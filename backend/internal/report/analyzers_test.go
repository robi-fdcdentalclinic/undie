package report

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestAnalyzeArchitectureDetectsCycles(t *testing.T) {
	files := []domain.ReportFile{
		{Path: "pkg/a/a.go", Content: "package a\nimport \"example.com/app/pkg/b\"\n"},
		{Path: "pkg/b/b.go", Content: "package b\nimport \"example.com/app/pkg/a\"\n"},
	}
	model := AnalyzeArchitecture(files)
	if len(model.Modules) != 2 {
		t.Fatalf("expected 2 modules, got %v", model.Modules)
	}
	if len(model.Dependencies) != 2 {
		t.Fatalf("expected 2 dependencies, got %v", model.Dependencies)
	}
	if len(model.Cycles) == 0 {
		t.Fatalf("expected cycle to be detected")
	}
}

func TestGenerateCBOMExtractsDepsAndCrypto(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\nrequire (\n\tgithub.com/example/lib v1.2.3\n)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := []domain.ReportFile{
		{Path: "auth/hash.go", Content: "package auth\nimport \"crypto/sha256\"\n"},
	}
	raw := GenerateCBOM("demo-proj", dir, files)
	if len(raw) == 0 {
		t.Fatalf("expected non-empty CBOM")
	}
	parsed, err := ParseCycloneDX(raw)
	if err != nil {
		t.Fatalf("ParseCycloneDX failed: %v", err)
	}
	if parsed.SpecVersion != "1.7" {
		t.Fatalf("expected CycloneDX 1.7, got %s", parsed.SpecVersion)
	}
	if parsed.ComponentCount != 2 {
		t.Fatalf("expected 2 total components (1 library + 1 crypto asset), got %d", parsed.ComponentCount)
	}
	if parsed.CryptoAssetCount != 1 {
		t.Fatalf("expected 1 crypto asset, got %d", parsed.CryptoAssetCount)
	}
}

func TestAnalyzeBuiltinRulesAndVEX(t *testing.T) {
	files := []domain.ReportFile{
		{Path: "Dockerfile", Content: "FROM alpine:latest\n"},
		{Path: "main.tf", Content: "cidr_blocks = [\"0.0.0.0/0\"]\n"},
		{Path: "app.py", Content: "data = yaml.load(raw)\n"},
		{Path: "App.swift", Content: "let x = try! parse()\n"},
	}
	issues := AnalyzeBuiltinRules(files)
	if len(issues) != 4 {
		t.Fatalf("expected 4 builtin rule findings, got %d: %+v", len(issues), issues)
	}

	vex := BuildCycloneDXVEX("demo-proj", "main", []domain.SCAAlert{
		{PackageName: "lodash", PackageVersion: "4.17.20", CVEID: "CVE-2021-23337", Status: "OPEN"},
		{PackageName: "openssl", PackageVersion: "1.1.1", CVEID: "CVE-2022-0778", Status: "DISMISSED"},
	})
	if vex.SpecVersion != "1.7" || len(vex.Vulnerabilities) != 2 {
		t.Fatalf("unexpected VEX doc: %+v", vex)
	}
	if vex.Vulnerabilities[0].Analysis.State != "exploitable" || vex.Vulnerabilities[1].Analysis.State != "not_affected" {
		t.Fatalf("unexpected VEX states: %+v", vex.Vulnerabilities)
	}
}
