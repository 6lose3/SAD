package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/campus"
	"sad/mcp/internal/httpx"
)

type Config struct {
	PublicOrigin string
	Auth         *auth.Store
	BackendURL   string
	ServiceKey   string
}
type Server struct {
	config      Config
	connections *campus.Connections
	logger      *slog.Logger
	services    []serviceTool
	agentGrants sync.Map
}

func New(cfg Config, logger *slog.Logger) *Server {
	return &Server{config: cfg, connections: campus.NewConnections(campus.New()), logger: logger, services: newServiceTools(nil)}
}
func (s *Server) Cleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.connections.Cleanup()
			s.cleanupAgentGrants(now)
			if err := s.config.Auth.Cleanup(); err != nil {
				s.logger.Error("auth cleanup failed")
			}
		}
	}
}
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var f *httpx.Fault
	if !errors.As(err, &f) {
		if errors.Is(err, context.DeadlineExceeded) {
			f = httpx.NewFault(504, "TIMEOUT", "请求超时")
		} else {
			f = httpx.NewFault(500, "INTERNAL", "服务发生内部错误")
		}
	}
	httpx.Fail(w, r, f)
}
func (s *Server) service(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ok, err := s.config.Auth.Service(r.Header.Get("X-SAD-Service-Key"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			httpx.Fail(w, r, httpx.NewFault(401, "SERVICE_UNAUTHORIZED", "内部服务未获授权"))
			return
		}
		next(w, r)
	}
}

type authKey struct{}
type protocolAuth struct{ token, listedScope string }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, r, map[string]string{"status": "ok", "mode": "live"})
	})
	mux.HandleFunc("POST /internal/connections", s.service(s.connect))
	mux.HandleFunc("POST /internal/connections/status", s.service(s.status))
	mux.HandleFunc("POST /internal/connections/revoke", s.service(s.revoke))
	mux.HandleFunc("POST /internal/agent/grants", s.service(s.issueAgentGrant))
	mux.HandleFunc("POST /internal/tools/{name}", func(w http.ResponseWriter, r *http.Request) {
		var args campus.Arguments
		if !httpx.Decode(w, r, &args, 8<<10) {
			return
		}
		var result httpx.Result
		if err := s.query(r.Context(), httpx.Bearer(r), r.PathValue("name"), args, &result); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, result)
	})
	s.oauthRoutes(mux)
	transport := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		auth := r.Context().Value(authKey{}).(protocolAuth)
		return s.protocol(auth.token, auth.listedScope)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && origin != s.config.PublicOrigin {
			httpx.Fail(w, r, httpx.NewFault(403, "ORIGIN_DENIED", "不允许该来源访问"))
			return
		}
		token := httpx.Bearer(r)
		_, _, scope, err := s.authorize(token)
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+s.config.PublicOrigin+`/.well-known/oauth-protected-resource"`)
			s.fail(w, r, err)
			return
		}
		if !strings.HasPrefix(token, agentTokenPrefix) {
			scope = "*"
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		transport.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), authKey{}, protocolAuth{token, scope})))
	}))
	return httpx.Boundary(s.logger, mux)
}
func (s *Server) authorize(token string) (*campus.Record, string, string, error) {
	if token == "" {
		return nil, "", "", httpx.NewFault(401, "UNAUTHENTICATED", "请提供 MCP 授权令牌")
	}
	if strings.HasPrefix(token, agentTokenPrefix) {
		grant, err := s.agentGrant(token)
		if err != nil {
			return nil, "", "", err
		}
		return s.connections.User(grant.userID), grant.userID, grant.scope, nil
	}
	if r := s.connections.Token(token); r != nil {
		return r, r.UserID, "*", nil
	}
	g, err := s.config.Auth.Authorize(token, s.config.PublicOrigin+"/mcp")
	if err != nil {
		return nil, "", "", err
	}
	// OAuth remains valid independently of the current campus connection.
	return s.connections.User(g.UserID), g.UserID, g.Scope, nil
}
func (s *Server) authorizeTool(token, name string) (*campus.Record, string, error) {
	record, userID, scope, err := s.authorize(token)
	if err != nil {
		return nil, "", err
	}
	if scope != "*" && !contains(strings.Fields(scope), name) {
		return nil, "", httpx.NewFault(403, "INSUFFICIENT_SCOPE", "未授权该校园工具")
	}
	return record, userID, nil
}

