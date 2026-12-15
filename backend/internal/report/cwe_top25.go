package report

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/undie/undie/internal/domain"
)

type cweTop25Def struct {
	Rank int
	ID   string
	Name string
}

// CWETop25List2025 lists the 2025 MITRE CWE Top 25 Most Dangerous Software Weaknesses.
var CWETop25List2025 = []cweTop25Def{
	{1, "CWE-79", "Improper Neutralization of Input During Web Page Generation (XSS)"},
	{2, "CWE-787", "Out-of-bounds Write"},
	{3, "CWE-89", "Improper Neutralization of Special Elements used in an SQL Command"},
	{4, "CWE-352", "Cross-Site Request Forgery (CSRF)"},
	{5, "CWE-22", "Improper Limitation of a Pathname to a Restricted Directory (Path Traversal)"},
	{6, "CWE-125", "Out-of-bounds Read"},
	{7, "CWE-78", "Improper Neutralization of Special Elements used in an OS Command"},
	{8, "CWE-416", "Use After Free"},
	{9, "CWE-862", "Missing Authorization"},
	{10, "CWE-434", "Unrestricted Upload of File with Dangerous Type"},
	{11, "CWE-94", "Improper Control of Generation of Code (Code Injection)"},
	{12, "CWE-20", "Improper Input Validation"},
	{13, "CWE-77", "Improper Neutralization of Special Elements used in a Command"},
	{14, "CWE-287", "Improper Authentication"},
	{15, "CWE-269", "Improper Privilege Management"},
	{16, "CWE-502", "Deserialization of Untrusted Data"},
	{17, "CWE-200", "Exposure of Sensitive Information to an Unauthorized Actor"},
	{18, "CWE-863", "Incorrect Authorization"},
	{19, "CWE-918", "Server-Side Request Forgery (SSRF)"},
	{20, "CWE-119", "Improper Restriction of Operations within Memory Buffer Bounds"},
	{21, "CWE-476", "NULL Pointer Dereference"},
	{22, "CWE-798", "Use of Hard-coded Credentials"},
	{23, "CWE-190", "Integer Overflow or Wraparound"},
	{24, "CWE-400", "Uncontrolled Resource Consumption"},
	{25, "CWE-306", "Missing Authentication for Critical Function"},
}

// BuildCWETop25Report aggregates issue and SCA CWE counts against the 2025 CWE Top 25 list.
func BuildCWETop25Report(projectKey, branch string, issueCounts, scaCounts map[string]int) domain.CWETop25Report {
	entries := make([]domain.CWETop25Entry, 0, len(CWETop25List2025))
	total := 0
	for _, def := range CWETop25List2025 {
		ic := issueCounts[def.ID]
		sc := scaCounts[def.ID]
		sum := ic + sc
		total += sum
		entries = append(entries, domain.CWETop25Entry{
			Rank:       def.Rank,
			CWEID:      def.ID,
			Name:       def.Name,
			IssueCount: ic,
			SCACount:   sc,
			TotalCount: sum,
		})
	}
	return domain.CWETop25Report{
		ProjectKey:   projectKey,
		Branch:       branch,
		Year:         2025,
		GeneratedAt:  time.Now().UTC(),
		TotalMatched: total,
		Entries:      entries,
	}
}

// RenderCWETop25PDF renders a CWE Top 25 2025 report as a single-page PDF 1.4 document.
func RenderCWETop25PDF(rep domain.CWETop25Report) []byte {
	var stream strings.Builder
	stream.WriteString("BT\n/F1 14 Tf\n40 760 Td\n")
	stream.WriteString(fmt.Sprintf("(%s) Tj\n", pdfEscape(fmt.Sprintf("Undie - CWE Top 25 (%d) Security Report", rep.Year))))
	stream.WriteString("/F1 10 Tf\n0 -18 Td\n")
	stream.WriteString(fmt.Sprintf("(%s) Tj\n", pdfEscape(fmt.Sprintf("Project: %s | Branch: %s | Total Matched Findings: %d", rep.ProjectKey, rep.Branch, rep.TotalMatched))))
	stream.WriteString("0 -14 Td\n")
	stream.WriteString(fmt.Sprintf("(%s) Tj\n", pdfEscape(fmt.Sprintf("Generated: %s", rep.GeneratedAt.Format(time.RFC3339)))))
	stream.WriteString("/F1 9 Tf\n0 -20 Td\n")
	stream.WriteString("(Rank  CWE       Issues  SCA  Total  Weakness) Tj\n")
	stream.WriteString("0 -12 Td\n")
	stream.WriteString("(------------------------------------------------------------------------------------) Tj\n")

	for _, e := range rep.Entries {
		name := e.Name
		if len(name) > 52 {
			name = name[:49] + "..."
		}
		line := fmt.Sprintf("#%-3d  %-8s  %-6d  %-3d  %-5d  %s", e.Rank, e.CWEID, e.IssueCount, e.SCACount, e.TotalCount, name)
		stream.WriteString("0 -14 Td\n")
		stream.WriteString(fmt.Sprintf("(%s) Tj\n", pdfEscape(line)))
	}
	stream.WriteString("ET\n")
	content := stream.String()

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 6)

	writeObj := func(id int, body string) {
		offsets[id] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>")
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>")

	xrefPos := pdf.Len()
	pdf.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefPos)
	return pdf.Bytes()
}

func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `(`, `\(`)
	s = strings.ReplaceAll(s, `)`, `\)`)
	return s
}
