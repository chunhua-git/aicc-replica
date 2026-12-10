package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"aicc-replica/backend/internal/auth"
	"aicc-replica/backend/internal/httputil"

	"github.com/gin-gonic/gin"
)

// --- Agent row / payload shapes ---

type agentRow struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	CallType      string    `json:"call_type"`
	Locale        string    `json:"locale"`
	Status        string    `json:"status"`
	PublishStatus int       `json:"publish_status"`
	Version       int       `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func publishStatusText(s int) string {
	switch s {
	case 0:
		return "unpublished"
	case 1:
		return "published"
	case 2:
		return "publish_failed"
	case 3:
		return "modified_unpublished"
	default:
		return "unknown"
	}
}

type createAgentRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	CallType    string `json:"call_type"`
	Locale      string `json:"locale"`
}

func defaultEnginesJSON() (asr, llm, tts, adv string) {
	asr = `{"engine":"default","language":"zh-CN","vad":true,"hotword_enabled":false}`
	llm = `{"model":"default","temperature":0.7,"top_p":0.9,"context_turns":10,"max_tokens":1024,"web_search":false}`
	tts = `{"engine":"default","voice":"xiaochun","speed":1.0,"pitch":1.0,"volume":1.0}`
	adv = `{"tolerance_time":3,"interrupt_enabled":true,"max_call_duration_sec":300}`
	return
}

func (s *Server) CreateAgent(c *gin.Context) {
	var req createAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "name is required")
		return
	}
	if req.CallType == "" {
		req.CallType = "outbound"
	}
	if req.CallType != "outbound" && req.CallType != "inbound" {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "call_type must be outbound or inbound")
		return
	}
	if req.Locale == "" {
		req.Locale = "zh-CN"
	}
	ctx := c.Request.Context()
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer tx.Rollback(ctx)
	var a agentRow
	err = tx.QueryRow(ctx,
		`INSERT INTO agents(tenant_id, name, description, call_type, locale)
		 VALUES($1,$2,$3,$4,$5)
		 RETURNING id, tenant_id, name, description, call_type, locale, status, publish_status, version, created_at, updated_at`,
		auth.TenantID(c), req.Name, req.Description, req.CallType, req.Locale).
		Scan(&a.ID, &a.TenantID, &a.Name, &a.Description, &a.CallType, &a.Locale,
			&a.Status, &a.PublishStatus, &a.Version, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO agent_prompts(agent_id) VALUES($1)`, a.ID); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	asr, llm, tts, adv := defaultEnginesJSON()
	if _, err := tx.Exec(ctx,
		`INSERT INTO agent_engine_configs(agent_id, asr, llm, tts, advanced) VALUES($1,$2,$3,$4,$5)`,
		a.ID, asr, llm, tts, adv); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httputil.Created(c, a)
}

