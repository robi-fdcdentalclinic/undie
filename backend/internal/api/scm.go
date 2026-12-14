package api

import (
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
)

func (s *Server) handleListSCM(ctx *web.Ctx) error {
	projectID := ""
	if projectKey := strings.TrimSpace(ctx.Req().Query("project")); projectKey != "" {
		if !s.checkProjectAccess(ctx, projectKey, "admin") {
			return nil
		}
		proj, err := s.store.GetProjectByKey(ctx, projectKey)
		if err != nil {
			return writeDomainErr(ctx, err)
		}
		projectID = proj.ID
	} else if u := currentUser(ctx); u == nil || u.Role != "admin" {
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
		return nil
	}
	items, err := s.store.ListSCMIntegrations(ctx, projectID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"integrations": items})
	return nil
}

func (s *Server) handleCreateSCM(ctx *web.Ctx) error {
	var req struct {
		Project  string `json:"project" mod:"trim" validate:"required"`
		Provider string `json:"provider" mod:"trim" validate:"required"`
		RepoSlug string `json:"repoSlug" mod:"trim" validate:"required"`
		APIURL   string `json:"apiUrl" mod:"trim"`
		Token    string `json:"token" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	provider := strings.ToLower(req.Provider)
	validProvider := provider == "github" || provider == "gitlab" || provider == "bitbucket" || provider == "azure_devops"
	if !validProvider {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "provider must be github, gitlab, bitbucket, or azure_devops"})
		return nil
	}
	proj, err := s.store.GetProjectByKey(ctx, req.Project)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	item, err := s.store.UpsertSCMIntegration(ctx, proj.ID, provider, req.RepoSlug, req.APIURL, req.Token)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"integration": item})
	return nil
}

func (s *Server) handleDeleteSCM(ctx *web.Ctx) error {
	var req struct {
		ID string `json:"id" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteSCMIntegration(ctx, req.ID); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}
