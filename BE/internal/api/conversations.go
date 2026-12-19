package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sad/be/internal/agent"
	"sad/be/internal/httpx"
	"sad/be/internal/store"
)

type activeRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type streamEvent struct {
	agent.Event
	Run     *store.Run     `json:"run,omitempty"`
	Message *store.Message `json:"message,omitempty"`
}

func pageNumber(w http.ResponseWriter, r *http.Request, key string, defaultValue, max int) (int, bool) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return defaultValue, true
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n > max || (key == "limit" && n == 0) {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "分页参数无效"))
		return 0, false
	}
	return n, true
}

func titleInput(w http.ResponseWriter, r *http.Request) (string, bool) {
	var input struct {
		Title string `json:"title"`
	}
	if !httpx.Decode(w, r, &input, 8<<10) {
		return "", false
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 100 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "对话标题应为 1–100 个字符"))
		return "", false
	}
	return title, true
}

func methodDenied(w http.ResponseWriter, r *http.Request, allow string) {
	w.Header().Set("Allow", allow)
	httpx.Fail(w, r, httpx.NewFault(405, "METHOD_NOT_ALLOWED", "不支持该请求方法"))
}

func (s *Server) conversations(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		offset, ok := pageNumber(w, r, "offset", 0, 1000000)
		if !ok {
			return
		}
		limit, ok := pageNumber(w, r, "limit", 30, 100)
		if !ok {
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(query) > 1000 {
			httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "搜索内容过长"))
			return
		}
		items, err := s.chats.List(r.Context(), user.Identity.StudentID, query, offset, limit)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, items)
	case http.MethodPost:
		title, ok := titleInput(w, r)
		if !ok {
			return
		}
		item, err := s.chats.Create(r.Context(), user.Identity.StudentID, title, s.agent.ModelName())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, item)
	default:
		methodDenied(w, r, "GET, POST")
	}
}

func (s *Server) conversation(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	id := r.PathValue("id")
	switch r.Method {
	case http.MethodPatch:
		title, ok := titleInput(w, r)
		if !ok {
			return
		}
		item, err := s.chats.Rename(r.Context(), user.Identity.StudentID, id, title)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, item)
	case http.MethodDelete:
		if err := s.chats.Delete(r.Context(), user.Identity.StudentID, id); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, map[string]bool{"deleted": true})
	default:
		methodDenied(w, r, "PATCH, DELETE")
	}
}

func (s *Server) messages(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	limit, ok := pageNumber(w, r, "limit", 50, 100)
	if !ok {
		return
	}
	before := int64(0)
	if raw := r.URL.Query().Get("before"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "消息分页参数无效"))
			return
		}
		before = n
	}
	history, err := s.chats.History(r.Context(), user.Identity.StudentID, r.PathValue("id"), before, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, history)
}

func (s *Server) runStatus(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	run, err := s.chats.Run(r.Context(), user.Identity.StudentID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, run)
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	run, err := s.chats.Run(r.Context(), user.Identity.StudentID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if run.Status == "running" {
		s.runMu.Lock()
		active := s.running[run.ID]
		s.runMu.Unlock()
		if active == nil {
			httpx.Fail(w, r, httpx.NewFault(409, "RUN_NOT_ACTIVE", "执行状态正在更新，请刷新后重试"))
			return
		}
		active.cancel()
		select {
		case <-active.done:
		case <-r.Context().Done():
			return
		}
		run, err = s.chats.Run(r.Context(), user.Identity.StudentID, run.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	httpx.JSON(w, r, run)
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var input struct {
		Content string `json:"content"`
	}
	if !httpx.Decode(w, r, &input, 16<<10) {
		return
	}
	input.Content = strings.TrimSpace(input.Content)
	if input.Content == "" || len(input.Content) > 8000 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_MESSAGE", "消息不能为空，且最多 8000 字节"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	grant, err := s.agentGrant(ctx, user.Identity.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	run, message, history, err := s.chats.Start(ctx, user.Identity.StudentID, r.PathValue("id"), s.agent.ModelName(), input.Content)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	active := &activeRun{cancel: cancel, done: make(chan struct{})}
	s.runMu.Lock()
	s.running[run.ID] = active
	s.runMu.Unlock()
	defer func() { s.runMu.Lock(); delete(s.running, run.ID); s.runMu.Unlock(); close(active.done) }()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	emit := func(event streamEvent) error {
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return err
		}
		return controller.Flush()
	}
	err = emit(streamEvent{Event: agent.Event{Type: "start"}, Run: &run, Message: &message})
	var summary string
	if err == nil {
		summary, history, err = s.agentHistory(ctx, run, history)
	}
	if err == nil {
		err = s.agent.RunWithSummary(ctx, grant, summary, agentMessages(history), func(event agent.Event) error {
			out := streamEvent{Event: event}
			if event.Type == "message" {
				persisted, err := s.chats.AppendAssistant(ctx, user.Identity.StudentID, run, event.Content)
				if err != nil {
					return err
				}
				out.Message = &persisted
			}
			return emit(out)
		})
	}
	status, code := "completed", ""
	var fault *httpx.Fault
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		fault = safeFault(err)
		code = fault.Code
		status = "failed"
		if errors.Is(err, context.Canceled) {
			status = "canceled"
		}
	}
	// The browser may already be disconnected. Persist the terminal state independently.
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer finishCancel()
	final, finishErr := s.chats.Finish(finishCtx, user.Identity.StudentID, run, status, code)
	if finishErr != nil {
		fault = safeFault(finishErr)
	}
	if fault != nil {
		fault.RequestID = httpx.ID(r.Context())
		s.logger.Error("agent failed", "requestId", fault.RequestID, "code", fault.Code)
		_ = emit(streamEvent{Event: agent.Event{Type: "error", Error: fault}, Run: &final})
		return
	}
	_ = emit(streamEvent{Event: agent.Event{Type: "done"}, Run: &final})
}

func (s *Server) agentHistory(ctx context.Context, run store.Run, recent []store.Message) (string, []store.Message, error) {
	summary, err := s.chats.Summary(ctx, run)
	if err != nil {
		return "", nil, err
	}
	for len(recent) > 0 && recent[0].Sequence <= summary.Through {
		recent = recent[1:]
	}
	if len(recent) <= store.AgentHistoryLimit {
		return summary.Content, recent, nil
	}

	// Leave room for more turns before the next summary call.
	recent = recent[len(recent)-12:]
	for summary.Through < recent[0].Sequence-1 {
		batch, err := s.chats.SummaryBatch(ctx, run, summary.Through, recent[0].Sequence)
		if err != nil {
			return "", nil, err
		}
		if len(batch) == 0 {
			break
		}
		summary.Content, err = s.agent.SummarizeHistory(ctx, summary.Content, agentMessages(batch))
		if err != nil {
			return "", nil, err
		}
		summary.Through = batch[len(batch)-1].Sequence
		if err := s.chats.SaveSummary(ctx, run, summary); err != nil {
			return "", nil, err
		}
	}
	return summary.Content, recent, nil
}

func agentMessages(history []store.Message) []agent.Message {
	messages := make([]agent.Message, len(history))
	for i, message := range history {
		messages[i] = agent.Message{Role: message.Role, Content: message.Content}
	}
	return messages
}
