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

type builtinRule struct {
	id         string
	severity   string
	issueType  string
	message    string
	extensions []string // empty means any file
	pattern    *regexp.Regexp
}

var builtinRules = []builtinRule{
	// Secrets & Security (armor / security)
	{id: "undie-sec:hardcoded-aws-key", severity: "BLOCKER", issueType: "VULNERABILITY", message: "Hardcoded AWS access key ID detected", pattern: regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{id: "undie-sec:private-key", severity: "BLOCKER", issueType: "VULNERABILITY", message: "Embedded private key material detected", pattern: regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)},
	{id: "undie-sec:weak-hash", severity: "MAJOR", issueType: "VULNERABILITY", message: "Weak cryptographic hash (MD5/SHA-1) used; prefer SHA-256 or stronger", extensions: []string{".go", ".py", ".js", ".ts", ".java", ".cs", ".swift"}, pattern: regexp.MustCompile(`\b(?:md5\.New|hashlib\.(?:md5|sha1)|crypto\.createHash\(['"](?:md5|sha1)['"]\)|MD5\.Create|CC_MD5)\b`)},
	// IaC (Dockerfile, Terraform, Kubernetes)
	{id: "undie-iac:docker-latest", severity: "MINOR", issueType: "CODE_SMELL", message: "Pin Docker base image tag instead of using :latest", extensions: []string{"Dockerfile", ".dockerfile"}, pattern: regexp.MustCompile(`(?m)^FROM\s+\S+:latest\b`)},
	{id: "undie-iac:k8s-privileged", severity: "CRITICAL", issueType: "VULNERABILITY", message: "Privileged container securityContext enabled", extensions: []string{".yml", ".yaml"}, pattern: regexp.MustCompile(`privileged:\s*true\b`)},
	{id: "undie-iac:tf-open-cidr", severity: "CRITICAL", issueType: "VULNERABILITY", message: "Unrestricted 0.0.0.0/0 CIDR ingress/egress rule", extensions: []string{".tf"}, pattern: regexp.MustCompile(`"0\.0\.0\.0/0"`)},
	// Language-specific (Go, Python, JS/TS, Swift, .NET, COBOL)
	{id: "undie-py:unsafe-yaml", severity: "CRITICAL", issueType: "VULNERABILITY", message: "Unsafe yaml.load() without SafeLoader", extensions: []string{".py"}, pattern: regexp.MustCompile(`\byaml\.load\s*\([^)]*\)`)},
	{id: "undie-js:eval", severity: "CRITICAL", issueType: "VULNERABILITY", message: "Avoid dynamic eval() execution", extensions: []string{".js", ".ts", ".vue"}, pattern: regexp.MustCompile(`\beval\s*\(`)},
	{id: "undie-swift:force-try", severity: "MAJOR", issueType: "BUG", message: "Avoid force-try (try!) which crashes on error", extensions: []string{".swift"}, pattern: regexp.MustCompile(`\btry!\s+`)},
	{id: "undie-dotnet:insecure-cert", severity: "BLOCKER", issueType: "VULNERABILITY", message: "TLS certificate validation bypassed", extensions: []string{".cs"}, pattern: regexp.MustCompile(`ServerCertificateValidationCallback\s*=\s*[^;]*=>\s*true`)},
	{id: "undie-cobol:goto", severity: "MINOR", issueType: "CODE_SMELL", message: "Avoid unstructured GO TO control flow in COBOL", extensions: []string{".cbl", ".cob", ".cobol"}, pattern: regexp.MustCompile(`(?i)\bGO\s+TO\b`)},
}

func matchesExtension(path string, exts []string) bool {
	if len(exts) == 0 {
		return true
	}
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(path))
	for _, want := range exts {
		if strings.EqualFold(base, want) || strings.EqualFold(ext, want) {
			return true
		}
	}
	return false
}

// AnalyzeBuiltinRules runs lightweight built-in security, IaC, and multi-language pattern checks over scanned files.
func AnalyzeBuiltinRules(files []domain.ReportFile) []domain.ReportIssue {
	var out []domain.ReportIssue
	for _, f := range files {
		if f.Content == "" {
			continue
		}
		lines := strings.Split(f.Content, "\n")
		for _, rule := range builtinRules {
			if !matchesExtension(f.Path, rule.extensions) {
				continue
			}
			for i, line := range lines {
				if rule.pattern.MatchString(line) {
					out = append(out, domain.ReportIssue{
						RuleKey:  rule.id,
						Severity: rule.severity,
						Type:     rule.issueType,
						Message:  rule.message,
						FilePath: f.Path,
						Line:     i + 1,
					})
				}
			}
		}
	}
	return out
}
