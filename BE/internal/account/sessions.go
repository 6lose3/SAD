package account

import (
	"crypto/sha256"
	"sync"
	"time"

	"sad/be/internal/httpx"
)

type Identity struct {
	ID        string `json:"id"`
	StudentID string `json:"studentId"`
	// Mode identifies the campus data source, independently of site authentication.
	Mode      string    `json:"mode"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Session struct{ Identity Identity }
type Sessions struct {
	mu       sync.Mutex
	browsers map[[32]byte]*Session
}

func NewSessions() *Sessions     { return &Sessions{browsers: make(map[[32]byte]*Session)} }
func hash(token string) [32]byte { return sha256.Sum256([]byte(token)) }
func (st *Sessions) Create(id string) (string, *Session) {
	token := httpx.Token()
	s := &Session{Identity: Identity{ID: id, StudentID: id, Mode: "live", ExpiresAt: time.Now().Add(8 * time.Hour)}}
	st.mu.Lock()
	defer st.mu.Unlock()
	for k, v := range st.browsers {
		if !time.Now().Before(v.Identity.ExpiresAt) {
			delete(st.browsers, k)
		}
	}
	st.browsers[hash(token)] = s
	return token, s
}
func (st *Sessions) Browser(token string) *Session {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.browsers[hash(token)]
	if s == nil || !time.Now().Before(s.Identity.ExpiresAt) {
		delete(st.browsers, hash(token))
		return nil
	}
	return s
}
func (st *Sessions) Delete(s *Session) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for k, v := range st.browsers {
		if v == s {
			delete(st.browsers, k)
		}
	}
}
