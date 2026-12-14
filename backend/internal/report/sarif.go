package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/undie/undie/internal/domain"
)

// SARIFDocument models the subset of SARIF 2.1.0 needed for static analysis ingestion.
type SARIFDocument struct {
	Version string     `json:"version"`
	Runs    []SARIFRun `json:"runs"`
}

type SARIFRun struct {
	Tool    SARIFTool     `json:"tool"`
	Results []SARIFResult `json:"results"`
}

type SARIFTool struct {
	Driver SARIFDriver `json:"driver"`
}

type SARIFDriver struct {
	Name  string      `json:"name"`
	Rules []SARIFRule `json:"rules"`
}

type SARIFRule struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	ShortDescription     *SARIFMessage     `json:"shortDescription"`
	FullDescription      *SARIFMessage     `json:"fullDescription"`
	Help                 *SARIFMessage     `json:"help"`
	DefaultConfiguration *SARIFRuleConfig  `json:"defaultConfiguration"`
	Properties           map[string]any    `json:"properties"`
}

type SARIFRuleConfig struct {
	Level string `json:"level"`
}

type SARIFResult struct {
	RuleID              string            `json:"ruleId"`
	Level               string            `json:"level"`
	Kind                string            `json:"kind"`
	Message             SARIFMessage      `json:"message"`
	Locations           []SARIFLocation   `json:"locations"`
	PartialFingerprints map[string]string `json:"partialFingerprints"`
}

type SARIFMessage struct {
	Text string `json:"text"`
}

type SARIFLocation struct {
	PhysicalLocation *SARIFPhysicalLocation `json:"physicalLocation"`
}

type SARIFPhysicalLocation struct {
	ArtifactLocation *SARIFArtifactLocation `json:"artifactLocation"`
	Region           *SARIFRegion           `json:"region"`
}

type SARIFArtifactLocation struct {
	URI string `json:"uri"`
}

type SARIFRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndColumn   int `json:"endColumn"`
}

// ParseSARIF converts a SARIF 2.1.0 JSON document into canonical ReportIssues.
func ParseSARIF(raw []byte) ([]domain.ReportIssue, error) {
	var doc SARIFDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decoding sarif json: %w", err)
	}
	if len(doc.Runs) == 0 {
		return nil, fmt.Errorf("%w: sarif document contains no runs", domain.ErrInvalidInput)
	}

	var issues []domain.ReportIssue
	for _, run := range doc.Runs {
		toolName := strings.TrimSpace(run.Tool.Driver.Name)
		if toolName == "" {
			toolName = "external"
		}
		ruleMap := make(map[string]SARIFRule, len(run.Tool.Driver.Rules))
		for _, r := range run.Tool.Driver.Rules {
			ruleMap[r.ID] = r
		}

		for _, res := range run.Results {
			ruleMeta := ruleMap[res.RuleID]
			ruleKey := res.RuleID
			if ruleKey == "" {
				ruleKey = toolName + ":unknown"
			} else if !strings.Contains(ruleKey, ":") {
				ruleKey = strings.ToLower(strings.ReplaceAll(toolName, " ", "-")) + ":" + ruleKey
			}

			filePath := ""
			line := 0
			startCol := 0
			endCol := 0
			if len(res.Locations) > 0 && res.Locations[0].PhysicalLocation != nil {
				phys := res.Locations[0].PhysicalLocation
				if phys.ArtifactLocation != nil {
					filePath = cleanURI(phys.ArtifactLocation.URI)
				}
				if phys.Region != nil {
					line = phys.Region.StartLine
					startCol = phys.Region.StartColumn
					endCol = phys.Region.EndColumn
				}
			}

			level := res.Level
			if level == "" && ruleMeta.DefaultConfiguration != nil {
				level = ruleMeta.DefaultConfiguration.Level
			}

			ruleName := ruleMeta.Name
			if ruleName == "" && ruleMeta.ShortDescription != nil {
				ruleName = ruleMeta.ShortDescription.Text
			}
			if ruleName == "" {
				ruleName = ruleKey
			}

			ruleDesc := ""
			if ruleMeta.FullDescription != nil && ruleMeta.FullDescription.Text != "" {
				ruleDesc = ruleMeta.FullDescription.Text
			} else if ruleMeta.Help != nil {
				ruleDesc = ruleMeta.Help.Text
			}

			severity, issueType := classifySARIF(level, res.Kind, ruleMeta.Properties)
			fp := firstFingerprint(res.PartialFingerprints)
			if fp == "" {
				fp = ComputeFingerprint(ruleKey, filePath, line, res.Message.Text)
			}

			var tags []string
			if ruleMeta.Properties != nil {
				if rawTags, ok := ruleMeta.Properties["tags"].([]any); ok {
					for _, t := range rawTags {
						if s := strings.TrimSpace(fmt.Sprint(t)); s != "" {
							tags = append(tags, s)
						}
					}
				}
			}

			issues = append(issues, domain.ReportIssue{
				RuleKey:     ruleKey,
				RuleName:    ruleName,
				RuleDesc:    ruleDesc,
				Severity:    severity,
				Type:        issueType,
				Language:    DetectLanguage(filePath),
				FilePath:    filePath,
				Line:        line,
				StartCol:    startCol,
				EndCol:      endCol,
				Message:     strings.TrimSpace(res.Message.Text),
				Fingerprint: fp,
				Tags:        tags,
			})
		}
	}

	return issues, nil
}

