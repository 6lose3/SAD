package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/campus"
	"sad/mcp/internal/httpx"
	"sad/mcp/internal/tongji"
)

type fictionalCampus struct {
	captcha bool
	queries int
}

func (c *fictionalCampus) Login(_ context.Context, id, password string) (*tongji.Client, error) {
	if c.captcha {
		return nil, httpx.NewFault(409, "CAPTCHA_REQUIRED", "fictional captcha")
	}
	return &tongji.Client{Session: tongji.Session{UID: id}}, nil
}
func (c *fictionalCampus) Query(_ context.Context, client *tongji.Client, _ string, _ campus.Arguments) (any, error) {
	c.queries++
	return map[string]string{"studentId": client.Session.UID}, nil
}

type tokenTransport struct{ token string }

func (t tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	v := r.Clone(r.Context())
	v.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(v)
}
func TestOAuthAndConnectionBoundary(t *testing.T) {
	store, err := auth.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, key, err := store.CreateKey("fictional-be", nil)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{PublicOrigin: "https://site.test", Auth: store}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	upstream := &fictionalCampus{}
	s.connections = campus.NewConnections(upstream)
	handler := s.Handler()
	request := func(method, path, credential string, body any) *httptest.ResponseRecorder {
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(path, "/internal/connections") || strings.HasPrefix(path, "/internal/oauth") {
			r.Header.Set("X-SAD-Service-Key", credential)
		} else {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, r)
		return rr
	}
	want := func(rr *httptest.ResponseRecorder, code int) {
		t.Helper()
		if rr.Code != code {
			t.Fatalf("HTTP %d want %d: %s", rr.Code, code, rr.Body.String())
		}
	}
	payload := map[string]string{"userId": "user-a", "studentId": "20990001", "password": "fictional-password"}
	want(request("POST", "/internal/connections", "wrong", payload), 401)
	upstream.captcha = true
	rr := request("POST", "/internal/connections", key, payload)
	want(rr, 409)
	if !strings.Contains(rr.Body.String(), "CAPTCHA_REQUIRED") || strings.Contains(rr.Body.String(), "token") {
		t.Fatal("captcha must fail before token issuance")
	}
	upstream.captcha = false
	rr = request("POST", "/internal/connections", key, payload)
	want(rr, 200)
	var connected struct{ Data campus.Connection }
	if err := json.Unmarshal(rr.Body.Bytes(), &connected); err != nil {
		t.Fatal(err)
	}
	want(request("POST", "/internal/tools/tongji_grades", key, map[string]any{}), 401)
	rr = request("POST", "/internal/tools/tongji_grades", connected.Data.Token, map[string]any{})
	want(rr, 200)
	if !strings.Contains(rr.Body.String(), "20990001") {
		t.Fatal("identity must come from credential")
	}
	want(request("POST", "/internal/tools/tongji_grades", connected.Data.Token, map[string]any{"studentId": "20990002"}), 400)
	registered := request("POST", "/oauth/register", "", map[string]any{"client_name": "Fictional client", "redirect_uris": []string{"http://127.0.0.1/callback"}})
	want(registered, 201)
	var client auth.Client
	if err := json.Unmarshal(registered.Body.Bytes(), &client); err != nil {
		t.Fatal(err)
	}
	verifier := strings.Repeat("v", 43)
	h := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {client.ID}, "redirect_uri": {client.Redirects[0]}, "response_type": {"code"}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(h[:])}, "resource": {"https://site.test/mcp"}, "scope": {"tongji_grades"}, "state": {"fictional-state"}}
	bad := q.Encode()
	want(request("GET", "/oauth/authorize?"+strings.Replace(bad, "S256", "plain", 1), "", nil), 400)
	rr = request("GET", "/oauth/authorize?"+q.Encode(), "", nil)
	want(rr, 302)
	location, _ := url.Parse(rr.Header().Get("Location"))
	id := location.Query().Get("oauth_request")
	rr = request("POST", "/internal/oauth/approve", key, map[string]any{"requestId": id, "userId": "user-a", "approve": true})
	want(rr, 200)
	var approval struct{ Data struct{ Redirect string } }
	_ = json.Unmarshal(rr.Body.Bytes(), &approval)
	callback, _ := url.Parse(approval.Data.Redirect)
	if callback.Query().Get("state") != "fictional-state" {
		t.Fatal("OAuth state lost")
	}
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {client.ID}, "redirect_uri": {client.Redirects[0]}, "code": {callback.Query().Get("code")}, "code_verifier": {verifier}, "resource": {"https://site.test/mcp"}}
	exchange := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, r)
		return rr
	}
	rr = exchange()
	want(rr, 200)
	var token struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &token)
	if token.Access == "" || token.Refresh != "" {
		t.Fatal("OAuth should issue only an access token")
	}
	want(exchange(), 400)
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 200)
	want(request("POST", "/internal/tools/tongji_calendars", token.Access, map[string]any{}), 403)
	// Test the actual MCP transport, including authentication and tool invocation.
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	cli := mcp.NewClient(&mcp.Implementation{Name: "fictional-test", Version: "1"}, nil)
	session, err := cli.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL + "/mcp", HTTPClient: &http.Client{Transport: tokenTransport{token.Access}}, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "tongji_grades", Arguments: map[string]any{}})
	if err != nil || result.IsError {
		t.Fatalf("MCP tool failed: %v %v", result, err)
	}
	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "tongji_mail_send", Arguments: map[string]string{
		"to": "recipient@example.test", "subject": "Fictional subject", "content": "Fictional message",
	}})
	if err != nil || !result.IsError || len(result.Content) != 1 {
		t.Fatalf("a grades-only grant must deny mail sending: %v %v", result, err)
	}
	denial, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(denial.Text, "INSUFFICIENT_SCOPE") {
		t.Fatalf("expected an OAuth scope error, got %v", result.Content)
	}
	s.connections = campus.NewConnections(upstream)
	want(request("POST", "/internal/tools/tongji_grades", connected.Data.Token, map[string]any{}), 401)
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 409)
	var callbacks atomic.Int32
	var callbackCaptcha atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callbacks.Add(1)
		if r.Method != "POST" || r.URL.Path != "/internal/campus/ensure" || r.Header.Get("X-SAD-Service-Key") != key {
			t.Error("unexpected backend callback")
			w.WriteHeader(401)
			return
		}
		var input struct{ UserID string }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.UserID != "user-a" {
			t.Error("callback must use identity from the OAuth grant")
			w.WriteHeader(400)
			return
		}
		if callbackCaptcha.Load() {
			httpx.Fail(w, r, httpx.NewFault(409, "CAPTCHA_REQUIRED", "fictional captcha"))
			return
		}
		if _, err := s.connections.Connect(r.Context(), input.UserID, "20990001", "fictional-password"); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, map[string]bool{"ready": true})
	}))
	defer backend.Close()
	s.config.BackendURL, s.config.ServiceKey = backend.URL, key
	want(request("POST", "/internal/tools/tongji_calendars", token.Access, map[string]any{}), 403)
	if callbacks.Load() != 0 {
		t.Fatal("scope denial must happen before contacting BE")
	}
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 200)
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 200)
	if callbacks.Load() != 1 {
		t.Fatal("OAuth must rebuild a missing connection once and reuse it")
	}
	s.connections.Revoke("user-a")
	callbackCaptcha.Store(true)
	queries := upstream.queries
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 409)
	if callbacks.Load() != 2 || upstream.queries != queries {
		t.Fatal("captcha must fail without retrying or executing the query")
	}
	callbackCaptcha.Store(false)
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 200)
	if err := store.Revoke(token.Access, client.ID); err != nil {
		t.Fatal(err)
	}
	want(request("POST", "/internal/tools/tongji_grades", token.Access, map[string]any{}), 401)
	if callbacks.Load() != 3 {
		t.Fatal("revoked OAuth must not trigger a connection callback")
	}
}
