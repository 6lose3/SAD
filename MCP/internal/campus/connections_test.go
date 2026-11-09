package campus

import (
	"context"
	"errors"
	"testing"
	"time"

	"sad/mcp/internal/httpx"
	"sad/mcp/internal/tongji"
)

type fakeCampus struct {
	logins, queries int
	captcha         bool
	queryErr        error
}

func (c *fakeCampus) Login(_ context.Context, id, password string) (*tongji.Client, error) {
	c.logins++
	if c.captcha {
		return nil, httpx.NewFault(409, "CAPTCHA_REQUIRED", "fictional captcha")
	}
	return &tongji.Client{Session: tongji.Session{UID: id}}, nil
}
func (c *fakeCampus) Query(context.Context, *tongji.Client, string, Arguments) (any, error) {
	c.queries++
	return "fictional", c.queryErr
}
func faultCode(t *testing.T, err error, code string) {
	t.Helper()
	var f *httpx.Fault
	if !errors.As(err, &f) || f.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}
func TestConnectionLifecycle(t *testing.T) {
	ctx := context.Background()
	campus := &fakeCampus{}
	s := NewConnections(campus)
	first, err := s.Connect(ctx, "user-a", "20990001", "fictional-password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Connect(ctx, "user-b", "20990002", "fictional-password")
	if err != nil {
		t.Fatal(err)
	}
	a, b := s.Token(first.Token), s.Token(second.Token)
	if a == nil || b == nil || a == b || a.UserID != "user-a" {
		t.Fatal("separate connection identities required")
	}
	expiry := a.ExpiresAt
	if _, err := s.Execute(ctx, a, "tongji_grades", Arguments{}); err != nil {
		t.Fatal(err)
	}
	if !a.ExpiresAt.Equal(expiry) {
		t.Fatal("queries must not extend fixed expiry")
	}
	campus.queryErr = tongji.ErrSessionExpired
	_, err = s.Execute(ctx, a, "tongji_grades", Arguments{})
	faultCode(t, err, "CAMPUS_SESSION_EXPIRED")
	if campus.queries != 2 || campus.logins != 2 || a.client != nil {
		t.Fatal("failed query must invalidate session without a retry")
	}
	campus.captcha = true
	_, err = s.Execute(ctx, a, "tongji_grades", Arguments{})
	faultCode(t, err, "CAPTCHA_REQUIRED")
	if campus.queries != 2 {
		t.Fatal("captcha must stop before querying")
	}
	campus.captcha = false
	campus.queryErr = nil
	if _, err = s.Execute(ctx, a, "tongji_grades", Arguments{}); err != nil {
		t.Fatal(err)
	}
	s.Revoke("user-a")
	if s.Token(first.Token) != nil || a.password != "" || a.client != nil {
		t.Fatal("revoke must erase credentials")
	}
	if s.Token(second.Token) == nil {
		t.Fatal("revocation must not affect other users")
	}
	b.ExpiresAt = time.Now().Add(-time.Second)
	s.Cleanup()
	if s.Token(second.Token) != nil || b.password != "" || b.client != nil || len(s.tokens) != 0 {
		t.Fatal("expiry must remove the entire record")
	}
	if NewConnections(campus).Token(first.Token) != nil {
		t.Fatal("connections must not survive a restart")
	}
}
func TestCaptchaDoesNotIssueConnection(t *testing.T) {
	s := NewConnections(&fakeCampus{captcha: true})
	result, err := s.Connect(context.Background(), "a", "20990001", "fictional")
	faultCode(t, err, "CAPTCHA_REQUIRED")
	if result.Token != "" || len(s.tokens) != 0 {
		t.Fatal("failed login cannot issue a connection token")
	}
}
