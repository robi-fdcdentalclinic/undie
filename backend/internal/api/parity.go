package api

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/report"
)

func (s *Server) handleResolutionHistory(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	windowDays := 30
	if raw := strings.TrimSpace(ctx.Req().Query("windowDays")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 3650 {
			windowDays = v
		} else {
			ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "windowDays must be a positive integer <= 3650"})
			return nil
		}
	}
	hist, err := s.store.GetResolutionHistory(ctx, project, branch, windowDays)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"resolutionHistory": hist})
	return nil
}

func (s *Server) handleListSCAAlerts(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	status := strings.TrimSpace(ctx.Req().Query("status"))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	alerts, err := s.store.ListSCAAlerts(ctx, project, branch, status)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"alerts": alerts})
	return nil
}

func (s *Server) handleSCATTRHistory(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	windowDays := 30
	if raw := strings.TrimSpace(ctx.Req().Query("windowDays")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 3650 {
			windowDays = v
		}
	}
	points, err := s.store.GetSCATTRHistory(ctx, project, branch, windowDays)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"history": points, "windowDays": windowDays})
	return nil
}

func (s *Server) handleListCBOMReports(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	reports, err := s.store.ListCBOMReports(ctx, project, branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"reports": reports})
	return nil
}

func (s *Server) handleListArchOrgModels(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	models, err := s.store.ListArchOrgModels(ctx, project, branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"models": models})
	return nil
}

func (s *Server) handlePortfolioHistory(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("portfolio"))
	if key == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "portfolio is required"})
		return nil
	}
	if err := s.store.CanBrowsePortfolio(ctx, key, currentUser(ctx)); err != nil {
		return writeDomainErr(ctx, err)
	}
	points, err := s.store.GetPortfolioHistory(ctx, key)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"history": points})
	return nil
}

func (s *Server) handleCWETop25Report(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	format := strings.ToLower(strings.TrimSpace(ctx.Req().Query("format")))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	issueCounts, scaCounts, resolvedBranch, err := s.store.GetCWETop25Counts(ctx, project, branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	rep := report.BuildCWETop25Report(project, resolvedBranch, issueCounts, scaCounts)
	if format == "pdf" {
		pdfBytes := report.RenderCWETop25PDF(rep)
		ctx.Res().Header("Content-Type", "application/pdf")
		ctx.Res().Header("Content-Disposition", `attachment; filename="cwe-top25-2025-`+project+`.pdf"`)
		ctx.Res().Status(http.StatusOK)
		_, _ = ctx.Res().Write(pdfBytes)
		return nil
	}
	ctx.Res().JSON(map[string]any{"report": rep})
	return nil
}

// handleVEXReport generates a CycloneDX 1.7 VEX JSON document from the project's SCA alerts.
func (s *Server) handleVEXReport(ctx *web.Ctx) error {
	project := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if project == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, project, "browse") {
		return nil
	}
	alerts, err := s.store.ListSCAAlerts(ctx, project, branch, "")
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	doc := report.BuildCycloneDXVEX(project, branch, alerts)
	if strings.EqualFold(strings.TrimSpace(ctx.Req().Query("download")), "true") {
		ctx.Res().Header("Content-Disposition", `attachment; filename="vex-`+project+`.cdx.json"`)
	}
	ctx.Res().JSON(doc)
	return nil
}

// handleMCPProtectedResourceMetadata serves RFC 9728 OAuth Protected Resource Metadata at the host root.
func (s *Server) handleMCPProtectedResourceMetadata(ctx *web.Ctx) error {
	r := ctx.Req().ToHttp()
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(firstForwardedValue(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	host := firstForwardedValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	base := scheme + "://" + host + s.webContext
	ctx.Res().JSON(map[string]any{
		"resource":                 base + "/api",
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"scan", "read", "admin"},
	})
	return nil
}

func (s *Server) handleMCPProtectedResourceNotFound(ctx *web.Ctx) error {
	ctx.Res().Status(http.StatusNotFound).JSON(map[string]any{"error": "unknown MCP OAuth protected resource path"})
	return nil
}

// handleSAMLTest validates and UTF-8-decodes a SAML test assertion payload for admin verification.
func (s *Server) handleSAMLTest(ctx *web.Ctx) error {
	var req struct {
		SAMLResponse string `json:"samlResponse" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.SAMLResponse))
	if err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid base64 SAMLResponse"})
		return nil
	}
	if !utf8.Valid(decoded) {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "SAMLResponse is not valid UTF-8"})
		return nil
	}
	ctx.Res().JSON(map[string]any{
		"valid":   true,
		"utf8":    true,
		"payload": string(decoded),
	})
	return nil
}
