package ce

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestPostPRDecorationGitHubAndGitLab(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if gotAuth == "" {
			gotAuth = r.Header.Get("PRIVATE-TOKEN")
		}
		var payload map[string]string
		_ = json.NewDecoder(r.Body).Decode(&payload)
		gotBody = payload["body"]
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	proj := &domain.Project{Key: "demo-app"}
	md := FormatPRComment(proj, "feat/auth", domain.QGStatusError, []domain.QualityGateConditionResult{
		{MetricKey: "new_bugs", Operator: "GT", ErrorThreshold: 0, ActualValue: 1, Status: "ERROR"},
	}, map[string]float64{"bugs": 2, "new_bugs": 1, "coverage": 82.5, "new_coverage": 82.5})

	if !strings.Contains(md, "FAILED") || !strings.Contains(md, "new_bugs") {
		t.Fatalf("unexpected markdown comment: %s", md)
	}

	err := PostPRDecoration(context.Background(), srv.Client(), domain.SCMIntegration{
		Provider: "github",
		RepoSlug: "acme/demo-app",
		APIURL:   srv.URL,
		Token:    "ghp_test",
	}, "42", md)
	if err != nil {
		t.Fatalf("github post err: %v", err)
	}
	if gotPath != "/repos/acme/demo-app/issues/42/comments" || gotAuth != "Bearer ghp_test" {
		t.Fatalf("unexpected github request: path=%s auth=%s", gotPath, gotAuth)
	}
	if !strings.Contains(gotBody, "FAILED") {
		t.Fatalf("missing comment body")
	}

	err = PostPRDecoration(context.Background(), srv.Client(), domain.SCMIntegration{
		Provider: "gitlab",
		RepoSlug: "acme/demo-app",
		APIURL:   srv.URL,
		Token:    "glpat_test",
	}, "7", md)
	if err != nil {
		t.Fatalf("gitlab post err: %v", err)
	}
	if !strings.Contains(gotPath, "/merge_requests/7/notes") || gotAuth != "glpat_test" {
		t.Fatalf("unexpected gitlab request: path=%s auth=%s", gotPath, gotAuth)
	}

	err = PostGitHubCheckRun(context.Background(), srv.Client(), domain.SCMIntegration{
		Provider: "github",
		RepoSlug: "acme/demo-app",
		APIURL:   srv.URL,
		Token:    "ghp_test",
	}, "deadbeef1234", domain.QGStatusError, md, []domain.ReportIssue{
		{RuleKey: "gosec:G104", Severity: domain.SeverityCritical, FilePath: "main.go", Line: 10, Message: "unhandled error"},
	})
	if err != nil {
		t.Fatalf("check-run err: %v", err)
	}
	if gotPath != "/repos/acme/demo-app/check-runs" {
		t.Fatalf("unexpected check-run path: %s", gotPath)
	}

	err = PostPRDecoration(context.Background(), srv.Client(), domain.SCMIntegration{
		Provider: "bitbucket",
		RepoSlug: "acme/demo-app",
		APIURL:   srv.URL,
		Token:    "bb_test",
	}, "11", md)
	if err != nil {
		t.Fatalf("bitbucket post err: %v", err)
	}
	if gotPath != "/repositories/acme/demo-app/pullrequests/11/comments" {
		t.Fatalf("unexpected bitbucket path: %s", gotPath)
	}

	err = PostPRDecoration(context.Background(), srv.Client(), domain.SCMIntegration{
		Provider: "azure_devops",
		RepoSlug: "org/proj/_apis/git/repositories/repo",
		APIURL:   srv.URL,
		Token:    "az_test",
	}, "99", md)
	if err != nil {
		t.Fatalf("azure devops post err: %v", err)
	}
	if !strings.Contains(gotPath, "/pullRequests/99/threads") {
		t.Fatalf("unexpected azure devops path: %s", gotPath)
	}
}

func TestPostPRDecorationGitLabPermissionError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"403 Forbidden"}`))
	}))
	defer srv.Close()

	err := PostPRDecoration(context.Background(), srv.Client(), domain.SCMIntegration{
		Provider: "gitlab",
		RepoSlug: "acme/private-repo",
		APIURL:   srv.URL,
		Token:    "glpat_limited",
	}, "12", "summary")
	if err == nil || !strings.Contains(err.Error(), "gitlab token cannot read or comment on project") {
		t.Fatalf("expected clear gitlab permission error, got: %v", err)
	}
}
