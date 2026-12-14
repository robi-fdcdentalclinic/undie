package report

import (
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestComputeComplexity(t *testing.T) {
	code := `package demo
func check(a, b bool, items []int) int {
	// if inside comment shouldn't count && ||
	s := "while if for"
	if a && b {
		for _, v := range items {
			if v > 0 {
				return v
			}
		}
	}
	return 0
}
`
	got := ComputeComplexity(code, "go")
	// 1 base + if + && + for + if = 5
	if got != 5 {
		t.Fatalf("ComputeComplexity() = %d, want 5", got)
	}
}

func TestComputeDuplicationsRecordsBlocks(t *testing.T) {
	shared := "lineOne := computeValue(1)\nlineTwo := computeValue(2)\nlineThree := computeValue(3)\nlineFour := computeValue(4)\nlineFive := computeValue(5)\nlineSix := computeValue(6)\nlineSeven := computeValue(7)"
	files := []domain.ReportFile{
		{Path: "a.go", Content: shared, Lines: 7},
		{Path: "b.go", Content: "package main\n" + shared, Lines: 8},
	}
	ComputeDuplications(files)
	if len(files[0].DuplicatedBlocks) == 0 || files[0].DuplicatedBlocks[0].TargetPath != "b.go" {
		t.Fatalf("expected duplicated block pointing to b.go, got %+v", files[0].DuplicatedBlocks)
	}
	if files[0].DuplicatedBlocks[0].StartLine != 1 || files[0].DuplicatedBlocks[0].EndLine != 7 {
		t.Fatalf("expected merged block 1..7, got %+v", files[0].DuplicatedBlocks[0])
	}
}
