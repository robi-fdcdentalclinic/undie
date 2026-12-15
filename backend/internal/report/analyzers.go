package report

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/undie/undie/internal/domain"
)

var (
	reGoImport     = regexp.MustCompile(`"([^"]+)"`)
	reJSImport     = regexp.MustCompile(`(?:import\s+[^'"]*from\s+|require\s*\(\s*)['"]([^'"]+)['"]`)
	rePyImport     = regexp.MustCompile(`^(?:from|import)\s+([a-zA-Z0-9_\.]+)`)
	cryptoPatterns = []struct {
		pattern   *regexp.Regexp
		name      string
		primitive string
		variant   string
	}{
		{regexp.MustCompile(`(?i)\b(AES[-_]?(?:128|192|256)?|crypto/aes)\b`), "AES", "block-cipher", "AES-256"},
		{regexp.MustCompile(`(?i)\b(crypto/rsa|RSA[-_]?(?:2048|4096)?)\b`), "RSA", "pke", "RSA-2048"},
		{regexp.MustCompile(`(?i)\b(crypto/ecdsa|ECDSA|P-256|P-384)\b`), "ECDSA", "signature", "ECDSA-P256"},
		{regexp.MustCompile(`(?i)\b(crypto/ed25519|Ed25519)\b`), "Ed25519", "signature", "Ed25519"},
		{regexp.MustCompile(`(?i)\b(crypto/sha256|SHA-?256)\b`), "SHA-256", "hash", "SHA-256"},
		{regexp.MustCompile(`(?i)\b(crypto/sha512|SHA-?512)\b`), "SHA-512", "hash", "SHA-512"},
		{regexp.MustCompile(`(?i)\b(crypto/sha1|SHA-?1)\b`), "SHA-1", "hash", "SHA-1"},
		{regexp.MustCompile(`(?i)\b(crypto/md5|MD5)\b`), "MD5", "hash", "MD5"},
		{regexp.MustCompile(`(?i)\b(crypto/hmac|HMAC)\b`), "HMAC", "mac", "HMAC-SHA256"},
		{regexp.MustCompile(`(?i)\b(ChaCha20|Poly1305)\b`), "ChaCha20-Poly1305", "ae", "ChaCha20-Poly1305"},
		{regexp.MustCompile(`(?i)\b(crypto/tls|TLSv?1\.[23])\b`), "TLS", "protocol", "TLS-1.3"},
	}
)

// AnalyzeArchitecture builds a module dependency graph and detects circular dependencies from scanned files.
func AnalyzeArchitecture(files []domain.ReportFile) *domain.ArchOrgModelInput {
	moduleSet := make(map[string]bool)
	for _, f := range files {
		mod := moduleForPath(f.Path)
		if mod != "" {
			moduleSet[mod] = true
		}
	}

	adj := make(map[string]map[string]bool)
	for _, f := range files {
		srcMod := moduleForPath(f.Path)
		if srcMod == "" || f.Content == "" {
			continue
		}
		for _, target := range extractModuleRefs(f.Path, srcMod, f.Content, moduleSet) {
			if target == srcMod || !moduleSet[target] {
				continue
			}
			if adj[srcMod] == nil {
				adj[srcMod] = make(map[string]bool)
			}
			adj[srcMod][target] = true
		}
	}

	modules := make([]string, 0, len(moduleSet))
	for m := range moduleSet {
		modules = append(modules, m)
	}
	sort.Strings(modules)

	var deps [][2]string
	for _, src := range modules {
		targets := make([]string, 0, len(adj[src]))
		for dst := range adj[src] {
			targets = append(targets, dst)
		}
		sort.Strings(targets)
		for _, dst := range targets {
			deps = append(deps, [2]string{src, dst})
		}
	}

	cycles := detectCycles(modules, adj)
	return &domain.ArchOrgModelInput{
		ModelVersion: "1.0",
		Modules:      modules,
		Dependencies: deps,
		Cycles:       cycles,
	}
}

func moduleForPath(p string) string {
	dir := filepath.ToSlash(filepath.Dir(filepath.Clean(p)))
	if dir == "." || dir == "/" {
		return "root"
	}
	return dir
}

func extractModuleRefs(filePath, srcMod, content string, knownModules map[string]bool) []string {
	var refs []string
	ext := strings.ToLower(filepath.Ext(filePath))
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch ext {
		case ".go":
			if m := reGoImport.FindStringSubmatch(line); len(m) == 2 {
				imp := m[1]
				for mod := range knownModules {
					if mod != "root" && (strings.HasSuffix(imp, "/"+mod) || imp == mod) {
						refs = append(refs, mod)
					}
				}
			}
		case ".ts", ".tsx", ".js", ".jsx", ".vue":
			if m := reJSImport.FindStringSubmatch(line); len(m) == 2 {
				imp := m[1]
				if strings.HasPrefix(imp, ".") {
					resolved := filepath.ToSlash(filepath.Clean(filepath.Join(srcMod, imp)))
					if knownModules[resolved] {
						refs = append(refs, resolved)
					} else if parent := moduleForPath(resolved); knownModules[parent] {
						refs = append(refs, parent)
					}
				}
			}
		case ".py":
			if m := rePyImport.FindStringSubmatch(line); len(m) == 2 {
				imp := strings.ReplaceAll(m[1], ".", "/")
				if knownModules[imp] {
					refs = append(refs, imp)
				}
			}
		}
	}
	return refs
}

