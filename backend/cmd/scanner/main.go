package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/report"
)

var ignoredDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"target":       true,
	".venv":        true,
	"__pycache__":  true,
}

func main() {
	serverURL := flag.String("server", envOr("UNDIE_HOST_URL", "http://localhost:9000"), "Undie server base URL")
	token := flag.String("token", os.Getenv("UNDIE_TOKEN"), "API token (sqt_...)")
	projectKey := flag.String("project", "", "Project key (required)")
	projectName := flag.String("name", "", "Project display name")
	branch := flag.String("branch", "main", "Branch name")
	revision := flag.String("revision", "", "Git commit SHA / revision")
	prNumber := flag.String("pr", "", "Pull Request / Merge Request number for PR decoration")
	prTarget := flag.String("pr-target", "main", "Pull Request target branch for New Code comparison")
	srcDir := flag.String("sources", ".", "Root directory to collect source files from")
	sarifPaths := flag.String("sarif", "", "Comma-separated paths to SARIF 2.1.0 report files")
	bomPath := flag.String("bom", "", "Path to CycloneDX 1.4-1.7 SBOM/CBOM JSON file")
	issuesPath := flag.String("issues", "", "Path to generic ReportIssue JSON array file")
	attributionAgent := flag.String("attribution-agent", os.Getenv("UNDIE_SCANNER_AGENT"), "Scanner/Hunter agent name for scan attribution")
	hunterID := flag.String("hunter-id", os.Getenv("UNDIE_HUNTER_ID"), "Hunter scan attribution ID")
	coverProfile := flag.String("coverprofile", "", "Path to Go coverage profile (go test -coverprofile)")
	goModule := flag.String("module", "", "Optional Go module prefix to strip from coverprofile paths")
	lcovPath := flag.String("lcov", "", "Path to LCOV coverage report (lcov.info)")
	coberturaPath := flag.String("cobertura", "", "Path to Cobertura XML coverage report")
	coverage := flag.Float64("coverage", -1, "Optional overall coverage percentage override (0-100)")
	duplication := flag.Float64("duplication", -1, "Optional duplicated lines density percentage override (0-100)")
	blame := flag.Bool("blame", true, "Collect git blame authors for lines when inside a git repo")
	wait := flag.Bool("wait", true, "Wait for Compute Engine task completion and enforce Quality Gate")
	failOnGate := flag.Bool("fail-on-gate", true, "Exit non-zero when Quality Gate returns ERROR (requires -wait)")
	annotations := flag.Bool("annotations", true, "Emit GitHub Actions workflow annotations when running in GitHub Actions")
	configPath := flag.String("config", "", "Path to .undie.yaml config file (auto-detected if present)")
	exclude := flag.String("exclude", "", "Comma-separated path/glob patterns to exclude from scan")
	fullUpload := flag.Bool("full", false, "Upload all source file contents instead of skipping unchanged SHA-256 hashes")
	flag.Parse()

	setFlags := map[string]bool{}
	flag.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	fileCfg, _, cfgErr := loadScannerConfig(*configPath, *srcDir)
	if cfgErr != nil {
		fmt.Fprintf(os.Stderr, "error loading scanner config: %v\n", cfgErr)
		os.Exit(2)
	}
	var cfgExcludes []string
	if fileCfg != nil {
		if !setFlags["server"] && strings.TrimSpace(fileCfg.Server) != "" {
			*serverURL = fileCfg.Server
		}
		if !setFlags["project"] && strings.TrimSpace(fileCfg.Project) != "" {
			*projectKey = fileCfg.Project
			setFlags["project"] = true
		}
		if !setFlags["name"] && strings.TrimSpace(fileCfg.Name) != "" {
			*projectName = fileCfg.Name
			setFlags["name"] = true
		}
		if !setFlags["branch"] && strings.TrimSpace(fileCfg.Branch) != "" {
			*branch = fileCfg.Branch
			setFlags["branch"] = true
		}
		if !setFlags["sources"] && strings.TrimSpace(fileCfg.Sources) != "" {
			*srcDir = fileCfg.Sources
		}
		if !setFlags["sarif"] && len(fileCfg.SARIF) > 0 {
			*sarifPaths = strings.Join(fileCfg.SARIF, ",")
		}
		if !setFlags["bom"] && strings.TrimSpace(fileCfg.BOM) != "" {
			*bomPath = fileCfg.BOM
		}
		if !setFlags["issues"] && strings.TrimSpace(fileCfg.Issues) != "" {
			*issuesPath = fileCfg.Issues
		}
		if !setFlags["coverprofile"] && strings.TrimSpace(fileCfg.CoverProfile) != "" {
			*coverProfile = fileCfg.CoverProfile
		}
		if !setFlags["module"] && strings.TrimSpace(fileCfg.Module) != "" {
			*goModule = fileCfg.Module
		}
		if !setFlags["lcov"] && strings.TrimSpace(fileCfg.LCOV) != "" {
			*lcovPath = fileCfg.LCOV
		}
		if !setFlags["cobertura"] && strings.TrimSpace(fileCfg.Cobertura) != "" {
			*coberturaPath = fileCfg.Cobertura
		}
		if !setFlags["blame"] && fileCfg.Blame != nil {
			*blame = *fileCfg.Blame
		}
		if !setFlags["wait"] && fileCfg.Wait != nil {
			*wait = *fileCfg.Wait
		}
		if !setFlags["fail-on-gate"] && fileCfg.FailOnGate != nil {
			*failOnGate = *fileCfg.FailOnGate
		}
		if !setFlags["annotations"] && fileCfg.Annotations != nil {
			*annotations = *fileCfg.Annotations
		}
		cfgExcludes = fileCfg.Exclude
	}
	excludePatterns := parseExcludePatterns(cfgExcludes, *exclude)

	ci := ciConfig{
		ProjectKey:  *projectKey,
		ProjectName: *projectName,
		Branch:      *branch,
		Revision:    *revision,
		PRNumber:    *prNumber,
		PRTarget:    *prTarget,
	}
	applyCIDefaults(&ci, setFlags, os.Getenv, os.ReadFile)

	if strings.TrimSpace(ci.ProjectKey) == "" {
		fmt.Fprintln(os.Stderr, "error: -project is required (or set GITHUB_REPOSITORY / UNDIE_PROJECT)")
		os.Exit(2)
	}
	if strings.TrimSpace(*token) == "" {
		fmt.Fprintln(os.Stderr, "error: -token or UNDIE_TOKEN is required")
		os.Exit(2)
	}

	files, err := collectSourceFiles(*srcDir, *blame, excludePatterns)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error collecting sources: %v\n", err)
		os.Exit(1)
	}

	// Automatically detect duplicated code windows across source files unless overridden.
	if *duplication < 0 {
		report.ComputeDuplications(files)
	}

	// Merge line-level coverage reports if supplied.
	covMerged := make(map[string]report.FileCoverage)
	if strings.TrimSpace(*coverProfile) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(*coverProfile))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading coverprofile: %v\n", err)
			os.Exit(1)
		}
		mod := strings.TrimSpace(*goModule)
		if mod == "" {
			mod = detectGoModule(*srcDir)
		}
		parsed, err := report.ParseGoCoverProfile(raw, mod)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error parsing coverprofile: %v\n", err)
			os.Exit(1)
		}
		for k, v := range parsed {
			covMerged[k] = v
		}
	}
	if strings.TrimSpace(*lcovPath) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(*lcovPath))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading lcov: %v\n", err)
			os.Exit(1)
		}
		parsed, err := report.ParseLCOV(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error parsing lcov: %v\n", err)
			os.Exit(1)
		}
		for k, v := range parsed {
			covMerged[k] = v
		}
	}
	if strings.TrimSpace(*coberturaPath) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(*coberturaPath))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading cobertura: %v\n", err)
			os.Exit(1)
		}
		parsed, err := report.ParseCobertura(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error parsing cobertura: %v\n", err)
			os.Exit(1)
		}
		for k, v := range parsed {
			covMerged[k] = v
		}
	}

	applyCoverageToFiles(files, covMerged)

	var allIssues []domain.ReportIssue
	if strings.TrimSpace(*sarifPaths) != "" {
		for _, p := range strings.Split(*sarifPaths, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error reading sarif %s: %v\n", p, err)
				os.Exit(1)
			}
			parsed, err := report.ParseSARIF(raw)
			if err != nil {
				fmt.Fprintf(os.Stderr, "error parsing sarif %s: %v\n", p, err)
				os.Exit(1)
			}
			allIssues = append(allIssues, parsed...)
		}
	}

	if strings.TrimSpace(*issuesPath) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(*issuesPath))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading issues file: %v\n", err)
			os.Exit(1)
		}
		var extra []domain.ReportIssue
		if err := json.Unmarshal(raw, &extra); err != nil {
			fmt.Fprintf(os.Stderr, "error parsing issues json: %v\n", err)
			os.Exit(1)
		}
		allIssues = append(allIssues, extra...)
	}

	allIssues = append(allIssues, report.AnalyzeBuiltinRules(files)...)
	allIssues = filterExcludedIssues(allIssues, excludePatterns)

	archModel := report.AnalyzeArchitecture(files)

	var bomRaw json.RawMessage
	if strings.TrimSpace(*bomPath) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(*bomPath))
		if err != nil {
			fmt.Fprintf(os.Stderr, "error reading bom %s: %v\n", *bomPath, err)
			os.Exit(1)
		}
		if _, err := report.ParseCycloneDX(raw); err != nil {
			fmt.Fprintf(os.Stderr, "error parsing bom %s: %v\n", *bomPath, err)
			os.Exit(1)
		}
		bomRaw = raw
	} else {
		bomRaw = report.GenerateCBOM(strings.TrimSpace(ci.ProjectKey), *srcDir, files)
	}

	base := strings.TrimRight(*serverURL, "/")
	client := &http.Client{Timeout: 60 * time.Second}
	skippedBodies := 0
	if !*fullUpload && len(files) > 0 {
		if remoteHashes := fetchRemoteHashes(client, base, strings.TrimSpace(*token), ci.ProjectKey, ci.Branch); len(remoteHashes) > 0 {
			for i := range files {
				if files[i].ContentHash != "" && remoteHashes[files[i].Path] == files[i].ContentHash {
					files[i].Content = ""
					skippedBodies++
				}
			}
		}
	}

	metrics := map[string]float64{}
	if *coverage >= 0 {
		metrics["coverage"] = *coverage
	}
	if *duplication >= 0 {
		metrics["duplicated_lines_density"] = *duplication
	}

	var attribution *domain.ScanAttribution
	agentName := strings.TrimSpace(*attributionAgent)
	if agentName == "" && os.Getenv("GITHUB_ACTIONS") == "true" {
		agentName = "github-actions"
	}
	if agentName != "" || strings.TrimSpace(*hunterID) != "" {
		attribution = &domain.ScanAttribution{
			Agent:      agentName,
			HunterID:   strings.TrimSpace(*hunterID),
			Trigger:    strings.TrimSpace(os.Getenv("GITHUB_EVENT_NAME")),
			Repository: strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY")),
		}
	}

	payload := domain.ReportPayload{
		ProjectKey:     strings.TrimSpace(ci.ProjectKey),
		ProjectName:    strings.TrimSpace(ci.ProjectName),
		Branch:         strings.TrimSpace(ci.Branch),
		Revision:       strings.TrimSpace(ci.Revision),
		PRNumber:       strings.TrimSpace(ci.PRNumber),
		Attribution:    attribution,
		BOM:            bomRaw,
		Architecture:   archModel,
		PRTargetBranch: strings.TrimSpace(ci.PRTarget),
		Files:          files,
		Issues:         allIssues,
		Metrics:        metrics,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error marshaling report: %v\n", err)
		os.Exit(1)
	}

	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	if _, err := gzw.Write(body); err != nil {
		fmt.Fprintf(os.Stderr, "error compressing report: %v\n", err)
		os.Exit(1)
	}
	_ = gzw.Close()

	req, err := http.NewRequest(http.MethodPost, base+"/api/ce/submit", &gzBuf)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error creating request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(*token))

	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error submitting report: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		fmt.Fprintf(os.Stderr, "server rejected report (%d): %s\n", resp.StatusCode, string(respBytes))
		os.Exit(1)
	}

	var submitResp struct {
		Task domain.CETask `json:"task"`
	}
	if err := json.Unmarshal(respBytes, &submitResp); err != nil {
		fmt.Fprintf(os.Stderr, "unexpected server response: %v\n", err)
		os.Exit(1)
	}

	projectURL := fmt.Sprintf("%s/project/%s", base, url.PathEscape(payload.ProjectKey))
	fmt.Printf("Submitted %d files (%d unchanged bodies skipped) and %d issues -> CE Task %s\n", len(files), skippedBodies, len(allIssues), submitResp.Task.ID)
	if !*wait {
		if err := writeGitHubOutputs(os.Getenv("GITHUB_OUTPUT"), "PENDING", submitResp.Task.ID, projectURL); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed writing GITHUB_OUTPUT: %v\n", err)
		}
		return
	}

	opts := waitGateOptions{
		Client:          client,
		BaseURL:         base,
		ProjectURL:      projectURL,
		Token:           strings.TrimSpace(*token),
		TaskID:          submitResp.Task.ID,
		ProjectKey:      payload.ProjectKey,
		Branch:          payload.Branch,
		PRNumber:        payload.PRNumber,
		FileCount:       len(files),
		Issues:          allIssues,
		FailOnGate:      *failOnGate,
		EmitAnnotations: *annotations && strings.EqualFold(os.Getenv("GITHUB_ACTIONS"), "true"),
	}
	if err := waitForTaskAndGate(opts); err != nil {
		fmt.Fprintf(os.Stderr, "FAILED: %v\n", err)
		os.Exit(1)
	}
}

