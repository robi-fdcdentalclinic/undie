package api

import (
	"bytes"
	"compress/flate"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"encoding/xml"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/domain"
)

var oauthHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
	},
}

func (s *Server) handleListPublicOAuthProviders(ctx *web.Ctx) error {
	list, err := s.store.ListOAuthProviders(ctx, true)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	type publicProvider struct {
		Name         string `json:"name"`
		DisplayName  string `json:"displayName"`
		ProviderType string `json:"providerType"`
	}
	out := make([]publicProvider, 0, len(list))
	for _, p := range list {
		out = append(out, publicProvider{
			Name:         p.Name,
			DisplayName:  p.DisplayName,
			ProviderType: p.ProviderType,
		})
	}
	ctx.Res().JSON(map[string]any{"providers": out})
	return nil
}

func (s *Server) handleAdminListOAuthProviders(ctx *web.Ctx) error {
	list, err := s.store.ListOAuthProviders(ctx, false)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"providers": list})
	return nil
}

func (s *Server) handleAdminSaveOAuthProvider(ctx *web.Ctx) error {
	var req struct {
		Name           string `json:"name" mod:"trim" validate:"required"`
		DisplayName    string `json:"displayName" mod:"trim"`
		ProviderType   string `json:"providerType" mod:"trim"`
		AuthURL        string `json:"authUrl" mod:"trim" validate:"required"`
		TokenURL       string `json:"tokenUrl" mod:"trim" validate:"required"`
		UserinfoURL    string `json:"userinfoUrl" mod:"trim" validate:"required"`
		ClientID       string `json:"clientId" mod:"trim" validate:"required"`
		ClientSecret   string `json:"clientSecret" mod:"trim"`
		Scopes         string `json:"scopes" mod:"trim"`
		LoginField     string `json:"loginField" mod:"trim"`
		NameField      string `json:"nameField" mod:"trim"`
		EmailField     string `json:"emailField" mod:"trim"`
		RoleField      string `json:"roleField" mod:"trim"`
		AdminRoleValue string `json:"adminRoleValue" mod:"trim"`
		GroupsField    string `json:"groupsField" mod:"trim"`
		UsePKCE        bool   `json:"usePkce"`
		Enabled        bool   `json:"enabled"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	name := strings.ToLower(req.Name)
	if req.DisplayName == "" {
		req.DisplayName = name
	}
	if req.ProviderType == "" {
		req.ProviderType = "custom_oauth2"
	}
	if req.LoginField == "" {
		req.LoginField = "preferred_username"
	}
	if req.NameField == "" {
		req.NameField = "name"
	}
	if req.EmailField == "" {
		req.EmailField = "email"
	}
	if req.AdminRoleValue == "" {
		req.AdminRoleValue = "admin"
	}

	p, err := s.store.UpsertOAuthProvider(ctx, domain.OAuthProvider{
		Name:           name,
		DisplayName:    strings.TrimSpace(req.DisplayName),
		ProviderType:   req.ProviderType,
		AuthURL:        strings.TrimSpace(req.AuthURL),
		TokenURL:       strings.TrimSpace(req.TokenURL),
		UserinfoURL:    strings.TrimSpace(req.UserinfoURL),
		ClientID:       strings.TrimSpace(req.ClientID),
		ClientSecret:   strings.TrimSpace(req.ClientSecret),
		Scopes:         strings.TrimSpace(req.Scopes),
		LoginField:     strings.TrimSpace(req.LoginField),
		NameField:      strings.TrimSpace(req.NameField),
		EmailField:     strings.TrimSpace(req.EmailField),
		RoleField:      strings.TrimSpace(req.RoleField),
		AdminRoleValue: strings.TrimSpace(req.AdminRoleValue),
		GroupsField:    strings.TrimSpace(req.GroupsField),
		UsePKCE:        req.UsePKCE,
		Enabled:        req.Enabled,
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "oauth.upsert", "oauth_provider", p.Name, map[string]any{"type": p.ProviderType})
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"provider": p})
	return nil
}

func (s *Server) handleAdminDeleteOAuthProvider(ctx *web.Ctx) error {
	var req struct {
		Name string `json:"name" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	name := req.Name
	if err := s.store.DeleteOAuthProvider(ctx, name); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "oauth.delete", "oauth_provider", name, nil)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleOAuthStart(ctx *web.Ctx) error {
	providerName := strings.TrimSpace(ctx.Req().Query("provider"))
	if providerName == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "provider is required"})
		return nil
	}
	prov, err := s.store.GetOAuthProviderWithSecret(ctx, providerName)
	if err != nil || !prov.Enabled {
		ctx.Res().Status(http.StatusNotFound).JSON(map[string]any{"error": "oauth provider not found or disabled"})
		return nil
	}

	r := ctx.Req().ToHttp()
	redirectURI := strings.TrimSpace(ctx.Req().Query("redirect_uri"))
	if redirectURI == "" {
		scheme := "http"
		proto := firstForwardedValue(r.Header.Get("X-Forwarded-Proto"))
		if r.TLS != nil || strings.EqualFold(proto, "https") {
			scheme = "https"
		}
		host := firstForwardedValue(r.Header.Get("X-Forwarded-Host"))
		if host == "" {
			host = r.Host
		}
		redirectURI = fmt.Sprintf("%s://%s/api/authentication/oauth/callback", scheme, host)
	}

	verifier := ""
	challenge := ""
	if prov.UsePKCE {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		verifier = base64.RawURLEncoding.EncodeToString(buf)
		sum := sha256.Sum256([]byte(verifier))
		challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	}

	stateToken, err := auth.SignSession(s.authSecret, auth.SessionClaims{
		UserID: prov.Name,
		Login:  verifier,
		Role:   redirectURI,
		Exp:    time.Now().Add(10 * time.Minute).Unix(),
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	u, err := url.Parse(prov.AuthURL)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if prov.ProviderType == "saml" {
		acsURL := strings.Replace(redirectURI, "/api/authentication/oauth/callback", "/api/authentication/saml/acs", 1)
		samlReq, err := buildSAMLAuthnRequest(prov.ClientID, acsURL)
		if err != nil {
			return writeDomainErr(ctx, err)
		}
		q := u.Query()
		q.Set("SAMLRequest", samlReq)
		q.Set("RelayState", stateToken)
		u.RawQuery = q.Encode()
		http.Redirect(ctx.Res().ToHttp(), r, u.String(), http.StatusFound)
		return nil
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", prov.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("state", stateToken)
	if prov.Scopes != "" {
		q.Set("scope", prov.Scopes)
	}
	if challenge != "" {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	}
	u.RawQuery = q.Encode()

	http.Redirect(ctx.Res().ToHttp(), r, u.String(), http.StatusFound)
	return nil
}

func (s *Server) handleOAuthCallback(ctx *web.Ctx) error {
	if errMsg := strings.TrimSpace(ctx.Req().Query("error")); errMsg != "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": errMsg})
		return nil
	}
	code := strings.TrimSpace(ctx.Req().Query("code"))
	state := strings.TrimSpace(ctx.Req().Query("state"))
	if code == "" || state == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "code and state are required"})
		return nil
	}

	claims, err := auth.VerifySession(s.authSecret, state)
	if err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid or expired oauth state"})
		return nil
	}

	prov, err := s.store.GetOAuthProviderWithSecret(ctx, claims.UserID)
	if err != nil || !prov.Enabled {
		ctx.Res().Status(http.StatusNotFound).JSON(map[string]any{"error": "oauth provider unavailable"})
		return nil
	}

	accessToken, err := exchangeOAuthCode(prov, code, claims.Role, claims.Login)
	if err != nil {
		ctx.Res().Status(http.StatusBadGateway).JSON(map[string]any{"error": fmt.Sprintf("oauth token exchange failed: %v", err)})
		return nil
	}

	profile, err := fetchOAuthUserinfo(prov.UserinfoURL, accessToken)
	if err != nil {
		ctx.Res().Status(http.StatusBadGateway).JSON(map[string]any{"error": fmt.Sprintf("oauth userinfo failed: %v", err)})
		return nil
	}

	return s.completeExternalLogin(ctx, prov, profile, "oauth.login")
}

