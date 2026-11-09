package api

import (
	"context"
	"net/http"
	"time"

	"sad/be/internal/httpx"
)

func (s *Server) campusCredentials(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	s.campusMu.Lock()
	defer s.campusMu.Unlock()
	switch r.Method {
	case http.MethodGet:
		password, err := s.accounts.CampusPassword(r.Context(), user.Identity.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		connection, exists := s.connections[user.Identity.ID]
		if exists {
			status, err := s.campus.Status(r.Context(), user.Identity.ID)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			connection.Connected = status.Connected
			connection.ExpiresAt = status.ExpiresAt
			if !time.Now().Before(status.ExpiresAt) {
				delete(s.connections, user.Identity.ID)
			}
		}
		httpx.JSON(w, r, map[string]any{"configured": password != "", "connected": connection.Connected, "studentId": user.Identity.StudentID, "expiresAt": connection.ExpiresAt})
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
		httpx.JSON(w, r, map[string]any{"configured": true, "connected": false, "studentId": user.Identity.StudentID})
	default:
		methodDenied(w, r, "GET, PUT")
	}
}
func (s *Server) campusConnect(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	var in struct{}
	if !httpx.Decode(w, r, &in, 1024) {
		return
	}
	s.campusMu.Lock()
	defer s.campusMu.Unlock()
	password, err := s.accounts.CampusPassword(r.Context(), user.Identity.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if password == "" {
		httpx.Fail(w, r, httpx.NewFault(409, "CAMPUS_NOT_CONFIGURED", "请先保存同济认证密码"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	connection, err := s.campus.Connect(ctx, user.Identity.ID, password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.connections[user.Identity.ID] = connection
	// Connection tokens are server-side credentials and never returned to the browser.
	httpx.JSON(w, r, map[string]any{"connected": true, "expiresAt": connection.ExpiresAt})
}
func (s *Server) campusToken(id string) (string, error) {
	s.campusMu.Lock()
	defer s.campusMu.Unlock()
	c, ok := s.connections[id]
	if !ok || !time.Now().Before(c.ExpiresAt) {
		delete(s.connections, id)
		return "", httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "请先在设置中连接教务")
	}
	return c.Token, nil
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
