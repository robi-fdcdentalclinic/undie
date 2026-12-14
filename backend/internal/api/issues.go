package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/store"
)

func (s *Server) handleSearchIssues(ctx *web.Ctx) error {
	limit, _ := strconv.Atoi(ctx.Req().Query("ps", "50"))
	page, _ := strconv.Atoi(ctx.Req().Query("p", "1"))
	if page < 1 {
		page = 1
	}

	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	if projectKey != "" && !s.checkProjectAccess(ctx, projectKey, "browse") {
		return nil
	}

	types := splitCSV(ctx.Req().Query("types"))
	if len(types) == 0 {
		types = []string{domain.IssueTypeBug, domain.IssueTypeVulnerability, domain.IssueTypeCodeSmell}
	}

	u := currentUser(ctx)
	viewerID := ""
	viewerAdmin := false
	if u != nil {
		viewerID = u.ID
		viewerAdmin = u.Role == "admin"
	}

	filter := store.IssueFilter{
		ProjectKey:    projectKey,
		Branch:        strings.TrimSpace(ctx.Req().Query("branch")),
		Types:         types,
		Severities:    splitCSV(ctx.Req().Query("severities")),
		Statuses:      splitCSV(ctx.Req().Query("statuses")),
		RuleKey:       strings.TrimSpace(ctx.Req().Query("rules")),
		FilePath:      strings.TrimSpace(ctx.Req().Query("file")),
		Query:         strings.TrimSpace(ctx.Req().Query("q")),
		ViewerUserID:  viewerID,
		ViewerIsAdmin: viewerAdmin,
		Limit:         limit,
		Offset:        (page - 1) * limit,
	}

	issues, total, err := s.store.SearchIssues(ctx, filter)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	facets, err := s.store.SearchIssueFacets(ctx, filter)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{
		"issues": issues,
		"total":  total,
		"facets": facets,
		"p":      page,
		"ps":     limit,
	})
	return nil
}

func (s *Server) handleGetIssue(ctx *web.Ctx) error {
	id := strings.TrimSpace(ctx.Req().Query("issue"))
	if id == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "issue id is required"})
		return nil
	}
	issue, err := s.store.GetIssue(ctx, id)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, issue.ProjectKey, "browse") {
		return nil
	}
	comments, err := s.store.ListIssueComments(ctx, id)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	changelog, err := s.store.ListIssueChangelog(ctx, id)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	rules, _ := s.store.SearchRules(ctx, issue.RuleKey, "", "", "")
	var ruleMeta *domain.Rule
	for i := range rules {
		if rules[i].Key == issue.RuleKey {
			ruleMeta = &rules[i]
			break
		}
	}
	ctx.Res().JSON(map[string]any{
		"issue":     issue,
		"comments":  comments,
		"changelog": changelog,
		"rule":      ruleMeta,
	})
	return nil
}

func (s *Server) handleIssueTransition(ctx *web.Ctx) error {
	var req struct {
		Issue      string `json:"issue" mod:"trim" validate:"required"`
		Transition string `json:"transition" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	existing, err := s.store.GetIssue(ctx, req.Issue)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, existing.ProjectKey, "issueadmin") {
		return nil
	}
	actor := ""
	if u := currentUser(ctx); u != nil {
		actor = u.Login
	}
	issue, err := s.store.TransitionIssue(ctx, existing.ID, req.Transition, actor)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"issue": issue})
	return nil
}

func (s *Server) handleIssueAssign(ctx *web.Ctx) error {
	var req struct {
		Issue    string `json:"issue" mod:"trim" validate:"required"`
		Assignee string `json:"assignee" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	existing, err := s.store.GetIssue(ctx, req.Issue)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, existing.ProjectKey, "issueadmin") {
		return nil
	}
	actor := ""
	if u := currentUser(ctx); u != nil {
		actor = u.Login
	}
	issue, err := s.store.AssignIssue(ctx, existing.ID, req.Assignee, actor)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"issue": issue})
	return nil
}

