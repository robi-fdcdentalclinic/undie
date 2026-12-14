package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
)

func (s *Server) checkProjectAccess(ctx *web.Ctx, projectKey, perm string) bool {
	u := currentUser(ctx)
	allowed, err := s.store.CanAccessProject(ctx, u, projectKey, perm)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			ctx.Res().Status(http.StatusNotFound).JSON(map[string]any{"error": "project not found"})
			return false
		}
		_ = writeDomainErr(ctx, err)
		return false
	}
	if !allowed {
		if u == nil {
			ctx.Res().Status(http.StatusUnauthorized).JSON(map[string]any{"error": "authentication required"})
		} else {
			ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "insufficient project permissions"})
		}
		return false
	}
	return true
}

func (s *Server) handleListPermissions(ctx *web.Ctx) error {
	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	if projectKey == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, projectKey, "admin") {
		return nil
	}
	perms, err := s.store.ListProjectPermissions(ctx, projectKey)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"permissions": perms})
	return nil
}

func (s *Server) handleAddPermission(ctx *web.Ctx) error {
	var req struct {
		Project    string `json:"project" mod:"trim" validate:"required"`
		Login      string `json:"login" mod:"trim" validate:"required"`
		Permission string `json:"permission" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.AddProjectPermission(ctx, req.Project, req.Login, req.Permission); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "permission.grant", "project", req.Project, map[string]any{"user": req.Login, "permission": req.Permission})
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"added": true})
	return nil
}

func (s *Server) handleRemovePermission(ctx *web.Ctx) error {
	var req struct {
		Project    string `json:"project" mod:"trim" validate:"required"`
		Login      string `json:"login" mod:"trim" validate:"required"`
		Permission string `json:"permission" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.RemoveProjectPermission(ctx, req.Project, req.Login, req.Permission); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "permission.revoke", "project", req.Project, map[string]any{"user": req.Login, "permission": req.Permission})
	}
	ctx.Res().JSON(map[string]any{"removed": true})
	return nil
}

func (s *Server) handleUpdateVisibility(ctx *web.Ctx) error {
	var req struct {
		Project    string `json:"project" mod:"trim" validate:"required"`
		Visibility string `json:"visibility" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.UpdateProjectVisibility(ctx, req.Project, req.Visibility); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "project.visibility", "project", req.Project, map[string]any{"visibility": req.Visibility})
	}
	ctx.Res().JSON(map[string]any{"updated": true})
	return nil
}
