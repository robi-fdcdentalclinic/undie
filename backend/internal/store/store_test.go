package store

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreReaderFallback(t *testing.T) {
	primary := new(pgxpool.Pool)
	replica := new(pgxpool.Pool)

	st := New(primary)
	if st.reader() != primary {
		t.Fatalf("expected reader() to fall back to primary pool when readPool is nil")
	}
	st.WithReadPool(replica)
	if st.reader() != replica {
		t.Fatalf("expected reader() to return readPool when configured")
	}
}

func TestEscapeLike(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"plain", "plain"},
		{"100%", `100\%`},
		{"foo_bar", `foo\_bar`},
		{`a\b`, `a\\b`},
		{`%_\mix`, `\%\_\\mix`},
	}
	for _, tc := range cases {
		if got := escapeLike(tc.in); got != tc.want {
			t.Errorf("escapeLike(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
