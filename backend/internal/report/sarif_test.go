package report

import (
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestParseSARIF(t *testing.T) {
	raw := []byte(`{
		"version": "2.1.0",
		"runs": [{
			"tool": {
				"driver": {
					"name": "gosec",
					"rules": [{
						"id": "G101",
						"name": "HardcodedCredentials",
						"shortDescription": {"text": "Potential hardcoded credentials"},
						"defaultConfiguration": {"level": "error"},
						"properties": {
							"security-severity": "8.5",
							"tags": ["security", "CWE-798"]
						}
					}]
				}
			},
			"results": [{
				"ruleId": "G101",
				"message": {"text": "Potential hardcoded API secret"},
				"locations": [{
					"physicalLocation": {
						"artifactLocation": {"uri": "./internal/config/auth.go"},
						"region": {"startLine": 42, "startColumn": 5, "endColumn": 30}
					}
				}]
			}]
		}]
	}`)

	issues, err := ParseSARIF(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(issues))
	}
	got := issues[0]
	if got.RuleKey != "gosec:G101" {
		t.Fatalf("unexpected rule key: %s", got.RuleKey)
	}
	if got.Severity != domain.SeverityCritical {
		t.Fatalf("expected CRITICAL, got %s", got.Severity)
	}
	if got.Type != domain.IssueTypeVulnerability {
		t.Fatalf("expected VULNERABILITY, got %s", got.Type)
	}
	if got.FilePath != "internal/config/auth.go" || got.Line != 42 || got.Language != "go" {
		t.Fatalf("unexpected location metadata: %+v", got)
	}
	if got.Fingerprint == "" {
		t.Fatal("expected non-empty fingerprint")
	}
}
