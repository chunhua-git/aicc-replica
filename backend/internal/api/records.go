package api

import (
	"net/http"
	"time"

	"aicc-replica/backend/internal/auth"
	"aicc-replica/backend/internal/httputil"

	"github.com/gin-gonic/gin"
)

type recordRow struct {
	ID           string     `json:"id"`
	TaskID       string     `json:"task_id"`
	NumberID     *string    `json:"number_id"`
	Phone        string     `json:"phone"`
	StartAt      time.Time  `json:"start_at"`
	AnswerAt     *time.Time `json:"answer_at"`
	EndAt        time.Time  `json:"end_at"`
	Duration     int        `json:"duration"`
	Rounds       int        `json:"rounds"`
	RecordingURL string     `json:"recording_url"`
	IntentionTag string     `json:"intention_tag"`
	IntentionLog string     `json:"intention_log"`
	HangupReason string     `json:"hangup_reason"`
	Simulated    bool       `json:"simulated"`
	DialProvider string     `json:"dial_provider"`
	CreatedAt    time.Time  `json:"created_at"`
}

const recordCols = `id, task_id, number_id, phone, start_at, answer_at, end_at, duration,
	rounds, recording_url, intention_tag, intention_log, hangup_reason, simulated, dial_provider, created_at`

func scanRecord(row interface{ Scan(...interface{}) error }) (recordRow, error) {
	var r recordRow
	err := row.Scan(&r.ID, &r.TaskID, &r.NumberID, &r.Phone, &r.StartAt, &r.AnswerAt, &r.EndAt,
		&r.Duration, &r.Rounds, &r.RecordingURL, &r.IntentionTag, &r.IntentionLog,
		&r.HangupReason, &r.Simulated, &r.DialProvider, &r.CreatedAt)
	return r, err
}