func (s *Server) ListAgents(c *gin.Context) {
	page, pageSize := httputil.Pagination(c)
	keyword := c.Query("keyword")
	callType := c.Query("call_type")
	publishStatus := c.Query("publish_status")
	status := c.Query("status")

	where := `WHERE tenant_id=$1`
	args := []interface{}{auth.TenantID(c)}
	n := 1
	if keyword != "" {
		n++
		where += ` AND name ILIKE $` + itoa(n)
		args = append(args, "%"+keyword+"%")
	}
	if callType != "" {
		n++
		where += ` AND call_type=$` + itoa(n)
		args = append(args, callType)
	}
	if publishStatus != "" {
		n++
		where += ` AND publish_status=$` + itoa(n)
		args = append(args, publishStatus)
	}
	if status != "" {
		n++
		where += ` AND status=$` + itoa(n)
		args = append(args, status)
	}

	ctx := c.Request.Context()
	var total int64
	if err := s.store.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM agents `+where, args...).Scan(&total); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	rows, err := s.store.Pool.Query(ctx,
		`SELECT id, tenant_id, name, description, call_type, locale, status, publish_status,
		 version, created_at, updated_at FROM agents `+where+
			` ORDER BY created_at DESC LIMIT $`+itoa(n+1)+` OFFSET $`+itoa(n+2),
		append(append([]interface{}{}, args...), pageSize, httputil.Offset(page, pageSize))...)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	items := []agentRow{}
	for rows.Next() {
		var a agentRow
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Name, &a.Description, &a.CallType, &a.Locale,
			&a.Status, &a.PublishStatus, &a.Version, &a.CreatedAt, &a.UpdatedAt); err == nil {
			items = append(items, a)
		}
	}
	httputil.OK(c, httputil.Page{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (s *Server) GetAgent(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var a agentRow
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT id, tenant_id, name, description, call_type, locale, status, publish_status,
		 version, created_at, updated_at FROM agents WHERE id=$1`, c.Param("id")).
		Scan(&a.ID, &a.TenantID, &a.Name, &a.Description, &a.CallType, &a.Locale,
			&a.Status, &a.PublishStatus, &a.Version, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "agent not found")
		return
	}
	httputil.OK(c, a)
}

type patchAgentRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

func (s *Server) PatchAgent(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var req patchAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "invalid body")
		return
	}
	if req.Status != nil && *req.Status != "enabled" && *req.Status != "disabled" {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "status must be enabled or disabled")
		return
	}
	ctx := c.Request.Context()
	if req.Name != nil {
		if _, err := s.store.Pool.Exec(ctx,
			`UPDATE agents SET name=$1 WHERE id=$2`, *req.Name, c.Param("id")); err != nil {
			httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
	}
	if req.Description != nil {
		if _, err := s.store.Pool.Exec(ctx,
			`UPDATE agents SET description=$1 WHERE id=$2`, *req.Description, c.Param("id")); err != nil {
			httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
	}
	if req.Status != nil {
		if _, err := s.store.Pool.Exec(ctx,
			`UPDATE agents SET status=$1 WHERE id=$2`, *req.Status, c.Param("id")); err != nil {
			httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
	}
	// Any edit moves a published agent back to "modified, unpublished".
	_, _ = s.store.Pool.Exec(ctx,
		`UPDATE agents SET publish_status=3 WHERE id=$1 AND publish_status=1`, c.Param("id"))
	s.GetAgent(c)
}

// PublishAgent submits an async publish: status becomes 3 immediately and a
// background goroutine flips it to 1 (published) after PublishDelay.
func (s *Server) PublishAgent(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	id := c.Param("id")
	if _, err := s.store.Pool.Exec(c.Request.Context(),
		`UPDATE agents SET publish_status=3, version=version+1 WHERE id=$1`, id); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	delay := s.cfg.PublishDelay
	go func() {
		time.Sleep(delay)
		if _, err := s.store.Pool.Exec(contextBackground(),
			`UPDATE agents SET publish_status=1 WHERE id=$1 AND publish_status=3`, id); err != nil {
			// Best effort; a failed flip leaves status 3 (not a terminal state).
			return
		}
	}()
	httputil.OK(c, gin.H{
		"id": id, "publish_status": 3, "status": 3,
		"publish_status_text": publishStatusText(3),
		"message":             "publish submitted, poll publish-status",
	})
}

func (s *Server) PublishStatus(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var st, version int
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT publish_status, version FROM agents WHERE id=$1`, c.Param("id")).Scan(&st, &version)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "agent not found")
		return
	}
	httputil.OK(c, gin.H{
		"id": c.Param("id"), "publish_status": st, "status": st,
		"publish_status_text": publishStatusText(st),
		"terminal":            st == 1 || st == 2,
		"version":             version,
	})
}

// --- Prompt ---

type promptPayload struct {
	SystemPrompt   string `json:"system_prompt"`
	OpeningMode    string `json:"opening_mode"`
	OpeningContent string `json:"opening_content"`
}

func (s *Server) GetPrompt(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var p promptPayload
	var version int
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT system_prompt, opening_mode, opening_content, version FROM agent_prompts WHERE agent_id=$1`,
		c.Param("id")).Scan(&p.SystemPrompt, &p.OpeningMode, &p.OpeningContent, &version)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "prompt not found")
		return
	}
	httputil.OK(c, gin.H{
		"agent_id": c.Param("id"), "system_prompt": p.SystemPrompt,
		"opening_mode": p.OpeningMode, "opening_content": p.OpeningContent, "version": version,
	})
}

