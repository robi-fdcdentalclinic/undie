package report

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ParseGitBlamePorcelain parses `git blame --line-porcelain` output into line -> author email (or name).
func ParseGitBlamePorcelain(raw []byte) map[int]string {
	out := make(map[int]string)
	sc := bufio.NewScanner(bytes.NewReader(raw))
	currentLine := 0
	currentAuthor := ""
	for sc.Scan() {
		line := sc.Text()
		if currentLine == 0 {
			fields := strings.Fields(line)
			if len(fields) >= 3 && len(fields[0]) == 40 {
				if ln, err := strconv.Atoi(fields[2]); err == nil && ln > 0 {
					currentLine = ln
					currentAuthor = ""
				}
			}
			continue
		}
		if strings.HasPrefix(line, "author-mail ") {
			mail := strings.TrimSpace(strings.TrimPrefix(line, "author-mail "))
			mail = strings.Trim(mail, "<>")
			if mail != "" && mail != "not.committed.yet" {
				currentAuthor = mail
			}
		} else if strings.HasPrefix(line, "author ") && currentAuthor == "" {
			name := strings.TrimSpace(strings.TrimPrefix(line, "author "))
			if name != "" && name != "Not Committed Yet" {
				currentAuthor = name
			}
		} else if strings.HasPrefix(line, "\t") {
			if currentLine > 0 && currentAuthor != "" {
				out[currentLine] = currentAuthor
			}
			currentLine = 0
			currentAuthor = ""
		}
	}
	return out
}

// CollectGitBlame runs `git blame --line-porcelain` for a file inside repoRoot with a short timeout.
func CollectGitBlame(repoRoot, relPath string) map[int]string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", repoRoot, "blame", "--line-porcelain", "--", relPath)
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	return ParseGitBlamePorcelain(raw)
}
