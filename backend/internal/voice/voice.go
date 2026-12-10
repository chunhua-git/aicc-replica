// Package voice abstracts the ASR -> LLM -> TTS chain.
//
// Each link is a Provider interface. The OpenAI-compatible HTTP clients
// below work with any OpenAI-compatible endpoint (OpenAI, DeepSeek,
// Qwen, Kimi, GLM, ...); when no API key is configured the factory returns
// the mock implementations instead, and the mock branch is explicit:
// MockLLM.IsMock() == true, logs say voice=mock, and call records carry
// simulated=true so a simulated transcript can never be mistaken for a
// real one.
package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// LLMProvider generates chat text.
type LLMProvider interface {
	Chat(ctx context.Context, system string, messages []Message) (string, error)
	Name() string
	IsMock() bool
}

// ASRProvider transcribes audio bytes to text.
type ASRProvider interface {
	Transcribe(ctx context.Context, audio []byte, format string) (string, error)
	Name() string
	IsMock() bool
}

// TTSProvider synthesizes speech audio from text.
type TTSProvider interface {
	Synthesize(ctx context.Context, text string) ([]byte, error)
	Name() string
	IsMock() bool
}

// ---------- Mock providers (no key configured) ----------

type MockLLM struct{}

func (MockLLM) Name() string { return "mock" }
func (MockLLM) IsMock() bool { return true }
func (MockLLM) Chat(_ context.Context, _ string, _ []Message) (string, error) {
	return "嗯，我先了解一下。", nil
}

type MockASR struct{}

func (MockASR) Name() string { return "mock" }
func (MockASR) IsMock() bool { return true }
func (MockASR) Transcribe(_ context.Context, _ []byte, _ string) (string, error) {
	return "", nil
}

type MockTTS struct{}

func (MockTTS) Name() string { return "mock" }
func (MockTTS) IsMock() bool { return true }
func (MockTTS) Synthesize(_ context.Context, _ string) ([]byte, error) {
	return []byte{}, nil
}

// ---------- OpenAI-compatible HTTP clients ----------

type OpenAICompatibleLLM struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  *http.Client
}

func (p *OpenAICompatibleLLM) Name() string { return "openai-compatible" }
func (p *OpenAICompatibleLLM) IsMock() bool { return false }

func (p *OpenAICompatibleLLM) Chat(ctx context.Context, system string, messages []Message) (string, error) {
	msgs := []Message{{Role: "system", Content: system}}
	msgs = append(msgs, messages...)
	body, _ := json.Marshal(map[string]interface{}{
		"model": p.Model, "messages": msgs, "temperature": 0.7,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(p.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	resp, err := p.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("llm http %d: %s", resp.StatusCode, string(data))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("llm: empty choices")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

type OpenAICompatibleASR struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func (p *OpenAICompatibleASR) Name() string { return "openai-compatible" }
func (p *OpenAICompatibleASR) IsMock() bool { return false }

func (p *OpenAICompatibleASR) Transcribe(ctx context.Context, audio []byte, format string) (string, error) {
	if format == "" {
		format = "wav"
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("model", "whisper-1")
	_ = w.WriteField("language", "zh")
	fw, err := w.CreateFormFile("file", "audio."+format)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write(audio); err != nil {
		return "", err
	}
	_ = w.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(p.BaseURL, "/")+"/audio/transcriptions", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	resp, err := p.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("asr http %d: %s", resp.StatusCode, string(data))
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", err
	}
	return out.Text, nil
}

type OpenAICompatibleTTS struct {
	BaseURL string
	APIKey  string
	Model   string
	Voice   string
	Client  *http.Client
}

func (p *OpenAICompatibleTTS) Name() string { return "openai-compatible" }
func (p *OpenAICompatibleTTS) IsMock() bool { return false }

func (p *OpenAICompatibleTTS) Synthesize(ctx context.Context, text string) ([]byte, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"model": p.Model, "input": text, "voice": p.Voice, "response_format": "mp3",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(p.BaseURL, "/")+"/audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tts http %d: %s", resp.StatusCode, string(data))
	}
	return data, nil
}

// ---------- Factories: real client when a key is set, mock otherwise ----------

func NewLLM(baseURL, apiKey, model string) LLMProvider {
	if strings.TrimSpace(apiKey) == "" {
		log.Printf("voice: LLM_API_KEY not set, using MockLLM (simulated transcripts)")
		return MockLLM{}
	}
	log.Printf("voice: LLM configured (openai-compatible, base=%s model=%s)", baseURL, model)
	return &OpenAICompatibleLLM{BaseURL: baseURL, APIKey: apiKey, Model: model,
		Client: &http.Client{Timeout: 60 * time.Second}}
}

func NewASR(baseURL, apiKey string) ASRProvider {
	if strings.TrimSpace(apiKey) == "" {
		log.Printf("voice: ASR_API_KEY not set, using MockASR")
		return MockASR{}
	}
	log.Printf("voice: ASR configured (openai-compatible, base=%s)", baseURL)
	return &OpenAICompatibleASR{BaseURL: baseURL, APIKey: apiKey,
		Client: &http.Client{Timeout: 120 * time.Second}}
}

func NewTTS(baseURL, apiKey, voiceName string) TTSProvider {
	if strings.TrimSpace(apiKey) == "" {
		log.Printf("voice: TTS_API_KEY not set, using MockTTS")
		return MockTTS{}
	}
	log.Printf("voice: TTS configured (openai-compatible, base=%s voice=%s)", baseURL, voiceName)
	return &OpenAICompatibleTTS{BaseURL: baseURL, APIKey: apiKey, Model: "tts-1", Voice: voiceName,
		Client: &http.Client{Timeout: 120 * time.Second}}
}