func applyCoverageToFiles(files []domain.ReportFile, cov map[string]report.FileCoverage) {
	if len(cov) == 0 {
		return
	}
	for i := range files {
		p := files[i].Path
		if fc, ok := cov[p]; ok {
			files[i].HasCoverage = true
			files[i].Coverage = fc.Percent
			files[i].CoveredLines = fc.CoveredLines
			files[i].UncoveredLines = fc.UncoveredLines
			continue
		}
		// Suffix match fallback when coverprofile omits a repo subdirectory prefix or vice versa.
		for k, fc := range cov {
			if strings.HasSuffix(p, "/"+k) || strings.HasSuffix(k, "/"+p) {
				files[i].HasCoverage = true
				files[i].Coverage = fc.Percent
				files[i].CoveredLines = fc.CoveredLines
				files[i].UncoveredLines = fc.UncoveredLines
				break
			}
		}
	}
}

func detectGoModule(root string) string {
	for _, candidate := range []string{filepath.Join(root, "go.mod"), filepath.Join(root, "backend", "go.mod")} {
		raw, err := os.ReadFile(candidate)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "module ") {
				return strings.TrimSpace(strings.TrimPrefix(line, "module "))
			}
		}
	}
	return ""
}

func getJSONWithToken(client *http.Client, targetURL, token string, dst any) error {
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

type waitGateOptions struct {
	Client          *http.Client
	BaseURL         string
	ProjectURL      string
	Token           string
	TaskID          string
	ProjectKey      string
	Branch          string
	PRNumber        string
	FileCount       int
	Issues          []domain.ReportIssue
	FailOnGate      bool
	EmitAnnotations bool
}

func waitForTaskAndGate(opts waitGateOptions) error {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		var out struct {
			Task domain.CETask `json:"task"`
		}
		if err := getJSONWithToken(opts.Client, opts.BaseURL+"/api/ce/task?id="+url.QueryEscape(opts.TaskID), opts.Token, &out); err != nil {
			return err
		}

		switch out.Task.Status {
		case domain.TaskStatusSuccess:
			var ov struct {
				Branch struct {
					QualityGateStatus string `json:"qualityGateStatus"`
				} `json:"branch"`
				LatestAnalysis *struct {
					QualityGateDetails []domain.QualityGateConditionResult `json:"qualityGateDetails"`
				} `json:"latestAnalysis"`
			}
			ovURL := fmt.Sprintf("%s/api/projects/overview?project=%s&branch=%s", opts.BaseURL, url.QueryEscape(opts.ProjectKey), url.QueryEscape(opts.Branch))
			if err := getJSONWithToken(opts.Client, ovURL, opts.Token, &ov); err != nil {
				return err
			}
			var details []domain.QualityGateConditionResult
			if ov.LatestAnalysis != nil {
				details = ov.LatestAnalysis.QualityGateDetails
			}
			fmt.Printf("Analysis complete. Quality Gate: %s (%s)\n", ov.Branch.QualityGateStatus, opts.ProjectURL)
			for _, cond := range details {
				if cond.Status == domain.QGStatusError {
					op := ">"
					if cond.Operator == "LT" {
						op = "<"
					}
					fmt.Printf("  - %s: %.2f (fails when %s %.2f)\n", cond.MetricKey, cond.ActualValue, op, cond.ErrorThreshold)
				}
			}
			if opts.EmitAnnotations {
				emitGitHubAnnotations(opts.Issues, ov.Branch.QualityGateStatus, details, os.Stdout)
			}
			if err := writeGitHubOutputs(os.Getenv("GITHUB_OUTPUT"), ov.Branch.QualityGateStatus, opts.TaskID, opts.ProjectURL); err != nil {
				fmt.Fprintf(os.Stderr, "warning: failed writing GITHUB_OUTPUT: %v\n", err)
			}
			if err := writeGitHubStepSummary(os.Getenv("GITHUB_STEP_SUMMARY"), stepSummaryData{
				ProjectKey:  opts.ProjectKey,
				ProjectURL:  opts.ProjectURL,
				Branch:      opts.Branch,
				PRNumber:    opts.PRNumber,
				TaskID:      opts.TaskID,
				FileCount:   opts.FileCount,
				IssueCount:  len(opts.Issues),
				GateStatus:  ov.Branch.QualityGateStatus,
				GateDetails: details,
			}); err != nil {
				fmt.Fprintf(os.Stderr, "warning: failed writing GITHUB_STEP_SUMMARY: %v\n", err)
			}
			if ov.Branch.QualityGateStatus == domain.QGStatusError && opts.FailOnGate {
				return fmt.Errorf("quality gate failed")
			}
			return nil
		case domain.TaskStatusFailed, domain.TaskStatusCanceled:
			return fmt.Errorf("ce task %s: %s", out.Task.Status, out.Task.ErrorMessage)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for ce task %s", opts.TaskID)
}

func filterExcludedIssues(issues []domain.ReportIssue, excludePatterns []string) []domain.ReportIssue {
	if len(excludePatterns) == 0 || len(issues) == 0 {
		return issues
	}
	filtered := make([]domain.ReportIssue, 0, len(issues))
	for _, iss := range issues {
		if iss.FilePath != "" && isPathExcluded(iss.FilePath, excludePatterns) {
			continue
		}
		filtered = append(filtered, iss)
	}
	return filtered
}

func collectSourceFiles(root string, collectBlame bool, excludePatterns []string) ([]domain.ReportFile, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	hasGit := false
	if collectBlame {
		if _, statErr := os.Stat(filepath.Join(absRoot, ".git")); statErr == nil {
			hasGit = true
		}
	}

	var files []domain.ReportFile
	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if ignoredDirs[d.Name()] || (strings.HasPrefix(d.Name(), ".") && path != absRoot) {
				return filepath.SkipDir
			}
			if rel != "." && isPathExcluded(rel+"/", excludePatterns) {
				return filepath.SkipDir
			}
			return nil
		}

		if isPathExcluded(rel, excludePatterns) {
			return nil
		}

		info, err := d.Info()
		if err != nil || info.Size() > 512*1024 {
			return nil
		}

		lang := report.DetectLanguage(rel)
		if lang == "generic" && filepath.Ext(rel) == "" {
			return nil
		}

		raw, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(raw) {
			return nil
		}

		content := string(raw)
		sum := sha256.Sum256(raw)
		var lineAuthors map[int]string
		if hasGit {
			lineAuthors = report.CollectGitBlame(absRoot, rel)
		}
		files = append(files, domain.ReportFile{
			Path:        rel,
			Language:    lang,
			Content:     content,
			ContentHash: hex.EncodeToString(sum[:]),
			Lines:       strings.Count(content, "\n") + 1,
			Complexity:  report.ComputeComplexity(content, lang),
			LineAuthors: lineAuthors,
		})
		return nil
	})
	return files, err
}

func envOr(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func fetchRemoteHashes(client *http.Client, base, token, projectKey, branch string) map[string]string {
	var out struct {
		Hashes map[string]string `json:"hashes"`
	}
	u := fmt.Sprintf("%s/api/components/hashes?project=%s&branch=%s", base, url.QueryEscape(strings.TrimSpace(projectKey)), url.QueryEscape(strings.TrimSpace(branch)))
	if err := getJSONWithToken(client, u, token, &out); err != nil {
		return nil
	}
	return out.Hashes
}