// ListRecords lists a task's call records with phone/intention/time filters.
func (s *Server) ListRecords(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	page, pageSize := httputil.Pagination(c)
	phone := c.Query("phone")
	intention := c.Query("intention")
	startAt, hasStart := parseTimeParam(c.Query("start_at"))
	endAt, hasEnd := parseTimeParam(c.Query("end_at"))

	where := `WHERE task_id=$1`
	args := []interface{}{c.Param("id")}
	n := 1
	if phone != "" {
		n++
		where += ` AND phone ILIKE $` + itoa(n)
		args = append(args, "%"+phone+"%")
	}
	if intention != "" {
		n++
		where += ` AND intention_tag=$` + itoa(n)
		args = append(args, intention)
	}
	if hasStart {
		n++
		where += ` AND start_at >= $` + itoa(n)
		args = append(args, startAt)
	}
	if hasEnd {
		n++
		where += ` AND start_at <= $` + itoa(n)
		args = append(args, endAt)
	}
	ctx := c.Request.Context()
	var total int64
	if err := s.store.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM call_records `+where, args...).Scan(&total); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	rows, err := s.store.Pool.Query(ctx,
		`SELECT `+recordCols+` FROM call_records `+where+
			` ORDER BY start_at DESC LIMIT $`+itoa(n+1)+` OFFSET $`+itoa(n+2),
		append(append([]interface{}{}, args...), pageSize, httputil.Offset(page, pageSize))...)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	items := []recordRow{}
	for rows.Next() {
		r, err := scanRecord(rows)
		if err == nil {
			items = append(items, r)
		}
	}
	httputil.OK(c, httputil.Page{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type transcriptTurn struct {
	Seq     int    `json:"seq"`
	Role    string `json:"role"`
	Text    string `json:"text"`
	StartMs int    `json:"start_ms"`
	EndMs   int    `json:"end_ms"`
}

// GetRecord returns one record with its full transcript turns.
func (s *Server) GetRecord(c *gin.Context) {
	ctx := c.Request.Context()
	r, err := scanRecord(s.store.Pool.QueryRow(ctx,
		`SELECT `+recordCols+` FROM call_records WHERE id=$1 AND tenant_id=$2`,
		c.Param("id"), auth.TenantID(c)))
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "record not found")
		return
	}
	rows, err := s.store.Pool.Query(ctx,
		`SELECT seq, role, text, start_ms, end_ms FROM transcript_turns
		 WHERE record_id=$1 ORDER BY seq`, r.ID)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	turns := []transcriptTurn{}
	for rows.Next() {
		var t transcriptTurn
		if err := rows.Scan(&t.Seq, &t.Role, &t.Text, &t.StartMs, &t.EndMs); err == nil {
			turns = append(turns, t)
		}
	}
	httputil.OK(c, gin.H{
		"record":           r,
		"transcript":       turns,
		"transcript_turns": turns,
		"warnings":         transcriptWarnings(turns),
	})
}

func transcriptWarnings(turns []transcriptTurn) []string {
	warnings := []string{}
	hasAI, hasCustomer := false, false
	for _, t := range turns {
		if t.Role == "ai" {
			hasAI = true
		}
		if t.Role == "customer" {
			hasCustomer = true
		}
	}
	if !hasAI {
		warnings = append(warnings, "missing AI replies in transcript")
	}
	if !hasCustomer {
		warnings = append(warnings, "missing customer replies in transcript (ASR incomplete?)")
	}
	return warnings
}

// AccountData returns tenant-level stats computed from real tables:
// balance, spend estimate, call volume, answer rate, intention A/B counts.
// Query: ?range=today|7d|30d or ?start_date=YYYY-MM-DD&end_date=YYYY-MM-DD (max 31 days).
func (s *Server) AccountData(c *gin.Context) {
	ctx := c.Request.Context()
	tenantID := auth.TenantID(c)

	end := time.Now()
	start := end.AddDate(0, 0, -6)
	switch c.Query("range") {
	case "today":
		start = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
	case "30d":
		start = end.AddDate(0, 0, -29)
	case "7d", "":
		start = end.AddDate(0, 0, -6)
	}
	if sd, ok := parseTimeParam(c.Query("start_date")); ok {
		start = sd
	}
	if ed, ok := parseTimeParam(c.Query("end_date")); ok {
		// End of day for a bare date.
		if ed.Hour() == 0 && ed.Minute() == 0 && ed.Second() == 0 {
			ed = ed.Add(24*time.Hour - time.Second)
		}
		end = ed
	}
	if end.Sub(start) > 31*24*time.Hour {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "date range must be at most 31 days")
		return
	}

	balance, err := s.store.TenantBalance(ctx, tenantID)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	var totalCalls, answered, totalDur int64
	var intentionA, intentionB int64
	_ = s.store.Pool.QueryRow(ctx,
		`SELECT COUNT(*),
		 COUNT(*) FILTER (WHERE answer_at IS NOT NULL),
		 COALESCE(SUM(duration),0),
		 COUNT(*) FILTER (WHERE intention_tag='A'),
		 COUNT(*) FILTER (WHERE intention_tag='B')
		 FROM call_records WHERE tenant_id=$1 AND start_at >= $2 AND start_at <= $3`,
		tenantID, start, end).Scan(&totalCalls, &answered, &totalDur, &intentionA, &intentionB)

	answerRate := 0.0
	if totalCalls > 0 {
		answerRate = float64(answered) / float64(totalCalls)
	}
	abRate := 0.0
	if totalCalls > 0 {
		abRate = float64(intentionA+intentionB) / float64(totalCalls)
	}
	// Spend estimate: mock telephony rate, labelled as such (no billing table in MVP).
	const costPerMinute = 0.12
	costEstimate := float64(totalDur) / 60.0 * costPerMinute

	httputil.OK(c, gin.H{
		"balance_cents": balance, "balance": float64(balance) / 100.0,
		"currency":   "CNY",
		"start_date": start.Format("2006-01-02"), "end_date": end.Format("2006-01-02"),
		"total_calls": totalCalls, "answered_calls": answered,
		"unanswered_calls": totalCalls - answered, "answer_rate": answerRate,
		"total_duration_sec": totalDur,
		"avg_duration_sec": func() float64 {
			if totalCalls == 0 {
				return 0
			}
			return float64(totalDur) / float64(totalCalls)
		}(),
		"intention_a": intentionA, "intention_b": intentionB, "ab_rate": abRate,
		"cost_estimate":         costEstimate,
		"cost_rate_per_minute":  costPerMinute,
		"cost_estimate_is_mock": true,
		"cost_estimate_note":    "no billing table in MVP; estimate = duration_minutes x 0.12 CNY/min",
	})
}
