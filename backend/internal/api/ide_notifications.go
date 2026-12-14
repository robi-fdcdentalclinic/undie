package api

import (
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/store"
)

// handleIDESync provides Connected Mode sync for IDE extensions (VS Code / JetBrains):
// active Quality Profile rules, suppressed issues, and reviewed hotspots.
func (s *Server) handleIDESync(ctx *web.Ctx) error {
	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if projectKey == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, projectKey, "browse") {
		return nil
	}

	proj, err := s.store.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	suppressed, _, err := s.store.SearchIssues(ctx, store.IssueFilter{
		ProjectKey: projectKey,
		Branch:     branch,
		Statuses:   []string{domain.IssueStatusResolved},
		Limit:      200,
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	profileOverrides, err := s.store.GetEffectiveProfileRuleMapForProject(ctx, proj.ID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	hotspots, _, err := s.store.SearchIssues(ctx, store.IssueFilter{
		ProjectKey: projectKey,
		Branch:     branch,
		Types:      []string{domain.IssueTypeSecurityHotspot},
		Limit:      200,
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	ctx.Res().JSON(map[string]any{
		"project":          proj.Key,
		"branch":           branch,
		"qualityGate":      proj.QualityGateStatus,
		"suppressedIssues": suppressed,
		"hotspots":         hotspots,
		"profileOverrides": profileOverrides,
	})
	return nil
}

func (s *Server) handleListNotifications(ctx *web.Ctx) error {
	u := currentUser(ctx)
	items, unread, err := s.store.ListUserNotifications(ctx, u.ID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{
		"notifications": items,
		"unreadCount":   unread,
	})
	return nil
}

func (s *Server) handleMarkNotificationsRead(ctx *web.Ctx) error {
	u := currentUser(ctx)
	var req struct {
		ID string `json:"id" mod:"trim"`
	}
	if ctx.Req().ToHttp().ContentLength != 0 {
		_ = validateJSON(ctx, &req)
	}
	if err := s.store.MarkNotificationsRead(ctx, u.ID, req.ID); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"read": true})
	return nil
}