func detectCycles(modules []string, adj map[string]map[string]bool) [][]string {
	state := make(map[string]int, len(modules)) // 0=unvisited, 1=visiting, 2=done
	var stack []string
	var cycles [][]string
	seen := make(map[string]bool)

	var dfs func(u string)
	dfs = func(u string) {
		state[u] = 1
		stack = append(stack, u)
		targets := make([]string, 0, len(adj[u]))
		for v := range adj[u] {
			targets = append(targets, v)
		}
		sort.Strings(targets)
		for _, v := range targets {
			if state[v] == 1 {
				for idx, s := range stack {
					if s == v {
						cyc := append([]string{}, stack[idx:]...)
						cyc = append(cyc, v)
						key := strings.Join(cyc, "->")
						if !seen[key] {
							seen[key] = true
							cycles = append(cycles, cyc)
						}
						break
					}
				}
			} else if state[v] == 0 {
				dfs(v)
			}
		}
		stack = stack[:len(stack)-1]
		state[u] = 2
	}

	for _, m := range modules {
		if state[m] == 0 {
			dfs(m)
		}
	}
	return cycles
}

// GenerateCBOM synthesizes a CycloneDX 1.7 SBOM/CBOM document from project manifests and scanned source files.
func GenerateCBOM(projectKey, srcDir string, files []domain.ReportFile) json.RawMessage {
	doc := cdxDocument{
		BOMFormat:    "CycloneDX",
		SpecVersion:  "1.7",
		SerialNumber: "urn:uuid:undie-" + projectKey,
	}

	if srcDir != "" {
		doc.Components = append(doc.Components, parseGoModComponents(filepath.Join(srcDir, "go.mod"))...)
		doc.Components = append(doc.Components, parsePackageJSONComponents(filepath.Join(srcDir, "package.json"))...)
		doc.Components = append(doc.Components, parseRequirementsComponents(filepath.Join(srcDir, "requirements.txt"))...)
	}

	cryptoSeen := make(map[string]bool)
	for _, f := range files {
		if f.Content == "" {
			continue
		}
		for _, cp := range cryptoPatterns {
			if !cryptoSeen[cp.name] && cp.pattern.MatchString(f.Content) {
				cryptoSeen[cp.name] = true
				doc.Components = append(doc.Components, cdxComponent{
					BOMRef: "crypto-" + strings.ToLower(cp.name),
					Type:   "cryptographic-asset",
					Name:   cp.name,
					CryptoProperties: &cdxCryptoProperties{
						AssetType: "algorithm",
						AlgorithmProperties: &cdxAlgorithmProperties{
							Primitive: cp.primitive,
							Variant:   cp.variant,
						},
					},
				})
			}
		}
	}

	if len(doc.Components) == 0 {
		return nil
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil
	}
	return raw
}

func parseGoModComponents(path string) []cdxComponent {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []cdxComponent
	inRequire := false
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "require (") {
			inRequire = true
			continue
		}
		if inRequire && line == ")" {
			inRequire = false
			continue
		}
		if strings.HasPrefix(line, "require ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "require "))
		} else if !inRequire {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			name, ver := fields[0], fields[1]
			out = append(out, cdxComponent{
				BOMRef:  "pkg:golang/" + name + "@" + ver,
				Type:    "library",
				Name:    name,
				Version: ver,
				PURL:    "pkg:golang/" + name + "@" + ver,
			})
		}
	}
	return out
}

func parsePackageJSONComponents(path string) []cdxComponent {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return nil
	}
	names := make([]string, 0, len(pkg.Dependencies))
	for n := range pkg.Dependencies {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]cdxComponent, 0, len(names))
	for _, n := range names {
		ver := strings.TrimLeft(pkg.Dependencies[n], "^~")
		out = append(out, cdxComponent{
			BOMRef:  "pkg:npm/" + n + "@" + ver,
			Type:    "library",
			Name:    n,
			Version: ver,
			PURL:    "pkg:npm/" + n + "@" + ver,
		})
	}
	return out
}

func parseRequirementsComponents(path string) []cdxComponent {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []cdxComponent
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "==", 2)
		name := strings.TrimSpace(parts[0])
		ver := ""
		if len(parts) == 2 {
			ver = strings.TrimSpace(parts[1])
		}
		if name != "" {
			out = append(out, cdxComponent{
				BOMRef:  "pkg:pypi/" + name + "@" + ver,
				Type:    "library",
				Name:    name,
				Version: ver,
				PURL:    "pkg:pypi/" + name + "@" + ver,
			})
		}
	}
	return out
}
