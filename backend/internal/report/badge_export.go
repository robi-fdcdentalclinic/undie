package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"strconv"

	"github.com/undie/undie/internal/domain"
)

// RenderMeasureBadgeSVG renders a compact shields.io-style SVG badge for README embedding.
func RenderMeasureBadgeSVG(label, value, colorHex string) string {
	lw := len(label)*7 + 16
	vw := len(value)*7 + 16
	tw := lw + vw
	lx := lw / 2
	vx := lw + vw/2
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s: %s">
  <linearGradient id="s" x2="0" y2="100%%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>
  <clipPath id="r"><rect width="%d" height="20" rx="3" fill="#fff"/></clipPath>
  <g clip-path="url(#r)">
    <rect width="%d" height="20" fill="#555"/>
    <rect x="%d" width="%d" height="20" fill="%s"/>
    <rect width="%d" height="20" fill="url(#s)"/>
  </g>
  <g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" text-rendering="geometricPrecision" font-size="11">
    <text x="%d" y="14">%s</text>
    <text x="%d" y="14" font-weight="bold">%s</text>
  </g>
</svg>`,
		tw, html.EscapeString(label), html.EscapeString(value),
		tw, lw, lw, vw, html.EscapeString(colorHex), tw,
		lx, html.EscapeString(label), vx, html.EscapeString(value))
}

// ExportIssuesCSV formats issues into RFC 4180 CSV.
func ExportIssuesCSV(issues []domain.Issue) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"id", "project", "type", "severity", "status", "resolution", "rule", "file", "line", "author", "assignee", "message"}); err != nil {
		return nil, err
	}
	for _, iss := range issues {
		if err := w.Write([]string{
			iss.ID,
			iss.ProjectKey,
			iss.IssueType,
			iss.Severity,
			iss.Status,
			iss.Resolution,
			iss.RuleKey,
			iss.FilePath,
			strconv.Itoa(iss.Line),
			iss.Author,
			iss.AssigneeLogin,
			iss.Message,
		}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// ExportIssuesSARIF serializes filtered issues back into a valid SARIF 2.1.0 document.
func ExportIssuesSARIF(issues []domain.Issue) ([]byte, error) {
	seenRules := make(map[string]bool)
	var rules []SARIFRule
	results := make([]SARIFResult, 0, len(issues))

	for _, iss := range issues {
		if !seenRules[iss.RuleKey] {
			seenRules[iss.RuleKey] = true
			name := iss.RuleName
			if name == "" {
				name = iss.RuleKey
			}
			rules = append(rules, SARIFRule{
				ID:               iss.RuleKey,
				Name:             name,
				ShortDescription: &SARIFMessage{Text: name},
			})
		}
		level := "warning"
		switch iss.Severity {
		case domain.SeverityBlocker, domain.SeverityCritical:
			level = "error"
		case domain.SeverityMinor, domain.SeverityInfo:
			level = "note"
		}
		line := iss.Line
		if line <= 0 {
			line = 1
		}
		results = append(results, SARIFResult{
			RuleID:  iss.RuleKey,
			Level:   level,
			Message: SARIFMessage{Text: iss.Message},
			Locations: []SARIFLocation{{
				PhysicalLocation: &SARIFPhysicalLocation{
					ArtifactLocation: &SARIFArtifactLocation{URI: iss.FilePath},
					Region: &SARIFRegion{
						StartLine:   line,
						StartColumn: iss.StartCol,
						EndColumn:   iss.EndCol,
					},
				},
			}},
			PartialFingerprints: map[string]string{"primaryLocationLineHash": iss.Fingerprint},
		})
	}

	doc := SARIFDocument{
		Version: "2.1.0",
		Runs: []SARIFRun{{
			Tool:    SARIFTool{Driver: SARIFDriver{Name: "undie", Rules: rules}},
			Results: results,
		}},
	}
	return json.MarshalIndent(doc, "", "  ")
}
