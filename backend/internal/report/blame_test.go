package report

import "testing"

func TestParseGitBlamePorcelain(t *testing.T) {
	raw := []byte(`0123456789abcdef0123456789abcdef01234567 1 1 1
author Alice Dev
author-mail <alice@example.com>
	package main
0123456789abcdef0123456789abcdef01234567 2 2 1
author Bob
author-mail <bob@example.com>
	func main() {}
`)
	got := ParseGitBlamePorcelain(raw)
	if got[1] != "alice@example.com" || got[2] != "bob@example.com" {
		t.Fatalf("unexpected blame map: %+v", got)
	}
}