// handleSAMLACS processes SAML 2.0 HTTP-POST Assertion Consumer Service callbacks.
func (s *Server) handleSAMLACS(ctx *web.Ctx) error {
	r := ctx.Req().ToHttp()
	if err := r.ParseForm(); err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid SAML form payload"})
		return nil
	}
	rawResp := strings.TrimSpace(r.FormValue("SAMLResponse"))
	relayState := strings.TrimSpace(r.FormValue("RelayState"))
	providerName := strings.TrimSpace(ctx.Req().Query("provider"))
	if rawResp == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "SAMLResponse is required"})
		return nil
	}
	if relayState != "" {
		claims, err := auth.VerifySession(s.authSecret, relayState)
		if err != nil {
			ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid or expired SAML RelayState"})
			return nil
		}
		if providerName == "" {
			providerName = claims.UserID
		}
	}
	if providerName == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "provider or RelayState is required"})
		return nil
	}
	prov, err := s.store.GetOAuthProviderWithSecret(ctx, providerName)
	if err != nil || !prov.Enabled || prov.ProviderType != "saml" {
		ctx.Res().Status(http.StatusNotFound).JSON(map[string]any{"error": "saml provider unavailable"})
		return nil
	}
	if strings.TrimSpace(prov.ClientSecret) != "" {
		decodedXML, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rawResp))
		if err != nil {
			ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid base64 SAMLResponse"})
			return nil
		}
		if err := verifySAMLResponseSignature(decodedXML, prov.ClientSecret); err != nil {
			ctx.Res().Status(http.StatusUnauthorized).JSON(map[string]any{"error": "saml signature verification failed: " + err.Error()})
			return nil
		}
	}
	profile, err := parseSAMLResponseProfile(rawResp)
	if err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": err.Error()})
		return nil
	}
	return s.completeExternalLogin(ctx, prov, profile, "saml.login")
}

