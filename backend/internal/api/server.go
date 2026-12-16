package api

import (
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gowok/gowok"
	"github.com/gowok/gowok/web"
	"github.com/gowok/plugins/cache"
	"github.com/gowok/plugins/opentelemetry/tracer"
	"github.com/gowok/plugins/policy"
	"github.com/gowok/plugins/validator"
	"github.com/ngamux/ngamux"
	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/ce"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/plugins"
	"github.com/undie/undie/internal/store"
)

type ctxKey string

const userCtxKey ctxKey = "auth_user"

// Server exposes Undie REST APIs on top of gowok.Web.
type Server struct {
	store        *store.Store
	ce           *ce.Engine
	authSecret   string
	webContext   string
	reqCount     atomic.Int64
	loginLimiter *loginLimiter
}

func NewServer(s *store.Store, engine *ce.Engine, authSecret string) *Server {
	return &Server{
		store:        s,
		ce:           engine,
		authSecret:   authSecret,
		loginLimiter: newLoginLimiter(10, 5*time.Minute),
	}
}

// WithWebContext configures an optional URL subpath prefix for externally hosted endpoints.
func (s *Server) WithWebContext(webContext string) *Server {
	wc := strings.TrimSpace(webContext)
	if wc == "/" {
		wc = ""
	} else if wc != "" {
		if !strings.HasPrefix(wc, "/") {
			wc = "/" + wc
		}
		wc = strings.TrimRight(wc, "/")
	}
	s.webContext = wc
	return s
}

