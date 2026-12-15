package report

import (
	"bytes"
	"testing"
)

func TestBuildAndRenderCWETop25PDF(t *testing.T) {
	rep := BuildCWETop25Report("demo-app", "main", map[string]int{"CWE-79": 3, "CWE-89": 1}, map[string]int{"CWE-22": 2})
	if len(rep.Entries) != 25 {
		t.Fatalf("expected 25 entries, got %d", len(rep.Entries))
	}
	if rep.TotalMatched != 6 {
		t.Fatalf("expected TotalMatched=6, got %d", rep.TotalMatched)
	}
	pdf := RenderCWETop25PDF(rep)
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatalf("expected PDF-1.4 header")
	}
	if !bytes.Contains(pdf, []byte("CWE-79")) || !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatalf("expected CWE-79 content and %%EOF marker")
	}
}
