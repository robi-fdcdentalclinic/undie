package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ngamux/ngamux"
)

func TestSystemStatusOpenAPIValidationAndAuthMiddleware(t *testing.T) {
	srv := NewServer(nil, nil, "test-secret")
	mux := ngamux.NewHttpServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/system/status", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/system/status, got %d: %s", rec.Code, rec.Body.String())
	}

	protectedReq := httptest.NewRequest(http.MethodPost, "/api/projects/create", nil)
	protectedRec := httptest.NewRecorder()
	mux.ServeHTTP(protectedRec, protectedReq)
	if protectedRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /api/projects/create, got %d", protectedRec.Code)
	}

	invalidLoginReq := httptest.NewRequest(http.MethodPost, "/api/authentication/login", strings.NewReader(`{"login":""}`))
	invalidLoginReq.Header.Set("Content-Type", "application/json")
	invalidLoginRec := httptest.NewRecorder()
	mux.ServeHTTP(invalidLoginRec, invalidLoginReq)
	if invalidLoginRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 from validator on empty login, got %d: %s", invalidLoginRec.Code, invalidLoginRec.Body.String())
	}

	oaReq := httptest.NewRequest(http.MethodGet, "/api/openapi.json", nil)
	oaRec := httptest.NewRecorder()
	mux.ServeHTTP(oaRec, oaReq)
	if oaRec.Code != http.StatusOK || !strings.Contains(oaRec.Body.String(), "Undie Code Quality API") {
		t.Fatalf("expected valid OpenAPI spec on /api/openapi.json, got %d: %s", oaRec.Code, oaRec.Body.String())
	}

	docsReq := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
	docsRec := httptest.NewRecorder()
	mux.ServeHTTP(docsRec, docsReq)
	if docsRec.Code != http.StatusOK || !strings.Contains(docsRec.Body.String(), "/api/openapi.json") {
		t.Fatalf("expected Swagger UI HTML on /api/docs, got %d", docsRec.Code)
	}
}

func TestLoginRateLimiterBlocksAndResets(t *testing.T) {
	now := time.Now()
	lim := newLoginLimiter(3, 5*time.Minute)
	lim.nowFn = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if _, ok := lim.check("203.0.113.10", "admin"); !ok {
			t.Fatalf("unexpected block at attempt %d", i)
		}
		lim.recordFailure("203.0.113.10", "admin")
	}

	retryAfter, ok := lim.check("203.0.113.10", "admin")
	if ok || retryAfter <= 0 {
		t.Fatalf("expected rate limit block with positive retryAfter, got ok=%v wait=%v", ok, retryAfter)
	}
	// Different IP stays unaffected.
	if _, ok := lim.check("203.0.113.11", "admin"); !ok {
		t.Fatalf("expected separate IP not blocked")
	}

	// Reset clears lock immediately; window expiration clears too.
	lim.reset("203.0.113.10", "admin")
	if _, ok := lim.check("203.0.113.10", "admin"); !ok {
		t.Fatalf("expected reset to clear block")
	}

	for i := 0; i < 3; i++ {
		lim.recordFailure("203.0.113.10", "admin")
	}
	now = now.Add(6 * time.Minute)
	if _, ok := lim.check("203.0.113.10", "admin"); !ok {
		t.Fatalf("expected expired window to unblock")
	}
}
