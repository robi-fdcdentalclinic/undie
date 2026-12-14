//go:build embed_ui

package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ngamux/ngamux"
)

func TestEmbeddedSPA(t *testing.T) {
	mux := ngamux.NewHttpServeMux()
	RegisterSPA(mux)

	for _, p := range []string{"/", "/projects", "/project/demo"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<div id=\"app\">") {
			t.Fatalf("expected SPA index.html for %s, got %d", p, rec.Code)
		}
	}

	apiRec := httptest.NewRecorder()
	mux.ServeHTTP(apiRec, httptest.NewRequest(http.MethodGet, "/api/unknown", nil))
	if apiRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for /api/unknown, got %d", apiRec.Code)
	}
}