// ComputeFingerprint produces a stable issue identity hash across repeated scans.
func ComputeFingerprint(ruleKey, filePath string, line int, message string) string {
	h := sha256.New()
	h.Write([]byte(ruleKey))
	h.Write([]byte("|"))
	h.Write([]byte(filePath))
	h.Write([]byte("|"))
	h.Write([]byte(strconv.Itoa(line)))
	h.Write([]byte("|"))
	h.Write([]byte(strings.TrimSpace(message)))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// DetectLanguage infers a language key from a file path extension.
func DetectLanguage(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx", ".mts", ".cts":
		return "ts"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "js"
	case ".vue":
		return "vue"
	case ".py":
		return "py"
	case ".java":
		return "java"
	case ".rs":
		return "rust"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".cs":
		return "cs"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".hpp":
		return "cpp"
	case ".sql":
		return "sql"
	case ".yaml", ".yml":
		return "yaml"
	case ".json":
		return "json"
	case ".sh", ".bash":
		return "shell"
	default:
		return "generic"
	}
}

func cleanURI(raw string) string {
	if strings.HasPrefix(raw, "file://") {
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			raw = u.Path
		}
	}
	raw = strings.TrimPrefix(raw, "./")
	return filepath.ToSlash(filepath.Clean(raw))
}

func firstFingerprint(m map[string]string) string {
	for _, k := range []string{"primaryLocationLineHash", "lineHash", "id"} {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	for _, v := range m {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func classifySARIF(level, kind string, props map[string]any) (severity string, issueType string) {
	switch strings.ToLower(level) {
	case "error":
		severity = domain.SeverityCritical
	case "warning":
		severity = domain.SeverityMajor
	case "note":
		severity = domain.SeverityMinor
	case "none":
		severity = domain.SeverityInfo
	default:
		severity = domain.SeverityMajor
	}

	issueType = domain.IssueTypeCodeSmell
	if strings.EqualFold(kind, "review") {
		issueType = domain.IssueTypeSecurityHotspot
	}

	if props == nil {
		return severity, issueType
	}

	if rawScore, ok := props["security-severity"]; ok {
		score := toFloat(rawScore)
		if score >= 9.0 {
			severity = domain.SeverityBlocker
			issueType = domain.IssueTypeVulnerability
		} else if score >= 7.0 {
			severity = domain.SeverityCritical
			issueType = domain.IssueTypeVulnerability
		} else if score >= 4.0 {
			severity = domain.SeverityMajor
			issueType = domain.IssueTypeSecurityHotspot
		} else if score > 0 {
			severity = domain.SeverityMinor
			issueType = domain.IssueTypeSecurityHotspot
		}
	}

	if tagsRaw, ok := props["tags"].([]any); ok {
		for _, t := range tagsRaw {
			tag := strings.ToLower(fmt.Sprint(t))
			switch {
			case strings.Contains(tag, "hotspot"):
				issueType = domain.IssueTypeSecurityHotspot
			case strings.Contains(tag, "security") || strings.Contains(tag, "cwe") || strings.Contains(tag, "vulnerability"):
				if issueType == domain.IssueTypeCodeSmell {
					issueType = domain.IssueTypeVulnerability
				}
			case strings.Contains(tag, "bug") || strings.Contains(tag, "correctness"):
				if issueType == domain.IssueTypeCodeSmell {
					issueType = domain.IssueTypeBug
				}
			}
		}
	}

	return severity, issueType
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f
	default:
		return 0
	}
}