func (s *Server) completeExternalLogin(ctx *web.Ctx, prov *domain.OAuthProvider, profile map[string]any, auditAction string) error {
	r := ctx.Req().ToHttp()
	subject := extractClaimString(profile, "sub", "id")
	loginName := extractClaimString(profile, prov.LoginField, "preferred_username", "login", "username", "email", "sub", "id")
	if loginName == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "external provider did not return a login identifier"})
		return nil
	}
	fullName := extractClaimString(profile, prov.NameField, "name", "display_name")
	email := extractClaimString(profile, prov.EmailField, "email")
	role := "user"
	if prov.RoleField != "" && hasClaimValue(profile, prov.RoleField, prov.AdminRoleValue) {
		role = "admin"
	}

	u, err := s.store.UpsertOAuthUser(ctx, prov.Name, subject, loginName, fullName, email, role)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if !u.Active {
		ctx.Res().Status(http.StatusForbidden).JSON(map[string]any{"error": "user account disabled"})
		return nil
	}
	if prov.GroupsField != "" {
		if groups := extractClaimStrings(profile, prov.GroupsField); len(groups) > 0 {
			_ = s.store.SyncUserGroupsByName(ctx, u.ID, groups)
		}
	}

	sessionToken, err := auth.SignSession(s.authSecret, auth.SessionClaims{
		UserID: u.ID,
		Login:  u.Login,
		Role:   u.Role,
		Exp:    time.Now().Add(24 * time.Hour).Unix(),
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	s.store.RecordAudit(ctx, u.Login, auditAction, "oauth_provider", prov.Name, nil)

	// Return JSON when requested by API tests/clients, otherwise redirect to the SPA with fragment token.
	if strings.Contains(r.Header.Get("Accept"), "application/json") || ctx.Req().Query("mode") == "json" {
		ctx.Res().JSON(map[string]any{"token": sessionToken, "user": u})
		return nil
	}
	http.Redirect(ctx.Res().ToHttp(), r, "/#oauth_token="+url.QueryEscape(sessionToken), http.StatusFound)
	return nil
}

func buildSAMLAuthnRequest(issuer, acsURL string) (string, error) {
	if issuer == "" {
		issuer = "undie"
	}
	idBuf := make([]byte, 16)
	_, _ = rand.Read(idBuf)
	reqID := "_" + hex.EncodeToString(idBuf)
	issueInstant := time.Now().UTC().Format(time.RFC3339)
	xmlStr := fmt.Sprintf(
		`<samlp:AuthnRequest xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="%s" Version="2.0" IssueInstant="%s" AssertionConsumerServiceURL="%s" ProtocolBinding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST"><saml:Issuer>%s</saml:Issuer></samlp:AuthnRequest>`,
		reqID, issueInstant, acsURL, issuer,
	)
	var buf bytes.Buffer
	fw, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write([]byte(xmlStr)); err != nil {
		return "", err
	}
	if err := fw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

type samlResponseDoc struct {
	Status struct {
		StatusCode struct {
			Value string `xml:"Value,attr"`
		} `xml:"StatusCode"`
	} `xml:"Status"`
	Assertion struct {
		Subject struct {
			NameID string `xml:"NameID"`
		} `xml:"Subject"`
		Conditions struct {
			NotBefore    string `xml:"NotBefore,attr"`
			NotOnOrAfter string `xml:"NotOnOrAfter,attr"`
		} `xml:"Conditions"`
		AttributeStatement struct {
			Attributes []struct {
				Name   string   `xml:"Name,attr"`
				Values []string `xml:"AttributeValue"`
			} `xml:"Attribute"`
		} `xml:"AttributeStatement"`
	} `xml:"Assertion"`
}

func parseSAMLResponseProfile(rawBase64 string) (map[string]any, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rawBase64))
	if err != nil {
		return nil, fmt.Errorf("invalid base64 SAMLResponse")
	}
	var doc samlResponseDoc
	if err := xml.Unmarshal(decoded, &doc); err != nil {
		return nil, fmt.Errorf("invalid SAMLResponse XML: %w", err)
	}
	if code := strings.TrimSpace(doc.Status.StatusCode.Value); code != "" && !strings.HasSuffix(code, ":Success") {
		return nil, fmt.Errorf("saml authentication failed with status %s", code)
	}
	now := time.Now().UTC()
	if nb := strings.TrimSpace(doc.Assertion.Conditions.NotBefore); nb != "" {
		if t, err := time.Parse(time.RFC3339, nb); err == nil && now.Add(5*time.Minute).Before(t) {
			return nil, fmt.Errorf("saml assertion not yet valid")
		}
	}
	if noa := strings.TrimSpace(doc.Assertion.Conditions.NotOnOrAfter); noa != "" {
		if t, err := time.Parse(time.RFC3339, noa); err == nil && now.Add(-5*time.Minute).After(t) {
			return nil, fmt.Errorf("saml assertion expired")
		}
	}
	profile := map[string]any{}
	if nameID := strings.TrimSpace(doc.Assertion.Subject.NameID); nameID != "" {
		profile["sub"] = nameID
		profile["email"] = nameID
	}
	for _, attr := range doc.Assertion.AttributeStatement.Attributes {
		if len(attr.Values) == 0 {
			continue
		}
		if len(attr.Values) == 1 {
			profile[attr.Name] = strings.TrimSpace(attr.Values[0])
		} else {
			vals := make([]any, 0, len(attr.Values))
			for _, v := range attr.Values {
				vals = append(vals, strings.TrimSpace(v))
			}
			profile[attr.Name] = vals
		}
	}
	return profile, nil
}

