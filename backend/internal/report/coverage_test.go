package report

import (
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestParseGoCoverProfile(t *testing.T) {
	raw := []byte(`mode: set
github.com/example/app/internal/calc.go:10.2,12.15 2 1
github.com/example/app/internal/calc.go:14.2,15.10 1 0
`)
	got, err := ParseGoCoverProfile(raw, "github.com/example/app")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fc, ok := got["internal/calc.go"]
	if !ok {
		t.Fatalf("missing internal/calc.go in %+v", got)
	}
	if len(fc.CoveredLines) != 3 || len(fc.UncoveredLines) != 2 {
		t.Fatalf("unexpected coverage lines: %+v", fc)
	}
	if fc.Percent != 60.0 {
		t.Fatalf("expected 60%%, got %.2f", fc.Percent)
	}
}

func TestParseLCOVAndCobertura(t *testing.T) {
	lcov := []byte("SF:./src/app.ts\nDA:1,2\nDA:2,0\nend_of_record\n")
	res, err := ParseLCOV(lcov)
	if err != nil {
		t.Fatalf("lcov err: %v", err)
	}
	if res["src/app.ts"].Percent != 50.0 {
		t.Fatalf("expected 50%%, got %+v", res["src/app.ts"])
	}

	cob := []byte(`<coverage><packages><package><classes><class filename="pkg/main.py"><lines><line number="1" hits="1"/><line number="2" hits="1"/><line number="3" hits="0"/></lines></class></classes></package></packages></coverage>`)
	res2, err := ParseCobertura(cob)
	if err != nil {
		t.Fatalf("cobertura err: %v", err)
	}
	if len(res2["pkg/main.py"].CoveredLines) != 2 || len(res2["pkg/main.py"].UncoveredLines) != 1 {
		t.Fatalf("unexpected cobertura result: %+v", res2["pkg/main.py"])
	}
}

func TestComputeDuplications(t *testing.T) {
	block := "func helper(x int) int {\n\tif x < 0 {\n\t\treturn -x\n\t}\n\treturn x * 2\n}\n"
	files := []domain.ReportFile{
		{Path: "a.go", Content: block, Lines: 6},
		{Path: "b.go", Content: "package b\n" + block, Lines: 7},
	}
	ComputeDuplications(files)
	if len(files[0].DuplicatedLines) != 6 || len(files[1].DuplicatedLines) != 6 {
		t.Fatalf("expected 6 duplicated lines in each file, got a=%v b=%v", files[0].DuplicatedLines, files[1].DuplicatedLines)
	}
}
