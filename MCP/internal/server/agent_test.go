package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/campus"
	"sad/mcp/internal/httpx"
)

func TestAgentGrantScopesAndLazyCampusConnection(t *testing.T) {
	store, err := auth.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, key, err := store.CreateKey("fictional-be", nil)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{PublicOrigin: "https://site.test", Auth: store, ServiceKey: key}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.connections = campus.NewConnections(&fictionalCampus{})
	s.services = newServiceTools(serviceTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Hostname() != "news.tongji.edu.cn" || req.URL.Path != "/tjyw1.htm" || req.Header.Get("Authorization") != "" {
			t.Error("unexpected public news request")
		}
		page := `<div class="main-left"><a href="/info/1002/1.htm" title="Fictional news"><i>2026-12-10</i></a></div>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(page)), Request: req}, nil
	}))
	var callbacks atomic.Int32
	var campusConfigured atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callbacks.Add(1)
		var input struct{ UserID string }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.UserID != "fictional-user" || r.Header.Get("X-SAD-Service-Key") != key {
			t.Error("callback must use the Agent grant's user")
			w.WriteHeader(400)
			return
		}
		if !campusConfigured.Load() {
			httpx.Fail(w, r, httpx.NewFault(409, "CAMPUS_NOT_CONFIGURED", "fictional missing campus password"))
			return
		}
		if _, err := s.connections.Connect(r.Context(), input.UserID, "20990001", "fictional-password"); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, map[string]bool{"ready": true})
	}))
	defer backend.Close()
	s.config.BackendURL = backend.URL
	handler := s.Handler()
	issue := func(credential string, services []string, want int) string {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"userId": "fictional-user", "services": services})
		request := httptest.NewRequest(http.MethodPost, "/internal/agent/grants", bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-SAD-Service-Key", credential)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("grant HTTP %d, want %d: %s", response.Code, want, response.Body.String())
		}
		var result struct{ Data struct{ Token string } }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data.Token
	}
	issue("", []string{"news"}, 401)
	issue(key, []string{"*"}, 400)
	issue(key, []string{"news", "news"}, 400)
	token := issue(key, []string{"academic", "news"}, 200)
	svc := httptest.NewServer(handler)
	defer svc.Close()
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "fictional-agent", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: svc.URL + "/mcp", HTTPClient: &http.Client{Transport: tokenTransport{token}},
		MaxRetries: -1, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	catalog, err := session.ListTools(ctx, nil)
	if err != nil || len(catalog.Tools) != len(campus.Tools)+1 || callbacks.Load() != 0 {
		t.Fatalf("catalog without campus login = %+v, error = %v", catalog, err)
	}
	for _, tool := range catalog.Tools {
		if tool.Name != "tongji_news_before" && !contains(s.toolScopes(false)[:len(campus.Tools)], tool.Name) {
			t.Fatalf("disabled tool in Agent list: %s", tool.Name)
		}
	}
	if result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "tongji_canvas_todos"}); err == nil && !result.IsError {
		t.Fatal("disabled tool must be denied")
	}
	call := func(name string, args any, failed bool, expected string) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		data, _ := json.Marshal(result)
		if err != nil || result.IsError != failed || !strings.Contains(string(data), expected) {
			t.Fatalf("%s response should include %s: %s, error %v", name, expected, data, err)
		}
	}
	call("tongji_news_before", map[string]string{"before": "2026-12-09"}, false, "Fictional news")
	if callbacks.Load() != 0 {
		t.Fatal("public news and denied tools must not request a campus session")
	}
	call("tongji_grades", nil, true, "CAMPUS_NOT_CONFIGURED")
	campusConfigured.Store(true)
	call("tongji_grades", nil, false, "20990001")
	call("tongji_grades", nil, false, "20990001")
	if callbacks.Load() != 2 {
		t.Fatal("only actual protected calls should open a connection, then reuse it")
	}
	s.cleanupAgentGrants(time.Now().Add(agentGrantTTL))
	if _, _, _, err := s.authorize(token); err == nil || !strings.Contains(err.Error(), "AGENT_GRANT_EXPIRED") {
		t.Fatalf("expired Agent grant still works: %v", err)
	}
}
