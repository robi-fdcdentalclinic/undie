package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestApplyCIDefaultsGitHubPushAndPullRequest(t *testing.T) {
	pushEnv := map[string]string{
		"GITHUB_ACTIONS":    "true",
		"GITHUB_REPOSITORY": "acme/payments-api",
		"GITHUB_REF":        "refs/heads/release/v2",
		"GITHUB_REF_NAME":   "release/v2",
		"GITHUB_SHA":        "deadbeef1234",
	}
	cfg := ciConfig{Branch: "main"}
	applyCIDefaults(&cfg, map[string]bool{}, func(k string) string { return pushEnv[k] }, os.ReadFile)

	if cfg.ProjectKey != "acme-payments-api" {
		t.Fatalf("expected sanitized project key, got %q", cfg.ProjectKey)
	}
	if cfg.ProjectName != "acme/payments-api" {
		t.Fatalf("expected project name from GITHUB_REPOSITORY, got %q", cfg.ProjectName)
	}
	if cfg.Branch != "release/v2" {
		t.Fatalf("expected branch release/v2, got %q", cfg.Branch)
	}
	if cfg.Revision != "deadbeef1234" {
		t.Fatalf("expected revision deadbeef1234, got %q", cfg.Revision)
	}
	if cfg.PRNumber != "" {
		t.Fatalf("expected empty PR on push, got %q", cfg.PRNumber)
	}

	// Pull request event with GITHUB_EVENT_PATH fallback and explicit flag preservation.
	eventFile := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(eventFile, []byte(`{"pull_request":{"number":87,"head":{"ref":"feat/oauth"},"base":{"ref":"develop"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	prEnv := map[string]string{
		"GITHUB_ACTIONS":    "true",
		"GITHUB_REPOSITORY": "acme/payments-api",
		"GITHUB_EVENT_NAME": "pull_request",
		"GITHUB_EVENT_PATH": eventFile,
		"GITHUB_REF":        "refs/pull/87/merge",
		"GITHUB_SHA":        "cafebabe",
	}
	prCfg := ciConfig{ProjectKey: "custom-key", Branch: "main", PRTarget: "main"}
	applyCIDefaults(&prCfg, map[string]bool{"project": true}, func(k string) string { return prEnv[k] }, os.ReadFile)

	if prCfg.ProjectKey != "custom-key" {
		t.Fatalf("expected explicit project key kept, got %q", prCfg.ProjectKey)
	}
	if prCfg.Branch != "feat/oauth" {
		t.Fatalf("expected PR head branch feat/oauth, got %q", prCfg.Branch)
	}
	if prCfg.PRNumber != "87" {
		t.Fatalf("expected PR number 87, got %q", prCfg.PRNumber)
	}
	if prCfg.PRTarget != "develop" {
		t.Fatalf("expected PR target develop, got %q", prCfg.PRTarget)
	}
}

func TestGitHubOutputsSummaryAndAnnotations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "github_output.txt")
	sumPath := filepath.Join(dir, "step_summary.md")

	if err := writeGitHubOutputs(outPath, "ERROR", "task-123", "https://undie.example/project/demo"); err != nil {
		t.Fatalf("writeGitHubOutputs failed: %v", err)
	}
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	outStr := string(outBytes)
	if !strings.Contains(outStr, "quality_gate_status=ERROR\n") || !strings.Contains(outStr, "task_id=task-123\n") {
		t.Fatalf("unexpected GITHUB_OUTPUT contents: %q", outStr)
	}

	details := []domain.QualityGateConditionResult{
		{MetricKey: "coverage", Operator: "LT", ErrorThreshold: 80, ActualValue: 45, Status: domain.QGStatusError},
		{MetricKey: "bugs", Operator: "GT", ErrorThreshold: 0, ActualValue: 0, Status: domain.QGStatusOK},
	}
	err = writeGitHubStepSummary(sumPath, stepSummaryData{
		ProjectKey:  "demo",
		ProjectURL:  "https://undie.example/project/demo",
		Branch:      "feat/gha",
		PRNumber:    "12",
		TaskID:      "task-123",
		FileCount:   10,
		IssueCount:  2,
		GateStatus:  domain.QGStatusError,
		GateDetails: details,
	})
	if err != nil {
		t.Fatalf("writeGitHubStepSummary failed: %v", err)
	}
	sumBytes, err := os.ReadFile(sumPath)
	if err != nil {
		t.Fatal(err)
	}
	sumStr := string(sumBytes)
	if !strings.Contains(sumStr, "## Undie Analysis Summary") || !strings.Contains(sumStr, "`FAILED`") || !strings.Contains(sumStr, "`coverage`") {
		t.Fatalf("unexpected step summary: %s", sumStr)
	}

	var buf bytes.Buffer
	var issues []domain.ReportIssue
	for i := 0; i < 12; i++ {
		issues = append(issues, domain.ReportIssue{
			FilePath: "main.go",
			Line:     i + 1,
			RuleKey:  "gosec:G101",
			Severity: domain.SeverityCritical,
			Type:     domain.IssueTypeVulnerability,
			Message:  "hardcoded credential\nline2",
		})
	}
	emitGitHubAnnotations(issues, domain.QGStatusError, details, &buf)
	annStr := buf.String()
	if strings.Count(annStr, "::error file=main.go") != 10 {
		t.Fatalf("expected 10 capped issue annotations, got output:\n%s", annStr)
	}
	if !strings.Contains(annStr, "::error title=Undie Quality Gate Failed::coverage is 45.00 (fails when < 80.00)") {
		t.Fatalf("expected quality gate annotation in output:\n%s", annStr)
	}
}
