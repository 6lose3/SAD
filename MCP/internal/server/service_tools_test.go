package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/mcp/internal/campus"
)

type serviceTestTransport func(*http.Request) (*http.Response, error)

func (f serviceTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestServiceToolsUseCurrentCampusAccount(t *testing.T) {
	ctx := context.Background()
	s := New(Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.connections = campus.NewConnections(&fictionalCampus{})
	connection, err := s.connections.Connect(ctx, "fictional-site-user", "20990001", "fictional-password")
	if err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	s.services = newServiceTools(serviceTestTransport(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		if req.URL.Hostname() != "mail.tongji.edu.cn" {
			return nil, fmt.Errorf("unexpected service host %s", req.URL.Hostname())
		}
		res := &http.Response{StatusCode: http.StatusOK, Request: req, Header: make(http.Header)}
		var body string
		switch req.URL.Path {
		case "/coremail/index.jsp":
			if err := req.ParseForm(); err != nil {
				return nil, err
			}
			if req.PostForm.Get("uid") != "20990001" || req.PostForm.Get("password") != "fictional-password" {
				t.Error("Coremail must use the current connection's credentials")
			}
			inboxURL, _ := url.Parse("https://mail.tongji.edu.cn/coremail/XT/index.jsp?sid=mock-session")
			res.Request = req.Clone(req.Context())
			res.Request.URL = inboxURL
		case "/coremail/s/json":
			body = `{"code":"S_OK","total":2,"var":[{"id":"1","subject":"Fictional unread","receivedDate":"2026-11-30 11:00:00","flags":{"read":false}},{"id":"2","subject":"Fictional read","receivedDate":"2026-11-30 10:00:00","flags":{"read":true}}]}`
		case "/coremail/XT/jsp/compose.jsp":
			body = `{"code":"S_OK","var":{"id":"mock-draft","account":"fictional@example.test"}}`
		case "/coremail/common/mbox/compose.jsp":
			var delivery struct {
				Action string `json:"action"`
				Attrs  struct {
					To      []string `json:"to"`
					Subject string   `json:"subject"`
					Content string   `json:"content"`
				} `json:"attrs"`
			}
			if err := json.NewDecoder(req.Body).Decode(&delivery); err != nil {
				return nil, err
			}
			if delivery.Action != "deliver" || len(delivery.Attrs.To) != 1 || delivery.Attrs.To[0] != "recipient@example.test" ||
				delivery.Attrs.Subject != "Fictional subject" || delivery.Attrs.Content != "Fictional message" {
				t.Error("delivery used unexpected content")
			}
			body = `{"code":"S_OK","sentTInfo":"mock-delivery"}`
		default:
			return nil, fmt.Errorf("unexpected Coremail route %s", req.URL.Path)
		}
		res.Body = io.NopCloser(strings.NewReader(body))
		return res, nil
	}))

	protocol := s.protocol(connection.Token)
	ct, st := mcp.NewInMemoryTransports()
	serverSession, err := protocol.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "service-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	catalog, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]*mcp.Tool{}
	for _, tool := range catalog.Tools {
		registered[tool.Name] = tool
	}
	expected := []string{
		"tongji_canvas_todos", "tongji_news_before", "tongji_mail_unread", "tongji_mail_before", "tongji_mail_send",
		"tongji_library_rooms", "tongji_library_available", "tongji_library_schedule", "tongji_library_find",
		"tongji_library_detail", "tongji_library_mine", "tongji_library_reserve",
	}
	for _, name := range expected {
		tool := registered[name]
		if tool == nil {
			t.Fatalf("missing MCP tool %s", name)
		}
		write := name == "tongji_mail_send" || name == "tongji_library_reserve"
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint == write || tool.Annotations.IdempotentHint == write {
			t.Errorf("incorrect annotations for %s", name)
		}
		if !contains(s.toolScopes(true), name) || contains(s.toolScopes(false), name) == write {
			t.Errorf("incorrect OAuth scopes for %s", name)
		}
	}

	call := func(name string, args any, wantError bool) string {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError != wantError {
			t.Fatalf("%s: got %v, error %v", name, result, err)
		}
		payload, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		return string(payload)
	}

	reply := call("tongji_mail_unread", nil, false)
	if !strings.Contains(reply, "Fictional unread") || strings.Contains(reply, "Fictional read") {
		t.Fatalf("unexpected unread response: %s", reply)
	}
	reply = call("tongji_mail_send", map[string]string{
		"to": "recipient@example.test", "subject": "Fictional subject", "content": "Fictional message",
	}, false)
	if !strings.Contains(reply, "mock-delivery") {
		t.Fatalf("missing delivery response: %s", reply)
	}
	reply = call("tongji_library_reserve", map[string]string{
		"roomId": "fictional-room", "date": "2026-12-01", "start": "13:00", "end": "12:00", "purpose": "fictional-study",
	}, true)
	if !strings.Contains(reply, "INVALID_ARGUMENTS") || requests.Load() != 5 {
		t.Fatalf("invalid reservation should fail locally, got %s with %d requests", reply, requests.Load())
	}
}
