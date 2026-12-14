package api

import (
	"net/http"

	"github.com/go-openapi/spec"
	"github.com/gowok/plugins/openapi"
	"github.com/ngamux/ngamux"
	"github.com/undie/undie/internal/domain"
)

type docRoute struct {
	method string
	path   string
}

func (r docRoute) Method() string { return r.method }
func (r docRoute) Path() string   { return r.path }

func registerOpenAPIDocs(mux *ngamux.HttpServeMux) {
	docs := openapi.Docs()
	if docs.Title == "" {
		docs.SetInfo(spec.InfoProps{
			Title:       "Undie Code Quality API",
			Description: "Undie Code Quality & Security Platform built with Go, gowok, and PostgreSQL.",
			Version:     "1.0.0-gowok",
		})
		docs.SetBasePath("/api")
	}

	tags := [][2]string{
		{"Auth & OAuth2", "Authentication, JWT sessions, API tokens, and OAuth2/OIDC SSO"},
		{"Projects", "Project management, branches, components, sources, and measures"},
		{"Compute Engine", "SARIF/JSON analysis ingestion, task queue, and live SSE events"},
		{"Issues & Hotspots", "Issue triage, comments, bulk changes, CSV/SARIF export, and security hotspots"},
		{"Quality", "Quality Gates, Coding Rules, and Quality Profiles"},
		{"Administration", "Webhooks, SCM PR decoration, groups, permission templates, portfolios, and audit log"},
	}
	for _, t := range tags {
		if !docs.HasTag(t[0]) {
			docs.AddTag(t[0], t[1])
		}
	}

	projRef := docs.AddDefinition(domain.Project{})
	issueRef := docs.AddDefinition(domain.Issue{})
	gateRef := docs.AddDefinition(domain.QualityGate{})
	ruleRef := docs.AddDefinition(domain.Rule{})
	taskRef := docs.AddDefinition(domain.CETask{})

	addOp := func(method, path, tag, summary string, ref *spec.Ref) {
		docs.Add(summary, func(op *spec.Operation) {
			op.WithTags(tag)
			resp := spec.NewResponse().WithDescription("OK")
			if ref != nil {
				resp.WithSchema(&spec.Schema{SchemaProps: spec.SchemaProps{Ref: *ref}})
			}
			op.RespondsWith(http.StatusOK, resp)
		})(docRoute{method: method, path: path})
	}

	addOp(http.MethodPost, "/authentication/login", "Auth & OAuth2", "Sign in with username/password", nil)
	addOp(http.MethodGet, "/authentication/validate", "Auth & OAuth2", "Validate current bearer token", nil)
	addOp(http.MethodGet, "/authentication/oauth/providers", "Auth & OAuth2", "List enabled SSO providers", nil)
	addOp(http.MethodGet, "/projects/search", "Projects", "Search projects with quality gate metrics", &projRef)
	addOp(http.MethodGet, "/projects/overview", "Projects", "Get project branch overview and measures", &projRef)
	addOp(http.MethodPost, "/projects/create", "Projects", "Create a new project", &projRef)
	addOp(http.MethodPost, "/ce/submit_sarif", "Compute Engine", "Submit SARIF 2.1.0 report for async analysis", &taskRef)
	addOp(http.MethodPost, "/ce/submit", "Compute Engine", "Submit native JSON scanner report for async analysis", &taskRef)
	addOp(http.MethodGet, "/ce/activity", "Compute Engine", "List recent Compute Engine tasks", &taskRef)
	addOp(http.MethodGet, "/issues/search", "Issues & Hotspots", "Search issues with facets", &issueRef)
	addOp(http.MethodPost, "/issues/do_transition", "Issues & Hotspots", "Transition an issue status", &issueRef)
	addOp(http.MethodGet, "/qualitygates/list", "Quality", "List quality gates and conditions", &gateRef)
	addOp(http.MethodGet, "/rules/search", "Quality", "Search coding rules and Clean Code metadata", &ruleRef)
	addOp(http.MethodGet, "/portfolios/list", "Administration", "List executive portfolios", nil)
	addOp(http.MethodGet, "/webhooks/list", "Administration", "List configured webhooks", nil)
	addOp(http.MethodGet, "/audit/logs", "Administration", "List security audit logs", nil)

	mux.Get("/openapi.json", docs.ServeHTTP)
	mux.Get("/api/openapi.json", docs.ServeHTTP)
	mux.Get("/api/docs", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		rw.WriteHeader(http.StatusOK)
		_, _ = rw.Write([]byte(`<!doctype html>
<html>
<head>
  <meta charset="utf-8" />
  <title>Undie API Docs (OpenAPI)</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>SwaggerUIBundle({ url: '/api/openapi.json', dom_id: '#swagger-ui' });</script>
</body>
</html>`))
	})
}
