package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/undie/undie/internal/domain"
)

type ciConfig struct {
	ProjectKey  string
	ProjectName string
	Branch      string
	Revision    string
	PRNumber    string
	PRTarget    string
}

type githubEventPayload struct {
	Number      int `json:"number"`
	PullRequest *struct {
		Number int `json:"number"`
		Head   struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"`
}

type stepSummaryData struct {
	ProjectKey  string
	ProjectURL  string
	Branch      string
	PRNumber    string
	TaskID      string
	FileCount   int
	IssueCount  int
	GateStatus  string
	GateDetails []domain.QualityGateConditionResult
}

// applyCIDefaults fills unset scanner flags from Undie CI and GitHub Actions env vars.
func applyCIDefaults(cfg *ciConfig, setFlags map[string]bool, getenv func(string) string, readFile func(string) ([]byte, error)) {
	repo := strings.TrimSpace(getenv("GITHUB_REPOSITORY"))
	gha := strings.EqualFold(strings.TrimSpace(getenv("GITHUB_ACTIONS")), "true") ||
		repo != "" ||
		strings.TrimSpace(getenv("GITHUB_SHA")) != ""

	var ev githubEventPayload
	if eventPath := strings.TrimSpace(getenv("GITHUB_EVENT_PATH")); gha && eventPath != "" {
		if raw, err := readFile(eventPath); err == nil {
			_ = json.Unmarshal(raw, &ev)
		}
	}

	if !setFlags["project"] && strings.TrimSpace(cfg.ProjectKey) == "" {
		if v := strings.TrimSpace(getenv("UNDIE_PROJECT")); v != "" {
			cfg.ProjectKey = v
		} else if repo != "" {
			cfg.ProjectKey = sanitizeProjectKey(repo)
		}
	}

	if !setFlags["name"] && strings.TrimSpace(cfg.ProjectName) == "" && !setFlags["project"] && repo != "" {
		cfg.ProjectName = repo
	}

	if !setFlags["branch"] {
		if v := strings.TrimSpace(getenv("UNDIE_BRANCH")); v != "" {
			cfg.Branch = v
		} else if gha {
			cfg.Branch = detectGitHubBranch(getenv, ev)
		}
	}

	if !setFlags["revision"] && strings.TrimSpace(cfg.Revision) == "" {
		cfg.Revision = strings.TrimSpace(getenv("GITHUB_SHA"))
	}

	if !setFlags["pr"] && strings.TrimSpace(cfg.PRNumber) == "" && gha {
		cfg.PRNumber = detectGitHubPRNumber(getenv, ev)
	}

	if !setFlags["pr-target"] && gha {
		if base := strings.TrimSpace(getenv("GITHUB_BASE_REF")); base != "" {
			cfg.PRTarget = base
		} else if ev.PullRequest != nil && strings.TrimSpace(ev.PullRequest.Base.Ref) != "" {
			cfg.PRTarget = strings.TrimSpace(ev.PullRequest.Base.Ref)
		}
	}
}

func sanitizeProjectKey(repo string) string {
	r := strings.NewReplacer("/", "-", " ", "-", ":", "-")
	return strings.Trim(r.Replace(strings.TrimSpace(repo)), "-")
}

func detectGitHubBranch(getenv func(string) string, ev githubEventPayload) string {
	if head := strings.TrimSpace(getenv("GITHUB_HEAD_REF")); head != "" {
		return head
	}
	if ev.PullRequest != nil && strings.TrimSpace(ev.PullRequest.Head.Ref) != "" {
		return strings.TrimSpace(ev.PullRequest.Head.Ref)
	}
	ref := strings.TrimSpace(getenv("GITHUB_REF"))
	if strings.HasPrefix(ref, "refs/heads/") {
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	if refName := strings.TrimSpace(getenv("GITHUB_REF_NAME")); refName != "" && !strings.HasPrefix(ref, "refs/pull/") {
		return refName
	}
	return "main"
}

func detectGitHubPRNumber(getenv func(string) string, ev githubEventPayload) string {
	ref := strings.TrimSpace(getenv("GITHUB_REF"))
	if strings.HasPrefix(ref, "refs/pull/") {
		rest := strings.TrimPrefix(ref, "refs/pull/")
		if idx := strings.Index(rest, "/"); idx > 0 {
			num := rest[:idx]
			if _, err := strconv.Atoi(num); err == nil {
				return num
			}
		}
	}
	if ev.PullRequest != nil && ev.PullRequest.Number > 0 {
		return strconv.Itoa(ev.PullRequest.Number)
	}
	if ev.Number > 0 && strings.HasPrefix(strings.TrimSpace(getenv("GITHUB_EVENT_NAME")), "pull_request") {
		return strconv.Itoa(ev.Number)
	}
	return ""
}

func writeGitHubOutputs(outputPath, gateStatus, taskID, projectURL string) error {
	if strings.TrimSpace(outputPath) == "" {
		return nil
	}
	f, err := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "quality_gate_status=%s\ntask_id=%s\nproject_url=%s\n",
		sanitizeSingleLine(gateStatus),
		sanitizeSingleLine(taskID),
		sanitizeSingleLine(projectURL),
	)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func writeGitHubStepSummary(summaryPath string, data stepSummaryData) error {
	if strings.TrimSpace(summaryPath) == "" {
		return nil
	}
	f, err := os.OpenFile(summaryPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}

	_, err = io.WriteString(f, formatGitHubStepSummary(data))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func formatGitHubStepSummary(data stepSummaryData) string {
	badge := "PASSED"
	switch data.GateStatus {
	case domain.QGStatusError:
		badge = "FAILED"
	case domain.QGStatusNone, "":
		badge = "NONE"
	}

	var b strings.Builder
	b.WriteString("## Undie Analysis Summary\n\n")
	if data.ProjectURL != "" {
		fmt.Fprintf(&b, "**Quality Gate:** `%s` · **Project:** [%s](%s) · **Branch:** `%s`", badge, data.ProjectKey, data.ProjectURL, data.Branch)
	} else {
		fmt.Fprintf(&b, "**Quality Gate:** `%s` · **Project:** `%s` · **Branch:** `%s`", badge, data.ProjectKey, data.Branch)
	}
	if data.PRNumber != "" {
		fmt.Fprintf(&b, " · **PR:** `#%s`", data.PRNumber)
	}
	fmt.Fprintf(&b, "\n\nSubmitted **%d** files and **%d** issues (CE Task `%s`).\n", data.FileCount, data.IssueCount, data.TaskID)

	if len(data.GateDetails) > 0 {
		b.WriteString("\n| Metric | Actual | Rule | Status |\n|---|---:|---|---|\n")
		for _, cond := range data.GateDetails {
			op := ">"
			if cond.Operator == "LT" {
				op = "<"
			}
			st := "OK"
			if cond.Status == domain.QGStatusError {
				st = "FAILED"
			}
			fmt.Fprintf(&b, "| `%s` | %.2f | fails when %s %.2f | %s |\n", cond.MetricKey, cond.ActualValue, op, cond.ErrorThreshold, st)
		}
	}
	b.WriteByte('\n')
	return b.String()
}

func emitGitHubAnnotations(issues []domain.ReportIssue, gateStatus string, details []domain.QualityGateConditionResult, w io.Writer) {
	const maxIssueAnnotations = 10
	emitted := 0
	for _, iss := range issues {
		if emitted >= maxIssueAnnotations {
			break
		}
		if strings.TrimSpace(iss.FilePath) == "" || iss.Line <= 0 {
			continue
		}
		level := "warning"
		if iss.Severity == domain.SeverityBlocker || iss.Severity == domain.SeverityCritical ||
			iss.Type == domain.IssueTypeVulnerability || iss.Type == domain.IssueTypeBug {
			level = "error"
		}
		title := iss.RuleKey
		if title == "" {
			title = "Undie Finding"
		}
		_, _ = fmt.Fprintf(w, "::%s file=%s,line=%d,title=%s::%s\n",
			level,
			escapeAnnotationProperty(iss.FilePath),
			iss.Line,
			escapeAnnotationProperty(title),
			escapeAnnotationData(iss.Message),
		)
		emitted++
	}

	if gateStatus == domain.QGStatusError {
		for _, cond := range details {
			if cond.Status != domain.QGStatusError {
				continue
			}
			op := ">"
			if cond.Operator == "LT" {
				op = "<"
			}
			msg := fmt.Sprintf("%s is %.2f (fails when %s %.2f)", cond.MetricKey, cond.ActualValue, op, cond.ErrorThreshold)
			_, _ = fmt.Fprintf(w, "::error title=Undie Quality Gate Failed::%s\n", escapeAnnotationData(msg))
		}
	}
}

func sanitizeSingleLine(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(s))
}

func escapeAnnotationData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escapeAnnotationProperty(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