// RegisterRoutes attaches all API endpoints onto a gowok/ngamux HttpServeMux.
func (s *Server) RegisterRoutes(mux *ngamux.HttpServeMux) {
	mux.Get("/metrics", gowok.Web.Handler.Handler(s.handlePrometheusMetrics))
	mux.Get("/.well-known/oauth-protected-resource", gowok.Web.Handler.Handler(s.handleMCPProtectedResourceMetadata))
	mux.Get("/.well-known/oauth-protected-resource/{path}", gowok.Web.Handler.Handler(s.handleMCPProtectedResourceNotFound))
	mux.Get("/.well-known/oauth-authorization-server", gowok.Web.Handler.Handler(s.handleMCPAuthServerMetadata))
	registerOpenAPIDocs(mux)

	apiGroup := mux.Group("/api")
	apiGroup.Use(func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s.reqCount.Add(1)
			ctx, span := tracer.Start(r.Context(), "http "+r.Method+" "+r.URL.Path)
			defer span.End()
			next(w, r.WithContext(ctx))
		}
	})

	// Public / Auth endpoints
	apiGroup.Post("/authentication/login", gowok.Web.Handler.Handler(s.handleLogin))
	apiGroup.Get("/authentication/validate", gowok.Web.Handler.Handler(s.handleValidateAuth), s.requireAuth)
	apiGroup.Post("/authentication/change_password", gowok.Web.Handler.Handler(s.handleChangePassword), s.requireAuth)
	apiGroup.Get("/authentication/oauth/providers", gowok.Web.Handler.Handler(s.handleListPublicOAuthProviders))
	apiGroup.Get("/authentication/oauth/start", gowok.Web.Handler.Handler(s.handleOAuthStart))
	apiGroup.Get("/authentication/oauth/callback", gowok.Web.Handler.Handler(s.handleOAuthCallback))
	apiGroup.Post("/authentication/saml/acs", gowok.Web.Handler.Handler(s.handleSAMLACS))
	apiGroup.Get("/system/status", gowok.Web.Handler.Handler(s.handleSystemStatus))
	apiGroup.Post("/system/housekeeping", gowok.Web.Handler.Handler(s.handleRunHousekeeping), s.requirePolicy("system", policy.ActionUpdate))
	apiGroup.Get("/audit/logs", gowok.Web.Handler.Handler(s.handleListAuditLogs), s.requirePolicy("audit", policy.ActionRead))
	apiGroup.Get("/oauth/list", gowok.Web.Handler.Handler(s.handleAdminListOAuthProviders), s.requirePolicy("oauth", policy.ActionCreate))
	apiGroup.Post("/oauth/save", gowok.Web.Handler.Handler(s.handleAdminSaveOAuthProvider), s.requirePolicy("oauth", policy.ActionCreate))
	apiGroup.Post("/oauth/delete", gowok.Web.Handler.Handler(s.handleAdminDeleteOAuthProvider), s.requirePolicy("oauth", policy.ActionDelete))
	apiGroup.Post("/auth/saml/test", gowok.Web.Handler.Handler(s.handleSAMLTest), s.requirePolicy("oauth", policy.ActionCreate))

	// Users & Tokens
	apiGroup.Get("/users/search", gowok.Web.Handler.Handler(s.handleListUsers), s.requireAuth)
	apiGroup.Post("/users/create", gowok.Web.Handler.Handler(s.handleCreateUser), s.requirePolicy("users", policy.ActionCreate))
	apiGroup.Get("/user_tokens/search", gowok.Web.Handler.Handler(s.handleListTokens), s.requireAuth)
	apiGroup.Post("/user_tokens/generate", gowok.Web.Handler.Handler(s.handleGenerateToken), s.requireAuth)
	apiGroup.Post("/user_tokens/revoke", gowok.Web.Handler.Handler(s.handleRevokeToken), s.requireAuth)

	// Projects, Branches, Components, Measures
	apiGroup.Get("/projects/search", gowok.Web.Handler.Handler(s.handleListProjects), s.optionalAuth)
	apiGroup.Get("/projects/overview", gowok.Web.Handler.Handler(s.handleProjectOverview), s.optionalAuth)
	apiGroup.Post("/projects/create", gowok.Web.Handler.Handler(s.handleCreateProject), s.requireAuth)
	apiGroup.Post("/projects/delete", gowok.Web.Handler.Handler(s.handleDeleteProject), s.requirePolicy("projects", policy.ActionDelete))
	apiGroup.Post("/projects/set_new_code_period", gowok.Web.Handler.Handler(s.handleSetNewCodePeriod), s.requireAuth)
	apiGroup.Post("/projects/update_visibility", gowok.Web.Handler.Handler(s.handleUpdateVisibility), s.requireAuth)
	apiGroup.Get("/permissions/users", gowok.Web.Handler.Handler(s.handleListPermissions), s.requireAuth)
	apiGroup.Post("/permissions/add_user", gowok.Web.Handler.Handler(s.handleAddPermission), s.requireAuth)
	apiGroup.Post("/permissions/remove_user", gowok.Web.Handler.Handler(s.handleRemovePermission), s.requireAuth)
	apiGroup.Get("/permissions/groups", gowok.Web.Handler.Handler(s.handleListProjectGroupPerms), s.requireAuth)
	apiGroup.Post("/permissions/add_group", gowok.Web.Handler.Handler(s.handleAddProjectGroupPerm), s.requireAuth)
	apiGroup.Post("/permissions/remove_group", gowok.Web.Handler.Handler(s.handleRemoveProjectGroupPerm), s.requireAuth)
	apiGroup.Get("/groups/list", gowok.Web.Handler.Handler(s.handleListGroups), s.requireAuth)
	apiGroup.Post("/groups/create", gowok.Web.Handler.Handler(s.handleCreateGroup), s.requirePolicy("groups", policy.ActionCreate))
	apiGroup.Post("/groups/delete", gowok.Web.Handler.Handler(s.handleDeleteGroup), s.requirePolicy("groups", policy.ActionDelete))
	apiGroup.Post("/groups/add_member", gowok.Web.Handler.Handler(s.handleAddGroupMember), s.requirePolicy("groups", policy.ActionUpdate))
	apiGroup.Post("/groups/remove_member", gowok.Web.Handler.Handler(s.handleRemoveGroupMember), s.requirePolicy("groups", policy.ActionUpdate))
	apiGroup.Get("/permission_templates/list", gowok.Web.Handler.Handler(s.handleListPermissionTemplates), s.requirePolicy("templates", policy.ActionCreate))
	apiGroup.Post("/permission_templates/create", gowok.Web.Handler.Handler(s.handleCreatePermissionTemplate), s.requirePolicy("templates", policy.ActionCreate))
	apiGroup.Post("/permission_templates/delete", gowok.Web.Handler.Handler(s.handleDeletePermissionTemplate), s.requirePolicy("templates", policy.ActionDelete))
	apiGroup.Post("/permission_templates/add_entry", gowok.Web.Handler.Handler(s.handleAddTemplateEntry), s.requirePolicy("templates", policy.ActionUpdate))
	apiGroup.Post("/permission_templates/delete_entry", gowok.Web.Handler.Handler(s.handleDeleteTemplateEntry), s.requirePolicy("templates", policy.ActionDelete))
	apiGroup.Get("/project_branches/list", gowok.Web.Handler.Handler(s.handleListBranches), s.optionalAuth)
	apiGroup.Post("/project_branches/delete", gowok.Web.Handler.Handler(s.handleDeleteBranch), s.requireAuth)
	apiGroup.Get("/project_branches/compare", gowok.Web.Handler.Handler(s.handleCompareBranches), s.optionalAuth)
	apiGroup.Get("/components/tree", gowok.Web.Handler.Handler(s.handleComponentTree), s.optionalAuth)
	apiGroup.Get("/components/hashes", gowok.Web.Handler.Handler(s.handleComponentHashes), s.optionalAuth)
	apiGroup.Get("/sources/show", gowok.Web.Handler.Handler(s.handleSourceShow), s.optionalAuth)
	apiGroup.Get("/measures/component", gowok.Web.Handler.Handler(s.handleMeasuresComponent), s.optionalAuth)
	apiGroup.Get("/measures/history", gowok.Web.Handler.Handler(s.handleMeasuresHistory), s.optionalAuth)
	apiGroup.Get("/project_badges/measure", gowok.Web.Handler.Handler(s.handleProjectBadge), s.optionalAuth)

	// Compute Engine & Report Ingestion (JSON + SARIF 2.1.0)
	apiGroup.Post("/ce/submit", gowok.Web.Handler.Handler(s.handleCESubmit), s.requireAuth)
	apiGroup.Post("/ce/submit_sarif", gowok.Web.Handler.Handler(s.handleCESubmitSARIF), s.requireAuth)
	apiGroup.Get("/ce/task", gowok.Web.Handler.Handler(s.handleCETask), s.optionalAuth)
	apiGroup.Get("/ce/activity", gowok.Web.Handler.Handler(s.handleCEActivity), s.optionalAuth)
	apiGroup.Get("/ce/events", gowok.Web.Handler.SSE(s.handleCEEvents), s.optionalAuth)

	// Issues & Security Hotspots
	apiGroup.Get("/issues/search", gowok.Web.Handler.Handler(s.handleSearchIssues), s.optionalAuth)
	apiGroup.Get("/issues/export", gowok.Web.Handler.Handler(s.handleExportIssues), s.optionalAuth)
	apiGroup.Get("/issues/show", gowok.Web.Handler.Handler(s.handleGetIssue), s.optionalAuth)
	apiGroup.Get("/issues/resolution_history", gowok.Web.Handler.Handler(s.handleResolutionHistory), s.optionalAuth)
	apiGroup.Post("/issues/do_transition", gowok.Web.Handler.Handler(s.handleIssueTransition), s.requireAuth)
	apiGroup.Post("/issues/assign", gowok.Web.Handler.Handler(s.handleIssueAssign), s.requireAuth)
	apiGroup.Post("/issues/set_severity", gowok.Web.Handler.Handler(s.handleIssueSeverity), s.requireAuth)
	apiGroup.Post("/issues/bulk_change", gowok.Web.Handler.Handler(s.handleBulkIssues), s.requireAuth)
	apiGroup.Post("/issues/add_comment", gowok.Web.Handler.Handler(s.handleIssueAddComment), s.requireAuth)
	apiGroup.Get("/hotspots/search", gowok.Web.Handler.Handler(s.handleSearchHotspots), s.optionalAuth)
	apiGroup.Post("/hotspots/change_status", gowok.Web.Handler.Handler(s.handleHotspotChangeStatus), s.requireAuth)

	// Quality Gates
	apiGroup.Get("/qualitygates/list", gowok.Web.Handler.Handler(s.handleListQualityGates), s.optionalAuth)
	apiGroup.Get("/qualitygates/show", gowok.Web.Handler.Handler(s.handleShowQualityGate), s.optionalAuth)
	apiGroup.Post("/qualitygates/create", gowok.Web.Handler.Handler(s.handleCreateQualityGate), s.requirePolicy("qualitygates", policy.ActionCreate))
	apiGroup.Post("/qualitygates/destroy", gowok.Web.Handler.Handler(s.handleDeleteQualityGate), s.requirePolicy("qualitygates", policy.ActionDelete))
	apiGroup.Post("/qualitygates/set_as_default", gowok.Web.Handler.Handler(s.handleSetDefaultQualityGate), s.requirePolicy("qualitygates", policy.ActionUpdate))
	apiGroup.Post("/qualitygates/create_condition", gowok.Web.Handler.Handler(s.handleCreateGateCondition), s.requirePolicy("qualitygates", policy.ActionUpdate))
	apiGroup.Post("/qualitygates/delete_condition", gowok.Web.Handler.Handler(s.handleDeleteGateCondition), s.requirePolicy("qualitygates", policy.ActionUpdate))
	apiGroup.Post("/qualitygates/select", gowok.Web.Handler.Handler(s.handleSelectProjectGate), s.requireAuth)

	// Rules & Quality Profiles
	apiGroup.Get("/rules/search", gowok.Web.Handler.Handler(s.handleSearchRules), s.optionalAuth)
	apiGroup.Post("/rules/create", gowok.Web.Handler.Handler(s.handleCreateRule), s.requirePolicy("rules", policy.ActionCreate))
	apiGroup.Get("/qualityprofiles/search", gowok.Web.Handler.Handler(s.handleListProfiles), s.optionalAuth)
	apiGroup.Get("/qualityprofiles/rules", gowok.Web.Handler.Handler(s.handleListProfileRules), s.optionalAuth)
	apiGroup.Post("/qualityprofiles/create", gowok.Web.Handler.Handler(s.handleCreateProfile), s.requirePolicy("qualityprofiles", policy.ActionCreate))
	apiGroup.Post("/qualityprofiles/set_default", gowok.Web.Handler.Handler(s.handleSetDefaultProfile), s.requirePolicy("qualityprofiles", policy.ActionUpdate))
	apiGroup.Post("/qualityprofiles/activate_rule", gowok.Web.Handler.Handler(s.handleActivateProfileRule), s.requirePolicy("qualityprofiles", policy.ActionUpdate))
	apiGroup.Post("/qualityprofiles/deactivate_rule", gowok.Web.Handler.Handler(s.handleDeactivateProfileRule), s.requirePolicy("qualityprofiles", policy.ActionUpdate))
	apiGroup.Get("/qualityprofiles/export", gowok.Web.Handler.Handler(s.handleExportProfile), s.optionalAuth)
	apiGroup.Post("/qualityprofiles/import", gowok.Web.Handler.Handler(s.handleImportProfile), s.requirePolicy("qualityprofiles", policy.ActionCreate))
	apiGroup.Get("/qualityprofiles/project", gowok.Web.Handler.Handler(s.handleListProjectProfiles), s.optionalAuth)
	apiGroup.Post("/qualityprofiles/select", gowok.Web.Handler.Handler(s.handleSelectProjectProfile), s.requireAuth)

	// Webhooks & SCM PR Decoration
	apiGroup.Get("/webhooks/list", gowok.Web.Handler.Handler(s.handleListWebhooks), s.requirePolicy("webhooks", policy.ActionCreate))
	apiGroup.Post("/webhooks/create", gowok.Web.Handler.Handler(s.handleCreateWebhook), s.requirePolicy("webhooks", policy.ActionCreate))
	apiGroup.Post("/webhooks/update", gowok.Web.Handler.Handler(s.handleUpdateWebhook), s.requirePolicy("webhooks", policy.ActionUpdate))
	apiGroup.Post("/webhooks/delete", gowok.Web.Handler.Handler(s.handleDeleteWebhook), s.requirePolicy("webhooks", policy.ActionDelete))
	apiGroup.Get("/webhooks/deliveries", gowok.Web.Handler.Handler(s.handleListWebhookDeliveries), s.requirePolicy("webhooks", policy.ActionCreate))
	apiGroup.Get("/scm/list", gowok.Web.Handler.Handler(s.handleListSCM), s.requirePolicy("scm", policy.ActionCreate))
	apiGroup.Post("/scm/create", gowok.Web.Handler.Handler(s.handleCreateSCM), s.requirePolicy("scm", policy.ActionCreate))
	apiGroup.Post("/scm/delete", gowok.Web.Handler.Handler(s.handleDeleteSCM), s.requirePolicy("scm", policy.ActionDelete))

	// Portfolios
	apiGroup.Get("/portfolios/list", gowok.Web.Handler.Handler(s.handleListPortfolios), s.optionalAuth)
	apiGroup.Get("/portfolios/history", gowok.Web.Handler.Handler(s.handlePortfolioHistory), s.optionalAuth)

	// SCA, CBOM, Architecture & Compliance Reports
	apiGroup.Get("/sca/alerts", gowok.Web.Handler.Handler(s.handleListSCAAlerts), s.optionalAuth)
	apiGroup.Get("/sca/ttr_history", gowok.Web.Handler.Handler(s.handleSCATTRHistory), s.optionalAuth)
	apiGroup.Get("/cbom/reports", gowok.Web.Handler.Handler(s.handleListCBOMReports), s.optionalAuth)
	apiGroup.Get("/architecture/models", gowok.Web.Handler.Handler(s.handleListArchOrgModels), s.optionalAuth)
	apiGroup.Get("/reports/cwe_top25", gowok.Web.Handler.Handler(s.handleCWETop25Report), s.optionalAuth)
	apiGroup.Get("/reports/vex", gowok.Web.Handler.Handler(s.handleVEXReport), s.optionalAuth)
	apiGroup.Post("/mcp/register", gowok.Web.Handler.Handler(s.handleMCPClientRegister))
	apiGroup.Post("/mcp/token", gowok.Web.Handler.Handler(s.handleMCPToken), s.requireAuth)
	apiGroup.Post("/mcp", gowok.Web.Handler.Handler(s.handleMCPRPC), s.optionalAuth)
	apiGroup.Post("/portfolios/create", gowok.Web.Handler.Handler(s.handleCreatePortfolio), s.requirePolicy("portfolios", policy.ActionCreate))
	apiGroup.Post("/portfolios/delete", gowok.Web.Handler.Handler(s.handleDeletePortfolio), s.requirePolicy("portfolios", policy.ActionDelete))
	apiGroup.Post("/portfolios/add_project", gowok.Web.Handler.Handler(s.handlePortfolioAddProject), s.requirePolicy("portfolios", policy.ActionUpdate))
	apiGroup.Post("/portfolios/remove_project", gowok.Web.Handler.Handler(s.handlePortfolioRemoveProject), s.requirePolicy("portfolios", policy.ActionUpdate))

	// IDE Connected Mode & Notifications
	apiGroup.Get("/ide/sync", gowok.Web.Handler.Handler(s.handleIDESync), s.optionalAuth)
	apiGroup.Get("/notifications", gowok.Web.Handler.Handler(s.handleListNotifications), s.requireAuth)
	apiGroup.Post("/notifications/read", gowok.Web.Handler.Handler(s.handleMarkNotificationsRead), s.requireAuth)
}