func (s *Server) handleIssueSeverity(ctx *web.Ctx) error {
	var req struct {
		Issue    string `json:"issue" mod:"trim" validate:"required"`
		Severity string `json:"severity" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	existing, err := s.store.GetIssue(ctx, req.Issue)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, existing.ProjectKey, "issueadmin") {
		return nil
	}
	actor := ""
	if u := currentUser(ctx); u != nil {
		actor = u.Login
	}
	issue, err := s.store.SetIssueSeverity(ctx, existing.ID, strings.ToUpper(req.Severity), actor)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"issue": issue})
	return nil
}

func (s *Server) handleBulkIssues(ctx *web.Ctx) error {
	var req struct {
		Issues      []string `json:"issues" validate:"required,min=1"`
		Transition  string   `json:"transition" mod:"trim"`
		Severity    string   `json:"severity" mod:"trim"`
		Assignee    string   `json:"assignee" mod:"trim"`
		SetAssignee bool     `json:"setAssignee"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	checkedProjects := make(map[string]bool)
	for _, id := range req.Issues {
		iss, err := s.store.GetIssue(ctx, strings.TrimSpace(id))
		if err != nil {
			return writeDomainErr(ctx, err)
		}
		if !checkedProjects[iss.ProjectKey] {
			if !s.checkProjectAccess(ctx, iss.ProjectKey, "issueadmin") {
				return nil
			}
			checkedProjects[iss.ProjectKey] = true
		}
	}
	actor := ""
	if u := currentUser(ctx); u != nil {
		actor = u.Login
	}
	count, err := s.store.BulkUpdateIssues(ctx, req.Issues, strings.TrimSpace(req.Transition), strings.ToUpper(strings.TrimSpace(req.Severity)), strings.TrimSpace(req.Assignee), req.SetAssignee, actor)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"updated": count})
	return nil
}

func (s *Server) handleIssueAddComment(ctx *web.Ctx) error {
	u := currentUser(ctx)
	var req struct {
		Issue string `json:"issue" mod:"trim" validate:"required"`
		Text  string `json:"text" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	existing, err := s.store.GetIssue(ctx, req.Issue)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, existing.ProjectKey, "browse") {
		return nil
	}
	c, err := s.store.AddIssueComment(ctx, existing.ID, &u.ID, u.Login, req.Text)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"comment": c})
	return nil
}

func (s *Server) handleSearchHotspots(ctx *web.Ctx) error {
	limit, _ := strconv.Atoi(ctx.Req().Query("ps", "50"))
	page, _ := strconv.Atoi(ctx.Req().Query("p", "1"))
	if page < 1 {
		page = 1
	}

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

	hotspots, total, err := s.store.SearchIssues(ctx, store.IssueFilter{
		ProjectKey:    projectKey,
		Branch:        strings.TrimSpace(ctx.Req().Query("branch")),
		Types:         []string{domain.IssueTypeSecurityHotspot},
		HotspotStatus: strings.TrimSpace(ctx.Req().Query("status")),
		Query:         strings.TrimSpace(ctx.Req().Query("q")),
		ViewerUserID:  viewerID,
		ViewerIsAdmin: viewerAdmin,
		Limit:         limit,
		Offset:        (page - 1) * limit,
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{
		"hotspots": hotspots,
		"total":    total,
		"p":        page,
		"ps":       limit,
	})
	return nil
}

func (s *Server) handleHotspotChangeStatus(ctx *web.Ctx) error {
	var req struct {
		Hotspot    string `json:"hotspot" mod:"trim" validate:"required"`
		Status     string `json:"status" mod:"trim" validate:"required"`
		Resolution string `json:"resolution" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	existing, err := s.store.GetIssue(ctx, req.Hotspot)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !s.checkProjectAccess(ctx, existing.ProjectKey, "issueadmin") {
		return nil
	}
	actor := ""
	if u := currentUser(ctx); u != nil {
		actor = u.Login
	}
	item, err := s.store.ChangeHotspotStatus(ctx, existing.ID, req.Status, req.Resolution, actor)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"hotspot": item})
	return nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
