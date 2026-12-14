package report

import (
	"strings"
	"unicode"
)

var branchKeywords = map[string]bool{
	"if":     true,
	"elif":   true,
	"for":    true,
	"while":  true,
	"case":   true,
	"catch":  true,
	"except": true,
	"select": true,
}

// ComputeComplexity estimates cyclomatic complexity by counting control-flow decision points
// outside comments and string literals, starting from a base complexity of 1.
func ComputeComplexity(content, language string) int {
	if strings.TrimSpace(content) == "" {
		return 0
	}
	lang := strings.ToLower(language)
	hashComments := lang == "py" || lang == "yaml" || lang == "shell"

	complexity := 1
	n := len(content)
	for i := 0; i < n; {
		ch := content[i]

		// Line comment (// or # in script languages)
		if ch == '/' && i+1 < n && content[i+1] == '/' {
			for i < n && content[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '#' && hashComments {
			for i < n && content[i] != '\n' {
				i++
			}
			continue
		}
		// Block comment /* ... */
		if ch == '/' && i+1 < n && content[i+1] == '*' {
			i += 2
			for i+1 < n && !(content[i] == '*' && content[i+1] == '/') {
				i++
			}
			i += 2
			continue
		}
		// Quoted strings ("...", '...', `...`)
		if ch == '"' || ch == '\'' || ch == '`' {
			quote := ch
			i++
			for i < n {
				if content[i] == '\\' && quote != '`' {
					i += 2
					continue
				}
				if content[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}

		// Logical operators && and ||
		if i+1 < n && ((ch == '&' && content[i+1] == '&') || (ch == '|' && content[i+1] == '|')) {
			complexity++
			i += 2
			continue
		}

		if unicode.IsLetter(rune(ch)) || ch == '_' {
			start := i
			for i < n && (unicode.IsLetter(rune(content[i])) || unicode.IsDigit(rune(content[i])) || content[i] == '_') {
				i++
			}
			word := strings.ToLower(content[start:i])
			if branchKeywords[word] {
				complexity++
			}
			continue
		}
		i++
	}
	return complexity
}
