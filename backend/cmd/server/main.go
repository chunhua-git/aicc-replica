package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"aicc-replica/backend/internal/api"
	"aicc-replica/backend/internal/config"
	"aicc-replica/backend/internal/dial"
	"aicc-replica/backend/internal/store"
	"aicc-replica/backend/internal/voice"
	"aicc-replica/backend/internal/worker"

	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer st.Pool.Close()

	// Redis is optional: warn but keep serving if it is down.
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr(cfg.RedisURL)})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("warning: redis unavailable (%s): %v — continuing without cache", cfg.RedisURL, err)
	} else {
		log.Printf("redis connected: %s", cfg.RedisURL)
	}
	defer rdb.Close()

	// Voice chain: real OpenAI-compatible clients when keys are set, mocks otherwise.
	llm := voice.NewLLM(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
	_ = voice.NewASR(cfg.ASRBaseURL, cfg.ASRAPIKey)
	_ = voice.NewTTS(cfg.TTSBaseURL, cfg.TTSAPIKey, cfg.TTSVoice)

	// Telephony: mock dial provider for MVP. Swap for a real
	// dial.DialProvider (SIP/VOS/Twilio) without touching the worker or API.
	dialer := dial.NewMockDialProvider(llm)
	log.Printf("dial provider: %s (mock: deterministic results by phone hash)", dialer.Name())

	w := worker.New(st, dialer, time.Duration(cfg.DialIntervalMs)*time.Millisecond)
	srv := api.New(cfg, st, w, llm, rdb)

	httpSrv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      srv.Router(),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
	}
	go func() {
		log.Printf("aicc-replica backend listening on :%s (voice llm=%s mock=%v)", cfg.Port, llm.Name(), llm.IsMock())
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

// redisAddr converts a redis:// URL into a host:port for go-redis.
func redisAddr(u string) string {
	// redis://localhost:6379/0 -> localhost:6379
	s := u
	for _, p := range []string{"redis://", "rediss://"} {
		if len(s) > len(p) && s[:len(p)] == p {
			s = s[len(p):]
			break
		}
	}
	for i, ch := range s {
		if ch == '/' {
			s = s[:i]
			break
		}
	}
	if s == "" {
		return "localhost:6379"
	}
	return s
}
