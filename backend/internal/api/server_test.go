package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gowok/gowok/web"
	"github.com/ngamux/ngamux"
	"github.com/undie/undie/internal/domain"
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
	if !strings.Contains(oaRec.Body.String(), `"operationId":"projectsSearch"`) {
		t.Fatalf("expected stable operationId projectsSearch in OpenAPI spec, got %s", oaRec.Body.String())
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

func TestCreateWebhookChecksPermissionBeforeURLValidation(t *testing.T) {
	srv := NewServer(nil, nil, "test-secret")

	// Non-admin user sending an invalid URL must get 403, not 400.
	nonAdminReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/create", strings.NewReader(`{"name":"hook","url":"not-a-url"}`))
	nonAdminReq = nonAdminReq.WithContext(context.WithValue(nonAdminReq.Context(), userCtxKey, &domain.User{ID: "u1", Login: "dev", Role: "user"}))
	nonAdminRec := httptest.NewRecorder()
	_ = srv.handleCreateWebhook(web.NewCtx(nonAdminRec, nonAdminReq))
	if nonAdminRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin before URL validation, got %d: %s", nonAdminRec.Code, nonAdminRec.Body.String())
	}

	// Admin user sending an invalid URL gets 400.
	adminReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/create", strings.NewReader(`{"name":"hook","url":"not-a-url"}`))
	adminReq = adminReq.WithContext(context.WithValue(adminReq.Context(), userCtxKey, &domain.User{ID: "u2", Login: "admin", Role: "admin"}))
	adminRec := httptest.NewRecorder()
	_ = srv.handleCreateWebhook(web.NewCtx(adminRec, adminReq))
	if adminRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for admin with invalid URL, got %d: %s", adminRec.Code, adminRec.Body.String())
	}
}

func TestUpdateWebhookChecksPermissionBeforeURLValidation(t *testing.T) {
	srv := NewServer(nil, nil, "test-secret")

	// Unauthenticated caller gets 401 before URL validation.
	anonReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/update", strings.NewReader(`{"url":"not-a-url"}`))
	anonRec := httptest.NewRecorder()
	_ = srv.handleUpdateWebhook(web.NewCtx(anonRec, anonReq))
	if anonRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated caller, got %d: %s", anonRec.Code, anonRec.Body.String())
	}

	// Non-admin user sending an invalid URL without webhook id gets 403, not 400.
	nonAdminReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/update", strings.NewReader(`{"url":"not-a-url"}`))
	nonAdminReq = nonAdminReq.WithContext(context.WithValue(nonAdminReq.Context(), userCtxKey, &domain.User{ID: "u1", Login: "dev", Role: "user"}))
	nonAdminRec := httptest.NewRecorder()
	_ = srv.handleUpdateWebhook(web.NewCtx(nonAdminRec, nonAdminReq))
	if nonAdminRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin before URL validation, got %d: %s", nonAdminRec.Code, nonAdminRec.Body.String())
	}
}

func TestResolveComponentQualifiers(t *testing.T) {
	if quals, short := resolveComponentQualifiers(url.Values{"qualifiers": {""}}); !short || len(quals) != 0 {
		t.Fatalf("expected empty qualifiers to short-circuit, got quals=%v short=%v", quals, short)
	}
	if quals, short := resolveComponentQualifiers(url.Values{"scopes": {" , "}}); !short || len(quals) != 0 {
		t.Fatalf("expected whitespace-only scopes to short-circuit, got quals=%v short=%v", quals, short)
	}
	if quals, short := resolveComponentQualifiers(url.Values{"scopes": {"FIL"}}); short || len(quals) != 1 || quals[0] != "FIL" {
		t.Fatalf("expected scopes=FIL to map to [FIL], got quals=%v short=%v", quals, short)
	}
	if quals, short := resolveComponentQualifiers(url.Values{"qualifiers": {"FIL,DIR"}, "scopes": {"DIR"}}); short || len(quals) != 1 || quals[0] != "DIR" {
		t.Fatalf("expected intersection [DIR], got quals=%v short=%v", quals, short)
	}
	if quals, short := resolveComponentQualifiers(url.Values{"qualifiers": {"FIL"}, "scopes": {"DIR"}}); !short || len(quals) != 0 {
		t.Fatalf("expected disjoint qualifiers/scopes to short-circuit, got quals=%v short=%v", quals, short)
	}
	if quals, short := resolveComponentQualifiers(url.Values{}); short || len(quals) != 0 {
		t.Fatalf("expected omitted filters not to short-circuit, got quals=%v short=%v", quals, short)
	}
}

