package report

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/undie/undie/internal/domain"
)

const duplicationWindowLines = 6

type lineWindowLoc struct {
	fileIdx   int
	startLine int // 1-based
}

// ComputeDuplications detects identical normalized N-line windows across source files.
// It is language-agnostic and updates DuplicatedLines & DuplicatedDensity on each ReportFile.
func ComputeDuplications(files []domain.ReportFile) {
	if len(files) == 0 {
		return
	}

	windowMap := make(map[string][]lineWindowLoc)
	fileLineTotals := make([]int, len(files))

	for fi, f := range files {
		if f.Content == "" {
			continue
		}
		rawLines := strings.Split(strings.ReplaceAll(f.Content, "\r\n", "\n"), "\n")
		fileLineTotals[fi] = len(rawLines)
		if len(rawLines) < duplicationWindowLines {
			continue
		}

		norm := make([]string, len(rawLines))
		for i, ln := range rawLines {
			norm[i] = strings.Join(strings.Fields(ln), " ")
		}

		for start := 0; start <= len(norm)-duplicationWindowLines; start++ {
			nonTrivial := 0
			var b strings.Builder
			for off := 0; off < duplicationWindowLines; off++ {
				s := norm[start+off]
				if len(s) >= 3 {
					nonTrivial++
				}
				b.WriteString(s)
				b.WriteByte('\n')
			}
			// Ignore mostly blank/brace-only windows.
			if nonTrivial < 4 {
				continue
			}
			sum := sha256.Sum256([]byte(b.String()))
			sig := hex.EncodeToString(sum[:12])
			windowMap[sig] = append(windowMap[sig], lineWindowLoc{
				fileIdx:   fi,
				startLine: start + 1,
			})
		}
	}

	dupSets := make([]map[int]struct{}, len(files))
	for _, locs := range windowMap {
		if len(locs) < 2 {
			continue
		}
		for _, loc := range locs {
			if dupSets[loc.fileIdx] == nil {
				dupSets[loc.fileIdx] = make(map[int]struct{})
			}
			for off := 0; off < duplicationWindowLines; off++ {
				dupSets[loc.fileIdx][loc.startLine+off] = struct{}{}
			}
		}
	}

	for fi := range files {
		set := dupSets[fi]
		if len(set) == 0 {
			continue
		}
		lines := make([]int, 0, len(set))
		for ln := range set {
			lines = append(lines, ln)
		}
		sort.Ints(lines)
		files[fi].DuplicatedLines = lines
		total := files[fi].Lines
		if total <= 0 {
			total = fileLineTotals[fi]
		}
		if total > 0 {
			files[fi].DuplicatedDensity = float64(len(lines)) * 100.0 / float64(total)
		}
	}
}
