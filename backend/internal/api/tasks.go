package api

import (
	"net/http"
	"time"

	"aicc-replica/backend/internal/auth"
	"aicc-replica/backend/internal/httputil"

	"github.com/gin-gonic/gin"
)

type taskRow struct {
	ID             string     `json:"id"`
	TenantID       string     `json:"tenant_id"`
	Name           string     `json:"name"`
	CallType       string     `json:"call_type"`
	TaskType       int        `json:"task_type"`
	AgentID        *string    `json:"agent_id"`
	Status         string     `json:"status"`
	Active         bool       `json:"active"`
	MaxConcurrency int        `json:"max_concurrency"`
	CPS            int        `json:"cps"`
	DialIntervalMs int        `json:"dial_interval_ms"`
	StartTime      *time.Time `json:"start_time"`
	StopTime       *time.Time `json:"stop_time"`
	Remark         string     `json:"remark"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	TotalNumbers   int64      `json:"total_numbers,omitempty"`
	CalledNumbers  int64      `json:"called_numbers,omitempty"`
	AnsweredCount  int64      `json:"answered_count,omitempty"`
}

const taskCols = `id, tenant_id, name, call_type, task_type, agent_id, status, active,
	max_concurrency, cps, dial_interval_ms, start_time, stop_time, remark, created_at, updated_at`

func scanTask(row interface{ Scan(...interface{}) error }) (taskRow, error) {
	var t taskRow
	err := row.Scan(&t.ID, &t.TenantID, &t.Name, &t.CallType, &t.TaskType, &t.AgentID,
		&t.Status, &t.Active, &t.MaxConcurrency, &t.CPS, &t.DialIntervalMs,
		&t.StartTime, &t.StopTime, &t.Remark, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

type createTaskRequest struct {
	Name           string     `json:"name" binding:"required"`
	AgentID        *string    `json:"agent_id"`
	CallType       string     `json:"call_type"`
	TaskType       *int       `json:"task_type"`
	MaxConcurrency *int       `json:"max_concurrency"`
	CPS            *int       `json:"cps"`
	DialIntervalMs *int       `json:"dial_interval_ms"`
	StartTime      *time.Time `json:"start_time"`
	StopTime       *time.Time `json:"stop_time"`
	Remark         string     `json:"remark"`
}

func (s *Server) CreateTask(c *gin.Context) {
	var req createTaskRequest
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
	taskType := 7
	if req.TaskType != nil {
		taskType = *req.TaskType
	}
	maxConc := 5
	if req.MaxConcurrency != nil {
		maxConc = *req.MaxConcurrency
	}
	if maxConc < 1 {
		maxConc = 1
	}
	cps := 1
	if req.CPS != nil {
		cps = *req.CPS
	}
	interval := s.cfg.DialIntervalMs
	if req.DialIntervalMs != nil {
		interval = *req.DialIntervalMs
	}
	if req.AgentID != nil && *req.AgentID != "" {
		// Agent must belong to this tenant (or not exist at all).
		var tenantID string
		err := s.store.Pool.QueryRow(c.Request.Context(),
			`SELECT tenant_id FROM agents WHERE id=$1`, *req.AgentID).Scan(&tenantID)
		if err != nil {
			httputil.Fail(c, http.StatusBadRequest, "bad_request", "agent_id not found")
			return
		}
		if tenantID != auth.TenantID(c) {
			httputil.Fail(c, http.StatusForbidden, "forbidden", "agent belongs to another tenant")
			return
		}
	}
	var t taskRow
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`INSERT INTO tasks(tenant_id, name, call_type, task_type, agent_id, max_concurrency, cps,
		 dial_interval_ms, start_time, stop_time, remark)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING `+taskCols,
		auth.TenantID(c), req.Name, req.CallType, taskType, req.AgentID, maxConc, cps,
		interval, req.StartTime, req.StopTime, req.Remark).Scan(
		&t.ID, &t.TenantID, &t.Name, &t.CallType, &t.TaskType, &t.AgentID,
		&t.Status, &t.Active, &t.MaxConcurrency, &t.CPS, &t.DialIntervalMs,
		&t.StartTime, &t.StopTime, &t.Remark, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httputil.Created(c, t)
}

func (s *Server) ListTasks(c *gin.Context) {
	page, pageSize := httputil.Pagination(c)
	keyword := c.Query("keyword")
	status := c.Query("status")
	callType := c.Query("call_type")

	where := `WHERE tenant_id=$1`
	args := []interface{}{auth.TenantID(c)}
	n := 1
	if keyword != "" {
		n++
		where += ` AND name ILIKE $` + itoa(n)
		args = append(args, "%"+keyword+"%")
	}
	if status != "" {
		n++
		where += ` AND status=$` + itoa(n)
		args = append(args, status)
	}
	if callType != "" {
		n++
		where += ` AND call_type=$` + itoa(n)
		args = append(args, callType)
	}
	ctx := c.Request.Context()
	var total int64
	if err := s.store.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM tasks `+where, args...).Scan(&total); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	rows, err := s.store.Pool.Query(ctx,
		`SELECT `+taskCols+` FROM tasks `+where+
			` ORDER BY created_at DESC LIMIT $`+itoa(n+1)+` OFFSET $`+itoa(n+2),
		append(append([]interface{}{}, args...), pageSize, httputil.Offset(page, pageSize))...)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	items := []taskRow{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err == nil {
			items = append(items, t)
		}
	}
	httputil.OK(c, httputil.Page{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (s *Server) GetTask(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	t, err := scanTask(s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT `+taskCols+` FROM tasks WHERE id=$1`, c.Param("id")))
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "task not found")
		return
	}
	// Running overview counts.
	_ = s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT COUNT(*), COUNT(*) FILTER (WHERE status<>'pending'),
		 COUNT(*) FILTER (WHERE status='answered') FROM task_numbers WHERE task_id=$1`,
		t.ID).Scan(&t.TotalNumbers, &t.CalledNumbers, &t.AnsweredCount)
	httputil.OK(c, t)
}

type patchTaskRequest struct {
	Name           *string `json:"name"`
	Remark         *string `json:"remark"`
	MaxConcurrency *int    `json:"max_concurrency"`
	CPS            *int    `json:"cps"`
	DialIntervalMs *int    `json:"dial_interval_ms"`
}

func (s *Server) PatchTask(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	var req patchTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "invalid body")
		return
	}
	ctx := c.Request.Context()
	if req.Name != nil {
		_, _ = s.store.Pool.Exec(ctx, `UPDATE tasks SET name=$1 WHERE id=$2`, *req.Name, c.Param("id"))
	}
	if req.Remark != nil {
		_, _ = s.store.Pool.Exec(ctx, `UPDATE tasks SET remark=$1 WHERE id=$2`, *req.Remark, c.Param("id"))
	}
	if req.MaxConcurrency != nil && *req.MaxConcurrency >= 1 {
		_, _ = s.store.Pool.Exec(ctx, `UPDATE tasks SET max_concurrency=$1 WHERE id=$2`, *req.MaxConcurrency, c.Param("id"))
	}
	if req.CPS != nil && *req.CPS >= 1 {
		_, _ = s.store.Pool.Exec(ctx, `UPDATE tasks SET cps=$1 WHERE id=$2`, *req.CPS, c.Param("id"))
	}
	if req.DialIntervalMs != nil && *req.DialIntervalMs >= 0 {
		_, _ = s.store.Pool.Exec(ctx, `UPDATE tasks SET dial_interval_ms=$1 WHERE id=$2`, *req.DialIntervalMs, c.Param("id"))
	}
	s.GetTask(c)
}

