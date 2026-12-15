package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/report"
)

func (s *Server) handleCESubmit(ctx *web.Ctx) error {
	var payload domain.ReportPayload
	if !validateJSON(ctx, &payload) {
		return nil
	}
	return s.enqueuePayload(ctx, payload)
}

func (s *Server) handleCESubmitSARIF(ctx *web.Ctx) error {
	var req struct {
		ProjectKey     string                  `json:"projectKey" mod:"trim" validate:"required"`
		ProjectName    string                  `json:"projectName" mod:"trim"`
		Branch         string                  `json:"branch" mod:"trim"`
		Revision       string                  `json:"revision" mod:"trim"`
		PRNumber       string                  `json:"prNumber" mod:"trim"`
		PRTargetBranch string                  `json:"prTargetBranch" mod:"trim"`
		Files          []domain.ReportFile     `json:"files"`
		Metrics        map[string]float64      `json:"metrics"`
		Attribution    *domain.ScanAttribution `json:"attribution"`
		SARIF          json.RawMessage         `json:"sarif" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	issues, err := report.ParseSARIF(req.SARIF)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	payload := domain.ReportPayload{
		ProjectKey:     req.ProjectKey,
		ProjectName:    req.ProjectName,
		Branch:         req.Branch,
		Revision:       req.Revision,
		PRNumber:       req.PRNumber,
		PRTargetBranch: req.PRTargetBranch,
		Files:          req.Files,
		Issues:         issues,
		Metrics:        req.Metrics,
		Attribution:    req.Attribution,
	}
	return s.enqueuePayload(ctx, payload)
}

func (s *Server) enqueuePayload(ctx *web.Ctx, payload domain.ReportPayload) error {
	payload.ProjectKey = strings.TrimSpace(payload.ProjectKey)
	if payload.ProjectKey == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "projectKey is required"})
		return nil
	}
	if payload.Branch == "" {
		payload.Branch = "main"
	}

	if _, err := s.store.GetProjectByKey(ctx, payload.ProjectKey); err == nil {
		if !s.checkProjectAccess(ctx, payload.ProjectKey, "scan") {
			return nil
		}
	}

	proj, _, err := s.store.EnsureProjectAndBranch(ctx, payload.ProjectKey, payload.ProjectName, payload.Branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		_ = s.store.AddProjectPermission(ctx, proj.Key, u.Login, "admin")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	attrJSON := []byte("{}")
	if payload.Attribution != nil {
		if b, err := json.Marshal(payload.Attribution); err == nil {
			attrJSON = b
		}
	}
	task, err := s.store.EnqueueCETask(ctx, proj.ID, payload.Branch, "REPORT", raw, attrJSON)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	s.ce.Wake()
	ctx.Res().Status(http.StatusAccepted).JSON(map[string]any{"task": task})
	return nil
}

func (s *Server) handleCETask(ctx *web.Ctx) error {
	id := strings.TrimSpace(ctx.Req().Query("id"))
	if id == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "id is required"})
		return nil
	}
	task, err := s.store.GetCETask(ctx, id)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, task.ProjectKey, "browse") {
		return nil
	}
	ctx.Res().JSON(map[string]any{"task": task})
	return nil
}

func (s *Server) handleCEActivity(ctx *web.Ctx) error {
	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	if projectKey != "" && !s.checkProjectAccess(ctx, projectKey, "browse") {
		return nil
	}
	u := currentUser(ctx)
	viewerID := ""
	viewerAdmin := false
	if u != nil {
		viewerID = u.ID
		viewerAdmin = u.Role == "admin"
	}
	tasks, err := s.store.ListCEActivity(ctx, projectKey, strings.TrimSpace(ctx.Req().Query("status")), viewerID, viewerAdmin)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"tasks": tasks})
	return nil
}

func (s *Server) handleCEEvents(ctx *web.CtxSse) {
	projectFilter := strings.TrimSpace(ctx.Req().Query("project"))
	u := currentUser(ctx)
	if u == nil {
		if tok := strings.TrimSpace(ctx.Req().Query("token")); tok != "" {
			u = s.resolveUserFromToken(ctx, tok)
		}
	}
	if projectFilter != "" {
		allowed, err := s.store.CanAccessProject(ctx, u, projectFilter, "browse")
		if err != nil || !allowed {
			_ = ctx.Emit("error", []byte(`{"error":"forbidden"}`))
			return
		}
	}
	ch := s.ce.Subscribe()
	defer s.ce.Unsubscribe(ch)

	_ = ctx.Emit("connected", []byte(`{"ok":true}`))
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if err := ctx.PublishRaw(": keepalive\n\n"); err != nil {
				return
			}
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if projectFilter != "" && ev.ProjectKey != projectFilter {
				continue
			}
			if projectFilter == "" && ev.ProjectKey != "" {
				if allowed, err := s.store.CanAccessProject(ctx, u, ev.ProjectKey, "browse"); err != nil || !allowed {
					continue
				}
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if err := ctx.Emit("task_update", b); err != nil {
				return
			}
		}
	}
}
