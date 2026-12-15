package main

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"gopkg.in/yaml.v3"
)

type scannerFileConfig struct {
	Server       string   `yaml:"server"`
	Project      string   `yaml:"project"`
	Name         string   `yaml:"name"`
	Branch       string   `yaml:"branch"`
	Sources      string   `yaml:"sources"`
	Exclude      []string `yaml:"exclude"`
	SARIF        []string `yaml:"sarif"`
	BOM          string   `yaml:"bom"`
	Issues       string   `yaml:"issues"`
	CoverProfile string   `yaml:"coverprofile"`
	Module       string   `yaml:"module"`
	LCOV         string   `yaml:"lcov"`
	Cobertura    string   `yaml:"cobertura"`
	Blame        *bool    `yaml:"blame"`
	Wait         *bool    `yaml:"wait"`
	FailOnGate   *bool    `yaml:"fail_on_gate"`
	Annotations  *bool    `yaml:"annotations"`
}

// loadScannerConfig reads explicit -config or auto-discovers .undie.yaml / .undie.yml.
func loadScannerConfig(explicitPath, srcDir string) (*scannerFileConfig, string, error) {
	if strings.TrimSpace(explicitPath) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(explicitPath))
		if err != nil {
			return nil, "", err
		}
		var cfg scannerFileConfig
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return nil, "", err
		}
		return &cfg, explicitPath, nil
	}

	candidates := []string{
		filepath.Join(srcDir, ".undie.yaml"),
		filepath.Join(srcDir, ".undie.yml"),
		".undie.yaml",
		".undie.yml",
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, "", err
		}
		var cfg scannerFileConfig
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return nil, "", err
		}
		return &cfg, p, nil
	}
	return nil, "", nil
}

func parseExcludePatterns(cfgExcludes []string, cliCSV string) []string {
	var out []string
	add := func(raw string) {
		p := strings.TrimSpace(strings.TrimPrefix(filepath.ToSlash(raw), "./"))
		if p != "" {
			out = append(out, p)
		}
	}
	for _, p := range cfgExcludes {
		add(p)
	}
	if strings.TrimSpace(cliCSV) != "" {
		for _, p := range strings.Split(cliCSV, ",") {
			add(p)
		}
	}
	return out
}

func isPathExcluded(relPath string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	clean := strings.TrimPrefix(filepath.ToSlash(relPath), "./")
	base := path.Base(clean)

	for _, pat := range patterns {
		if strings.HasSuffix(pat, "/") {
			dir := strings.TrimSuffix(pat, "/")
			if clean == dir || strings.HasPrefix(clean, dir+"/") || strings.Contains(clean, "/"+dir+"/") {
				return true
			}
			continue
		}
		if !strings.Contains(pat, "/") {
			if ok, _ := doublestar.Match(pat, base); ok {
				return true
			}
			if clean == pat || strings.HasPrefix(clean, pat+"/") || strings.Contains(clean, "/"+pat+"/") {
				return true
			}
		}
		if ok, _ := doublestar.Match(pat, clean); ok {
			return true
		}
	}
	return false
}
