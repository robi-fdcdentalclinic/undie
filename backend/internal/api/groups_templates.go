package api

import (
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
)

func (s *Server) handleListGroups(ctx *web.Ctx) error {
	groups, err := s.store.ListGroups(ctx, strings.TrimSpace(ctx.Req().Query("q")))
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"groups": groups})
	return nil
}

func (s *Server) handleCreateGroup(ctx *web.Ctx) error {
	var req struct {
		Name        string `json:"name" mod:"trim" validate:"required"`
		Description string `json:"description" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	g, err := s.store.CreateGroup(ctx, req.Name, req.Description)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "group.create", "group", g.Name, nil)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"group": g})
	return nil
}

func (s *Server) handleDeleteGroup(ctx *web.Ctx) error {
	var req struct {
		Name string `json:"name" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteGroup(ctx, req.Name); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleAddGroupMember(ctx *web.Ctx) error {
	var req struct {
		Group string `json:"group" mod:"trim" validate:"required"`
		Login string `json:"login" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.AddGroupMember(ctx, req.Group, req.Login); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"added": true})
	return nil
}

func (s *Server) handleRemoveGroupMember(ctx *web.Ctx) error {
	var req struct {
		Group string `json:"group" mod:"trim" validate:"required"`
		Login string `json:"login" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.RemoveGroupMember(ctx, req.Group, req.Login); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"removed": true})
	return nil
}

func (s *Server) handleListProjectGroupPerms(ctx *web.Ctx) error {
	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	if !s.checkProjectAccess(ctx, projectKey, "admin") {
		return nil
	}
	perms, err := s.store.ListProjectGroupPermissions(ctx, projectKey)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"groupPermissions": perms})
	return nil
}

func (s *Server) handleAddProjectGroupPerm(ctx *web.Ctx) error {
	var req struct {
		Project    string `json:"project" mod:"trim" validate:"required"`
		Group      string `json:"group" mod:"trim" validate:"required"`
		Permission string `json:"permission" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.AddProjectGroupPermission(ctx, req.Project, req.Group, req.Permission); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "permission.grant_group", "project", req.Project, map[string]any{"group": req.Group, "permission": req.Permission})
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"added": true})
	return nil
}

func (s *Server) handleRemoveProjectGroupPerm(ctx *web.Ctx) error {
	var req struct {
		Project    string `json:"project" mod:"trim" validate:"required"`
		Group      string `json:"group" mod:"trim" validate:"required"`
		Permission string `json:"permission" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.RemoveProjectGroupPermission(ctx, req.Project, req.Group, req.Permission); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"removed": true})
	return nil
}

func (s *Server) handleListPermissionTemplates(ctx *web.Ctx) error {
	list, err := s.store.ListPermissionTemplates(ctx)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"templates": list})
	return nil
}

func (s *Server) handleCreatePermissionTemplate(ctx *web.Ctx) error {
	var req struct {
		Name        string `json:"name" mod:"trim" validate:"required"`
		Pattern     string `json:"projectKeyPattern" mod:"trim"`
		Description string `json:"description" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	tpl, err := s.store.CreatePermissionTemplate(ctx, req.Name, req.Pattern, req.Description)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"template": tpl})
	return nil
}

func (s *Server) handleDeletePermissionTemplate(ctx *web.Ctx) error {
	var req struct {
		Name string `json:"name" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeletePermissionTemplate(ctx, req.Name); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleAddTemplateEntry(ctx *web.Ctx) error {
	var req struct {
		Template   string `json:"template" mod:"trim" validate:"required"`
		TargetType string `json:"targetType" mod:"trim" validate:"required"`
		TargetName string `json:"targetName" mod:"trim" validate:"required"`
		Permission string `json:"permission" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.AddTemplateEntry(ctx, req.Template, req.TargetType, req.TargetName, req.Permission); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"added": true})
	return nil
}

func (s *Server) handleDeleteTemplateEntry(ctx *web.Ctx) error {
	var req struct {
		ID string `json:"id" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteTemplateEntry(ctx, req.ID); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}
