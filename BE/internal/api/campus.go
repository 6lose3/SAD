package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"time"

	"sad/be/internal/account"
	"sad/be/internal/httpx"
)

func (s *Server) campusCredentials(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		password, err := s.accounts.CampusPassword(r.Context(), user.Identity.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, map[string]any{"configured": password != "", "studentId": user.Identity.StudentID})
	case http.MethodPut:
		var in struct {
			Password string `json:"password"`
		}
		if !httpx.Decode(w, r, &in, 8<<10) {
			return
		}
		if len(in.Password) == 0 || len(in.Password) > 4096 {
			httpx.Fail(w, r, httpx.NewFault(400, "INVALID_PASSWORD", "同济认证密码不能为空，且最多 4096 字节"))
			return
		}
		s.campusMu.Lock()
		defer s.campusMu.Unlock()
		// Revoke old upstream credentials before saving their replacement.
		if err := s.campus.Disconnect(r.Context(), user.Identity.ID); err != nil {
			s.fail(w, r, err)
			return
		}
		delete(s.connections, user.Identity.ID)
		if err := s.accounts.SaveCampusPassword(r.Context(), user.Identity.ID, in.Password); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, map[string]any{"configured": true, "studentId": user.Identity.StudentID})
	default:
		methodDenied(w, r, "GET, PUT")
	}
}

// ensureCampus is called only by MCP after validating a user's OAuth grant.
func (s *Server) ensureCampus(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-SAD-Service-Key")
	if key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(s.config.ServiceKey)) != 1 {
		httpx.Fail(w, r, httpx.NewFault(401, "SERVICE_UNAUTHORIZED", "内部服务未获授权"))
		return
	}
	var in struct {
		UserID string `json:"userId"`
	}
	if !httpx.Decode(w, r, &in, 1024) {
		return
	}
	if err := account.ValidateStudentID(in.UserID); err != nil {
		s.fail(w, r, err)
		return
	}
	if _, err := s.campusToken(r.Context(), in.UserID); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, map[string]bool{"ready": true})
}

func (s *Server) campusToken(ctx context.Context, id string) (string, error) {
	s.campusMu.Lock()
	defer s.campusMu.Unlock()
	if connection, exists := s.connections[id]; exists && time.Now().Before(connection.ExpiresAt) {
		status, err := s.campus.Status(ctx, id)
		if err != nil {
			return "", err
		}
		// A live record can have an expired upstream session; MCP renews it before querying.
		if time.Now().Before(status.ExpiresAt) {
			return connection.Token, nil
		}
	}
	delete(s.connections, id)
	password, err := s.accounts.CampusPassword(ctx, id)
	if err != nil {
		return "", err
	}
	if password == "" {
		return "", httpx.NewFault(409, "CAMPUS_NOT_CONFIGURED", "请先在设置中保存同济认证密码")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	connection, err := s.campus.Connect(ctx, id, password)
	if err != nil {
		return "", err
	}
	s.connections[id] = connection
	return connection.Token, nil
}
func (s *Server) oauthRequest(w http.ResponseWriter, r *http.Request) {
	if s.browser(w, r) == nil {
		return
	}
	var out any
	if err := s.campus.Call(r.Context(), "POST", "/internal/oauth/request", "", map[string]string{"requestId": r.URL.Query().Get("id")}, &out); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, out)
}
func (s *Server) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var in struct {
		ID      string `json:"requestId"`
		Approve bool   `json:"approve"`
	}
	if !httpx.Decode(w, r, &in, 2048) {
		return
	}
	var out any
	if err := s.campus.Call(r.Context(), "POST", "/internal/oauth/approve", "", map[string]any{"requestId": in.ID, "userId": user.Identity.ID, "approve": in.Approve}, &out); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, out)
}
