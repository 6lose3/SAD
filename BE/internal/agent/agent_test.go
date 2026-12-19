package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sad/be/internal/httpx"
)

// All model and MCP requests in these tests stay on local fictional servers.
func localService(t *testing.T, handler http.HandlerFunc, toolCalls *atomic.Int32) *Service {
	t.Helper()
	protocol := mcp.NewServer(&mcp.Implementation{Name: "fictional", Version: "1"}, nil)
	mcp.AddTool(protocol, &mcp.Tool{Name: "fictional_lookup", Description: "Fictional lookup"},
		func(_ context.Context, _ *mcp.CallToolRequest, in struct {
			Term string `json:"term"`
		}) (*mcp.CallToolResult, any, error) {
			toolCalls.Add(1)
			if in.Term == "fictional-large" {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "large-tool-marker " + strings.Repeat("假数据", 800)}}}, nil, nil
			}
			if in.Term != "fictional" {
				return nil, nil, fmt.Errorf("unexpected term %q", in.Term)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "fictional-result"}}}, nil, nil
		})
	tools := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return protocol }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(tools.Close)
	model := httptest.NewServer(handler)
	t.Cleanup(model.Close)
	service, err := New(context.Background(), Config{MCPURL: tools.URL, ModelURL: model.URL + "/v1", ModelKey: "fictional-key", ModelName: "fictional-model"})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func checkStreamRequest(t *testing.T, r *http.Request) string {
	t.Helper()
	var body struct {
		Stream bool `json:"stream"`
		Tools  []struct {
			Strict *bool `json:"strict"`
		} `json:"tools"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Error(err)
	}
	if r.URL.Path != "/v1/responses" || !body.Stream {
		t.Errorf("expected streaming Responses request: %s, stream=%v", r.URL.Path, body.Stream)
	}
	if len(body.Tools) != 1 || body.Tools[0].Strict == nil || *body.Tools[0].Strict {
		t.Errorf("expected one non-strict tool: %+v", body.Tools)
	}
	return string(body.Input)
}

func sendSSE(w http.ResponseWriter, kind, fields string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "data: {\"type\":%q,%s}\n\n", kind, fields)
	w.(http.Flusher).Flush()
}

func startText(w http.ResponseWriter) {
	sendSSE(w, "response.created", `"response":{"id":"resp_fake","object":"response","model":"fictional-model","status":"in_progress"}`)
	sendSSE(w, "response.output_item.added", `"output_index":0,"item":{"id":"msg_fake","type":"message","role":"assistant","status":"in_progress","content":[]}`)
	sendSSE(w, "response.content_part.added", `"item_id":"msg_fake","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}`)
}

func textDelta(w http.ResponseWriter, text string) {
	encoded, _ := json.Marshal(text)
	sendSSE(w, "response.output_text.delta", `"item_id":"msg_fake","output_index":0,"content_index":0,"delta":`+string(encoded))
}

func finishResponse(w http.ResponseWriter, status string) {
	sendSSE(w, "response."+status, `"response":{"id":"resp_fake","object":"response","model":"fictional-model","status":"`+status+`","output":[],"usage":{"input_tokens":1,"output_tokens":2,"total_tokens":3}}`)
}

func TestRunSummarizesOversizedToolResult(t *testing.T) {
	var toolCalls, answerCalls, summaryCalls atomic.Int32
	var sawToolResult atomic.Bool
	service := localService(t, func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream bool            `json:"stream"`
			Input  json.RawMessage `json:"input"`
			Tools  []any           `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		input := string(request.Input)
		if !request.Stream {
			summaryCalls.Add(1)
			if strings.Contains(input, "large-tool-marker") {
				sawToolResult.Store(true)
			}
			if len(request.Tools) != 0 {
				t.Error("summary generation received callable tools")
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"resp_summary","object":"response","status":"completed","model":"fictional-model","output":[{"type":"message","id":"summary","status":"completed","role":"assistant","content":[{"type":"output_text","text":"Fictional tool action completed.","annotations":[]}]}]}`)
			return
		}
		if answerCalls.Add(1) == 1 {
			sendSSE(w, "response.created", `"response":{"id":"resp_tool","status":"in_progress"}`)
			sendSSE(w, "response.output_item.added", `"output_index":0,"item":{"type":"function_call","id":"fc_fake","call_id":"call_fake","name":"fictional_lookup","arguments":"","status":"in_progress"}`)
			sendSSE(w, "response.function_call_arguments.delta", `"output_index":0,"item_id":"fc_fake","delta":"{\"term\":\"fictional-large\"}"`)
			sendSSE(w, "response.output_item.done", `"output_index":0,"item":{"type":"function_call","id":"fc_fake","call_id":"call_fake","name":"fictional_lookup","arguments":"{\"term\":\"fictional-large\"}","status":"completed"}`)
			finishResponse(w, "completed")
			return
		}
		if !strings.Contains(input, "latest fictional request") || !strings.Contains(input, "Fictional tool action completed.") ||
			strings.Contains(input, "large-tool-marker") || strings.Contains(input, "function_call_output") {
			t.Errorf("expected latest user request and tool summary in model input: %s", input)
		}
		startText(w)
		textDelta(w, "Fictional reply.")
		finishResponse(w, "completed")
	}, &toolCalls)
	service.contextBudget = 3072
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var reply string
	err := service.Run(ctx, "fictional-grant", []Message{{Role: "user", Content: "latest fictional request"}}, func(event Event) error {
		if event.Type == "message" {
			reply = event.Content
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if reply != "Fictional reply." || answerCalls.Load() != 2 || toolCalls.Load() != 1 ||
		summaryCalls.Load() < 2 || !sawToolResult.Load() {
		t.Fatalf("reply=%q, answer calls=%d, tool calls=%d, summary calls=%d, saw tool result=%v",
			reply, answerCalls.Load(), toolCalls.Load(), summaryCalls.Load(), sawToolResult.Load())
	}
}

func TestRunStreamsBeforeModelCompletes(t *testing.T) {
	release := make(chan struct{})
	var toolCalls atomic.Int32
	service := localService(t, func(w http.ResponseWriter, r *http.Request) {
		checkStreamRequest(t, r)
		startText(w)
		textDelta(w, "Fictional ")
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		textDelta(w, "reply.")
		finishResponse(w, "completed")
	}, &toolCalls)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	events := make(chan Event, 10)
	done := make(chan error, 1)
	go func() {
		done <- service.Run(ctx, "fictional-grant", []Message{{Role: "user", Content: "hello"}}, func(event Event) error { events <- event; return nil })
	}()
	select {
	case first := <-events:
		if first.Type != "message_delta" || first.Content != "Fictional " {
			t.Fatalf("first event = %+v", first)
		}
	case err := <-done:
		t.Fatalf("run ended before first delta: %v", err)
	case <-ctx.Done():
		t.Fatal("first delta was buffered until completion")
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(events)
	var deltas, messages int
	for event := range events {
		switch event.Type {
		case "message_delta":
			deltas++
			if event.Content != "reply." {
				t.Fatalf("second delta = %+v", event)
			}
		case "message":
			messages++
			if event.Content != "Fictional reply." {
				t.Fatalf("message = %+v", event)
			}
		}
	}
	if deltas != 1 || messages != 1 || toolCalls.Load() != 0 {
		t.Fatalf("deltas=%d, messages=%d, tool calls=%d", deltas, messages, toolCalls.Load())
	}
}

func TestRunStreamsWithSplitToolArguments(t *testing.T) {
	var modelCalls, toolCalls atomic.Int32
	service := localService(t, func(w http.ResponseWriter, r *http.Request) {
		input := checkStreamRequest(t, r)
		if modelCalls.Add(1) == 1 {
			sendSSE(w, "response.created", `"response":{"id":"resp_tool","status":"in_progress"}`)
			sendSSE(w, "response.output_item.added", `"output_index":0,"item":{"type":"function_call","id":"fc_fake","call_id":"call_fake","name":"fictional_lookup","arguments":"","status":"in_progress"}`)
			sendSSE(w, "response.function_call_arguments.delta", `"output_index":0,"item_id":"fc_fake","delta":"{\"term\":"`)
			sendSSE(w, "response.function_call_arguments.delta", `"output_index":0,"item_id":"fc_fake","delta":"\"fictional\"}"`)
			sendSSE(w, "response.output_item.done", `"output_index":0,"item":{"type":"function_call","id":"fc_fake","call_id":"call_fake","name":"fictional_lookup","arguments":"{\"term\":\"fictional\"}","status":"completed"}`)
			finishResponse(w, "completed")
			return
		}
		if !strings.Contains(input, "function_call_output") || !strings.Contains(input, "fictional-result") {
			t.Errorf("tool result missing from next model input: %s", input)
		}
		startText(w)
		textDelta(w, "Tool ")
		textDelta(w, "reply.")
		finishResponse(w, "completed")
	}, &toolCalls)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	counts := map[string]int{}
	err := service.Run(ctx, "fictional-grant", []Message{{Role: "user", Content: "lookup"}}, func(event Event) error {
		counts[event.Type]++
		if event.Type == "message" && event.Content != "Tool reply." {
			t.Errorf("message = %+v", event)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if modelCalls.Load() != 2 || toolCalls.Load() != 1 || counts["tool_start"] != 1 || counts["tool_result"] != 1 || counts["message_delta"] != 2 || counts["message"] != 1 {
		t.Fatalf("model=%d tools=%d events=%v", modelCalls.Load(), toolCalls.Load(), counts)
	}
}

func TestRunRejectsUnfinishedStream(t *testing.T) {
	for _, status := range []string{"incomplete", "failed", ""} {
		t.Run("terminal_"+status, func(t *testing.T) {
			var toolCalls atomic.Int32
			service := localService(t, func(w http.ResponseWriter, r *http.Request) {
				checkStreamRequest(t, r)
				startText(w)
				textDelta(w, "Partial reply")
				if status != "" {
					finishResponse(w, status)
				}
			}, &toolCalls)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var completed int
			err := service.Run(ctx, "fictional-grant", []Message{{Role: "user", Content: "hello"}}, func(event Event) error {
				if event.Type == "message" {
					completed++
				}
				return nil
			})
			var fault *httpx.Fault
			if !errors.As(err, &fault) || fault.Code != "MODEL_RESPONSE_INVALID" || completed != 0 {
				t.Fatalf("err=%v, completed messages=%d", err, completed)
			}
		})
	}
}

func TestRunCancellationStopsUpstream(t *testing.T) {
	disconnected := make(chan struct{})
	var toolCalls atomic.Int32
	service := localService(t, func(w http.ResponseWriter, r *http.Request) {
		checkStreamRequest(t, r)
		startText(w)
		textDelta(w, "Partial reply")
		<-r.Context().Done()
		close(disconnected)
	}, &toolCalls)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := service.Run(ctx, "fictional-grant", []Message{{Role: "user", Content: "hello"}}, func(event Event) error {
		if event.Type == "message_delta" {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want canceled", err)
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("model request remained open after cancellation")
	}
}
