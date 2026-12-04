package auth

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestImportKeySurvivesRestartWithoutDuplicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.db")
	key := strings.Repeat("fictional-configured-key-", 2)
	var firstID string
	for startup := 0; startup < 2; startup++ {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ImportKey("be", key); err != nil {
			s.Close()
			t.Fatal(err)
		}
		var id, hash string
		var count int
		if err := s.DB.QueryRow("SELECT count(*) FROM api_keys").Scan(&count); err != nil || count != 1 {
			t.Fatalf("expected one registered key, got %d: %v", count, err)
		}
		if err := s.DB.QueryRow("SELECT id,key_hash FROM api_keys").Scan(&id, &hash); err != nil {
			t.Fatal(err)
		}
		if hash != Hash(key) {
			t.Fatal("configured key must be stored only as a hash")
		}
		if startup == 0 {
			firstID = id
		} else if id != firstID {
			t.Fatal("restart must preserve the existing key record")
		}
		if ok, err := s.Service(key); err != nil || !ok {
			t.Fatalf("configured key was not authorized: %v", err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestImportKeyRejectsInvalidCredentials(t *testing.T) {
	for _, state := range []string{"short", "revoked", "expired"} {
		t.Run(state, func(t *testing.T) {
			s, err := Open(filepath.Join(t.TempDir(), "auth.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			key := "fictional-short-key"
			wantCount := 0
			if state != "short" {
				var expiry *time.Time
				if state == "expired" {
					past := time.Now().Add(-time.Hour)
					expiry = &past
				}
				var id string
				id, key, err = s.CreateKey("fictional-be", expiry)
				if err != nil {
					t.Fatal(err)
				}
				if state == "revoked" {
					if err := s.RevokeKey(id); err != nil {
						t.Fatal(err)
					}
				}
				wantCount = 1
			}
			if err := s.ImportKey("be", key); err == nil {
				t.Fatal("invalid configured key must fail import")
			}
			if ok, err := s.Service(key); err != nil || ok {
				t.Fatalf("invalid key must remain unauthorized: %v", err)
			}
			var count int
			if err := s.DB.QueryRow("SELECT count(*) FROM api_keys").Scan(&count); err != nil || count != wantCount {
				t.Fatalf("failed import must not insert another key, got %d: %v", count, err)
			}
		})
	}
}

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