// StartTask moves draft/paused -> running and launches the dial worker.
func (s *Server) StartTask(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	var status string
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT status FROM tasks WHERE id=$1`, c.Param("id")).Scan(&status)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "task not found")
		return
	}
	if status == "running" {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "task is already running")
		return
	}
	if status == "finished" {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "finished task cannot be restarted; create a copy instead")
		return
	}
	if _, err := s.store.Pool.Exec(c.Request.Context(),
		`UPDATE tasks SET status='running', active=true WHERE id=$1`, c.Param("id")); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	s.worker.Start(c.Param("id"))
	httputil.OK(c, gin.H{"id": c.Param("id"), "status": "running"})
}

// StopTask moves running -> paused and stops the dial worker.
func (s *Server) StopTask(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	s.worker.Stop(c.Param("id"))
	if _, err := s.store.Pool.Exec(c.Request.Context(),
		`UPDATE tasks SET status='paused' WHERE id=$1 AND status='running'`, c.Param("id")); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httputil.OK(c, gin.H{"id": c.Param("id"), "status": "paused"})
}

// ActivateTask wakes a dormant task (active=true) so it can be started.
func (s *Server) ActivateTask(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	if _, err := s.store.Pool.Exec(c.Request.Context(),
		`UPDATE tasks SET active=true WHERE id=$1`, c.Param("id")); err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	httputil.OK(c, gin.H{"id": c.Param("id"), "active": true})
}

// TaskStat returns task statistics. type= over_all | intention | answer_rate | number_status.
func (s *Server) TaskStat(c *gin.Context) {
	ok, _ := s.taskTenant(c, c.Param("id"))
	if !ok {
		return
	}
	statType := c.DefaultQuery("type", "over_all")
	ctx := c.Request.Context()
	taskID := c.Param("id")

	switch statType {
	case "intention":
		rows, err := s.store.Pool.Query(ctx,
			`SELECT COALESCE(intention_tag,''), COUNT(*) FROM call_records
			 WHERE task_id=$1 GROUP BY intention_tag ORDER BY intention_tag`, taskID)
		if err != nil {
			httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		defer rows.Close()
		dist := []gin.H{}
		var total int64
		for rows.Next() {
			var tag string
			var n int64
			if err := rows.Scan(&tag, &n); err == nil {
				if tag == "" {
					tag = "unknown"
				}
				dist = append(dist, gin.H{"intention": tag, "count": n})
				total += n
			}
		}
		httputil.OK(c, gin.H{"type": "intention", "total": total, "distribution": dist})
	case "answer_rate":
		var called, answered int64
		_ = s.store.Pool.QueryRow(ctx,
			`SELECT COUNT(*), COUNT(*) FILTER (WHERE status='answered') FROM task_numbers WHERE task_id=$1`,
			taskID).Scan(&called, &answered)
		rate := 0.0
		if called > 0 {
			rate = float64(answered) / float64(called)
		}
		httputil.OK(c, gin.H{
			"type": "answer_rate", "called": called, "answered": answered,
			"answer_rate": rate * 100, "unanswered": called - answered,
		})
	case "number_status":
		rows, err := s.store.Pool.Query(ctx,
			`SELECT status, COUNT(*) FROM task_numbers WHERE task_id=$1 GROUP BY status ORDER BY status`, taskID)
		if err != nil {
			httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
			return
		}
		defer rows.Close()
		dist := []gin.H{}
		var total int64
		for rows.Next() {
			var st string
			var n int64
			if err := rows.Scan(&st, &n); err == nil {
				dist = append(dist, gin.H{"status": st, "count": n})
				total += n
			}
		}
		httputil.OK(c, gin.H{"type": "number_status", "total": total, "distribution": dist})
	case "over_all":
		var total, called, answered int64
		var totalDur, avgDur float64
		_ = s.store.Pool.QueryRow(ctx,
			`SELECT COUNT(*), COUNT(*) FILTER (WHERE status<>'pending'),
			 COUNT(*) FILTER (WHERE status='answered') FROM task_numbers WHERE task_id=$1`,
			taskID).Scan(&total, &called, &answered)
		_ = s.store.Pool.QueryRow(ctx,
			`SELECT COALESCE(SUM(duration),0), COALESCE(AVG(duration),0) FROM call_records WHERE task_id=$1`,
			taskID).Scan(&totalDur, &avgDur)
		rate := 0.0
		if called > 0 {
			rate = float64(answered) / float64(called)
		}
		progress := 0.0
		if total > 0 {
			progress = float64(called) / float64(total)
		}
		httputil.OK(c, gin.H{
			"type": "over_all", "total": total, "total_numbers": total, "called": called, "pending": total - called,
			"answered": answered, "answer_rate": rate * 100, "completion_rate": progress * 100, "progress": progress,
			"total_duration_sec": int64(totalDur), "avg_duration_sec": avgDur,
		})
	default:
		httputil.Fail(c, http.StatusBadRequest, "bad_request",
			"type must be one of over_all, intention, answer_rate, number_status")
	}
}
