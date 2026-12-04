package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"sad/be/internal/account"
	"sad/be/internal/agent"
	"sad/be/internal/campus"
	"sad/be/internal/httpx"
	"sad/be/internal/store"
)

type campusService interface {
	Connect(context.Context, string, string) (campus.Connection, error)
	Status(context.Context, string) (campus.Connection, error)
	Disconnect(context.Context, string) error
	Query(context.Context, string, string, campus.Arguments) (any, error)
	Call(context.Context, string, string, string, any, any) error
}

type Config struct {
	PublicOrigin, ServiceKey, MCPURL string
	Images                           *store.Images
}
type Server struct {
	config   Config
	images   *store.Images
	sessions *account.Sessions
	campus   campusService
	agent    *agent.Service
	accounts *account.Store
	state    *store.Workspaces
	chats    *store.Conversations
	// running belongs to this BE process; the database enforces one run per conversation.
	runMu       sync.Mutex
	running     map[string]*activeRun
	logger      *slog.Logger
	campusMu    sync.Mutex
	connections map[string]campus.Connection
}

func New(cfg Config, runner *agent.Service, state *store.Workspaces, chats *store.Conversations, accounts *account.Store, logger *slog.Logger) *Server {
	return &Server{config: cfg, images: cfg.Images, sessions: account.NewSessions(), campus: campus.New(cfg.MCPURL, cfg.ServiceKey), accounts: accounts, agent: runner, state: state, chats: chats, logger: logger, connections: make(map[string]campus.Connection), running: make(map[string]*activeRun)}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	register := func(path, method string, fn http.HandlerFunc) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				w.Header().Set("Allow", method)
				httpx.Fail(w, r, httpx.NewFault(405, "METHOD_NOT_ALLOWED", "不支持该请求方法"))
				return
			}
			fn(w, r)
		})
	}
	register("/health", "GET", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, r, map[string]string{"status": "ok"})
	})
	register("/api/runtime", "GET", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, r, map[string]string{"mcpEndpoint": s.config.PublicOrigin + "/mcp", "model": s.agent.ModelName()})
	})
	mux.HandleFunc("/api/workspace", s.workspace)
	register("/api/settings/profile", "PUT", s.saveProfile)
	register("/api/settings/preferences", "PUT", s.savePreferences)
	register("/api/settings/usage-threshold", "PUT", s.saveUsageThreshold)
	register("/api/settings/avatar", "POST", s.uploadAvatar)
	register("/api/images/{name}", "GET", s.image)
	register("/api/session", "GET", s.status)
	register("/api/auth/login", "POST", s.login)
	register("/api/auth/register-code", "POST", s.registerCode)
	register("/api/auth/register", "POST", s.register)
	mux.HandleFunc("/api/campus/credentials", s.campusCredentials)
	register("/internal/campus/ensure", "POST", s.ensureCampus)
	register("/api/oauth/request", "GET", s.oauthRequest)
	register("/api/oauth/authorize", "POST", s.oauthAuthorize)
	register("/api/auth/logout", "POST", s.logout)
	register("/api/tools", "GET", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, r, campus.Tools) })
	register("/api/tools/{name}", "POST", s.query)
	mux.HandleFunc("/api/conversations", s.conversations)
	mux.HandleFunc("/api/conversations/{id}", s.conversation)
	register("/api/conversations/{id}/messages", "GET", s.messages)
	register("/api/conversations/{id}/runs", "POST", s.startRun)
	register("/api/runs/{id}", "GET", s.runStatus)
	register("/api/runs/{id}/cancel", "POST", s.cancelRun)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Fail(w, r, httpx.NewFault(404, "NOT_FOUND", "接口不存在"))
	})
	origin := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("Origin") != s.config.PublicOrigin {
			httpx.Fail(w, r, httpx.NewFault(403, "ORIGIN_DENIED", "请求来源不匹配"))
			return
		}
		mux.ServeHTTP(w, r)
	})
	return httpx.Boundary(s.logger, origin)
}

func (s *Server) workspace(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		state, err := s.state.Load(r.Context(), user.Identity.StudentID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, state)
	case http.MethodPut:
		var body store.Workspace
		if !httpx.Decode(w, r, &body, 64<<10) {
			return
		}
		state := store.State{Workspace: body}
		if err := s.state.Save(r.Context(), user.Identity.StudentID, state); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, state)
	default:
		w.Header().Set("Allow", "GET, PUT")
		httpx.Fail(w, r, httpx.NewFault(405, "METHOD_NOT_ALLOWED", "不支持该请求方法"))
	}
}

func (s *Server) cookie(w http.ResponseWriter, name, value, path string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: maxAge, HttpOnly: true, Secure: strings.HasPrefix(s.config.PublicOrigin, "https://"), SameSite: http.SameSiteStrictMode})
}

func (s *Server) browser(w http.ResponseWriter, r *http.Request) *account.Session {
	cookie, err := r.Cookie("sad_session")
	if err == nil {
		if user := s.sessions.Browser(cookie.Value); user != nil {
			return user
		}
	}
	httpx.Fail(w, r, httpx.NewFault(401, "UNAUTHENTICATED", "请先登录济事通账号"))
	return nil
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("sad_session"); err == nil {
		if user := s.sessions.Browser(cookie.Value); user != nil {
			httpx.JSON(w, r, map[string]any{"authenticated": true, "user": user.Identity})
			return
		}
	}
	httpx.JSON(w, r, map[string]any{"authenticated": false})
}

func (s *Server) query(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var args campus.Arguments
	if !httpx.Decode(w, r, &args, 8<<10) {
		return
	}
	name := r.PathValue("name")
	if err := campus.Validate(name, args); err != nil {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", err.Error()))
		return
	}
	token, err := s.campusToken(r.Context(), user.Identity.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data, err := s.campus.Query(r.Context(), token, name, args)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, data)
}

func safeFault(err error) *httpx.Fault {
	var fault *httpx.Fault
	if errors.As(err, &fault) {
		copy := *fault
		return &copy
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return httpx.NewFault(504, "TIMEOUT", "请求超时，请稍后重试")
	}
	if errors.Is(err, context.Canceled) {
		return httpx.NewFault(408, "CANCELED", "请求已取消")
	}
	return httpx.NewFault(500, "INTERNAL", "服务发生内部错误，请凭请求编号反馈")
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	fault := safeFault(err)
	s.logger.Error("request failed", "requestId", httpx.ID(r.Context()), "code", fault.Code)
	httpx.Fail(w, r, fault)
}