func (s *Server) handleSystemStatus(ctx *web.Ctx) error {
	ctx.Res().JSON(map[string]any{
		"status":  "UP",
		"version": "1.0.0-gowok",
		"edition": "Community Go/Vue",
	})
	return nil
}

func (s *Server) optionalAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := s.resolveRequestUser(r); u != nil {
			r = r.WithContext(context.WithValue(r.Context(), userCtxKey, u))
		}
		next(w, r)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.resolveRequestUser(r)
		if u == nil {
			writeJSONErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), userCtxKey, u))
		next(w, r)
	}
}

func (s *Server) requirePolicy(resource, action string) ngamux.MiddlewareFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
			u := currentUser(r.Context())
			if u == nil {
				writeJSONErr(w, http.StatusUnauthorized, "authentication required")
				return
			}
			plugins.EnsureRBACPolicies()
			enf := policy.Enforcer()
			allowed := false
			if enf != nil {
				ok, err := enf.Enforce(u.Role, resource, action)
				allowed = err == nil && ok
			}
			if !allowed {
				writeJSONErr(w, http.StatusForbidden, "admin privilege required")
				return
			}
			next(w, r)
		})
	}
}

func (s *Server) resolveRequestUser(r *http.Request) *domain.User {
	rawToken := strings.TrimSpace(r.Header.Get("X-Auth-Token"))
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))

	if rawToken == "" && strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		rawToken = strings.TrimSpace(authHeader[7:])
	}
	// Undie Scanner sends Basic auth with token as username and empty password.
	if rawToken == "" && strings.HasPrefix(strings.ToLower(authHeader), "basic ") {
		if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(authHeader[6:])); err == nil {
			parts := strings.SplitN(string(decoded), ":", 2)
			if len(parts) == 2 && parts[0] != "" {
				if strings.HasPrefix(parts[0], "sqt_") {
					rawToken = parts[0]
				} else if parts[1] != "" {
					u, err := s.store.GetUserByLogin(r.Context(), parts[0])
					if err == nil && u.Active && auth.CheckPassword(u.PasswordHash, parts[1]) {
						return u
					}
				}
			}
		}
	}

	return s.resolveUserFromToken(r.Context(), rawToken)
}

