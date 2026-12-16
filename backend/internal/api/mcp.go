package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/report"
	"github.com/undie/undie/internal/store"
)

func (s *Server) baseExternalURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(firstForwardedValue(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	host := firstForwardedValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	return scheme + "://" + host + s.webContext
}

// handleMCPAuthServerMetadata serves RFC 8414 OAuth 2.0 Authorization Server Metadata for MCP clients.
func (s *Server) handleMCPAuthServerMetadata(ctx *web.Ctx) error {
	base := s.baseExternalURL(ctx.Req().ToHttp())
	ctx.Res().JSON(map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/api/authentication/oauth/start",
		"token_endpoint":                        base + "/api/mcp/token",
		"registration_endpoint":                 base + "/api/mcp/register",
		"scopes_supported":                      []string{"scan", "read", "admin"},
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "client_credentials"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
	return nil
}

// handleMCPClientRegister implements RFC 7591 dynamic client registration for MCP clients.
func (s *Server) handleMCPClientRegister(ctx *web.Ctx) error {
	var req struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	_ = json.NewDecoder(ctx.Req().Body).Decode(&req)
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	clientID := "mcp_" + hex.EncodeToString(buf)
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{
		"client_id":                  clientID,
		"client_name":                req.ClientName,
		"redirect_uris":              req.RedirectURIs,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "client_credentials"},
		"scope":                      "read scan",
	})
	return nil
}

// handleMCPToken issues a short-lived Bearer JWT for authenticated MCP clients.
func (s *Server) handleMCPToken(ctx *web.Ctx) error {
	u := currentUser(ctx)
	if u == nil {
		ctx.Res().Status(http.StatusUnauthorized).JSON(map[string]any{"error": "authentication required to mint MCP token"})
		return nil
	}
	tok, err := auth.SignSession(s.authSecret, auth.SessionClaims{
		UserID: u.ID,
		Login:  u.Login,
		Role:   u.Role,
		Exp:    time.Now().Add(1 * time.Hour).Unix(),
	})
	if err != nil {
		return err
	}
	ctx.Res().JSON(map[string]any{
		"access_token": tok,
		"token_type":   "Bearer",
		"expires_in":   3600,
		"scope":        "read scan",
	})
	return nil
}

type mcpRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// handleMCPRPC serves MCP JSON-RPC 2.0 requests (initialize, tools/list, tools/call).
func (s *Server) handleMCPRPC(ctx *web.Ctx) error {
	var req mcpRPCRequest
	if err := json.NewDecoder(ctx.Req().Body).Decode(&req); err != nil {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      nil,
			"error":   map[string]any{"code": -32700, "message": "parse error"},
		})
		return nil
	}
	if req.JSONRPC == "" {
		req.JSONRPC = "2.0"
	}

	switch req.Method {
	case "initialize":
		ctx.Res().JSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "undie-mcp", "version": "1.0.0"},
			},
		})
	case "notifications/initialized":
		ctx.Res().Status(http.StatusNoContent)
	case "tools/list":
		ctx.Res().JSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"tools": []map[string]any{
					{
						"name":        "list_projects",
						"description": "List Undie projects with optional search query",
						"inputSchema": map[string]any{
							"type":       "object",
							"properties": map[string]any{"query": map[string]any{"type": "string"}},
						},
					},
					{
						"name":        "search_issues",
						"description": "Search code quality, security, and architecture issues for a project",
						"inputSchema": map[string]any{
							"type":       "object",
							"properties": map[string]any{"project": map[string]any{"type": "string"}, "severity": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"}},
						},
					},
					{
						"name":        "get_quality_gate_status",
						"description": "Get project overview, measures, and Quality Gate status",
						"inputSchema": map[string]any{
							"type":       "object",
							"required":   []string{"project"},
							"properties": map[string]any{"project": map[string]any{"type": "string"}, "branch": map[string]any{"type": "string"}},
						},
					},
					{
						"name":        "get_cwe_top25",
						"description": "Get CWE Top 25 (2025) compliance report for a project",
						"inputSchema": map[string]any{
							"type":       "object",
							"required":   []string{"project"},
							"properties": map[string]any{"project": map[string]any{"type": "string"}, "branch": map[string]any{"type": "string"}},
						},
					},
				},
			},
		})
	case "tools/call":
		var call struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			ctx.Res().JSON(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": "invalid params"}})
			return nil
		}
		payload, errMsg := s.execMCPTool(ctx, call.Name, call.Arguments)
		if errMsg != "" {
			ctx.Res().JSON(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": errMsg}},
				},
			})
			return nil
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		ctx.Res().JSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(raw)}},
			},
		})
	default:
		ctx.Res().JSON(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": -32601, "message": "method not found: " + req.Method},
		})
	}
	return nil
}

func (s *Server) execMCPTool(ctx *web.Ctx, name string, args map[string]any) (any, string) {
	strArg := func(k string) string {
		if v, ok := args[k].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	switch name {
	case "list_projects":
		items, err := s.store.ListProjectsForUser(ctx, currentUser(ctx), strArg("query"), "")
		if err != nil {
			return nil, err.Error()
		}
		return items, ""
	case "search_issues":
		proj := strArg("project")
		if proj != "" {
			allowed, err := s.store.CanAccessProject(ctx, currentUser(ctx), proj, "browse")
			if err != nil || !allowed {
				return nil, "forbidden"
			}
		}
		items, total, err := s.store.SearchIssues(ctx, store.IssueFilter{
			ProjectKey: proj,
			Severities: splitCSV(strArg("severity")),
			Statuses:   splitCSV(strArg("status")),
			Limit:      25,
		})
		if err != nil {
			return nil, err.Error()
		}
		return map[string]any{"issues": items, "total": total}, ""
	case "get_quality_gate_status":
		proj := strArg("project")
		if proj == "" {
			return nil, "project is required"
		}
		if allowed, err := s.store.CanAccessProject(ctx, currentUser(ctx), proj, "browse"); err != nil || !allowed {
			return nil, "forbidden"
		}
		p, err := s.store.GetProjectByKey(ctx, proj)
		if err != nil {
			return nil, err.Error()
		}
		branches, err := s.store.ListProjectBranches(ctx, proj)
		if err != nil {
			return nil, err.Error()
		}
		return map[string]any{"project": p, "branches": branches}, ""
	case "get_cwe_top25":
		proj := strArg("project")
		if proj == "" {
			return nil, "project is required"
		}
		if allowed, err := s.store.CanAccessProject(ctx, currentUser(ctx), proj, "browse"); err != nil || !allowed {
			return nil, "forbidden"
		}
		ic, sc, br, err := s.store.GetCWETop25Counts(ctx, proj, strArg("branch"))
		if err != nil {
			return nil, err.Error()
		}
		return report.BuildCWETop25Report(proj, br, ic, sc), ""
	default:
		return nil, "unknown tool: " + name
	}
}
