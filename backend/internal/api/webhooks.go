package api

import (
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
)

func (s *Server) handleListWebhooks(ctx *web.Ctx) error {
	var projectID *string
	if projectKey := strings.TrimSpace(ctx.Req().Query("project")); projectKey != "" {
		if !s.checkProjectAccess(ctx, projectKey, "admin") {
			return nil
		}
		proj, err := s.store.GetProjectByKey(ctx, projectKey)
		if err != nil {
			return writeDomainErr(ctx, err)
		}
		projectID = &proj.ID
	} else if u := currentUser(ctx); u == nil || u.Role != "admin" {
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
		return nil
	}
	hooks, err := s.store.ListWebhooks(ctx, projectID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"webhooks": hooks})
	return nil
}

func (s *Server) handleCreateWebhook(ctx *web.Ctx) error {
	var req struct {
		Project string `json:"project" mod:"trim"`
		Name    string `json:"name" mod:"trim" validate:"required"`
		URL     string `json:"url" mod:"trim" validate:"required,url"`
		Secret  string `json:"secret"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	var projectID *string
	if req.Project != "" {
		proj, err := s.store.GetProjectByKey(ctx, req.Project)
		if err != nil {
			return writeDomainErr(ctx, err)
		}
		projectID = &proj.ID
	}
	wh, err := s.store.CreateWebhook(ctx, projectID, req.Name, req.URL, req.Secret)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"webhook": wh})
	return nil
}

func (s *Server) handleDeleteWebhook(ctx *web.Ctx) error {
	var req struct {
		Webhook string `json:"webhook" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteWebhook(ctx, req.Webhook); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleListWebhookDeliveries(ctx *web.Ctx) error {
	if u := currentUser(ctx); u == nil || u.Role != "admin" {
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
		return nil
	}
	id := strings.TrimSpace(ctx.Req().Query("webhook"))
	if id == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "webhook id is required"})
		return nil
	}
	deliveries, err := s.store.ListWebhookDeliveries(ctx, id)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deliveries": deliveries})
	return nil
}
