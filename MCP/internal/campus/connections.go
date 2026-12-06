package campus

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/coremail"
	"sad/mcp/internal/httpx"
	"sad/mcp/internal/library"
	"sad/mcp/internal/tongji"
)

type Campus interface {
	Login(context.Context, string, string) (*tongji.Client, error)
	Query(context.Context, *tongji.Client, string, Arguments) (any, error)
}
type Record struct {
	mu                          sync.Mutex
	UserID, StudentID, password string
	client                      *tongji.Client
	canvasClient                *http.Client
	mailClient                  *coremail.Client
	libraryClient               *library.Client
	ExpiresAt                   time.Time
	revoked                     bool
	gate                        chan struct{}
}
type Connections struct {
	mu     sync.Mutex
	tokens map[string]*Record
	users  map[string]string
	campus Campus
	TTL    time.Duration
}
type Connection struct {
	Token     string    `json:"token,omitempty"`
	Connected bool      `json:"connected"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func NewConnections(c Campus) *Connections {
	return &Connections{tokens: map[string]*Record{}, users: map[string]string{}, campus: c, TTL: 8 * time.Hour}
}
func (s *Connections) Connect(ctx context.Context, user, student, password string) (Connection, error) {
	// Log in before issuing a token. A failed attempt does not create a record.
	client, err := s.campus.Login(ctx, student, password)
	if err != nil {
		return Connection{}, err
	}
	if client.Session.UID != student {
		return Connection{}, httpx.NewFault(502, "CAMPUS_IDENTITY_MISMATCH", "教务返回学号与授权账号不一致")
	}
	token := httpx.Token()
	r := &Record{UserID: user, StudentID: student, password: password, client: client, ExpiresAt: time.Now().Add(s.TTL), gate: make(chan struct{}, 1)}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeUser(user)
	h := auth.Hash(token)
	s.tokens[h] = r
	s.users[user] = h
	return Connection{token, true, r.ExpiresAt}, nil
}
func (s *Connections) removeUser(user string) {
	h := s.users[user]
	r := s.tokens[h]
	if r != nil {
		r.mu.Lock()
		r.revoked = true
		r.clearCredentials()
		r.mu.Unlock()
		delete(s.tokens, h)
	}
	delete(s.users, user)
}
func (s *Connections) Revoke(user string) { s.mu.Lock(); defer s.mu.Unlock(); s.removeUser(user) }
func (r *Record) clearCredentials() {
	r.password = ""
	r.client = nil
	r.canvasClient = nil
	r.mailClient = nil
	r.libraryClient = nil
}
func (s *Connections) find(h string) *Record {
	r := s.tokens[h]
	if r == nil {
		return nil
	}
	r.mu.Lock()
	expired := !time.Now().Before(r.ExpiresAt)
	r.mu.Unlock()
	if expired {
		s.removeUser(r.UserID)
		return nil
	}
	return r
}
func (s *Connections) Token(token string) *Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(auth.Hash(token))
}
func (s *Connections) User(user string) *Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(s.users[user])
}
func (s *Connections) Status(user string) Connection {
	r := s.User(user)
	if r == nil {
		return Connection{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return Connection{Connected: !r.revoked && r.client != nil, ExpiresAt: r.ExpiresAt}
}
func (s *Connections) Cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h := range s.tokens {
		s.find(h)
	}
}
func (r *Record) acquire(ctx context.Context) error {
	select {
	case r.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Connections) Execute(ctx context.Context, r *Record, name string, args Arguments) (httpx.Result, error) {
	if err := r.acquire(ctx); err != nil {
		return httpx.Result{}, err
	}
	defer func() { <-r.gate }()
	r.mu.Lock()
	if r.revoked || !time.Now().Before(r.ExpiresAt) {
		r.clearCredentials()
		r.mu.Unlock()
		return httpx.Result{}, httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "教务连接已失效，请再次发起请求")
	}
	client, password := r.client, r.password
	r.mu.Unlock()
	if client == nil {
		var err error
		client, err = s.campus.Login(ctx, r.StudentID, password)
		if err != nil {
			return httpx.Result{}, err
		}
		if client.Session.UID != r.StudentID {
			return httpx.Result{}, httpx.NewFault(502, "CAMPUS_IDENTITY_MISMATCH", "教务返回学号与授权账号不一致")
		}
		r.mu.Lock()
		if r.revoked || !time.Now().Before(r.ExpiresAt) {
			r.mu.Unlock()
			return httpx.Result{}, httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "教务连接已失效，请再次发起请求")
		}
		r.client = client
		r.mu.Unlock()
	}
	data, err := s.campus.Query(ctx, client, name, args)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.revoked || !time.Now().Before(r.ExpiresAt) {
		r.clearCredentials()
		return httpx.Result{}, httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "教务连接已失效，请再次发起请求")
	}
	if errors.Is(err, tongji.ErrSessionExpired) {
		r.client = nil
		return httpx.Result{}, httpx.NewFault(409, "CAMPUS_SESSION_EXPIRED", "教务会话已失效；本次查询未重试，下次查询将自动建立会话")
	}
	if err != nil {
		if ctx.Err() != nil {
			return httpx.Result{}, ctx.Err()
		}
		return httpx.Result{}, httpx.NewFault(502, "CAMPUS_QUERY_FAILED", "教务查询失败")
	}
	return httpx.Result{Mode: "live", Source: "同济教务系统", FetchedAt: time.Now().UTC(), Data: data}, nil
}

// ExecuteService uses the current connection's credentials for a separate campus service.
func (r *Record) ExecuteService(ctx context.Context, source string, run func(context.Context, string, string) (any, error)) (httpx.Result, error) {
	if err := r.acquire(ctx); err != nil {
		return httpx.Result{}, err
	}
	defer func() { <-r.gate }()
	r.mu.Lock()
	active := !r.revoked && time.Now().Before(r.ExpiresAt)
	studentID, password := r.StudentID, r.password
	r.mu.Unlock()
	if !active {
		return httpx.Result{}, httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "教务连接已失效，请再次发起请求")
	}
	data, err := run(ctx, studentID, password)
	if err != nil {
		return httpx.Result{}, err
	}
	return httpx.Result{Mode: "live", Source: source, FetchedAt: time.Now().UTC(), Data: data}, nil
}
