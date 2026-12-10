package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/be/internal/agent"
	"sad/be/internal/campus"
	"sad/be/internal/store"
)

type mcpGrantTransport struct{ token string }

func (t mcpGrantTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	request := r.Clone(r.Context())
	request.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(request)
}

// This test uses the real MCP executable, the real BE auth handler and a fictional
// model response. It never connects to a model provider or a Tongji service.
func TestSiteAccountMCPGeneration(t *testing.T) {
	binary := os.Getenv("SAD_TEST_MCP_BINARY")
	if binary == "" {
		t.Skip("set SAD_TEST_MCP_BINARY to the compiled MCP server")
	}
	f := setup(t)
	f.server.config.ServiceKey = strings.Repeat("fictional-service-key-", 2)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	authPath := filepath.Join(t.TempDir(), "auth.db")
	keyCommand := exec.CommandContext(ctx, binary, "-key-create", "fictional-be")
	keyCommand.Env = append(os.Environ(), "MCP_AUTH_DB="+authPath)
	keyOutput, err := keyCommand.Output()
	if err != nil {
		t.Fatal(err)
	}
	f.server.config.ServiceKey = strings.TrimSpace(strings.Split(string(keyOutput), "key=")[1])
	backend := httptest.NewServer(f.handler)
	defer backend.Close()
	command.Env = append(os.Environ(),
		"MCP_AUTH_DB="+authPath,
		"MCP_ADDR="+address,
		"PUBLIC_ORIGIN="+f.server.config.PublicOrigin,
		"BE_URL="+backend.URL,
		"MCP_SERVICE_KEY="+f.server.config.ServiceKey,
	)
	command.Stderr = io.Discard
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = command.Wait() }()
	healthClient := &http.Client{Timeout: time.Second}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		response, err := healthClient.Get("http://" + address + "/health")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("MCP server did not start")
		case <-ticker.C:
		}
	}
	rr := f.register(t, testID)
	wantStatus(t, rr, 200)
	cookie := cookieNamed(t, rr, "sad_session")
	endpoint := "http://" + address + "/mcp"
	postJSON := func(path string, input any) map[string]any {
		data, _ := json.Marshal(input)
		req, _ := http.NewRequestWithContext(ctx, "POST", "http://"+address+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-SAD-Service-Key", f.server.config.ServiceKey)
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(response.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode >= 400 {
			t.Fatalf("OAuth HTTP %d: %v", response.StatusCode, out)
		}
		return out
	}
	registered := postJSON("/oauth/register", map[string]any{"client_name": "Fictional client", "redirect_uris": []string{"http://127.0.0.1/callback"}})
	verifier := strings.Repeat("v", 43)
	hash := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {registered["client_id"].(string)}, "redirect_uri": {"http://127.0.0.1/callback"}, "response_type": {"code"}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "resource": {f.server.config.PublicOrigin + "/mcp"}}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := noRedirect.Get("http://" + address + "/oauth/authorize?" + q.Encode())
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	location, _ := url.Parse(response.Header.Get("Location"))
	approved := postJSON("/internal/oauth/approve", map[string]any{"requestId": location.Query().Get("oauth_request"), "userId": testID, "approve": true})
	callback, _ := url.Parse(approved["data"].(map[string]any)["redirect"].(string))
	response, err = http.PostForm("http://"+address+"/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {registered["client_id"].(string)}, "redirect_uri": {"http://127.0.0.1/callback"}, "code_verifier": {verifier}, "code": {callback.Query().Get("code")}, "resource": {f.server.config.PublicOrigin + "/mcp"}})
	if err != nil {
		t.Fatal(err)
	}
	var oauth struct {
		Token string `json:"access_token"`
	}
	err = json.NewDecoder(response.Body).Decode(&oauth)
	response.Body.Close()
	if err != nil || oauth.Token == "" {
		t.Fatalf("OAuth exchange failed: %v", err)
	}
	f.server.campus = campus.New(endpoint, f.server.config.ServiceKey)
	client := mcp.NewClient(&mcp.Implementation{Name: "account-integration-test", Version: "1.0.0"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: &http.Client{Transport: mcpGrantTransport{oauth.Token}, Timeout: 5 * time.Second},
		MaxRetries: -1, DisableStandaloneSSE: true,
	}
	connection, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("site account MCP handshake failed: %v", err)
	}
	defer connection.Close()
	tools, err := connection.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	toolNames := make(map[string]bool, len(tools.Tools))
	for _, tool := range tools.Tools {
		toolNames[tool.Name] = true
	}
	for _, name := range []string{"tongji_grades", "tongji_canvas_todos", "tongji_news_before", "tongji_mail_send", "tongji_library_reserve"} {
		if !toolNames[name] {
			t.Fatalf("MCP is missing %s", name)
		}
	}

	var modelCalls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/responses" {
			t.Errorf("unexpected model request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		var request struct {
			Tools  []struct{ Name string }
			Input  json.RawMessage
			Stream bool
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		call := modelCalls.Add(1)
		switch call {
		case 1:
			if len(request.Tools) != len(tools.Tools) {
				t.Errorf("default model tools = %d, want %d", len(request.Tools), len(tools.Tools))
			}
		case 2, 3:
			if len(request.Tools) != 1 || request.Tools[0].Name != "tongji_canvas_todos" {
				t.Errorf("model should only see Canvas: %+v", request.Tools)
			}
		case 4:
			if len(request.Tools) != 0 {
				t.Error("all services disabled must produce a text-only model request")
			}
		}
		if !request.Stream {
			t.Error("model request must enable streaming")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		writeEvents := func(events ...string) {
			for _, event := range events {
				_, _ = fmt.Fprintf(w, "data: %s\n\n", event)
				w.(http.Flusher).Flush()
			}
		}
		if call == 2 {
			writeEvents(
				`{"type":"response.created","response":{"id":"resp_fictional","status":"in_progress"}}`,
				`{"type":"response.output_item.added","output_index":0,"item":{"id":"fictional_tool","type":"function_call","call_id":"fictional_call","name":"tongji_canvas_todos","arguments":"","status":"in_progress"}}`,
				`{"type":"response.function_call_arguments.delta","output_index":0,"item_id":"fictional_tool","delta":"{}"}`,
				`{"type":"response.output_item.done","output_index":0,"item":{"id":"fictional_tool","type":"function_call","call_id":"fictional_call","name":"tongji_canvas_todos","arguments":"{}","status":"completed"}}`,
				`{"type":"response.completed","response":{"id":"resp_fictional","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
			)
			return
		}
		if call == 3 && !strings.Contains(string(request.Input), "CAMPUS_NOT_CONFIGURED") {
			t.Error("missing campus password should reach the model as a tool error")
		}
		writeEvents(
			`{"type":"response.created","response":{"id":"resp_fictional","status":"in_progress"}}`,
			`{"type":"response.output_item.added","output_index":0,"item":{"id":"msg_fictional","type":"message","role":"assistant","status":"in_progress","content":[]}}`,
			`{"type":"response.content_part.added","item_id":"msg_fictional","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`,
			`{"type":"response.output_text.delta","item_id":"msg_fictional","output_index":0,"content_index":0,"delta":"Fictional local "}`,
			`{"type":"response.output_text.delta","item_id":"msg_fictional","output_index":0,"content_index":0,"delta":"test reply."}`,
			`{"type":"response.completed","response":{"id":"resp_fictional","status":"completed","model":"fictional-model","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
		)
	}))
	defer model.Close()
	runner, err := agent.New(ctx, agent.Config{MCPURL: endpoint, ModelURL: model.URL + "/v1", ModelKey: "fictional-model-key", ModelName: "fictional-model"})
	if err != nil {
		t.Fatal(err)
	}
	f.server.agent = runner
	rr = f.request("POST", "/api/conversations", map[string]string{"title": "Fictional MCP regression test"}, cookie)
	wantStatus(t, rr, 200)
	var created struct{ Data store.Conversation }
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rr = f.request("POST", "/api/conversations/"+created.Data.ID+"/runs", map[string]string{"content": "A fictional greeting for a local test."}, cookie)
	wantStatus(t, rr, 200)
	if !strings.Contains(rr.Body.String(), `"type":"done"`) || !strings.Contains(rr.Body.String(), "Fictional local test reply.") || strings.Contains(rr.Body.String(), `"type":"error"`) {
		t.Fatalf("generation did not complete: %s", rr.Body.String())
	}
	if strings.Count(rr.Body.String(), `"type":"message_delta"`) != 2 {
		t.Fatalf("expected two streamed text deltas: %s", rr.Body.String())
	}
	var replies []store.Message
	if err := f.db.NewSelect().Model(&replies).Where("conversation_id = ?", created.Data.ID).Where("role = ?", "assistant").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(replies) != 1 || replies[0].Content != "Fictional local test reply." {
		t.Fatalf("expected one complete persisted reply, got %+v", replies)
	}
	if modelCalls.Load() != 1 || f.campus.begins != 0 {
		t.Fatal("generation must use the local fake model without connecting to Tongji")
	}
	var status string
	if err := f.db.NewRaw("SELECT status FROM conversation_runs WHERE conversation_id = ?", created.Data.ID).Scan(ctx, &status); err != nil {
		t.Fatal(err)
	}
	if status != "completed" {
		t.Fatalf("stored run status is %s", status)
	}
	for _, id := range []string{"academic", "mail", "news", "library"} {
		wantStatus(t, f.request("PUT", "/api/settings/agent-services/"+id, map[string]bool{"enabled": false}, cookie), 200)
	}
	rr = f.request("POST", "/api/conversations/"+created.Data.ID+"/runs", map[string]string{"content": "Fictional Canvas lookup."}, cookie)
	wantStatus(t, rr, 200)
	if !strings.Contains(rr.Body.String(), `"type":"tool_result"`) ||
		!strings.Contains(rr.Body.String(), `"code":"CAMPUS_NOT_CONFIGURED"`) ||
		!strings.Contains(rr.Body.String(), `"type":"done"`) ||
		strings.Contains(rr.Body.String(), `"type":"error"`) {
		t.Fatalf("the missing campus session should fail just the tool: %s", rr.Body.String())
	}
	wantStatus(t, f.request("PUT", "/api/settings/agent-services/canvas", map[string]bool{"enabled": false}, cookie), 200)
	f.server.campus = f.campus // The fake rejects every management request.
	rr = f.request("POST", "/api/conversations/"+created.Data.ID+"/runs", map[string]string{"content": "Fictional plain chat."}, cookie)
	wantStatus(t, rr, 200)
	if !strings.Contains(rr.Body.String(), `"type":"done"`) || modelCalls.Load() != 4 {
		t.Fatalf("text-only generation should complete without using MCP: %s", rr.Body.String())
	}
}