func TestMCPProtectedResourceMetadataAnd404(t *testing.T) {
	srv := NewServer(nil, nil, "test-secret")
	mux := ngamux.NewHttpServeMux()
	srv.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource", nil)
	req.Host = "undie.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"resource":"https://undie.example.com/api"`) {
		t.Fatalf("unexpected metadata body: %s", rec.Body.String())
	}

	req404 := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/unknown", nil)
	rec404 := httptest.NewRecorder()
	mux.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown MCP OAuth path, got %d", rec404.Code)
	}

	srvCtx := NewServer(nil, nil, "test-secret").WithWebContext("/sonar/")
	muxCtx := ngamux.NewHttpServeMux()
	srvCtx.RegisterRoutes(muxCtx)
	reqCtx := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource", nil)
	reqCtx.Host = "undie.example.com"
	reqCtx.Header.Set("X-Forwarded-Proto", "https")
	recCtx := httptest.NewRecorder()
	muxCtx.ServeHTTP(recCtx, reqCtx)
	if recCtx.Code != http.StatusOK || !strings.Contains(recCtx.Body.String(), `"resource":"https://undie.example.com/sonar/api"`) {
		t.Fatalf("expected web-context metadata, got %d: %s", recCtx.Code, recCtx.Body.String())
	}
}

func TestSAMLTestUTF8Decoding(t *testing.T) {
	srv := NewServer(nil, nil, "test-secret")

	// Valid UTF-8 base64: "<samlp:Response>José</samlp:Response>" -> PHNhbWxwOlJlc3BvbnNlPkpvc8OpPC9zYW1scDpSZXNwb25zZT4=
	validReq := httptest.NewRequest(http.MethodPost, "/api/auth/saml/test", strings.NewReader(`{"samlResponse":"PHNhbWxwOlJlc3BvbnNlPkpvc8OpPC9zYW1scDpSZXNwb25zZT4="}`))
	validRec := httptest.NewRecorder()
	_ = srv.handleSAMLTest(web.NewCtx(validRec, validReq))
	if validRec.Code != http.StatusOK || !strings.Contains(validRec.Body.String(), "José") {
		t.Fatalf("expected 200 with UTF-8 payload, got %d: %s", validRec.Code, validRec.Body.String())
	}

	// Invalid UTF-8 bytes (0xff 0xfe) -> //4=
	badReq := httptest.NewRequest(http.MethodPost, "/api/auth/saml/test", strings.NewReader(`{"samlResponse":"//4="}`))
	badRec := httptest.NewRecorder()
	_ = srv.handleSAMLTest(web.NewCtx(badRec, badReq))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid UTF-8 SAMLResponse, got %d", badRec.Code)
	}
}

func TestSAMLAuthnRequestAndResponseParsing(t *testing.T) {
	reqB64, err := buildSAMLAuthnRequest("undie-sp", "https://undie.example.com/api/authentication/saml/acs")
	if err != nil || reqB64 == "" {
		t.Fatalf("buildSAMLAuthnRequest failed: %v", err)
	}

	validXML := `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion"><samlp:Status><samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:Success"/></samlp:Status><saml:Assertion><saml:Subject><saml:NameID>alice@example.com</saml:NameID></saml:Subject><saml:AttributeStatement><saml:Attribute Name="displayName"><saml:AttributeValue>Alice</saml:AttributeValue></saml:Attribute></saml:AttributeStatement></saml:Assertion></samlp:Response>`
	profile, err := parseSAMLResponseProfile(base64.StdEncoding.EncodeToString([]byte(validXML)))
	if err != nil {
		t.Fatalf("parseSAMLResponseProfile failed: %v", err)
	}
	if profile["email"] != "alice@example.com" || profile["displayName"] != "Alice" {
		t.Fatalf("unexpected SAML profile: %+v", profile)
	}

	failXML := `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol"><samlp:Status><samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:AuthnFailed"/></samlp:Status></samlp:Response>`
	if _, err := parseSAMLResponseProfile(base64.StdEncoding.EncodeToString([]byte(failXML))); err == nil {
		t.Fatal("expected error for AuthnFailed SAMLResponse")
	}
}

