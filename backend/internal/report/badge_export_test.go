package report

import (
	"strings"
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestBadgeAndExports(t *testing.T) {
	svg := RenderMeasureBadgeSVG("quality gate", "passed", "#10b981")
	if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "passed") {
		t.Fatalf("unexpected svg: %s", svg)
	}

	issues := []domain.Issue{
		{
			ID:         "1",
			ProjectKey: "demo",
			IssueType:  domain.IssueTypeBug,
			Severity:   domain.SeverityCritical,
			Status:     domain.IssueStatusOpen,
			RuleKey:    "gosec:G104",
			RuleName:   "Unhandled Error",
			FilePath:   "main.go",
			Line:       12,
			Message:    "Check error return",
			Fingerprint: "abc123",
		},
	}

	csvBytes, err := ExportIssuesCSV(issues)
	if err != nil || !strings.Contains(string(csvBytes), "gosec:G104") {
		t.Fatalf("csv export failed: %v %s", err, string(csvBytes))
	}

	sarifBytes, err := ExportIssuesSARIF(issues)
	if err != nil {
		t.Fatalf("sarif export failed: %v", err)
	}
	parsed, err := ParseSARIF(sarifBytes)
	if err != nil || len(parsed) != 1 || parsed[0].FilePath != "main.go" {
		t.Fatalf("round-trip sarif export failed: err=%v parsed=%+v", err, parsed)
	}
}
