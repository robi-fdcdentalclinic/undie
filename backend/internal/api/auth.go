package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/auth"
)

func (s *Server) handleLogin(ctx *web.Ctx) error {
	var req struct {
		Login    string `json:"login" mod:"trim" validate:"required"`
		Password string `json:"password" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}

	ip := clientIP(ctx.Req().ToHttp())
	if retryAfter, allowed := s.loginLimiter.check(ip, req.Login); !allowed {
		secs := int(retryAfter.Seconds())
		if secs < 1 {
			secs = 1
		}
		w := ctx.Res().ToHttp()
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		ctx.Res().Status(http.StatusTooManyRequests).JSON(map[string]any{"error": "too many failed login attempts; try again later"})
		return nil
	}

	u, err := s.store.GetUserByLogin(ctx, req.Login)
	if err != nil || !u.Active || !auth.CheckPassword(u.PasswordHash, req.Password) {
		s.loginLimiter.recordFailure(ip, req.Login)
		ctx.Res().Status(http.StatusUnauthorized).JSON(map[string]any{"error": "invalid credentials"})
		return nil
	}
	s.loginLimiter.reset(ip, req.Login)

	token, err := auth.SignSession(s.authSecret, auth.SessionClaims{
		UserID: u.ID,
		Login:  u.Login,
		Role:   u.Role,
		Exp:    time.Now().Add(24 * time.Hour).Unix(),
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	ctx.Res().JSON(map[string]any{
		"token":                  token,
		"user":                   u,
		"defaultPasswordWarning": u.Login == "admin" && auth.CheckPassword(u.PasswordHash, "admin"),
	})
	return nil
}

func (s *Server) handleValidateAuth(ctx *web.Ctx) error {
	u := currentUser(ctx)
	warn := u != nil && u.Login == "admin" && auth.CheckPassword(u.PasswordHash, "admin")
	ctx.Res().JSON(map[string]any{
		"valid":                  u != nil,
		"user":                   u,
		"defaultPasswordWarning": warn,
	})
	return nil
}

func (s *Server) handleChangePassword(ctx *web.Ctx) error {
	u := currentUser(ctx)
	var req struct {
		CurrentPassword string `json:"currentPassword" validate:"required"`
		NewPassword     string `json:"newPassword" validate:"required,min=6"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !auth.CheckPassword(u.PasswordHash, req.CurrentPassword) {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "current password is incorrect"})
		return nil
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if err := s.store.UpdateUserPassword(ctx, u.ID, hash); err != nil {
		return writeDomainErr(ctx, err)
	}
	s.store.RecordAudit(ctx, u.Login, "user.change_password", "user", u.Login, nil)
	ctx.Res().JSON(map[string]any{"updated": true})
	return nil
}

func (s *Server) handleListUsers(ctx *web.Ctx) error {
	users, err := s.store.ListUsers(ctx, ctx.Req().Query("q"))
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"users": users})
	return nil
}

func (s *Server) handleCreateUser(ctx *web.Ctx) error {
	var req struct {
		Login    string `json:"login" mod:"trim" validate:"required"`
		Name     string `json:"name" mod:"trim"`
		Email    string `json:"email" mod:"trim"`
		Password string `json:"password" validate:"required,min=4"`
		Role     string `json:"role" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if req.Name == "" {
		req.Name = req.Login
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	u, err := s.store.CreateUser(ctx, req.Login, req.Name, req.Email, hash, req.Role)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if actor := currentUser(ctx); actor != nil {
		s.store.RecordAudit(ctx, actor.Login, "user.create", "user", u.Login, map[string]any{"role": u.Role})
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"user": u})
	return nil
}

func (s *Server) handleListTokens(ctx *web.Ctx) error {
	u := currentUser(ctx)
	tokens, err := s.store.ListUserTokens(ctx, u.ID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"userTokens": tokens})
	return nil
}

func (s *Server) handleGenerateToken(ctx *web.Ctx) error {
	u := currentUser(ctx)
	var req struct {
		Name          string `json:"name" mod:"trim" validate:"required"`
		ExpiresInDays int    `json:"expiresInDays"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	name := req.Name
	raw, hash, prefix, err := auth.GenerateAPIToken()
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	var expiresAt *time.Time
	if req.ExpiresInDays > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}
	tok, err := s.store.CreateUserToken(ctx, u.ID, name, hash, prefix, expiresAt)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	s.store.RecordAudit(ctx, u.Login, "token.create", "token", name, nil)
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{
		"token":     raw,
		"tokenMeta": tok,
	})
	return nil
}

func (s *Server) handleRevokeToken(ctx *web.Ctx) error {
	u := currentUser(ctx)
	var req struct {
		Name string `json:"name" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.RevokeUserToken(ctx, u.ID, req.Name); err != nil {
		return writeDomainErr(ctx, err)
	}
	s.store.RecordAudit(ctx, u.Login, "token.revoke", "token", req.Name, nil)
	ctx.Res().JSON(map[string]any{"revoked": true})
	return nil
}