func TestOpenAPIOperationIDs(t *testing.T) {
	mux := ngamux.NewHttpServeMux()
	registerOpenAPIDocs(mux)
	req := httptest.NewRequest(http.MethodGet, "/api/openapi.json", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/openapi.json, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, opID := range []string{"authSamlAcs", "groupsList", "issuesExport", "ceEvents", "portfoliosHistory", "vexReport", "mcpRpc"} {
		if !strings.Contains(body, opID) {
			t.Fatalf("expected operationId %q in OpenAPI spec", opID)
		}
	}
}

func TestSAMLSignatureVerification(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "idp.example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))

	baseDoc := `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol"><samlp:Status><samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:Success"/></samlp:Status><saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion"><saml:Subject><saml:NameID>alice@example.com</saml:NameID></saml:Subject></saml:Assertion></samlp:Response>`
	refSum := sha256.Sum256([]byte(baseDoc))
	refDigest := base64.StdEncoding.EncodeToString(refSum[:])

	signedInfo := `<ds:SignedInfo xmlns:ds="http://www.w3.org/2000/09/xmldsig#"><ds:SignatureMethod Algorithm="http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"/><ds:Reference URI=""><ds:DigestMethod Algorithm="http://www.w3.org/2001/04/xmlenc#sha256"/><ds:DigestValue>` + refDigest + `</ds:DigestValue></ds:Reference></ds:SignedInfo>`
	siSum := sha256.Sum256([]byte(signedInfo))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, siSum[:])
	if err != nil {
		t.Fatal(err)
	}
	sigB64 := base64.StdEncoding.EncodeToString(sigBytes)
	fullXML := strings.Replace(baseDoc, "</samlp:Response>", `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#">`+signedInfo+`<ds:SignatureValue>`+sigB64+`</ds:SignatureValue></ds:Signature></samlp:Response>`, 1)

	if err := verifySAMLResponseSignature([]byte(fullXML), certPEM); err != nil {
		t.Fatalf("expected valid SAML signature to pass, got %v", err)
	}
	tampered := strings.Replace(fullXML, "alice@example.com", "mallory@example.com", 1)
	if err := verifySAMLResponseSignature([]byte(tampered), certPEM); err == nil {
		t.Fatal("expected tampered SAMLResponse to fail signature verification")
	}
}

func TestMCPAuthMetadataAndRPC(t *testing.T) {
	srv := NewServer(nil, nil, "test-secret")
	mux := ngamux.NewHttpServeMux()
	srv.RegisterRoutes(mux)

	asReq := httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil)
	asReq.Host = "undie.example.com"
	asRec := httptest.NewRecorder()
	mux.ServeHTTP(asRec, asReq)
	if asRec.Code != http.StatusOK || !strings.Contains(asRec.Body.String(), "/api/mcp/token") {
		t.Fatalf("unexpected oauth-authorization-server response: %d %s", asRec.Code, asRec.Body.String())
	}

	regReq := httptest.NewRequest(http.MethodPost, "/api/mcp/register", strings.NewReader(`{"client_name":"cursor-mcp","redirect_uris":["http://localhost:8080/cb"]}`))
	regRec := httptest.NewRecorder()
	mux.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated || !strings.Contains(regRec.Body.String(), `"client_id":"mcp_`) {
		t.Fatalf("unexpected mcp register response: %d %s", regRec.Code, regRec.Body.String())
	}

	rpcReq := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	rpcRec := httptest.NewRecorder()
	mux.ServeHTTP(rpcRec, rpcReq)
	if rpcRec.Code != http.StatusOK || !strings.Contains(rpcRec.Body.String(), "get_cwe_top25") {
		t.Fatalf("unexpected mcp tools/list response: %d %s", rpcRec.Code, rpcRec.Body.String())
	}
}
