package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadScannerConfigAndExclusions(t *testing.T) {
	dir := t.TempDir()
	cfgBody := `
project: demo-svc
name: Demo Service
branch: develop
exclude:
  - "*_pb.go"
  - "mocks/**"
  - "generated/"
sarif:
  - golangci.sarif
blame: false
`
	if err := os.WriteFile(filepath.Join(dir, ".undie.yaml"), []byte(cfgBody), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, pathUsed, err := loadScannerConfig("", dir)
	if err != nil {
		t.Fatalf("loadScannerConfig failed: %v", err)
	}
	if cfg == nil || filepath.Base(pathUsed) != ".undie.yaml" {
		t.Fatalf("expected .undie.yaml loaded, got cfg=%v path=%q", cfg, pathUsed)
	}
	if cfg.Project != "demo-svc" || cfg.Blame == nil || *cfg.Blame {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}

	patterns := parseExcludePatterns(cfg.Exclude, "*.gen.ts,vendor-custom")
	cases := []struct {
		file     string
		excluded bool
	}{
		{"internal/api/user_pb.go", true},
		{"mocks/store.go", true},
		{"internal/generated/schema.go", true},
		{"frontend/src/types.gen.ts", true},
		{"vendor-custom/lib.go", true},
		{"internal/api/server.go", false},
	}
	for _, tc := range cases {
		if got := isPathExcluded(tc.file, patterns); got != tc.excluded {
			t.Errorf("isPathExcluded(%q) = %v, want %v", tc.file, got, tc.excluded)
		}
	}
}
