package api

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"sad/be/internal/account"
	"sad/be/internal/httpx"
)

type credentials struct {
	StudentID string `json:"studentId"`
	Password  string `json:"password"`
}

func (s *Server) establishSession(w http.ResponseWriter, r *http.Request, id string) {
	if cookie, err := r.Cookie("sad_session"); err == nil {
		if old := s.sessions.Browser(cookie.Value); old != nil {
			s.sessions.Delete(old)
		}
	}
	token, user := s.sessions.Create(id)
	s.cookie(w, "sad_session", token, "/api", int(time.Until(user.Identity.ExpiresAt).Seconds()))
	httpx.JSON(w, r, map[string]any{"authenticated": true, "user": user.Identity})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !httpx.Decode(w, r, &input, 8<<10) {
		return
	}
	input.StudentID = strings.TrimSpace(input.StudentID)
	if err := account.ValidateStudentID(input.StudentID); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := account.ValidatePassword(input.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.accounts.Login(r.Context(), input.StudentID, input.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	s.establishSession(w, r, input.StudentID)
}

func (s *Server) registerCode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		StudentID string `json:"studentId"`
	}
	if !httpx.Decode(w, r, &input, 1024) {
		return
	}
	input.StudentID = strings.TrimSpace(input.StudentID)
	if err := account.ValidateStudentID(input.StudentID); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.accounts.SendCode(r.Context(), input.StudentID); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, map[string]any{"sent": true, "email": account.Email(input.StudentID), "retryAfter": 60})
}

var emailCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		StudentID string `json:"studentId"`
		Password  string `json:"password"`
		Code      string `json:"code"`
	}
	if !httpx.Decode(w, r, &input, 8<<10) {
		return
	}
	input.StudentID = strings.TrimSpace(input.StudentID)
	if err := account.ValidateStudentID(input.StudentID); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := account.ValidatePassword(input.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	if !emailCodePattern.MatchString(input.Code) {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_CODE", "请输入 6 位邮箱验证码"))
		return
	}
	if err := s.accounts.Register(r.Context(), input.StudentID, input.Password, input.Code); err != nil {
		s.fail(w, r, err)
		return
	}
	s.establishSession(w, r, input.StudentID)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("sad_session"); err == nil {
		if user := s.sessions.Browser(cookie.Value); user != nil {
			s.sessions.Delete(user)
		}
	}
	s.cookie(w, "sad_session", "", "/api", -1)
	httpx.JSON(w, r, map[string]bool{"loggedOut": true})
}
