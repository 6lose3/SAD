package server

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/campus"
	"sad/mcp/internal/httpx"
)

func rawJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func oauthError(w http.ResponseWriter, status int, code string) {
	rawJSON(w, status, map[string]string{"error": code})
}
func validRedirect(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())))
}
func (s *Server) oauthRoutes(mux *http.ServeMux) {
	origin := s.config.PublicOrigin
	metadata := func(w http.ResponseWriter, r *http.Request) {
		scopes := make([]string, len(campus.Tools))
		for i, t := range campus.Tools {
			scopes[i] = t.Name
		}
		rawJSON(w, 200, map[string]any{"issuer": origin, "authorization_endpoint": origin + "/oauth/authorize", "token_endpoint": origin + "/oauth/token", "registration_endpoint": origin + "/oauth/register", "revocation_endpoint": origin + "/oauth/revoke", "response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code"}, "code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"}, "scopes_supported": scopes})
	}
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", metadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server/mcp", metadata)
	protected := func(w http.ResponseWriter, r *http.Request) {
		rawJSON(w, 200, map[string]any{"resource": origin + "/mcp", "authorization_servers": []string{origin}, "bearer_methods_supported": []string{"header"}})
	}
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", protected)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", protected)
	mux.HandleFunc("POST /oauth/register", s.registerClient)
	mux.HandleFunc("GET /oauth/authorize", s.beginAuthorization)
	mux.HandleFunc("POST /oauth/token", s.exchangeCode)
	mux.HandleFunc("POST /oauth/revoke", s.revokeOAuth)
	mux.HandleFunc("POST /internal/oauth/request", s.service(s.authorizationRequest))
	mux.HandleFunc("POST /internal/oauth/approve", s.service(s.approveAuthorization))
}
func (s *Server) registerClient(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name          string   `json:"client_name"`
		Redirects     []string `json:"redirect_uris"`
		AuthMethod    string   `json:"token_endpoint_auth_method"`
		GrantTypes    []string `json:"grant_types"`
		ResponseTypes []string `json:"response_types"`
	}
	if !httpx.Decode(w, r, &in, 16<<10) {
		return
	}
	if in.Name == "" || len(in.Name) > 200 || len(in.Redirects) == 0 || len(in.Redirects) > 10 || (in.AuthMethod != "" && in.AuthMethod != "none") {
		oauthError(w, 400, "invalid_client_metadata")
		return
	}
	for _, v := range in.Redirects {
		if !validRedirect(v) {
			oauthError(w, 400, "invalid_redirect_uri")
			return
		}
	}
	for _, v := range in.GrantTypes {
		if v != "authorization_code" {
			oauthError(w, 400, "invalid_client_metadata")
			return
		}
	}
	for _, v := range in.ResponseTypes {
		if v != "code" {
			oauthError(w, 400, "invalid_client_metadata")
			return
		}
	}
	c, err := s.config.Auth.Register(in.Name, in.Redirects)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rawJSON(w, 201, c)
}

var challengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
var verifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

func (s *Server) beginAuthorization(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := s.config.Auth.Client(q.Get("client_id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			oauthError(w, 400, "invalid_client")
		} else {
			s.fail(w, r, err)
		}
		return
	}
	redirect := q.Get("redirect_uri")
	if !contains(c.Redirects, redirect) {
		oauthError(w, 400, "invalid_redirect_uri")
		return
	}
	if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || !challengePattern.MatchString(q.Get("code_challenge")) {
		oauthError(w, 400, "invalid_request")
		return
	}
	if q.Get("resource") != s.config.PublicOrigin+"/mcp" {
		oauthError(w, 400, "invalid_target")
		return
	}
	scope := strings.Fields(q.Get("scope"))
	if len(scope) == 0 {
		for _, t := range campus.Tools {
			scope = append(scope, t.Name)
		}
	}
	for _, v := range scope {
		if err := campus.Validate(v, campus.Arguments{}); err != nil && v != "tongji_timetable" {
			oauthError(w, 400, "invalid_scope")
			return
		}
	}
	if len(q.Get("state")) > 2048 {
		oauthError(w, 400, "invalid_request")
		return
	}
	id, err := s.config.Auth.NewRequest(auth.Request{ClientID: c.ID, Redirect: redirect, Scope: strings.Join(scope, " "), Resource: q.Get("resource"), State: q.Get("state"), Challenge: q.Get("code_challenge")})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, s.config.PublicOrigin+"/?oauth_request="+url.QueryEscape(id), http.StatusFound)
}
func (s *Server) authorizationRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"requestId"`
	}
	if !httpx.Decode(w, r, &in, 1024) {
		return
	}
	v, err := s.config.Auth.Request(in.ID)
	if err != nil {
		s.fail(w, r, httpx.NewFault(400, "OAUTH_REQUEST_EXPIRED", "授权请求已失效"))
		return
	}
	c, err := s.config.Auth.Client(v.ClientID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, map[string]any{"requestId": v.ID, "clientName": c.Name, "redirectUri": v.Redirect, "scope": strings.Fields(v.Scope), "expiresAt": v.Expires})
}
func (s *Server) approveAuthorization(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID      string `json:"requestId"`
		UserID  string `json:"userId"`
		Approve bool   `json:"approve"`
	}
	if !httpx.Decode(w, r, &in, 2048) {
		return
	}
	if in.UserID == "" || len(in.UserID) > 128 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "用户身份无效"))
		return
	}
	v, code, err := s.config.Auth.Approve(in.ID, in.UserID, in.Approve)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.fail(w, r, httpx.NewFault(400, "OAUTH_REQUEST_EXPIRED", "授权请求已失效"))
		} else {
			s.fail(w, r, err)
		}
		return
	}
	target, _ := url.Parse(v.Redirect)
	q := target.Query()
	if in.Approve {
		q.Set("code", code)
	} else {
		q.Set("error", "access_denied")
	}
	if v.State != "" {
		q.Set("state", v.State)
	}
	target.RawQuery = q.Encode()
	httpx.JSON(w, r, map[string]string{"redirect": target.String()})
}
func (s *Server) exchangeCode(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		oauthError(w, 400, "invalid_request")
		return
	}
	q := r.PostForm
	if q.Get("grant_type") != "authorization_code" {
		oauthError(w, 400, "unsupported_grant_type")
		return
	}
	verifier := q.Get("code_verifier")
	if !verifierPattern.MatchString(verifier) {
		oauthError(w, 400, "invalid_grant")
		return
	}
	h := sha256.Sum256([]byte(verifier))
	token, g, err := s.config.Auth.Exchange(q.Get("code"), q.Get("client_id"), q.Get("redirect_uri"), base64.RawURLEncoding.EncodeToString(h[:]), q.Get("resource"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || err.Error() == "invalid PKCE" {
			oauthError(w, 400, "invalid_grant")
		} else {
			s.fail(w, r, err)
		}
		return
	}
	rawJSON(w, 200, map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": g.Expires - time.Now().Unix(), "scope": g.Scope})
}
func (s *Server) revokeOAuth(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		oauthError(w, 400, "invalid_request")
		return
	}
	if err := s.config.Auth.Revoke(r.PostForm.Get("token"), r.PostForm.Get("client_id")); err != nil {
		s.fail(w, r, err)
		return
	}
	rawJSON(w, 200, map[string]any{})
}