func (s *Server) authorizedRecord(ctx context.Context, token, name string) (*campus.Record, error) {
	record, userID, err := s.authorizeTool(token, name)
	if err != nil {
		return nil, err
	}
	if record == nil {
		if err := s.ensureConnection(ctx, userID); err != nil {
			return nil, err
		}
		record = s.connections.User(userID)
		if record == nil {
			return nil, httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "后端未能建立教务连接")
		}
	}
	return record, nil
}
func (s *Server) query(ctx context.Context, token, name string, args campus.Arguments, output *httpx.Result) error {
	if err := campus.Validate(name, args); err != nil {
		return httpx.NewFault(400, "INVALID_ARGUMENTS", err.Error())
	}
	record, err := s.authorizedRecord(ctx, token, name)
	if err != nil {
		return err
	}
	data, err := s.connections.Execute(ctx, record, name, args)
	if err != nil {
		return err
	}
	*output = data
	return nil
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID    string `json:"userId"`
		StudentID string `json:"studentId"`
		Password  string `json:"password"`
	}
	if !httpx.Decode(w, r, &in, 8<<10) {
		return
	}
	if in.UserID == "" || len(in.UserID) > 128 || in.StudentID == "" || len(in.StudentID) > 32 || len(in.Password) == 0 || len(in.Password) > 4096 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "用户身份或账号密码无效"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	result, err := s.connections.Connect(ctx, in.UserID, in.StudentID, in.Password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, result)
}
func userInput(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		UserID string `json:"userId"`
	}
	if !httpx.Decode(w, r, &in, 1024) {
		return "", false
	}
	if in.UserID == "" || len(in.UserID) > 128 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "用户身份无效"))
		return "", false
	}
	return in.UserID, true
}
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if id, ok := userInput(w, r); ok {
		httpx.JSON(w, r, s.connections.Status(id))
	}
}
func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	if id, ok := userInput(w, r); ok {
		s.connections.Revoke(id)
		httpx.JSON(w, r, map[string]bool{"revoked": true})
	}
}

type noArgs struct{}
type schemeArgs struct {
	SchemeID int `json:"schemeId,omitempty" jsonschema:"培养方案编号，留空选择关联方案第一项"`
}
type pageArgs struct {
	PageNum  int `json:"pageNum,omitempty" jsonschema:"页码，默认 1"`
	PageSize int `json:"pageSize,omitempty" jsonschema:"每页条数，默认 100，最大 100"`
}
type timetableArgs struct {
	CalendarID int `json:"calendarId" jsonschema:"学期编号，从学期查询结果中取得"`
}

func (s *Server) protocol(token, listedScope string) *mcp.Server {
	protocol := mcp.NewServer(&mcp.Implementation{Name: "sad-campus", Version: "0.1.0"}, nil)
	names := strings.Fields(listedScope)
	for _, spec := range campus.Tools {
		if listedScope != "*" && !contains(names, spec.Name) {
			continue
		}
		switch spec.Name {
		case "tongji_training_scheme":
			add(s, protocol, token, spec, func(in schemeArgs) campus.Arguments { return campus.Arguments{SchemeID: in.SchemeID} })
		case "tongji_student_plans":
			add(s, protocol, token, spec, func(in pageArgs) campus.Arguments {
				return campus.Arguments{PageNum: in.PageNum, PageSize: in.PageSize}
			})
		case "tongji_timetable":
			add(s, protocol, token, spec, func(in timetableArgs) campus.Arguments { return campus.Arguments{CalendarID: in.CalendarID} })
		default:
			add(s, protocol, token, spec, func(noArgs) campus.Arguments { return campus.Arguments{} })
		}
	}
	for _, tool := range s.services {
		if listedScope == "*" || contains(names, tool.name) {
			tool.register(s, protocol, token)
		}
	}
	return protocol
}

func add[In any](s *Server, protocol *mcp.Server, token string, spec campus.Tool, arguments func(In) campus.Arguments) {
	mcp.AddTool(protocol, &mcp.Tool{Name: spec.Name, Description: spec.Description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			args := arguments(in)
			if err := campus.Validate(spec.Name, args); err != nil {
				return toolFault(httpx.NewFault(400, "INVALID_ARGUMENTS", err.Error()))
			}
			var result httpx.Result
			if err := s.query(ctx, token, spec.Name, args, &result); err != nil {
				var fault *httpx.Fault
				if !errors.As(err, &fault) {
					fault = httpx.NewFault(502, "CAMPUS_QUERY_FAILED", "教务查询失败")
				}
				return toolFault(fault)
			}
			return nil, result, nil
		})
}

func toolFault(fault *httpx.Fault) (*mcp.CallToolResult, any, error) {
	data, _ := json.Marshal(map[string]any{"error": fault})
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}