func (s *Server) PutPrompt(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var req promptPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "invalid body")
		return
	}
	if req.OpeningMode != "" && req.OpeningMode != "preset" && req.OpeningMode != "realtime" {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "opening_mode must be preset or realtime")
		return
	}
	if req.OpeningMode == "" {
		req.OpeningMode = "preset"
	}
	ctx := c.Request.Context()
	if _, err := s.store.Pool.Exec(ctx,
		`INSERT INTO agent_prompts(agent_id, system_prompt, opening_mode, opening_content, version)
		 VALUES($1,$2,$3,$4,1)
		 ON CONFLICT (agent_id) DO UPDATE SET system_prompt=EXCLUDED.system_prompt,
		 opening_mode=EXCLUDED.opening_mode, opening_content=EXCLUDED.opening_content,
		 version=agent_prompts.version+1`,
		c.Param("id"), req.SystemPrompt, req.OpeningMode, req.OpeningContent); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	_, _ = s.store.Pool.Exec(ctx,
		`UPDATE agents SET publish_status=3 WHERE id=$1 AND publish_status=1`, c.Param("id"))
	s.GetPrompt(c)
}

// --- Engines ---

type enginesPayload struct {
	ASR      json.RawMessage `json:"asr"`
	LLM      json.RawMessage `json:"llm"`
	TTS      json.RawMessage `json:"tts"`
	Advanced json.RawMessage `json:"advanced"`
}

func (s *Server) GetEngines(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var asr, llm, tts, adv []byte
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT asr, llm, tts, advanced FROM agent_engine_configs WHERE agent_id=$1`,
		c.Param("id")).Scan(&asr, &llm, &tts, &adv)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "engine config not found")
		return
	}
	httputil.OK(c, gin.H{
		"agent_id": c.Param("id"),
		"asr":      json.RawMessage(nullOr(asr)),
		"llm":      json.RawMessage(nullOr(llm)),
		"tts":      json.RawMessage(nullOr(tts)),
		"advanced": json.RawMessage(nullOr(adv)),
	})
}

func (s *Server) PutEngines(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var req enginesPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "invalid body")
		return
	}
	ctx := c.Request.Context()
	// Only provided groups are replaced; missing groups keep their value.
	if req.ASR != nil {
		_, _ = s.store.Pool.Exec(ctx,
			`UPDATE agent_engine_configs SET asr=$1 WHERE agent_id=$2`, string(req.ASR), c.Param("id"))
	}
	if req.LLM != nil {
		_, _ = s.store.Pool.Exec(ctx,
			`UPDATE agent_engine_configs SET llm=$1 WHERE agent_id=$2`, string(req.LLM), c.Param("id"))
	}
	if req.TTS != nil {
		_, _ = s.store.Pool.Exec(ctx,
			`UPDATE agent_engine_configs SET tts=$1 WHERE agent_id=$2`, string(req.TTS), c.Param("id"))
	}
	if req.Advanced != nil {
		_, _ = s.store.Pool.Exec(ctx,
			`UPDATE agent_engine_configs SET advanced=$1 WHERE agent_id=$2`, string(req.Advanced), c.Param("id"))
	}
	s.GetEngines(c)
}

func nullOr(b []byte) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

func itoa(n int) string { return strconv.Itoa(n) }

func contextBackground() context.Context { return context.Background() }
