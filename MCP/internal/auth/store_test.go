package auth

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPersistentKeysAndOAuth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, key, err := s.CreateKey("fictional-be", nil)
	if err != nil {
		t.Fatal(err)
	}
	expired := time.Now().Add(-time.Second)
	_, old, err := s.CreateKey("expired", &expired)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Service(old); ok {
		t.Fatal("expired key accepted")
	}
	var stored string
	if err = s.DB.QueryRow("SELECT key_hash FROM api_keys WHERE id=?", id).Scan(&stored); err != nil || stored == key || stored != Hash(key) {
		t.Fatal("only hash may be stored")
	}
	client, err := s.Register("Fictional client", []string{"http://127.0.0.1/callback"})
	if err != nil {
		t.Fatal(err)
	}
	request, err := s.NewRequest(Request{ClientID: client.ID, Redirect: client.Redirects[0], Scope: "tongji_grades", Resource: "https://site.test/mcp", State: "fictional-state", Challenge: "fictional-challenge"})
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := s.Approve(request, "user-a", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Approve(request, "user-b", true); err == nil {
		t.Fatal("authorization request reused")
	}
	if _, _, err = s.Exchange(code, client.ID, client.Redirects[0], "wrong", "https://site.test/mcp"); err == nil {
		t.Fatal("bad PKCE accepted")
	}
	token, g, err := s.Exchange(code, client.ID, client.Redirects[0], "fictional-challenge", "https://site.test/mcp")
	if err != nil {
		t.Fatal(err)
	}
	if g.UserID != "user-a" {
		t.Fatal("identity must come from trusted approval")
	}
	if _, _, err = s.Exchange(code, client.ID, client.Redirects[0], "fictional-challenge", "https://site.test/mcp"); err == nil {
		t.Fatal("authorization code reused")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if ok, err := s.Service(key); !ok || err != nil {
		t.Fatal("key must survive restart")
	}
	if _, err = s.Authorize(token, "https://site.test/mcp"); err != nil {
		t.Fatal("OAuth grant must survive restart")
	}
	if _, err = s.Authorize(token, "https://other.test/mcp"); err == nil {
		t.Fatal("wrong audience accepted")
	}
	if err = s.Revoke(token, client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authorize(token, "https://site.test/mcp"); err == nil {
		t.Fatal("revoked OAuth token accepted")
	}
	if err = s.RevokeKey(id); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Service(key); ok {
		t.Fatal("revoked key accepted")
	}
	if err = s.RevokeClient(client.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Client(client.ID); err == nil {
		t.Fatal("unregistered client still exists")
	}
	var count int
	if err = s.DB.QueryRow("SELECT count(*) FROM oauth_tokens WHERE client_id=?", client.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("client removal must erase all grants")
	}

}
