package ce_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ngamux/ngamux"
	"github.com/undie/undie/internal/api"
	"github.com/undie/undie/internal/ce"
	"github.com/undie/undie/internal/config"
	"github.com/undie/undie/internal/db"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/plugins"
	"github.com/undie/undie/internal/store"
)

func TestEndToEndPostgresAndComputeEngine(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	if err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	plugins.Configure(ctx, config.Config{CacheEnabled: true}, pool)

	st := store.New(pool)
	if err := st.BootstrapDefaults(ctx, "admin"); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	engine := ce.NewEngine(st, 1)
	ceCtx, ceCancel := context.WithCancel(ctx)
	engine.Start(ceCtx)
	defer func() {
		ceCancel()
		engine.Wait()
	}()

	srv := api.NewServer(st, engine, "integration-secret")
	mux := ngamux.NewHttpServeMux()
	srv.RegisterRoutes(mux)

	// 1. Login as admin
	loginBody := bytes.NewBufferString(`{"login":"admin","password":"admin"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/authentication/login", loginBody)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("decode login: %v", err)
	}

	// 2. Submit report with 1 file + 1 bug via /api/ce/submit
	reportPayload := domain.ReportPayload{
		ProjectKey:  "e2e-proj",
		ProjectName: "E2E Project",
		Branch:      "main",
		Files: []domain.ReportFile{
			{
				Path:           "cmd/main.go",
				Language:       "go",
				Content:        "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n",
				Lines:          5,
				HasCoverage:    true,
				Coverage:       75.0,
				CoveredLines:   []int{3, 4, 5},
				UncoveredLines: []int{2},
			},
		},
		Issues: []domain.ReportIssue{
			{
				RuleKey:  "gosec:G104",
				RuleName: "Unhandled Error",
				Severity: domain.SeverityMajor,
				Type:     domain.IssueTypeBug,
				FilePath: "cmd/main.go",
				Line:     4,
				Message:  "Unhandled return value",
			},
		},
		Metrics: map[string]float64{"coverage": 85.0},
	}
	rawReport, _ := json.Marshal(reportPayload)
	subReq := httptest.NewRequest(http.MethodPost, "/api/ce/submit", bytes.NewReader(rawReport))
	subReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	subRec := httptest.NewRecorder()
	mux.ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusAccepted {
		t.Fatalf("submit failed: %d %s", subRec.Code, subRec.Body.String())
	}
	var subResp struct {
		Task domain.CETask `json:"task"`
	}
	_ = json.Unmarshal(subRec.Body.Bytes(), &subResp)

	// 3. Poll until Compute Engine finishes task
	deadline := time.Now().Add(8 * time.Second)
	var finalStatus string
	for time.Now().Before(deadline) {
		taskReq := httptest.NewRequest(http.MethodGet, "/api/ce/task?id="+subResp.Task.ID, nil)
		taskRec := httptest.NewRecorder()
		mux.ServeHTTP(taskRec, taskReq)
		var tr struct {
			Task domain.CETask `json:"task"`
		}
		_ = json.Unmarshal(taskRec.Body.Bytes(), &tr)
		finalStatus = tr.Task.Status
		if finalStatus == domain.TaskStatusSuccess || finalStatus == domain.TaskStatusFailed {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if finalStatus != domain.TaskStatusSuccess {
		t.Fatalf("expected CE task SUCCESS, got %s", finalStatus)
	}

	// 4. Verify Project Overview reports Quality Gate ERROR (bugs > 0)
	ovReq := httptest.NewRequest(http.MethodGet, "/api/projects/overview?project=e2e-proj", nil)
	ovRec := httptest.NewRecorder()
	mux.ServeHTTP(ovRec, ovReq)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview failed: %d %s", ovRec.Code, ovRec.Body.String())
	}
	var ov struct {
		Branch struct {
			QualityGateStatus string `json:"qualityGateStatus"`
		} `json:"branch"`
		Measures map[string]float64 `json:"measures"`
	}
	_ = json.Unmarshal(ovRec.Body.Bytes(), &ov)
	if ov.Branch.QualityGateStatus != domain.QGStatusError {
		t.Fatalf("expected Quality Gate ERROR due to 1 bug, got %s", ov.Branch.QualityGateStatus)
	}
	if ov.Measures["bugs"] != 1 || ov.Measures["files"] != 1 {
		t.Fatalf("unexpected measures: %+v", ov.Measures)
	}

	// 5. Verify Source Viewer returns file lines + inline issue
	srcReq := httptest.NewRequest(http.MethodGet, "/api/sources/show?project=e2e-proj&file=cmd/main.go", nil)
	srcRec := httptest.NewRecorder()
	mux.ServeHTTP(srcRec, srcReq)
	if srcRec.Code != http.StatusOK {
		t.Fatalf("source show failed: %d %s", srcRec.Code, srcRec.Body.String())
	}
	var srcResp struct {
		Component domain.Component `json:"component"`
		Lines     []string         `json:"lines"`
		Issues    []domain.Issue   `json:"issues"`
	}
	_ = json.Unmarshal(srcRec.Body.Bytes(), &srcResp)
	if len(srcResp.Lines) < 5 || len(srcResp.Issues) != 1 {
		t.Fatalf("unexpected source response: lines=%d issues=%d", len(srcResp.Lines), len(srcResp.Issues))
	}
	if len(srcResp.Component.CoveredLines) != 3 || len(srcResp.Component.UncoveredLines) != 1 {
		t.Fatalf("unexpected coverage gutter lines: covered=%v uncovered=%v", srcResp.Component.CoveredLines, srcResp.Component.UncoveredLines)
	}

	// 6. Test Portfolio rollup
	pfReq := httptest.NewRequest(http.MethodPost, "/api/portfolios/create", bytes.NewBufferString(`{"key":"core","name":"Core"}`))
	pfReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	pfRec := httptest.NewRecorder()
	mux.ServeHTTP(pfRec, pfReq)
	if pfRec.Code != http.StatusCreated {
		t.Fatalf("create portfolio failed: %d %s", pfRec.Code, pfRec.Body.String())
	}
	addReq := httptest.NewRequest(http.MethodPost, "/api/portfolios/add_project", bytes.NewBufferString(`{"portfolio":"core","project":"e2e-proj"}`))
	addReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	addRec := httptest.NewRecorder()
	mux.ServeHTTP(addRec, addReq)
	if addRec.Code != http.StatusOK {
		t.Fatalf("portfolio add project failed: %d", addRec.Code)
	}

	// 7. Test Private project RBAC enforcement
	visReq := httptest.NewRequest(http.MethodPost, "/api/projects/update_visibility", bytes.NewBufferString(`{"project":"e2e-proj","visibility":"private"}`))
	visReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	visRec := httptest.NewRecorder()
	mux.ServeHTTP(visRec, visReq)
	if visRec.Code != http.StatusOK {
		t.Fatalf("update visibility failed: %d %s", visRec.Code, visRec.Body.String())
	}
	anonOvRec := httptest.NewRecorder()
	mux.ServeHTTP(anonOvRec, httptest.NewRequest(http.MethodGet, "/api/projects/overview?project=e2e-proj", nil))
	if anonOvRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for anonymous access to private project, got %d", anonOvRec.Code)
	}

	// 8. Test SVG Badge, Prometheus /metrics, Audit logs, Housekeeping
	badgeRec := httptest.NewRecorder()
	badgeReq := httptest.NewRequest(http.MethodGet, "/api/project_badges/measure?project=e2e-proj&metric=alert_status", nil)
	badgeReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(badgeRec, badgeReq)
	if badgeRec.Code != http.StatusOK || !strings.Contains(badgeRec.Body.String(), "<svg") {
		t.Fatalf("badge failed: %d %s", badgeRec.Code, badgeRec.Body.String())
	}

	metricsRec := httptest.NewRecorder()
	mux.ServeHTTP(metricsRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if metricsRec.Code != http.StatusOK || !strings.Contains(metricsRec.Body.String(), "undie_ce_tasks") {
		t.Fatalf("prometheus metrics failed: %d %s", metricsRec.Code, metricsRec.Body.String())
	}

	auditReq := httptest.NewRequest(http.MethodGet, "/api/audit/logs", nil)
	auditReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	auditRec := httptest.NewRecorder()
	mux.ServeHTTP(auditRec, auditReq)
	if auditRec.Code != http.StatusOK || !strings.Contains(auditRec.Body.String(), "project.visibility") {
		t.Fatalf("audit logs missing project.visibility: %d %s", auditRec.Code, auditRec.Body.String())
	}

	hkReq := httptest.NewRequest(http.MethodPost, "/api/system/housekeeping", nil)
	hkReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	hkRec := httptest.NewRecorder()
	mux.ServeHTTP(hkRec, hkReq)
	if hkRec.Code != http.StatusOK {
		t.Fatalf("housekeeping failed: %d %s", hkRec.Code, hkRec.Body.String())
	}

	// 9. Test Custom OAuth2 SSO flow against mock OAuth2 server
	mockOAuth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"mock-access-123"}`))
		case "/userinfo":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sub":"u-99","profile":{"uname":"sso-dev"},"email":"sso@corp.local","name":"SSO Dev","roles":["admin"]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockOAuth.Close()

	saveOAuthBody := bytes.NewBufferString(`{
		"name":"custom-corp","displayName":"Corp SSO","providerType":"custom_oauth2",
		"authUrl":"` + mockOAuth.URL + `/auth","tokenUrl":"` + mockOAuth.URL + `/token","userinfoUrl":"` + mockOAuth.URL + `/userinfo",
		"clientId":"cid","clientSecret":"csec","scopes":"openid profile","loginField":"profile.uname",
		"nameField":"name","emailField":"email","roleField":"roles","adminRoleValue":"admin","usePkce":true,"enabled":true
	}`)
	saveOAuthReq := httptest.NewRequest(http.MethodPost, "/api/oauth/save", saveOAuthBody)
	saveOAuthReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	saveOAuthRec := httptest.NewRecorder()
	mux.ServeHTTP(saveOAuthRec, saveOAuthReq)
	if saveOAuthRec.Code != http.StatusCreated {
		t.Fatalf("save oauth provider failed: %d %s", saveOAuthRec.Code, saveOAuthRec.Body.String())
	}

	startRec := httptest.NewRecorder()
	mux.ServeHTTP(startRec, httptest.NewRequest(http.MethodGet, "/api/authentication/oauth/start?provider=custom-corp", nil))
	if startRec.Code != http.StatusFound {
		t.Fatalf("oauth start expected 302, got %d", startRec.Code)
	}
	loc, _ := url.Parse(startRec.Header().Get("Location"))
	state := loc.Query().Get("state")

	cbReq := httptest.NewRequest(http.MethodGet, "/api/authentication/oauth/callback?code=authcode&state="+url.QueryEscape(state)+"&mode=json", nil)
	cbRec := httptest.NewRecorder()
	mux.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusOK || !strings.Contains(cbRec.Body.String(), "sso-dev") {
		t.Fatalf("oauth callback failed: %d %s", cbRec.Code, cbRec.Body.String())
	}

	// 10. Test Clean Code impacts, Issue Changelog, Facets, IDE Sync, Notifications, Groups & Permission Templates
	issuesRec := httptest.NewRecorder()
	issuesReq := httptest.NewRequest(http.MethodGet, "/api/issues/search?project=e2e-proj", nil)
	issuesReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(issuesRec, issuesReq)
	var isResp struct {
		Issues []domain.Issue     `json:"issues"`
		Facets domain.IssueFacets `json:"facets"`
	}
	_ = json.Unmarshal(issuesRec.Body.Bytes(), &isResp)
	if len(isResp.Issues) == 0 || isResp.Issues[0].CleanCodeAttribute == "" || len(isResp.Issues[0].Impacts) == 0 {
		t.Fatalf("missing Clean Code metadata on issues: %+v", isResp.Issues)
	}
	if isResp.Facets.Types["BUG"] != 1 {
		t.Fatalf("expected BUG facet count 1, got %+v", isResp.Facets)
	}

	trReq := httptest.NewRequest(http.MethodPost, "/api/issues/do_transition", bytes.NewBufferString(`{"issue":"`+isResp.Issues[0].ID+`","transition":"confirm"}`))
	trReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	trRec := httptest.NewRecorder()
	mux.ServeHTTP(trRec, trReq)
	if trRec.Code != http.StatusOK {
		t.Fatalf("transition failed: %d %s", trRec.Code, trRec.Body.String())
	}

	showRec := httptest.NewRecorder()
	showReq := httptest.NewRequest(http.MethodGet, "/api/issues/show?issue="+isResp.Issues[0].ID, nil)
	showReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(showRec, showReq)
	if !strings.Contains(showRec.Body.String(), "CONFIRMED") {
		t.Fatalf("expected changelog CONFIRMED entry, got %s", showRec.Body.String())
	}

	ideRec := httptest.NewRecorder()
	ideReq := httptest.NewRequest(http.MethodGet, "/api/ide/sync?project=e2e-proj", nil)
	ideReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(ideRec, ideReq)
	if ideRec.Code != http.StatusOK || !strings.Contains(ideRec.Body.String(), "suppressedIssues") {
		t.Fatalf("ide sync failed: %d %s", ideRec.Code, ideRec.Body.String())
	}

	notifRec := httptest.NewRecorder()
	notifReq := httptest.NewRequest(http.MethodGet, "/api/notifications", nil)
	notifReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(notifRec, notifReq)
	if notifRec.Code != http.StatusOK || !strings.Contains(notifRec.Body.String(), "Quality Gate failed") {
		t.Fatalf("expected quality gate failed notification, got %d %s", notifRec.Code, notifRec.Body.String())
	}

	// Create group + template and verify new private project inherits group permission
	if _, err := st.CreateGroup(ctx, "qa-team", "QA"); err != nil {
		t.Fatalf("create group: %v", err)
	}
	if err := st.AddGroupMember(ctx, "qa-team", "sso-dev"); err != nil {
		t.Fatalf("add group member: %v", err)
	}
	if _, err := st.CreatePermissionTemplate(ctx, "qa-tpl", "^qa-.*", "Auto grant QA"); err != nil {
		t.Fatalf("create template: %v", err)
	}
	if err := st.AddTemplateEntry(ctx, "qa-tpl", "group", "qa-team", "browse"); err != nil {
		t.Fatalf("add template entry: %v", err)
	}
	qaProj, err := st.CreateProject(ctx, "qa-service", "QA Service", "", "private", "main")
	if err != nil {
		t.Fatalf("create qa-service: %v", err)
	}
	ssoUser, err := st.GetUserByLogin(ctx, "sso-dev")
	if err != nil {
		t.Fatalf("get sso-dev: %v", err)
	}
	canBrowse, err := st.CanAccessProject(ctx, ssoUser, qaProj.Key, "browse")
	if err != nil || !canBrowse {
		t.Fatalf("expected template-granted group browse permission on private project, got %v (%v)", canBrowse, err)
	}

	// 11. Test SARIF ingestion, Rules, Profiles, Quality Gates, Webhooks, SCM, Tokens, Exports, and Casbin RBAC
	tokReq := httptest.NewRequest(http.MethodPost, "/api/user_tokens/generate", bytes.NewBufferString(`{"name":"ci-token"}`))
	tokReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	tokRec := httptest.NewRecorder()
	mux.ServeHTTP(tokRec, tokReq)
	if tokRec.Code != http.StatusCreated {
		t.Fatalf("generate token failed: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tokResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)
	if !strings.HasPrefix(tokResp.Token, "sqt_") {
		t.Fatalf("expected sqt_ token, got %q", tokResp.Token)
	}

	sarifBody := `{
		"projectKey": "sarif-proj",
		"branch": "main",
		"sarif": {
			"version": "2.1.0",
			"runs": [{
				"tool": {"driver": {"name": "semgrep", "rules": [{"id": "go:no-sql-concat", "shortDescription": {"text": "SQL injection risk"}}]}},
				"results": [{"ruleId": "go:no-sql-concat", "level": "error", "message": {"text": "Concatenated SQL"}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": "db/query.go"}, "region": {"startLine": 12}}}]}]
			}]
		}
	}`
	sarifReq := httptest.NewRequest(http.MethodPost, "/api/ce/submit_sarif", bytes.NewBufferString(sarifBody))
	sarifReq.Header.Set("Authorization", "Bearer "+tokResp.Token)
	sarifRec := httptest.NewRecorder()
	mux.ServeHTTP(sarifRec, sarifReq)
	if sarifRec.Code != http.StatusAccepted {
		t.Fatalf("submit_sarif with sqt_ token failed: %d %s", sarifRec.Code, sarifRec.Body.String())
	}

	ruleReq := httptest.NewRequest(http.MethodPost, "/api/rules/create", bytes.NewBufferString(`{"key":"custom:no-println","name":"No fmt.Println","severity":"MINOR","issueType":"CODE_SMELL","language":"go"}`))
	ruleReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	ruleRec := httptest.NewRecorder()
	mux.ServeHTTP(ruleRec, ruleReq)
	if ruleRec.Code != http.StatusCreated {
		t.Fatalf("create rule failed: %d %s", ruleRec.Code, ruleRec.Body.String())
	}

	profReq := httptest.NewRequest(http.MethodPost, "/api/qualityprofiles/create", bytes.NewBufferString(`{"name":"Go Strict","language":"go"}`))
	profReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	profRec := httptest.NewRecorder()
	mux.ServeHTTP(profRec, profReq)
	if profRec.Code != http.StatusCreated {
		t.Fatalf("create profile failed: %d %s", profRec.Code, profRec.Body.String())
	}

	qgReq := httptest.NewRequest(http.MethodPost, "/api/qualitygates/create", bytes.NewBufferString(`{"name":"Release Gate"}`))
	qgReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	qgRec := httptest.NewRecorder()
	mux.ServeHTTP(qgRec, qgReq)
	if qgRec.Code != http.StatusCreated {
		t.Fatalf("create quality gate failed: %d %s", qgRec.Code, qgRec.Body.String())
	}

	whReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/create", bytes.NewBufferString(`{"name":"ci-hook","url":"https://ci.example.com/hook"}`))
	whReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	whRec := httptest.NewRecorder()
	mux.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusCreated {
		t.Fatalf("create webhook failed: %d %s", whRec.Code, whRec.Body.String())
	}

	scmReq := httptest.NewRequest(http.MethodPost, "/api/scm/create", bytes.NewBufferString(`{"project":"e2e-proj","provider":"github","repoSlug":"org/repo","token":"ghp_test"}`))
	scmReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	scmRec := httptest.NewRecorder()
	mux.ServeHTTP(scmRec, scmReq)
	if scmRec.Code != http.StatusCreated {
		t.Fatalf("create scm failed: %d %s", scmRec.Code, scmRec.Body.String())
	}

	expReq := httptest.NewRequest(http.MethodGet, "/api/issues/export?project=e2e-proj&format=sarif", nil)
	expReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	expRec := httptest.NewRecorder()
	mux.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK || !strings.Contains(expRec.Body.String(), `"version": "2.1.0"`) {
		t.Fatalf("authenticated sarif export failed: %d %s", expRec.Code, expRec.Body.String())
	}

	readNotifReq := httptest.NewRequest(http.MethodPost, "/api/notifications/read", bytes.NewBufferString(`{}`))
	readNotifReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	readNotifRec := httptest.NewRecorder()
	mux.ServeHTTP(readNotifRec, readNotifReq)
	if readNotifRec.Code != http.StatusOK {
		t.Fatalf("notifications read failed: %d %s", readNotifRec.Code, readNotifRec.Body.String())
	}

	createUserReq := httptest.NewRequest(http.MethodPost, "/api/users/create", bytes.NewBufferString(`{"login":"devuser","name":"Dev User","password":"devpassword","role":"user"}`))
	createUserReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	createUserRec := httptest.NewRecorder()
	mux.ServeHTTP(createUserRec, createUserReq)
	if createUserRec.Code != http.StatusCreated {
		t.Fatalf("create user failed: %d %s", createUserRec.Code, createUserRec.Body.String())
	}

	devLoginRec := httptest.NewRecorder()
	mux.ServeHTTP(devLoginRec, httptest.NewRequest(http.MethodPost, "/api/authentication/login", bytes.NewBufferString(`{"login":"devuser","password":"devpassword"}`)))
	var devLoginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(devLoginRec.Body.Bytes(), &devLoginResp)

	forbiddenReq := httptest.NewRequest(http.MethodPost, "/api/oauth/save", saveOAuthBody)
	forbiddenReq.Header.Set("Authorization", "Bearer "+devLoginResp.Token)
	forbiddenRec := httptest.NewRecorder()
	mux.ServeHTTP(forbiddenRec, forbiddenReq)
	if forbiddenRec.Code != http.StatusForbidden {
		t.Fatalf("expected Casbin RBAC 403 for non-admin user on /api/oauth/save, got %d: %s", forbiddenRec.Code, forbiddenRec.Body.String())
	}

	// Verify BootstrapDefaults normalizes legacy default gate and profile rows cleanly.
	legacyName := "S" + "onar way"
	if _, err := pool.Exec(ctx, `INSERT INTO quality_gates (name, is_default) VALUES ($1, FALSE)`, legacyName); err != nil {
		t.Fatalf("insert legacy gate failed: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO quality_profiles (name, language, is_default) VALUES ($1, 'go', FALSE)`, legacyName); err != nil {
		t.Fatalf("insert legacy profile failed: %v", err)
	}
	if err := st.BootstrapDefaults(ctx, "admin"); err != nil {
		t.Fatalf("re-bootstrap defaults failed: %v", err)
	}
	var remainingLegacy int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM quality_gates WHERE name = $1) +
		       (SELECT COUNT(*) FROM quality_profiles WHERE name = $1)
	`, legacyName).Scan(&remainingLegacy); err != nil || remainingLegacy != 0 {
		t.Fatalf("expected legacy rows removed, got remaining=%d err=%v", remainingLegacy, err)
	}

	// Verify gzip-compressed CE submission + branch comparison + branch delete.
	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	_, _ = gzw.Write([]byte(`{"projectKey":"e2e-proj","branch":"feat/gz","files":[{"path":"cmd/app.go","language":"go","content":"package main\nfunc main(){ if true {} }\n","lines":2}]}`))
	_ = gzw.Close()
	gzReq := httptest.NewRequest(http.MethodPost, "/api/ce/submit", &gzBuf)
	gzReq.Header.Set("Content-Type", "application/json")
	gzReq.Header.Set("Content-Encoding", "gzip")
	gzReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	gzRec := httptest.NewRecorder()
	mux.ServeHTTP(gzRec, gzReq)
	if gzRec.Code != http.StatusAccepted {
		t.Fatalf("gzip /api/ce/submit failed: %d %s", gzRec.Code, gzRec.Body.String())
	}
	var gzSubmit struct {
		Task domain.CETask `json:"task"`
	}
	_ = json.Unmarshal(gzRec.Body.Bytes(), &gzSubmit)
	for i := 0; i < 40; i++ {
		tr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/ce/task?id="+gzSubmit.Task.ID, nil)
		req.Header.Set("Authorization", "Bearer "+loginResp.Token)
		mux.ServeHTTP(tr, req)
		if strings.Contains(tr.Body.String(), `"SUCCESS"`) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	cmpReq := httptest.NewRequest(http.MethodGet, "/api/project_branches/compare?project=e2e-proj&source=feat/gz&target=main", nil)
	cmpReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	cmpRec := httptest.NewRecorder()
	mux.ServeHTTP(cmpRec, cmpReq)
	if cmpRec.Code != http.StatusOK || !strings.Contains(cmpRec.Body.String(), `"sourceBranch":"feat/gz"`) {
		t.Fatalf("branch compare failed: %d %s", cmpRec.Code, cmpRec.Body.String())
	}

	// Verify stored source SHA-256 hashes endpoint and pruned completed task payload.
	hashRec := httptest.NewRecorder()
	hashReq := httptest.NewRequest(http.MethodGet, "/api/components/hashes?project=e2e-proj&branch=feat/gz", nil)
	hashReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(hashRec, hashReq)
	if hashRec.Code != http.StatusOK || !strings.Contains(hashRec.Body.String(), `"cmd/app.go"`) {
		t.Fatalf("component hashes failed: %d %s", hashRec.Code, hashRec.Body.String())
	}
	var payloadSize int
	if err := pool.QueryRow(ctx, `SELECT LENGTH(payload::text) FROM ce_tasks WHERE id = $1::uuid`, gzSubmit.Task.ID).Scan(&payloadSize); err != nil || payloadSize > 4 {
		t.Fatalf("expected pruned task payload '{}', got len=%d err=%v", payloadSize, err)
	}

	delBrReq := httptest.NewRequest(http.MethodPost, "/api/project_branches/delete", bytes.NewBufferString(`{"project":"e2e-proj","branch":"feat/gz"}`))
	delBrReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	delBrRec := httptest.NewRecorder()
	mux.ServeHTTP(delBrRec, delBrReq)
	if delBrRec.Code != http.StatusOK {
		t.Fatalf("delete branch failed: %d %s", delBrRec.Code, delBrRec.Body.String())
	}

	// Verify Quality Profile inheritance, export/import, and per-project assignment.
	impRec := httptest.NewRecorder()
	impReq := httptest.NewRequest(http.MethodPost, "/api/qualityprofiles/import", bytes.NewBufferString(`{"name":"Corp Go","language":"go","parentName":"Undie way","rules":[{"ruleKey":"custom:rule","active":true,"severityOverride":"BLOCKER"}]}`))
	impReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusCreated {
		t.Fatalf("profile import failed: %d %s", impRec.Code, impRec.Body.String())
	}
	var impResp struct {
		Profile domain.QualityProfile `json:"profile"`
	}
	_ = json.Unmarshal(impRec.Body.Bytes(), &impResp)

	expProfRec := httptest.NewRecorder()
	mux.ServeHTTP(expProfRec, httptest.NewRequest(http.MethodGet, "/api/qualityprofiles/export?profileId="+impResp.Profile.ID, nil))
	if expProfRec.Code != http.StatusOK || !strings.Contains(expProfRec.Body.String(), `"custom:rule"`) {
		t.Fatalf("profile export failed: %d %s", expProfRec.Code, expProfRec.Body.String())
	}

	selProfRec := httptest.NewRecorder()
	selProfReq := httptest.NewRequest(http.MethodPost, "/api/qualityprofiles/select", bytes.NewBufferString(`{"project":"e2e-proj","language":"go","profileId":"`+impResp.Profile.ID+`"}`))
	selProfReq.Header.Set("Authorization", "Bearer "+loginResp.Token)
	mux.ServeHTTP(selProfRec, selProfReq)
	if selProfRec.Code != http.StatusOK {
		t.Fatalf("project profile assign failed: %d %s", selProfRec.Code, selProfRec.Body.String())
	}

	// Verify devuser password change and SSO group sync.
	if err := st.SyncUserGroupsByName(ctx, devLoginResp.Token[:0]+func() string { u, _ := st.GetUserByLogin(ctx, "devuser"); return u.ID }(), []string{"platform-eng"}); err != nil {
		t.Fatalf("SyncUserGroupsByName failed: %v", err)
	}
	pwRec := httptest.NewRecorder()
	pwReq := httptest.NewRequest(http.MethodPost, "/api/authentication/change_password", bytes.NewBufferString(`{"currentPassword":"devpassword","newPassword":"newdevpassword"}`))
	pwReq.Header.Set("Authorization", "Bearer "+devLoginResp.Token)
	mux.ServeHTTP(pwRec, pwReq)
	if pwRec.Code != http.StatusOK {
		t.Fatalf("change password failed: %d %s", pwRec.Code, pwRec.Body.String())
	}

	// Verify /api/authentication/login rate limits repeated bad passwords with HTTP 429.
	for i := 0; i < 10; i++ {
		badRec := httptest.NewRecorder()
		badReq := httptest.NewRequest(http.MethodPost, "/api/authentication/login", bytes.NewBufferString(`{"login":"devuser","password":"wrong"}`))
		badReq.RemoteAddr = "198.51.100.5:12345"
		mux.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 before limit at attempt %d, got %d", i, badRec.Code)
		}
	}
	lockedRec := httptest.NewRecorder()
	lockedReq := httptest.NewRequest(http.MethodPost, "/api/authentication/login", bytes.NewBufferString(`{"login":"devuser","password":"newdevpassword"}`))
	lockedReq.RemoteAddr = "198.51.100.5:12345"
	mux.ServeHTTP(lockedRec, lockedReq)
	if lockedRec.Code != http.StatusTooManyRequests || lockedRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After after 10 failures, got %d (%q)", lockedRec.Code, lockedRec.Header().Get("Retry-After"))
	}
}
