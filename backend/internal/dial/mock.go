package dial

import (
	"context"
	"fmt"
	"hash/fnv"
	"log"
	"math/rand"
	"strings"
	"time"

	"aicc-replica/backend/internal/voice"
)

// MockDialProvider deterministically simulates dial outcomes from the phone
// number hash, so the same number always yields the same result:
// ~60% answered (with a 4-10 turn simulated transcript and an A-F
// intention), the rest split between no_answer / busy / invalid.
// Answered call duration is 30-180s. Nothing here touches a real network.
type MockDialProvider struct {
	llm voice.LLMProvider
}

func NewMockDialProvider(llm voice.LLMProvider) *MockDialProvider {
	return &MockDialProvider{llm: llm}
}

func (m *MockDialProvider) Name() string { return "mock" }

func hash64(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

var customerReplies = map[string][]string{
	"A": {"嗯，这个我正需要，你详细说说。", "额度多少？利率怎么算？", "可以，我想了解一下申请流程。"},
	"B": {"听起来还行，不过我最近比较忙。", "先发点资料我看看吧。", "利率能再低一点吗？"},
	"C": {"我先了解一下，不着急。", "哦，这样啊，我考虑考虑。", "你们是哪家公司来着？"},
	"D": {"我现在不需要，谢谢。", "我手头有别的渠道了。", "以后再说吧。"},
	"E": {"不需要，别再打了。", "我很忙，挂了。", "不要给我打电话了。"},
	"F": {"", "喂？喂？听不清……", "你打错了。"},
}

var aiFollowups = []string{
	"明白，那我简单介绍一下我们的核心优势，大概一分钟。",
	"好的，那我跟您确认一下，您目前最关心的是额度还是利率呢？",
	"没问题，我理解。那我最后再跟您同步一个关键信息。",
	"感谢您的反馈，那我再补充一点，方便您对比参考。",
}

func pickIntent(r *rand.Rand) string {
	// Weighted A-F: A 10%, B 20%, C 30%, D 20%, E 10%, F 10%.
	v := r.Intn(100)
	switch {
	case v < 10:
		return "A"
	case v < 30:
		return "B"
	case v < 60:
		return "C"
	case v < 80:
		return "D"
	case v < 90:
		return "E"
	default:
		return "F"
	}
}

func (m *MockDialProvider) Dial(ctx context.Context, task Task, number Number, opening string) (CallResult, error) {
	seed := hash64(task.ID + ":" + number.Phone)
	r := rand.New(rand.NewSource(int64(seed)))
	start := time.Now()
	voiceMode := "mock"
	if m.llm != nil {
		voiceMode = m.llm.Name()
	}
	log.Printf("dial: provider=mock voice=%s task=%s phone=%s", voiceMode, task.ID, number.Phone)

	roll := r.Intn(100)
	var status, hangup string
	switch {
	case roll < 60:
		status = "answered"
	case roll < 78:
		status = "no_answer"
		hangup = "no_answer"
	case roll < 90:
		status = "busy"
		hangup = "busy"
	default:
		status = "invalid"
		hangup = "invalid_number"
	}

	end := start.Add(time.Duration(5+r.Intn(10)) * time.Second)
	if status != "answered" {
		return CallResult{
			Status: status, DurationSec: int(end.Sub(start).Seconds()),
			StartAt: start, EndAt: end, HangupReason: hangup,
			Simulated: true, Provider: "mock",
		}, nil
	}

	// Answered: 30-180s, 4-10 transcript turns, A-F intention.
	duration := 30 + r.Intn(151)
	answerAt := start.Add(2 * time.Second)
	end = start.Add(time.Duration(duration) * time.Second)
	intention := pickIntent(r)
	rounds := 1 + r.Intn(4) // 1-4 exchanges => 4-10 turns (opening + closing included)
	if opening == "" {
		opening = "您好，我是 AI 语音助手，打扰您一分钟可以吗？"
	}
	turns := []TranscriptTurn{}
	ms := 0
	add := func(role, text string) {
		d := 2000 + r.Intn(4000)
		turns = append(turns, TranscriptTurn{Role: role, Text: text, StartMs: ms, EndMs: ms + d})
		ms += d + 500
	}
	add("ai", opening)
	replies := customerReplies[intention]
	for i := 0; i < rounds; i++ {
		cust := replies[r.Intn(len(replies))]
		if cust == "" {
			cust = "喂？听不清……你说什么？"
		}
		// If a real LLM is configured, ask it for the customer reply;
		// on any error fall back to the canned mock reply.
		if m.llm != nil && !m.llm.IsMock() {
			if gen, err := m.llm.Chat(ctx, "你正在扮演一位接到推销电话的客户，用一句简短口语中文回应。", []voice.Message{
				{Role: "user", Content: fmt.Sprintf("AI说：%s", turns[len(turns)-1].Text)},
			}); err == nil && strings.TrimSpace(gen) != "" {
				cust = strings.TrimSpace(gen)
			}
		}
		add("customer", cust)
		if i < rounds-1 {
			add("ai", aiFollowups[r.Intn(len(aiFollowups))])
		}
	}
	add("ai", "好的，感谢您的时间，祝您生活愉快，再见。")

	hangup = "customer_hangup"
	if intention == "E" {
		hangup = "customer_rejected"
	}
	return CallResult{
		Status: "answered", DurationSec: duration,
		StartAt: start, AnswerAt: &answerAt, EndAt: end,
		Intention:    intention,
		IntentionLog: fmt.Sprintf("mock intention classifier: %s (deterministic hash of phone)", intention),
		HangupReason: hangup,
		Turns:        turns,
		Simulated:    true,
		Provider:     "mock",
	}, nil
}
