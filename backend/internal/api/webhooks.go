package api

import (
	"encoding/json"
	"net/http"
	"net/url"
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
		Project string `json:"project"`
		Name    string `json:"name"`
		URL     string `json:"url"`
		Secret  string `json:"secret"`
	}
	if err := json.NewDecoder(ctx.Req().ToHttp().Body).Decode(&req); err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid JSON request body"})
		return nil
	}
	req.Project = strings.TrimSpace(req.Project)
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)

	// Check authorization before validating webhook fields/URLs so unauthorized callers cannot probe URL validation.
	if req.Project != "" {
		if !s.checkProjectAccess(ctx, req.Project, "admin") {
			return nil
		}
	} else if u := currentUser(ctx); u == nil || u.Role != "admin" {
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
		return nil
	}
	if req.Name == "" || req.URL == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "name and url are required"})
		return nil
	}
	if u, err := url.ParseRequestURI(req.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "url must be a valid http or https URL"})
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

func (s *Server) handleUpdateWebhook(ctx *web.Ctx) error {
	var req struct {
		Webhook string  `json:"webhook"`
		Name    string  `json:"name"`
		URL     string  `json:"url"`
		Secret  *string `json:"secret"`
		Active  *bool   `json:"active"`
	}
	if err := json.NewDecoder(ctx.Req().ToHttp().Body).Decode(&req); err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid JSON request body"})
		return nil
	}
	req.Webhook = strings.TrimSpace(req.Webhook)
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)

	u := currentUser(ctx)
	if u == nil {
		ctx.Res().Status(http.StatusUnauthorized).JSON(map[string]any{"error": "authentication required"})
		return nil
	}
	if req.Webhook == "" {
		if u.Role != "admin" {
			ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
			return nil
		}
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "webhook id is required"})
		return nil
	}

	existing, projectKey, err := s.store.GetWebhook(ctx, req.Webhook)
	if err != nil {
		// Avoid leaking existence to non-admins when webhook lookup fails.
		if u.Role != "admin" {
			ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
			return nil
		}
		return writeDomainErr(ctx, err)
	}

	// Check authorization before validating webhook fields/URLs (SONAR-33736).
	if projectKey != "" {
		if !s.checkProjectAccess(ctx, projectKey, "admin") {
			return nil
		}
	} else if u.Role != "admin" {
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "admin privilege required"})
		return nil
	}

	if req.Name == "" {
		req.Name = existing.Name
	}
	if req.URL == "" {
		req.URL = existing.URL
	}
	if parsed, err := url.ParseRequestURI(req.URL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "url must be a valid http or https URL"})
		return nil
	}

	secretVal := ""
	updateSecret := req.Secret != nil
	if updateSecret {
		secretVal = *req.Secret
	}
	wh, err := s.store.UpdateWebhook(ctx, existing.ID, req.Name, req.URL, secretVal, updateSecret, req.Active)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"webhook": wh})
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
