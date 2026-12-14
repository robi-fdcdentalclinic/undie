package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/report"
	"github.com/undie/undie/internal/store"
)

func (s *Server) handleProjectBadge(ctx *web.Ctx) error {
	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	metric := strings.TrimSpace(ctx.Req().Query("metric", "alert_status"))
	if projectKey == "" {
		ctx.Res().Status(http.StatusBadRequest).Text("project is required")
		return nil
	}
	if !s.checkProjectAccess(ctx, projectKey, "browse") {
		return nil
	}
	proj, err := s.store.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	label := metric
	value := "n/a"
	color := "#94a3b8"

	switch metric {
	case "alert_status", "quality_gate":
		label = "quality gate"
		if proj.QualityGateStatus == domain.QGStatusOK {
			value = "passed"
			color = "#10b981"
		} else if proj.QualityGateStatus == domain.QGStatusError {
			value = "failed"
			color = "#e11d48"
		}
	case "coverage":
		cov := proj.Metrics["coverage"]
		value = fmt.Sprintf("%.1f%%", cov)
		if cov >= 80 {
			color = "#10b981"
		} else if cov >= 50 {
			color = "#f59e0b"
		} else {
			color = "#e11d48"
		}
	case "bugs", "vulnerabilities", "code_smells":
		v := int(proj.Metrics[metric])
		value = strconv.Itoa(v)
		if v == 0 {
			color = "#10b981"
		} else {
			color = "#e11d48"
		}
	default:
		if v, ok := proj.Metrics[metric]; ok {
			value = fmt.Sprintf("%.1f", v)
			color = "#4f46e5"
		}
	}

	svg := report.RenderMeasureBadgeSVG(label, value, color)
	w := ctx.Res().ToHttp()
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(svg))
	return nil
}

func (s *Server) handleExportIssues(ctx *web.Ctx) error {
	projectKey := strings.TrimSpace(ctx.Req().Query("project"))
	if projectKey != "" && !s.checkProjectAccess(ctx, projectKey, "browse") {
		return nil
	}
	format := strings.ToLower(strings.TrimSpace(ctx.Req().Query("format", "csv")))

	u := currentUser(ctx)
	viewerID := ""
	viewerAdmin := false
	if u != nil {
		viewerID = u.ID
		viewerAdmin = u.Role == "admin"
	}

	types := splitCSV(ctx.Req().Query("types"))
	if len(types) == 0 {
		types = []string{domain.IssueTypeBug, domain.IssueTypeVulnerability, domain.IssueTypeCodeSmell}
	}

	issues, _, err := s.store.SearchIssues(ctx, store.IssueFilter{
		ProjectKey:    projectKey,
		Branch:        strings.TrimSpace(ctx.Req().Query("branch")),
		Types:         types,
		Severities:    splitCSV(ctx.Req().Query("severities")),
		Statuses:      splitCSV(ctx.Req().Query("statuses")),
		Query:         strings.TrimSpace(ctx.Req().Query("q")),
		ViewerUserID:  viewerID,
		ViewerIsAdmin: viewerAdmin,
		Limit:         200,
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	w := ctx.Res().ToHttp()
	if format == "sarif" {
		raw, err := report.ExportIssuesSARIF(issues)
		if err != nil {
			return writeDomainErr(ctx, err)
		}
		w.Header().Set("Content-Type", "application/sarif+json")
		w.Header().Set("Content-Disposition", "attachment; filename=\"undie-issues.sarif.json\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		return nil
	}

	raw, err := report.ExportIssuesCSV(issues)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\"undie-issues.csv\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	return nil
}

func (s *Server) handleListAuditLogs(ctx *web.Ctx) error {
	logs, err := s.store.ListAuditLogs(ctx, strings.TrimSpace(ctx.Req().Query("q")), 150)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"logs": logs})
	return nil
}

func (s *Server) handleRunHousekeeping(ctx *web.Ctx) error {
	res, err := s.store.RunHousekeeping(ctx, 30, 30)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "system.housekeeping", "system", "", res)
	}
	ctx.Res().JSON(map[string]any{"result": res})
	return nil
}

func (s *Server) handlePrometheusMetrics(ctx *web.Ctx) error {
	pending, inProg, success, failed, projects, openIssues, err := s.store.QueueAndRuntimeStats(ctx)
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	var b strings.Builder
	b.WriteString("# HELP undie_ce_tasks Compute Engine tasks by status\n")
	b.WriteString("# TYPE undie_ce_tasks gauge\n")
	fmt.Fprintf(&b, "undie_ce_tasks{status=\"PENDING\"} %d\n", pending)
	fmt.Fprintf(&b, "undie_ce_tasks{status=\"IN_PROGRESS\"} %d\n", inProg)
	fmt.Fprintf(&b, "undie_ce_tasks{status=\"SUCCESS\"} %d\n", success)
	fmt.Fprintf(&b, "undie_ce_tasks{status=\"FAILED\"} %d\n", failed)
	b.WriteString("# HELP undie_projects_total Total monitored projects\n")
	b.WriteString("# TYPE undie_projects_total gauge\n")
	fmt.Fprintf(&b, "undie_projects_total %d\n", projects)
	b.WriteString("# HELP undie_open_issues_total Active open/confirmed/reopened issues\n")
	b.WriteString("# TYPE undie_open_issues_total gauge\n")
	fmt.Fprintf(&b, "undie_open_issues_total %d\n", openIssues)
	b.WriteString("# HELP undie_http_requests_total Total HTTP API requests\n")
	b.WriteString("# TYPE undie_http_requests_total counter\n")
	fmt.Fprintf(&b, "undie_http_requests_total %d\n", s.reqCount.Load())

	w := ctx.Res().ToHttp()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
	return nil
}
