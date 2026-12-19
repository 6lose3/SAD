package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"sad/be/internal/agent"
	"sad/be/internal/store"
)

func TestConversationReusesHistorySummary(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if err := f.server.chats.EnsureConversationSummaries(ctx); err != nil {
		t.Fatal(err)
	}
	registered := f.register(t, testID)
	wantStatus(t, registered, 200)
	cookie := cookieNamed(t, registered, "sad_session")
	for _, service := range campusServices {
		wantStatus(t, f.request("PUT", "/api/settings/agent-services/"+service.ID, map[string]bool{"enabled": false}, cookie), 200)
	}
	chat, err := f.server.chats.Create(ctx, testID, "Fictional chat", "fictional-model")
	if err != nil {
		t.Fatal(err)
	}
	f.sql(t, `INSERT INTO messages (user_id, conversation_id, id, sequence, role, content)
		SELECT ?, ?, 'message-' || n, n, 'user', 'fictional-original-' || n
		FROM generate_series(1, 20) AS n`, testID, chat.ID)

	var summaries, replies atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Input  json.RawMessage
			Stream bool
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		input := string(request.Input)
		if !request.Stream {
			summaries.Add(1)
			if !strings.Contains(input, "fictional-original-1\\n") || !strings.Contains(input, "fictional-original-9") ||
				strings.Contains(input, "fictional-original-10") || strings.Contains(input, "fictional-current") {
				t.Errorf("summary input should cover only older history: %s", input)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"resp_summary","object":"response","status":"completed","model":"fictional-model","output":[{"type":"message","id":"summary","status":"completed","role":"assistant","content":[{"type":"output_text","text":"Fictional history summary.","annotations":[]}]}]}`)
			return
		}
		replies.Add(1)
		if !strings.Contains(input, "Fictional history summary.") || !strings.Contains(input, "fictional-original-10") ||
			strings.Contains(input, "fictional-original-9") || !strings.Contains(input, "fictional-current") {
			t.Errorf("reply input should contain the stored summary and recent messages: %s", input)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"type":"response.created","response":{"id":"resp_reply","status":"in_progress"}}

data: {"type":"response.output_item.added","output_index":0,"item":{"id":"msg_reply","type":"message","role":"assistant","status":"in_progress","content":[]}}

data: {"type":"response.content_part.added","item_id":"msg_reply","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}

data: {"type":"response.output_text.delta","item_id":"msg_reply","output_index":0,"content_index":0,"delta":"Fictional reply."}

data: {"type":"response.completed","response":{"id":"resp_reply","object":"response","status":"completed","output":[]}}

`)
	}))
	defer model.Close()
	f.server.agent, err = agent.New(ctx, agent.Config{ModelURL: model.URL + "/v1", ModelName: "fictional-model", ModelKey: "fictional-model-key"})
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range []string{"fictional-current-first", "fictional-current-second"} {
		rr := f.request("POST", "/api/conversations/"+chat.ID+"/runs", map[string]string{"content": message}, cookie)
		wantStatus(t, rr, 200)
		if !strings.Contains(rr.Body.String(), `"type":"done"`) || strings.Contains(rr.Body.String(), "Fictional history summary.") {
			t.Fatalf("expected a completed run with only the user-facing reply: %s", rr.Body.String())
		}
	}
	if summaries.Load() != 1 || replies.Load() != 2 {
		t.Fatalf("summary calls = %d, reply calls = %d", summaries.Load(), replies.Load())
	}
	summary, err := f.server.chats.Summary(ctx, store.Run{UserID: testID, ConversationID: chat.ID})
	if err != nil || summary.Through != 9 || summary.Content != "Fictional history summary." {
		t.Fatalf("stored summary = %+v, err = %v", summary, err)
	}
	history, err := f.server.chats.History(ctx, testID, chat.ID, 0, 30)
	if err != nil || len(history.Messages) != 24 || history.Messages[0].Content != "fictional-original-1" {
		t.Fatalf("expected all 24 original messages, got %d, err = %v", len(history.Messages), err)
	}
}