type xmlDSig struct {
	SignedInfo struct {
		SignatureMethod struct {
			Algorithm string `xml:"Algorithm,attr"`
		} `xml:"SignatureMethod"`
		Reference struct {
			URI          string `xml:"URI,attr"`
			DigestMethod struct {
				Algorithm string `xml:"Algorithm,attr"`
			} `xml:"DigestMethod"`
			DigestValue string `xml:"DigestValue"`
		} `xml:"Reference"`
	} `xml:"SignedInfo"`
	SignatureValue string `xml:"SignatureValue"`
	KeyInfo        struct {
		X509Data struct {
			X509Certificate string `xml:"X509Certificate"`
		} `xml:"X509Data"`
	} `xml:"KeyInfo"`
}

var (
	reSignedInfoBlock = regexp.MustCompile(`(?s)<(?:[a-zA-Z0-9_-]+:)?SignedInfo\b[^>]*>.*?</(?:[a-zA-Z0-9_-]+:)?SignedInfo>`)
	reSignatureBlock  = regexp.MustCompile(`(?s)<(?:[a-zA-Z0-9_-]+:)?Signature\b[^>]*>.*?</(?:[a-zA-Z0-9_-]+:)?Signature>`)
)

func parseX509CertPEMOrB64(raw string) (*x509.Certificate, error) {
	trimmed := strings.TrimSpace(raw)
	if block, _ := pem.Decode([]byte(trimmed)); block != nil {
		return x509.ParseCertificate(block.Bytes)
	}
	der, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(trimmed, "\r", ""), "\n", ""))
	if err != nil {
		return nil, fmt.Errorf("invalid IdP certificate encoding")
	}
	return x509.ParseCertificate(der)
}