func (s *Server) resolveUserFromToken(ctx context.Context, rawToken string) *domain.User {
	if rawToken == "" {
		return nil
	}
	if strings.HasPrefix(rawToken, "sqt_") {
		u, err := s.store.AuthenticateAPIToken(ctx, auth.HashAPIToken(rawToken))
		if err == nil {
			return u
		}
		return nil
	}
	claims, err := auth.VerifySession(s.authSecret, rawToken)
	if err != nil {
		return nil
	}
	u, err := s.store.GetUserByID(ctx, claims.UserID)
	if err != nil || !u.Active {
		return nil
	}
	return u
}

func currentUser(ctx context.Context) *domain.User {
	u, _ := ctx.Value(userCtxKey).(*domain.User)
	return u
}

func validateJSON[T any](ctx *web.Ctx, dst *T) bool {
	r := ctx.Req().ToHttp()
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(io.LimitReader(r.Body, 32<<20))
		if err != nil {
			ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid gzip request body"})
			return false
		}
		defer func() { _ = gz.Close() }()
		r.Body = gz
	}
	validated, vErr := validator.ValidateJSON(r, *dst, validator.WithModify())
	if vErr != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": vErr.Error()})
		return false
	}
	*dst = *validated
	return true
}

func cachedOrLoad[T any](ctx context.Context, key string, loader func() (T, error)) (T, error) {
	if c, ok := cache.Cache[T]().Get(); ok {
		if v, err := c.Get(ctx, key); err == nil {
			return v, nil
		}
		res, err := loader()
		if err != nil {
			return res, err
		}
		_ = c.Set(ctx, key, res)
		return res, nil
	}
	return loader()
}

func invalidateCache(ctx context.Context, keys ...string) {
	if c, ok := cache.Cache[any]().Get(); ok {
		for _, k := range keys {
			_ = c.Delete(ctx, k)
		}
	}
}

func writeJSONErr(w http.ResponseWriter, code int, msg string) {
	ngamux.Res(w).Status(code).JSON(map[string]any{
		"error": msg,
	})
}

func writeDomainErr(ctx *web.Ctx, err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		ctx.Res().Status(http.StatusNotFound).JSON(map[string]any{"error": err.Error()})
	case errors.Is(err, domain.ErrConflict):
		ctx.Res().Status(http.StatusConflict).JSON(map[string]any{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidInput):
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": err.Error()})
	case errors.Is(err, domain.ErrUnauthorized):
		ctx.Res().Status(http.StatusUnauthorized).JSON(map[string]any{"error": err.Error()})
	case errors.Is(err, domain.ErrForbidden):
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": err.Error()})
	default:
		ctx.Res().Status(http.StatusInternalServerError).JSON(map[string]any{"error": err.Error()})
	}
	return nil
}
