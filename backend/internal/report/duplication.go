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

type dupPairMatch struct {
	srcStart    int
	targetIdx   int
	targetStart int
}

// ComputeDuplications detects identical normalized N-line windows across source files.
// It updates DuplicatedLines, DuplicatedBlocks, and DuplicatedDensity on each ReportFile.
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
	rawBlocks := make([][]dupPairMatch, len(files))

	for _, locs := range windowMap {
		if len(locs) < 2 {
			continue
		}
		for i, loc := range locs {
			if dupSets[loc.fileIdx] == nil {
				dupSets[loc.fileIdx] = make(map[int]struct{})
			}
			for off := 0; off < duplicationWindowLines; off++ {
				dupSets[loc.fileIdx][loc.startLine+off] = struct{}{}
			}
			for j, peer := range locs {
				if i == j || (loc.fileIdx == peer.fileIdx && loc.startLine == peer.startLine) {
					continue
				}
				rawBlocks[loc.fileIdx] = append(rawBlocks[loc.fileIdx], dupPairMatch{
					srcStart:    loc.startLine,
					targetIdx:   peer.fileIdx,
					targetStart: peer.startLine,
				})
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
		files[fi].DuplicatedBlocks = mergePairMatches(files, rawBlocks[fi])
		total := files[fi].Lines
		if total <= 0 {
			total = fileLineTotals[fi]
		}
		if total > 0 {
			files[fi].DuplicatedDensity = float64(len(lines)) * 100.0 / float64(total)
		}
	}
}

func mergePairMatches(files []domain.ReportFile, matches []dupPairMatch) []domain.DuplicatedBlock {
	if len(matches) == 0 {
		return nil
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].targetIdx != matches[j].targetIdx {
			return matches[i].targetIdx < matches[j].targetIdx
		}
		if matches[i].srcStart != matches[j].srcStart {
			return matches[i].srcStart < matches[j].srcStart
		}
		return matches[i].targetStart < matches[j].targetStart
	})

	var blocks []domain.DuplicatedBlock
	cur := domain.DuplicatedBlock{
		StartLine:       matches[0].srcStart,
		EndLine:         matches[0].srcStart + duplicationWindowLines - 1,
		TargetPath:      files[matches[0].targetIdx].Path,
		TargetStartLine: matches[0].targetStart,
		TargetEndLine:   matches[0].targetStart + duplicationWindowLines - 1,
	}
	curTargetIdx := matches[0].targetIdx
	for _, m := range matches[1:] {
		targetPath := files[m.targetIdx].Path
		if m.targetIdx == curTargetIdx &&
			m.srcStart <= cur.EndLine-duplicationWindowLines+2 &&
			m.targetStart <= cur.TargetEndLine-duplicationWindowLines+2 {
			if m.srcStart+duplicationWindowLines-1 > cur.EndLine {
				cur.EndLine = m.srcStart + duplicationWindowLines - 1
			}
			if m.targetStart+duplicationWindowLines-1 > cur.TargetEndLine {
				cur.TargetEndLine = m.targetStart + duplicationWindowLines - 1
			}
			continue
		}
		blocks = append(blocks, cur)
		curTargetIdx = m.targetIdx
		cur = domain.DuplicatedBlock{
			StartLine:       m.srcStart,
			EndLine:         m.srcStart + duplicationWindowLines - 1,
			TargetPath:      targetPath,
			TargetStartLine: m.targetStart,
			TargetEndLine:   m.targetStart + duplicationWindowLines - 1,
		}
	}
	blocks = append(blocks, cur)

	sort.Slice(blocks, func(i, j int) bool {
		if blocks[i].StartLine != blocks[j].StartLine {
			return blocks[i].StartLine < blocks[j].StartLine
		}
		return blocks[i].TargetPath < blocks[j].TargetPath
	})
	if len(blocks) > 25 {
		blocks = blocks[:25]
	}
	return blocks
}
