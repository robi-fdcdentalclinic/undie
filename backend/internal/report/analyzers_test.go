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
