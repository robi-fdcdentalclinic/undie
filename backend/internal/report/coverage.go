package report

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// FileCoverage holds line-level execution coverage for a single source file.
type FileCoverage struct {
	Path           string
	CoveredLines   []int
	UncoveredLines []int
	Percent        float64
}

// ParseGoCoverProfile parses `go test -coverprofile=cover.out` output.
// modulePrefix (optional, from go.mod) is stripped so paths match repo-relative file paths.
func ParseGoCoverProfile(raw []byte, modulePrefix string) (map[string]FileCoverage, error) {
	lineHits := make(map[string]map[int]int)
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		count, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil {
			continue
		}
		colonIdx := strings.LastIndex(fields[0], ":")
		if colonIdx <= 0 {
			continue
		}
		filePath := filepath.ToSlash(fields[0][:colonIdx])
		if modulePrefix != "" {
			filePath = strings.TrimPrefix(filePath, strings.TrimSuffix(modulePrefix, "/")+"/")
		}
		startLine, endLine, ok := parseCoverRange(fields[0][colonIdx+1:])
		if !ok {
			continue
		}
		m := lineHits[filePath]
		if m == nil {
			m = make(map[int]int)
			lineHits[filePath] = m
		}
		for ln := startLine; ln <= endLine; ln++ {
			if count > 0 || m[ln] == 0 {
				if count > m[ln] {
					m[ln] = count
				} else if _, exists := m[ln]; !exists {
					m[ln] = 0
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scanning go coverprofile: %w", err)
	}
	return finalizeCoverageMap(lineHits), nil
}

// ParseLCOV parses standard LCOV (`lcov.info`) reports.
func ParseLCOV(raw []byte) (map[string]FileCoverage, error) {
	lineHits := make(map[string]map[int]int)
	currentFile := ""
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "SF:"):
			currentFile = cleanFilePath(strings.TrimPrefix(line, "SF:"))
			if currentFile != "" && lineHits[currentFile] == nil {
				lineHits[currentFile] = make(map[int]int)
			}
		case strings.HasPrefix(line, "DA:") && currentFile != "":
			parts := strings.Split(strings.TrimPrefix(line, "DA:"), ",")
			if len(parts) >= 2 {
				ln, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				hits, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				if err1 == nil && err2 == nil && ln > 0 {
					if hits > lineHits[currentFile][ln] {
						lineHits[currentFile][ln] = hits
					} else if _, exists := lineHits[currentFile][ln]; !exists {
						lineHits[currentFile][ln] = 0
					}
				}
			}
		case line == "end_of_record":
			currentFile = ""
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scanning lcov: %w", err)
	}
	return finalizeCoverageMap(lineHits), nil
}

type coberturaDoc struct {
	Packages []struct {
		Classes []struct {
			Filename string `xml:"filename,attr"`
			Lines    []struct {
				Number int `xml:"number,attr"`
				Hits   int `xml:"hits,attr"`
			} `xml:"lines>line"`
		} `xml:"classes>class"`
	} `xml:"packages>package"`
}

// ParseCobertura parses Cobertura XML coverage reports.
func ParseCobertura(raw []byte) (map[string]FileCoverage, error) {
	var doc coberturaDoc
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decoding cobertura xml: %w", err)
	}
	lineHits := make(map[string]map[int]int)
	for _, pkg := range doc.Packages {
		for _, cls := range pkg.Classes {
			fp := cleanFilePath(cls.Filename)
			if fp == "" {
				continue
			}
			if lineHits[fp] == nil {
				lineHits[fp] = make(map[int]int)
			}
			for _, ln := range cls.Lines {
				if ln.Number <= 0 {
					continue
				}
				if ln.Hits > lineHits[fp][ln.Number] {
					lineHits[fp][ln.Number] = ln.Hits
				} else if _, exists := lineHits[fp][ln.Number]; !exists {
					lineHits[fp][ln.Number] = 0
				}
			}
		}
	}
	return finalizeCoverageMap(lineHits), nil
}

func parseCoverRange(span string) (int, int, bool) {
	parts := strings.Split(span, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	sParts := strings.Split(parts[0], ".")
	eParts := strings.Split(parts[1], ".")
	sLine, err1 := strconv.Atoi(sParts[0])
	eLine, err2 := strconv.Atoi(eParts[0])
	if err1 != nil || err2 != nil || sLine <= 0 || eLine < sLine {
		return 0, 0, false
	}
	return sLine, eLine, true
}

func cleanFilePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.TrimPrefix(raw, "./")
	return filepath.ToSlash(filepath.Clean(raw))
}

func finalizeCoverageMap(lineHits map[string]map[int]int) map[string]FileCoverage {
	out := make(map[string]FileCoverage, len(lineHits))
	for path, hits := range lineHits {
		var covered, uncovered []int
		for ln, count := range hits {
			if count > 0 {
				covered = append(covered, ln)
			} else {
				uncovered = append(uncovered, ln)
			}
		}
		sort.Ints(covered)
		sort.Ints(uncovered)
		total := len(covered) + len(uncovered)
		pct := 0.0
		if total > 0 {
			pct = float64(len(covered)) * 100.0 / float64(total)
		}
		out[path] = FileCoverage{
			Path:           path,
			CoveredLines:   covered,
			UncoveredLines: uncovered,
			Percent:        pct,
		}
	}
	return out
}
