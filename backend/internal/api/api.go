// Package api implements the HTTP API: routing, handlers and tenant scoping.
package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"aicc-replica/backend/internal/auth"
	"aicc-replica/backend/internal/config"
	"aicc-replica/backend/internal/httputil"
	"aicc-replica/backend/internal/store"
	"aicc-replica/backend/internal/voice"
	"aicc-replica/backend/internal/worker"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type Server struct {
	cfg    config.Config
	store  *store.Store
	worker *worker.Manager
	llm    voice.LLMProvider
	redis  *redis.Client
}

func New(cfg config.Config, s *store.Store, w *worker.Manager, llm voice.LLMProvider, rdb *redis.Client) *Server {
	return &Server{cfg: cfg, store: s, worker: w, llm: llm, redis: rdb}
}

func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) {
		redisOK := "unknown"
		if s.redis != nil {
			ctx := c.Request.Context()
			if err := s.redis.Ping(ctx).Err(); err == nil {
				redisOK = "ok"
			} else {
				redisOK = "unavailable"
			}
		}
		dbOK := "ok"
		if err := s.store.Pool.Ping(c.Request.Context()); err != nil {
			dbOK = "unavailable"
		}
		status := http.StatusOK
		if dbOK != "ok" {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{
			"success": dbOK == "ok", "status": "ok",
			"database": dbOK, "redis": redisOK,
			"voice_llm": s.llm.Name(), "voice_llm_mock": s.llm.IsMock(),
			"time": time.Now().Format(time.RFC3339),
		})
	})

	v1 := r.Group("/api/v1")
	v1.POST("/auth/login", s.Login)
	v1.GET("/auth/me", auth.Middleware(s.cfg.JWTSecret), s.Me)

	authed := v1.Group("")
	authed.Use(auth.Middleware(s.cfg.JWTSecret))
	{
		// Agents
		authed.POST("/agents", s.CreateAgent)
		authed.GET("/agents", s.ListAgents)
		authed.GET("/agents/skills/templates", s.ListSkillTemplates)
		authed.GET("/agents/:id", s.GetAgent)
		authed.PATCH("/agents/:id", s.PatchAgent)
		authed.POST("/agents/:id/publish", s.PublishAgent)
		authed.GET("/agents/:id/publish-status", s.PublishStatus)
		authed.GET("/agents/:id/prompt", s.GetPrompt)
		authed.PUT("/agents/:id/prompt", s.PutPrompt)
		authed.GET("/agents/:id/engines", s.GetEngines)
		authed.PUT("/agents/:id/engines", s.PutEngines)
		authed.GET("/agents/:id/skills", s.ListSkills)
		authed.POST("/agents/:id/skills", s.BindSkill)
		authed.DELETE("/agents/:id/skills/:skill_id", s.UnbindSkill)

		// Tasks
		authed.POST("/tasks", s.CreateTask)
		authed.GET("/tasks", s.ListTasks)
		authed.GET("/tasks/:id", s.GetTask)
		authed.PATCH("/tasks/:id", s.PatchTask)
		authed.POST("/tasks/:id/start", s.StartTask)
		authed.POST("/tasks/:id/stop", s.StopTask)
		authed.POST("/tasks/:id/activate", s.ActivateTask)
		authed.GET("/tasks/:id/stat", s.TaskStat)

		// Numbers
		authed.GET("/tasks/:id/numbers", s.ListNumbers)
		authed.POST("/tasks/:id/numbers", s.AddNumber)
		authed.POST("/tasks/:id/numbers/batch", s.BatchAddNumbers)
		authed.POST("/tasks/:id/numbers/import", s.ImportNumbers)

		// Call records
		authed.GET("/tasks/:id/records", s.ListRecords)
		authed.GET("/records/:id", s.GetRecord)

		// Account
		authed.GET("/account/data", s.AccountData)
	}
	return r
}

// --- shared helpers ---

// taskBelongsToTenant checks the task exists under the caller's tenant.
func (s *Server) taskTenant(c *gin.Context, taskID string) (bool, string) {
	var tenantID string
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT tenant_id FROM tasks WHERE id=$1`, taskID).Scan(&tenantID)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "task not found")
		return false, ""
	}
	if tenantID != auth.TenantID(c) {
		httputil.Fail(c, http.StatusForbidden, "forbidden", "task belongs to another tenant")
		return false, ""
	}
	return true, tenantID
}

// agentBelongsToTenant checks the agent exists under the caller's tenant.
func (s *Server) agentTenant(c *gin.Context, agentID string) bool {
	var tenantID string
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT tenant_id FROM agents WHERE id=$1`, agentID).Scan(&tenantID)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "agent not found")
		return false
	}
	if tenantID != auth.TenantID(c) {
		httputil.Fail(c, http.StatusForbidden, "forbidden", "agent belongs to another tenant")
		return false
	}
	return true
}

// normalizePhone strips spaces/dashes and a leading +86.
func normalizePhone(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, " ", "")
	p = strings.ReplaceAll(p, "-", "")
	p = strings.TrimPrefix(p, "+86")
	p = strings.TrimPrefix(p, "86")
	return p
}

func validPhone(p string) bool {
	if len(p) < 7 || len(p) > 15 {
		return false
	}
	for _, ch := range p {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// parseTimeParam accepts RFC3339 or YYYY-MM-DD.
func parseTimeParam(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func jsonUnmarshal(b []byte, v interface{}) error { return json.Unmarshal(b, v) }
func jsonMarshal(v interface{}) ([]byte, error)   { return json.Marshal(v) }
