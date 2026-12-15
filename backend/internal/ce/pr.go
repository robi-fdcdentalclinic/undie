package ce

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/undie/undie/internal/domain"
)

// FormatPRComment builds a Markdown summary for GitHub/GitLab PR comments.
func FormatPRComment(project *domain.Project, branchName, qgStatus string, details []domain.QualityGateConditionResult, metrics map[string]float64) string {
	badge := "PASSED"
	if qgStatus == domain.QGStatusError {
		badge = "FAILED"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "### Undie Code Quality Gate: **%s**\n\n", badge)
	fmt.Fprintf(&b, "**Project:** `%s` | **Branch:** `%s`\n\n", project.Key, branchName)
	fmt.Fprintf(&b, "| Metric | Value | New Code |\n|---|---|---|\n")
	fmt.Fprintf(&b, "| Bugs | %.0f | %.0f |\n", metrics["bugs"], metrics["new_bugs"])
	fmt.Fprintf(&b, "| Vulnerabilities | %.0f | %.0f |\n", metrics["vulnerabilities"], metrics["new_vulnerabilities"])
	fmt.Fprintf(&b, "| Code Smells | %.0f | %.0f |\n", metrics["code_smells"], metrics["new_code_smells"])
	fmt.Fprintf(&b, "| Security Hotspots (To Review) | %.0f | %.0f |\n", metrics["security_hotspots_to_review"], metrics["new_security_hotspots_to_review"])
	fmt.Fprintf(&b, "| Coverage | %.1f%% | %.1f%% |\n", metrics["coverage"], metrics["new_coverage"])
	fmt.Fprintf(&b, "| Duplicated Lines | %.1f%% | %.1f%% |\n", metrics["duplicated_lines_density"], metrics["new_duplicated_lines_density"])

	if len(details) > 0 {
		b.WriteString("\n**Quality Gate Conditions:**\n")
		for _, c := range details {
			op := ">"
			if c.Operator == "LT" {
				op = "<"
			}
			fmt.Fprintf(&b, "- `%s`: **%s** (actual `%.2f`, fails when `%s %.2f`)\n", c.MetricKey, c.Status, c.ActualValue, op, c.ErrorThreshold)
		}
	}
	return b.String()
}

// PostPRDecoration sends the Quality Gate Markdown summary to GitHub, GitLab, Bitbucket, or Azure DevOps.
func PostPRDecoration(ctx context.Context, client *http.Client, scm domain.SCMIntegration, prNumber, markdown string) error {
	if strings.TrimSpace(prNumber) == "" || strings.TrimSpace(scm.RepoSlug) == "" {
		return nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var endpoint string
	var body any
	switch scm.Provider {
	case "github":
		base := strings.TrimRight(scm.APIURL, "/")
		if base == "" {
			base = "https://api.github.com"
		}
		endpoint = fmt.Sprintf("%s/repos/%s/issues/%s/comments", base, strings.Trim(scm.RepoSlug, "/"), url.PathEscape(prNumber))
		body = map[string]string{"body": markdown}
	case "gitlab":
		base := strings.TrimRight(scm.APIURL, "/")
		if base == "" {
			base = "https://gitlab.com/api/v4"
		}
		endpoint = fmt.Sprintf("%s/projects/%s/merge_requests/%s/notes", base, url.PathEscape(strings.Trim(scm.RepoSlug, "/")), url.PathEscape(prNumber))
		body = map[string]string{"body": markdown}
	case "bitbucket":
		base := strings.TrimRight(scm.APIURL, "/")
		if base == "" {
			base = "https://api.bitbucket.org/2.0"
		}
		endpoint = fmt.Sprintf("%s/repositories/%s/pullrequests/%s/comments", base, strings.Trim(scm.RepoSlug, "/"), url.PathEscape(prNumber))
		body = map[string]any{"content": map[string]string{"raw": markdown}}
	case "azure_devops":
		base := strings.TrimRight(scm.APIURL, "/")
		if base == "" {
			base = "https://dev.azure.com"
		}
		endpoint = fmt.Sprintf("%s/%s/pullRequests/%s/threads?api-version=7.0", base, strings.Trim(scm.RepoSlug, "/"), url.PathEscape(prNumber))
		body = map[string]any{
			"comments": []map[string]any{{"parentCommentId": 0, "content": markdown, "commentType": 1}},
			"status":   1,
		}
	default:
		return fmt.Errorf("unsupported scm provider %q", scm.Provider)
	}

	return postJSONWithAuth(reqCtx, client, scm, endpoint, body)
}

// PostGitHubCheckRun creates a GitHub Check Run with up to 50 inline file/line annotations.
func PostGitHubCheckRun(ctx context.Context, client *http.Client, scm domain.SCMIntegration, revision, qgStatus, summary string, issues []domain.ReportIssue) error {
	if scm.Provider != "github" || strings.TrimSpace(revision) == "" || strings.TrimSpace(scm.RepoSlug) == "" {
		return nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	base := strings.TrimRight(scm.APIURL, "/")
	if base == "" {
		base = "https://api.github.com"
	}
	endpoint := fmt.Sprintf("%s/repos/%s/check-runs", base, strings.Trim(scm.RepoSlug, "/"))

	conclusion := "success"
	title := "Quality Gate Passed"
	if qgStatus == domain.QGStatusError {
		conclusion = "failure"
		title = "Quality Gate Failed"
	}

	annotations := make([]map[string]any, 0, min(len(issues), 50))
	for _, iss := range issues {
		if iss.FilePath == "" {
			continue
		}
		line := iss.Line
		if line <= 0 {
			line = 1
		}
		level := "warning"
		switch iss.Severity {
		case domain.SeverityBlocker, domain.SeverityCritical:
			level = "failure"
		case domain.SeverityInfo:
			level = "notice"
		}
		annotations = append(annotations, map[string]any{
			"path":             iss.FilePath,
			"start_line":       line,
			"end_line":         line,
			"annotation_level": level,
			"title":            iss.RuleKey,
			"message":          iss.Message,
		})
		if len(annotations) >= 50 {
			break
		}
	}

	payload := map[string]any{
		"name":        "Undie Code Quality",
		"head_sha":    revision,
		"status":      "completed",
		"conclusion":  conclusion,
		"output": map[string]any{
			"title":       title,
			"summary":     summary,
			"annotations": annotations,
		},
	}

	return postJSONWithAuth(reqCtx, client, scm, endpoint, payload)
}

func postJSONWithAuth(ctx context.Context, client *http.Client, scm domain.SCMIntegration, endpoint string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if scm.Provider == "github" {
		req.Header.Set("Accept", "application/vnd.github+json")
		if scm.Token != "" {
			req.Header.Set("Authorization", "Bearer "+scm.Token)
		}
	} else if scm.Provider == "gitlab" && scm.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", scm.Token)
	} else if scm.Token != "" {
		req.Header.Set("Authorization", "Bearer "+scm.Token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		if scm.Provider == "gitlab" && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound) {
			return fmt.Errorf("gitlab token cannot read or comment on project %q (HTTP %d): verify the token has 'api' scope and access to the repository: %s", scm.RepoSlug, resp.StatusCode, strings.TrimSpace(string(msg)))
		}
		return fmt.Errorf("%s pr decoration HTTP %d: %s", scm.Provider, resp.StatusCode, string(msg))
	}
	return nil
}
