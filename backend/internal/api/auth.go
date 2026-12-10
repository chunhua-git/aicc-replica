package api

import (
	"net/http"

	"aicc-replica/backend/internal/auth"
	"aicc-replica/backend/internal/httputil"

	"github.com/gin-gonic/gin"
)

type loginRequest struct {
	Phone    string `json:"phone" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login authenticates by phone + password and returns a 24h JWT.
func (s *Server) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.Fail(c, http.StatusBadRequest, "bad_request", "phone and password are required")
		return
	}
	var userID, tenantID, hash, name, role, status string
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT id, tenant_id, password_hash, name, role, status FROM users
		 WHERE phone=$1 ORDER BY created_at LIMIT 1`, normalizePhone(req.Phone)).
		Scan(&userID, &tenantID, &hash, &name, &role, &status)
	if err != nil || status != "active" || !auth.CheckPassword(hash, req.Password) {
		httputil.Fail(c, http.StatusUnauthorized, "invalid_credentials", "phone or password is incorrect")
		return
	}
	token, err := auth.IssueToken(s.cfg.JWTSecret, userID, tenantID, normalizePhone(req.Phone), role, s.cfg.JWTExpiry)
	if err != nil {
		httputil.Fail(c, http.StatusInternalServerError, "internal", "failed to issue token")
		return
	}
	httputil.OK(c, gin.H{
		"token":      token,
		"expires_in": int(s.cfg.JWTExpiry.Seconds()),
		"token_type": "Bearer",
		"user": gin.H{
			"id": userID, "tenant_id": tenantID,
			"phone": normalizePhone(req.Phone), "name": name, "role": role,
		},
	})
}

// Me returns the current user + tenant.
func (s *Server) Me(c *gin.Context) {
	var name, role, status string
	err := s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT name, role, status FROM users WHERE id=$1`, auth.UserID(c)).
		Scan(&name, &role, &status)
	if err != nil {
		httputil.Fail(c, http.StatusNotFound, "not_found", "user not found")
		return
	}
	var tenantName, brandName, plan string
	_ = s.store.Pool.QueryRow(c.Request.Context(),
		`SELECT name, brand_name, plan FROM tenants WHERE id=$1`, auth.TenantID(c)).
		Scan(&tenantName, &brandName, &plan)
	httputil.OK(c, gin.H{
		"id": auth.UserID(c), "tenant_id": auth.TenantID(c),
		"phone": c.GetString(auth.CtxPhone),
		"name":  name, "role": role, "status": status,
		"tenant": gin.H{"id": auth.TenantID(c), "name": tenantName, "brand_name": brandName, "plan": plan},
	})
}
