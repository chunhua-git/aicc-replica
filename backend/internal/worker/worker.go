// Package worker runs the dial loop for a task: it pulls pending numbers and
// dials them through a dial.DialProvider with a bounded goroutine pool
// (max_concurrency), writing call_records + transcript_turns for every
// attempt. The provider is injected, so real telephony only swaps the
// provider, never this code.
package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"aicc-replica/backend/internal/dial"
	"aicc-replica/backend/internal/store"
)

type Manager struct {
	store    *store.Store
	dialer   dial.DialProvider
	mu       sync.Mutex
	running  map[string]context.CancelFunc
	interval time.Duration
}

func New(s *store.Store, d dial.DialProvider, interval time.Duration) *Manager {
	return &Manager{store: s, dialer: d, running: map[string]context.CancelFunc{}, interval: interval}
}

func (m *Manager) IsRunning(taskID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.running[taskID]
	return ok
}

// Start launches the dial loop for a task in the background. Safe to call
// twice: the second call is a no-op while a loop is already running.
func (m *Manager) Start(taskID string) {
	m.mu.Lock()
	if _, ok := m.running[taskID]; ok {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.running[taskID] = cancel
	m.mu.Unlock()
	go m.run(ctx, taskID)
}

// Stop cancels the dial loop for a task (the task row itself is updated by
// the API handler).
func (m *Manager) Stop(taskID string) {
	m.mu.Lock()
	cancel, ok := m.running[taskID]
	if ok {
		delete(m.running, taskID)
	}
	m.mu.Unlock()
	if ok {
		cancel()
	}
}

func (m *Manager) run(ctx context.Context, taskID string) {
	defer func() {
		m.mu.Lock()
		delete(m.running, taskID)
		m.mu.Unlock()
	}()
	log.Printf("worker: task %s dial loop started (provider=%s)", taskID, m.dialer.Name())

	for {
		select {
		case <-ctx.Done():
			log.Printf("worker: task %s dial loop stopped", taskID)
			return
		default:
		}

		// Re-check the task is still running and fetch its config.
		var status string
		var maxConc, dialInterval int
		var agentID *string
		err := m.store.Pool.QueryRow(ctx,
			`SELECT status, max_concurrency, dial_interval_ms, agent_id FROM tasks WHERE id=$1`,
			taskID).Scan(&status, &maxConc, &dialInterval, &agentID)
		if err != nil {
			log.Printf("worker: task %s lookup failed: %v", taskID, err)
			return
		}
		if status != "running" {
			log.Printf("worker: task %s no longer running (%s), loop exits", taskID, status)
			return
		}

		// Fetch one batch of pending numbers.
		rows, err := m.store.Pool.Query(ctx,
			`SELECT id, phone, name, company FROM task_numbers
			 WHERE task_id=$1 AND status='pending' ORDER BY created_at LIMIT 50`, taskID)
		if err != nil {
			log.Printf("worker: task %s fetch numbers failed: %v", taskID, err)
			return
		}
		type num struct {
			id, phone, name, company string
		}
		var numbers []num
		for rows.Next() {
			var n num
			if err := rows.Scan(&n.id, &n.phone, &n.name, &n.company); err == nil {
				numbers = append(numbers, n)
			}
		}
		rows.Close()
		if len(numbers) == 0 {
			// All done: mark finished.
			if _, err := m.store.Pool.Exec(ctx,
				`UPDATE tasks SET status='finished' WHERE id=$1 AND status='running'`, taskID); err != nil {
				log.Printf("worker: task %s finish update failed: %v", taskID, err)
			} else {
				log.Printf("worker: task %s finished (no pending numbers)", taskID)
			}
			return
		}

		// Agent opening line for the transcript.
		opening := ""
		if agentID != nil {
			_ = m.store.Pool.QueryRow(ctx,
				`SELECT opening_content FROM agent_prompts WHERE agent_id=$1`, *agentID).Scan(&opening)
		}

		if maxConc < 1 {
			maxConc = 1
		}
		sem := make(chan struct{}, maxConc)
		var wg sync.WaitGroup
		for _, n := range numbers {
			select {
			case <-ctx.Done():
				wg.Wait()
				return
			default:
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(n num) {
				defer wg.Done()
				defer func() { <-sem }()
				m.dialOne(ctx, taskID, agentID, opening, n)
			}(n)
			interval := time.Duration(dialInterval) * time.Millisecond
			if interval <= 0 {
				interval = m.interval
			}
			time.Sleep(interval)
		}
		wg.Wait()
		// Loop again for the next batch (or finish if none left).
	}
}

func (m *Manager) dialOne(ctx context.Context, taskID string, agentID *string, opening string, n struct {
	id, phone, name, company string
}) {
	res, err := m.dialer.Dial(ctx,
		dial.Task{ID: taskID, AgentID: deref(agentID)},
		dial.Number{ID: n.id, Phone: n.phone, Name: n.name, Company: n.company},
		opening)
	if err != nil {
		log.Printf("worker: task %s phone %s dial error: %v", taskID, n.phone, err)
		return
	}
	log.Printf("worker: task %s phone %s -> %s intention=%s duration=%ds simulated=%v",
		taskID, n.phone, res.Status, res.Intention, res.DurationSec, res.Simulated)

	// Tenant id for the record (denormalised for fast account stats).
	var tenantID string
	_ = m.store.Pool.QueryRow(ctx, `SELECT tenant_id FROM tasks WHERE id=$1`, taskID).Scan(&tenantID)

	tx, err := m.store.Pool.Begin(ctx)
	if err != nil {
		log.Printf("worker: task %s begin tx failed: %v", taskID, err)
		return
	}
	defer tx.Rollback(ctx)

	var recordID string
	numberStatus := "called"
	switch res.Status {
	case "answered":
		numberStatus = "answered"
	case "no_answer":
		numberStatus = "no_answer"
	case "busy":
		numberStatus = "busy"
	case "invalid":
		numberStatus = "invalid"
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO call_records(task_id, number_id, tenant_id, phone, start_at, answer_at, end_at,
		 duration, rounds, intention_tag, intention_log, hangup_reason, simulated, dial_provider)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id`,
		taskID, n.id, tenantID, n.phone, res.StartAt, res.AnswerAt, res.EndAt,
		res.DurationSec, len(res.Turns), res.Intention, res.IntentionLog, res.HangupReason,
		res.Simulated, res.Provider).Scan(&recordID)
	if err != nil {
		log.Printf("worker: task %s insert record failed: %v", taskID, err)
		return
	}
	for i, t := range res.Turns {
		if _, err := tx.Exec(ctx,
			`INSERT INTO transcript_turns(record_id, seq, role, text, start_ms, end_ms)
			 VALUES($1,$2,$3,$4,$5,$6)`,
			recordID, i+1, t.Role, t.Text, t.StartMs, t.EndMs); err != nil {
			log.Printf("worker: task %s insert turn failed: %v", taskID, err)
			return
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE task_numbers SET status=$1, call_id=$2, call_time=$3, duration=$4,
		 hangup_reason=$5, intention_tag=$6 WHERE id=$7`,
		numberStatus, recordID, res.StartAt, res.DurationSec, res.HangupReason, res.Intention, n.id); err != nil {
		log.Printf("worker: task %s update number failed: %v", taskID, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("worker: task %s commit failed: %v", taskID, err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