func hashAlgFromURI(uri string) (crypto.Hash, func() hash.Hash, error) {
	switch {
	case strings.HasSuffix(uri, "sha256"), strings.HasSuffix(uri, "rsa-sha256"), strings.HasSuffix(uri, "ecdsa-sha256"):
		return crypto.SHA256, sha256.New, nil
	case strings.HasSuffix(uri, "sha512"), strings.HasSuffix(uri, "rsa-sha512"), strings.HasSuffix(uri, "ecdsa-sha512"):
		return crypto.SHA512, sha512.New, nil
	case strings.HasSuffix(uri, "sha1"), strings.HasSuffix(uri, "rsa-sha1"):
		return crypto.SHA1, sha1.New, nil
	default:
		return 0, nil, fmt.Errorf("unsupported signature/digest algorithm: %s", uri)
	}
}

// verifySAMLResponseSignature verifies the XMLDSig signature on a decoded SAMLResponse against the IdP X.509 certificate.
func verifySAMLResponseSignature(xmlBytes []byte, idpCertPEM string) error {
	cert, err := parseX509CertPEMOrB64(idpCertPEM)
	if err != nil {
		return fmt.Errorf("invalid configured IdP certificate: %w", err)
	}
	sigRaw := reSignatureBlock.Find(xmlBytes)
	if len(sigRaw) == 0 {
		return fmt.Errorf("missing XML Signature element")
	}
	var sig xmlDSig
	if err := xml.Unmarshal(sigRaw, &sig); err != nil {
		return fmt.Errorf("malformed XML Signature: %w", err)
	}
	if embedded := strings.TrimSpace(sig.KeyInfo.X509Data.X509Certificate); embedded != "" {
		embeddedCert, err := parseX509CertPEMOrB64(embedded)
		if err != nil || !bytes.Equal(embeddedCert.Raw, cert.Raw) {
			return fmt.Errorf("embedded X509Certificate does not match configured IdP certificate")
		}
	}
	signedInfoRaw := reSignedInfoBlock.Find(sigRaw)
	if len(signedInfoRaw) == 0 {
		return fmt.Errorf("missing SignedInfo element")
	}
	sigValB64 := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, sig.SignatureValue)
	sigBytes, err := base64.StdEncoding.DecodeString(sigValB64)
	if err != nil {
		return fmt.Errorf("invalid base64 SignatureValue")
	}
	hashAlg, newHash, err := hashAlgFromURI(sig.SignedInfo.SignatureMethod.Algorithm)
	if err != nil {
		return err
	}
	h := newHash()
	h.Write(signedInfoRaw)
	digest := h.Sum(nil)

	switch pub := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(pub, hashAlg, digest, sigBytes); err != nil {
			return fmt.Errorf("RSA signature mismatch")
		}
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(pub, digest, sigBytes) {
			return fmt.Errorf("ECDSA signature mismatch")
		}
	default:
		return fmt.Errorf("unsupported IdP public key type %T", cert.PublicKey)
	}

	if dv := strings.TrimSpace(sig.SignedInfo.Reference.DigestValue); dv != "" && sig.SignedInfo.Reference.DigestMethod.Algorithm != "" {
		_, refHash, err := hashAlgFromURI(sig.SignedInfo.Reference.DigestMethod.Algorithm)
		if err != nil {
			return err
		}
		canonicalDoc := reSignatureBlock.ReplaceAll(xmlBytes, nil)
		rh := refHash()
		rh.Write(canonicalDoc)
		if base64.StdEncoding.EncodeToString(rh.Sum(nil)) != dv {
			return fmt.Errorf("XML Reference DigestValue mismatch")
		}
	}
	return nil
}

