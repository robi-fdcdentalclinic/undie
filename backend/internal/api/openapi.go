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

	addOp := func(operationID, method, path, tag, summary string, ref *spec.Ref) {
		docs.Add(summary, func(op *spec.Operation) {
			op.WithID(operationID)
			op.WithTags(tag)
			resp := spec.NewResponse().WithDescription("OK")
			if ref != nil {
				resp.WithSchema(&spec.Schema{SchemaProps: spec.SchemaProps{Ref: *ref}})
			}
			op.RespondsWith(http.StatusOK, resp)
		})(docRoute{method: method, path: path})
	}

	addOp("authLogin", http.MethodPost, "/authentication/login", "Auth & OAuth2", "Sign in with username/password", nil)
	addOp("authValidate", http.MethodGet, "/authentication/validate", "Auth & OAuth2", "Validate current bearer token", nil)
	addOp("authChangePassword", http.MethodPost, "/authentication/change_password", "Auth & OAuth2", "Change current user password", nil)
	addOp("authListOAuthProviders", http.MethodGet, "/authentication/oauth/providers", "Auth & OAuth2", "List enabled SSO providers", nil)
	addOp("authOAuthStart", http.MethodGet, "/authentication/oauth/start", "Auth & OAuth2", "Initiate OAuth2/OIDC/SAML login flow", nil)
	addOp("authOAuthCallback", http.MethodGet, "/authentication/oauth/callback", "Auth & OAuth2", "Handle OAuth2/OIDC provider callback", nil)
	addOp("authSamlAcs", http.MethodPost, "/authentication/saml/acs", "Auth & OAuth2", "SAML 2.0 Assertion Consumer Service endpoint", nil)
	addOp("authSamlTest", http.MethodPost, "/auth/saml/test", "Auth & OAuth2", "Validate and UTF-8 decode a SAML test assertion", nil)
	addOp("oauthList", http.MethodGet, "/oauth/list", "Auth & OAuth2", "List configured SSO providers (admin)", nil)
	addOp("oauthSave", http.MethodPost, "/oauth/save", "Auth & OAuth2", "Create or update an SSO provider", nil)
	addOp("oauthDelete", http.MethodPost, "/oauth/delete", "Auth & OAuth2", "Delete an SSO provider", nil)

	addOp("systemStatus", http.MethodGet, "/system/status", "System", "Get server health and version", nil)
	addOp("systemHousekeeping", http.MethodPost, "/system/housekeeping", "System", "Trigger data retention housekeeping", nil)
	addOp("usersSearch", http.MethodGet, "/users/search", "Users & Groups", "Search users", nil)
	addOp("usersCreate", http.MethodPost, "/users/create", "Users & Groups", "Create a user", nil)
	addOp("userTokensSearch", http.MethodGet, "/user_tokens/search", "Users & Groups", "List user API tokens", nil)
	addOp("userTokensGenerate", http.MethodPost, "/user_tokens/generate", "Users & Groups", "Generate an API token", nil)
	addOp("userTokensRevoke", http.MethodPost, "/user_tokens/revoke", "Users & Groups", "Revoke an API token", nil)
	addOp("groupsList", http.MethodGet, "/groups/list", "Users & Groups", "Search user groups", nil)
	addOp("groupsCreate", http.MethodPost, "/groups/create", "Users & Groups", "Create a user group", nil)
	addOp("groupsDelete", http.MethodPost, "/groups/delete", "Users & Groups", "Delete a user group", nil)
	addOp("groupsAddMember", http.MethodPost, "/groups/add_member", "Users & Groups", "Add user to group", nil)
	addOp("groupsRemoveMember", http.MethodPost, "/groups/remove_member", "Users & Groups", "Remove user from group", nil)

	addOp("projectsSearch", http.MethodGet, "/projects/search", "Projects", "Search projects with quality gate metrics", &projRef)
	addOp("projectsOverview", http.MethodGet, "/projects/overview", "Projects", "Get project branch overview and measures", &projRef)
	addOp("projectsCreate", http.MethodPost, "/projects/create", "Projects", "Create a new project", &projRef)
	addOp("projectsDelete", http.MethodPost, "/projects/delete", "Projects", "Delete a project", nil)
	addOp("projectsSetNewCodePeriod", http.MethodPost, "/projects/set_new_code_period", "Projects", "Configure project new code period", nil)
	addOp("projectsUpdateVisibility", http.MethodPost, "/projects/update_visibility", "Projects", "Update project visibility", nil)
	addOp("permissionsUsersList", http.MethodGet, "/permissions/users", "Permissions", "List project user permissions", nil)
	addOp("permissionsAddUser", http.MethodPost, "/permissions/add_user", "Permissions", "Grant user permission on project", nil)
	addOp("permissionsRemoveUser", http.MethodPost, "/permissions/remove_user", "Permissions", "Revoke user permission on project", nil)
	addOp("permissionsGroupsList", http.MethodGet, "/permissions/groups", "Permissions", "List project group permissions", nil)
	addOp("permissionsAddGroup", http.MethodPost, "/permissions/add_group", "Permissions", "Grant group permission on project", nil)
	addOp("permissionsRemoveGroup", http.MethodPost, "/permissions/remove_group", "Permissions", "Revoke group permission on project", nil)
	addOp("permissionTemplatesList", http.MethodGet, "/permission_templates/list", "Permissions", "List permission templates", nil)
	addOp("permissionTemplatesCreate", http.MethodPost, "/permission_templates/create", "Permissions", "Create permission template", nil)
	addOp("permissionTemplatesDelete", http.MethodPost, "/permission_templates/delete", "Permissions", "Delete permission template", nil)
	addOp("permissionTemplatesAddEntry", http.MethodPost, "/permission_templates/add_entry", "Permissions", "Add entry to permission template", nil)
	addOp("permissionTemplatesDeleteEntry", http.MethodPost, "/permission_templates/delete_entry", "Permissions", "Remove entry from permission template", nil)

	addOp("projectBranchesList", http.MethodGet, "/project_branches/list", "Projects", "List project branches", nil)
	addOp("projectBranchesDelete", http.MethodPost, "/project_branches/delete", "Projects", "Delete a project branch", nil)
	addOp("projectBranchesCompare", http.MethodGet, "/project_branches/compare", "Projects", "Compare two branches", nil)
	addOp("componentsTree", http.MethodGet, "/components/tree", "Projects", "Browse component tree", nil)
	addOp("componentsHashes", http.MethodGet, "/components/hashes", "Projects", "Get incremental file hashes for branch", nil)
	addOp("sourcesShow", http.MethodGet, "/sources/show", "Projects", "Get file source lines and issues", nil)
	addOp("measuresComponent", http.MethodGet, "/measures/component", "Projects", "Get component measures", nil)
	addOp("measuresHistory", http.MethodGet, "/measures/history", "Projects", "Get historical measures for branch", nil)
	addOp("projectBadgesMeasure", http.MethodGet, "/project_badges/measure", "Projects", "Get SVG status badge for project measure", nil)

	addOp("ceSubmitSarif", http.MethodPost, "/ce/submit_sarif", "Compute Engine", "Submit SARIF 2.1.0 report for async analysis", &taskRef)
	addOp("ceSubmit", http.MethodPost, "/ce/submit", "Compute Engine", "Submit native JSON scanner report for async analysis", &taskRef)
	addOp("ceTask", http.MethodGet, "/ce/task", "Compute Engine", "Get Compute Engine task status", &taskRef)
	addOp("ceActivity", http.MethodGet, "/ce/activity", "Compute Engine", "List recent Compute Engine tasks", &taskRef)
	addOp("ceEvents", http.MethodGet, "/ce/events", "Compute Engine", "Stream live Compute Engine task events (SSE)", nil)

	addOp("issuesSearch", http.MethodGet, "/issues/search", "Issues & Hotspots", "Search issues with facets", &issueRef)
	addOp("issuesExport", http.MethodGet, "/issues/export", "Issues & Hotspots", "Export issues as CSV or JSON", nil)
	addOp("issuesShow", http.MethodGet, "/issues/show", "Issues & Hotspots", "Get single issue details", &issueRef)
	addOp("issuesResolutionHistory", http.MethodGet, "/issues/resolution_history", "Issues & Hotspots", "Get issue resolution MTTR history by windowDays", nil)
	addOp("issuesTransition", http.MethodPost, "/issues/do_transition", "Issues & Hotspots", "Transition an issue status", &issueRef)
	addOp("issuesAssign", http.MethodPost, "/issues/assign", "Issues & Hotspots", "Assign an issue to a user", nil)
	addOp("issuesSetSeverity", http.MethodPost, "/issues/set_severity", "Issues & Hotspots", "Override issue severity", nil)
	addOp("issuesBulkChange", http.MethodPost, "/issues/bulk_change", "Issues & Hotspots", "Bulk update issues", nil)
	addOp("issuesAddComment", http.MethodPost, "/issues/add_comment", "Issues & Hotspots", "Add a comment to an issue", nil)
	addOp("hotspotsSearch", http.MethodGet, "/hotspots/search", "Issues & Hotspots", "Search security hotspots", nil)
	addOp("hotspotsChangeStatus", http.MethodPost, "/hotspots/change_status", "Issues & Hotspots", "Review a security hotspot", nil)

	addOp("qualityGatesList", http.MethodGet, "/qualitygates/list", "Quality", "List quality gates and conditions", &gateRef)
	addOp("qualityGatesShow", http.MethodGet, "/qualitygates/show", "Quality", "Get a quality gate", &gateRef)
	addOp("qualityGatesCreate", http.MethodPost, "/qualitygates/create", "Quality", "Create a quality gate", &gateRef)
	addOp("qualityGatesDestroy", http.MethodPost, "/qualitygates/destroy", "Quality", "Delete a quality gate", nil)
	addOp("qualityGatesSetDefault", http.MethodPost, "/qualitygates/set_as_default", "Quality", "Set default quality gate", nil)
	addOp("qualityGatesCreateCondition", http.MethodPost, "/qualitygates/create_condition", "Quality", "Add condition to quality gate", nil)
	addOp("qualityGatesDeleteCondition", http.MethodPost, "/qualitygates/delete_condition", "Quality", "Delete condition from quality gate", nil)
	addOp("qualityGatesSelect", http.MethodPost, "/qualitygates/select", "Quality", "Assign quality gate to project", nil)

	addOp("rulesSearch", http.MethodGet, "/rules/search", "Quality", "Search coding rules and Clean Code metadata", &ruleRef)
	addOp("rulesCreate", http.MethodPost, "/rules/create", "Quality", "Create a custom rule", &ruleRef)
	addOp("qualityProfilesSearch", http.MethodGet, "/qualityprofiles/search", "Quality", "List quality profiles", nil)
	addOp("qualityProfilesRules", http.MethodGet, "/qualityprofiles/rules", "Quality", "List rules in a quality profile", nil)
	addOp("qualityProfilesCreate", http.MethodPost, "/qualityprofiles/create", "Quality", "Create a quality profile", nil)
	addOp("qualityProfilesSetDefault", http.MethodPost, "/qualityprofiles/set_default", "Quality", "Set default quality profile", nil)
	addOp("qualityProfilesActivateRule", http.MethodPost, "/qualityprofiles/activate_rule", "Quality", "Activate rule in profile", nil)
	addOp("qualityProfilesDeactivateRule", http.MethodPost, "/qualityprofiles/deactivate_rule", "Quality", "Deactivate rule in profile", nil)
	addOp("qualityProfilesExport", http.MethodGet, "/qualityprofiles/export", "Quality", "Export quality profile as JSON", nil)
	addOp("qualityProfilesImport", http.MethodPost, "/qualityprofiles/import", "Quality", "Import quality profile from JSON", nil)
	addOp("qualityProfilesProject", http.MethodGet, "/qualityprofiles/project", "Quality", "List quality profiles assigned to project", nil)
	addOp("qualityProfilesSelect", http.MethodPost, "/qualityprofiles/select", "Quality", "Assign quality profile to project", nil)

	addOp("scaAlertsList", http.MethodGet, "/sca/alerts", "SCA", "List SCA dependency alerts and PR metadata", nil)
	addOp("scaTtrHistory", http.MethodGet, "/sca/ttr_history", "SCA", "Get SCA time-to-resolution history", nil)
	addOp("cbomReportsList", http.MethodGet, "/cbom/reports", "SCA", "List CycloneDX CBOM/SBOM reports", nil)
	addOp("architectureModelsList", http.MethodGet, "/architecture/models", "Architecture", "List architecture organization models", nil)
	addOp("cweTop25Report", http.MethodGet, "/reports/cwe_top25", "Compliance", "Get CWE Top 25 (2025) report (JSON or PDF)", nil)
	addOp("vexReport", http.MethodGet, "/reports/vex", "Compliance", "Get CycloneDX 1.7 VEX vulnerability exploitability report", nil)
	addOp("mcpRegister", http.MethodPost, "/mcp/register", "MCP", "Dynamic OAuth client registration for MCP clients", nil)
	addOp("mcpToken", http.MethodPost, "/mcp/token", "MCP", "Issue Bearer token for MCP clients", nil)
	addOp("mcpRpc", http.MethodPost, "/mcp", "MCP", "MCP JSON-RPC 2.0 endpoint", nil)

	addOp("portfoliosList", http.MethodGet, "/portfolios/list", "Portfolios & Applications", "List executive portfolios and applications", nil)
	addOp("portfoliosHistory", http.MethodGet, "/portfolios/history", "Portfolios & Applications", "Get rolled-up portfolio issue-count history", nil)
	addOp("portfoliosCreate", http.MethodPost, "/portfolios/create", "Portfolios & Applications", "Create a portfolio or application", nil)
	addOp("portfoliosDelete", http.MethodPost, "/portfolios/delete", "Portfolios & Applications", "Delete a portfolio or application", nil)
	addOp("portfoliosAddProject", http.MethodPost, "/portfolios/add_project", "Portfolios & Applications", "Add project to portfolio or application", nil)
	addOp("portfoliosRemoveProject", http.MethodPost, "/portfolios/remove_project", "Portfolios & Applications", "Remove project from portfolio or application", nil)

	addOp("webhooksList", http.MethodGet, "/webhooks/list", "Administration", "List configured webhooks", nil)
	addOp("webhooksCreate", http.MethodPost, "/webhooks/create", "Administration", "Create a webhook", nil)
	addOp("webhooksUpdate", http.MethodPost, "/webhooks/update", "Administration", "Update a webhook", nil)
	addOp("webhooksDelete", http.MethodPost, "/webhooks/delete", "Administration", "Delete a webhook", nil)
	addOp("webhooksDeliveries", http.MethodGet, "/webhooks/deliveries", "Administration", "List webhook delivery attempts", nil)
	addOp("scmList", http.MethodGet, "/scm/list", "Administration", "List SCM integrations", nil)
	addOp("scmCreate", http.MethodPost, "/scm/create", "Administration", "Create an SCM integration", nil)
	addOp("scmDelete", http.MethodPost, "/scm/delete", "Administration", "Delete an SCM integration", nil)
	addOp("auditLogsList", http.MethodGet, "/audit/logs", "Administration", "List security audit logs", nil)

	addOp("ideSync", http.MethodGet, "/ide/sync", "IDE & Notifications", "Sync Connected Mode rules and suppressed issues", nil)
	addOp("notificationsList", http.MethodGet, "/notifications", "IDE & Notifications", "List user notifications", nil)
	addOp("notificationsRead", http.MethodPost, "/notifications/read", "IDE & Notifications", "Mark notifications as read", nil)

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
