// Package dial abstracts the telephony layer.
//
// DialProvider is the single seam between the dial worker and any real
// telephony backend (SIP/VOS/cloud call centre/Twilio). Swapping the
// implementation only requires providing a new DialProvider; the worker,
// storage and API layers never change.
package dial

import (
	"context"
	"time"
)

// TranscriptTurn is one turn of a call transcript.
type TranscriptTurn struct {
	Role    string `json:"role"` // "ai" | "customer"
	Text    string `json:"text"`
	StartMs int    `json:"start_ms"`
	EndMs   int    `json:"end_ms"`
}

// CallResult is what a dial attempt produces, whatever the provider.
type CallResult struct {
	Status       string // answered | no_answer | busy | invalid
	DurationSec  int
	StartAt      time.Time
	AnswerAt     *time.Time
	EndAt        time.Time
	Intention    string // A-F when answered, "" otherwise
	IntentionLog string
	HangupReason string
	Turns        []TranscriptTurn
	Simulated    bool   // true when produced by a mock/simulated provider
	Provider     string // e.g. "mock", "vos", "twilio"
}

// Number is the minimal dial target the provider needs.
type Number struct {
	ID      string
	Phone   string
	Name    string
	Company string
}

// Task is the minimal task context the provider needs.
type Task struct {
	ID             string
	Name           string
	AgentID        string
	MaxConcurrency int
	DialIntervalMs int
}

// DialProvider dials one number for one task and returns the outcome.
type DialProvider interface {
	Dial(ctx context.Context, task Task, number Number, opening string) (CallResult, error)
	Name() string
}