func exchangeOAuthCode(prov *domain.OAuthProvider, code, redirectURI, verifier string) (string, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", prov.ClientID)
	if prov.ClientSecret != "" {
		form.Set("client_secret", prov.ClientSecret)
	}
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}

	req, err := http.NewRequest(http.MethodPost, prov.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", err
	}
	if tokenResp.AccessToken == "" {
		return "", fmt.Errorf("missing access_token (%s)", tokenResp.Error)
	}
	return tokenResp.AccessToken, nil
}

func fetchOAuthUserinfo(userinfoURL, accessToken string) (map[string]any, error) {
	req, err := http.NewRequest(http.MethodGet, userinfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	return data, nil
}

func extractClaimString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if v, ok := lookupDotPath(m, k); ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" && s != "<nil>" {
				return s
			}
		}
	}
	return ""
}

func extractClaimStrings(m map[string]any, path string) []string {
	v, ok := lookupDotPath(m, strings.TrimSpace(path))
	if !ok || v == nil {
		return nil
	}
	switch val := v.(type) {
	case string:
		var out []string
		for _, part := range strings.Split(val, ",") {
			if s := strings.TrimSpace(part); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s := strings.TrimSpace(fmt.Sprint(item)); s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func hasClaimValue(m map[string]any, path, target string) bool {
	v, ok := lookupDotPath(m, path)
	if !ok || v == nil {
		return false
	}
	switch val := v.(type) {
	case string:
		return strings.EqualFold(strings.TrimSpace(val), target)
	case []any:
		for _, item := range val {
			if strings.EqualFold(strings.TrimSpace(fmt.Sprint(item)), target) {
				return true
			}
		}
	}
	return false
}

func lookupDotPath(m map[string]any, path string) (any, bool) {
	curr := any(m)
	for _, seg := range strings.Split(path, ".") {
		obj, ok := curr.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := obj[seg]
		if !exists {
			return nil, false
		}
		curr = next
	}
	return curr, true
}

func firstForwardedValue(raw string) string {
	if raw == "" {
		return ""
	}
	first, _, _ := strings.Cut(raw, ",")
	return strings.TrimSpace(first)
}
