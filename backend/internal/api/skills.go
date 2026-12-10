package api

import (
	"net/http"

	"aicc-replica/backend/internal/httputil"

	"github.com/gin-gonic/gin"
)

// SkillTemplate is one of the 5 built-in hangup skill templates.
type SkillTemplate struct {
	TemplateID  string `json:"template_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

// The fixed built-in catalogue (plan §2.2.3: hangup skills first).
var skillTemplates = []SkillTemplate{
	{"opening-assistant-interrupt", "开场白小助理打断", "开场白阶段允许客户打断 AI，检测到客户说话即停止开场白", "hangup"},
	{"max-duration-hangup", "最大通话时长挂断", "通话达到最大时长后自动挂断", "hangup"},
	{"assistant-hangup", "小助理挂断", "小助理在对话结束时主动挂断", "hangup"},
	{"ai-decision-hangup", "AI判断挂断", "AI 判断对话已完成或无继续价值时挂断", "hangup"},
	{"angry-customer-hangup", "客户暴躁挂断", "检测到客户情绪激动/辱骂时礼貌结束并挂断", "hangup"},
}

func findTemplate(id string) *SkillTemplate {
	for i := range skillTemplates {
		if skillTemplates[i].TemplateID == id {
			return &skillTemplates[i]
		}
	}
	return nil
}

// ListSkillTemplates returns the 5 built-in templates.
func (s *Server) ListSkillTemplates(c *gin.Context) {
	httputil.OK(c, gin.H{"items": skillTemplates, "total": len(skillTemplates)})
}

type skillBinding struct {
	ID         string                 `json:"id"`
	AgentID    string                 `json:"agent_id"`
	TemplateID string                 `json:"template_id"`
	Name       string                 `json:"name"`
	Enabled    bool                   `json:"enabled"`
	Config     map[string]interface{} `json:"config"`
}

func (s *Server) ListSkills(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	rows, err := s.store.Pool.Query(c.Request.Context(),
		`SELECT id, agent_id, template_id, name, enabled, config FROM agent_skills
		 WHERE agent_id=$1 ORDER BY created_at`, c.Param("id"))
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	defer rows.Close()
	items := []skillBinding{}
	for rows.Next() {
		var b skillBinding
		var cfg []byte
		if err := rows.Scan(&b.ID, &b.AgentID, &b.TemplateID, &b.Name, &b.Enabled, &cfg); err == nil {
			b.Config = map[string]interface{}{}
			_ = jsonUnmarshal(cfg, &b.Config)
			items = append(items, b)
		}
	}
	httputil.OK(c, gin.H{"items": items, "total": len(items), "templates": skillTemplates})
}

type bindSkillRequest struct {
	TemplateID string                 `json:"template_id" binding:"required"`
	Enabled    *bool                  `json:"enabled"`
	Config     map[string]interface{} `json:"config"`
}

// BindSkill binds one of the 5 fixed templates to the agent.
func (s *Server) BindSkill(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	var req bindSkillRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "template_id is required")
		return
	}
	tpl := findTemplate(req.TemplateID)
	if tpl == nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "unknown skill template_id")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	cfgJSON := "{}"
	if req.Config != nil {
		if b, err := jsonMarshal(req.Config); err == nil {
			cfgJSON = string(b)
		}
	}
	var b skillBinding
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`INSERT INTO agent_skills(agent_id, template_id, name, enabled, config)
		 VALUES($1,$2,$3,$4,$5)
		 ON CONFLICT (agent_id, template_id) DO UPDATE SET enabled=EXCLUDED.enabled, config=EXCLUDED.config
		 RETURNING id, agent_id, template_id, name, enabled`,
		c.Param("id"), tpl.TemplateID, tpl.Name, enabled, cfgJSON).
		Scan(&b.ID, &b.AgentID, &b.TemplateID, &b.Name, &b.Enabled)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	b.Config = req.Config
	if b.Config == nil {
		b.Config = map[string]interface{}{}
	}
	httputil.Created(c, b)
}

// UnbindSkill removes a binding. :skill_id accepts either the binding id
// or the template_id.
func (s *Server) UnbindSkill(c *gin.Context) {
	if !s.agentTenant(c, c.Param("id")) {
		return
	}
	skillID := c.Param("skill_id")
	cmd, err := s.store.Pool.Exec(c.Request.Context(),
		`DELETE FROM agent_skills WHERE agent_id=$1 AND (id::text=$2 OR template_id=$2)`,
		c.Param("id"), skillID)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if cmd.RowsAffected() == 0 {
		httputil.Fail(c, http.StatusNotFound, "not_found", "skill binding not found")
		return
	}
	httputil.OK(c, gin.H{"deleted": true, "skill_id": skillID})
}
