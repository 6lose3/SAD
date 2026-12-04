// Package auth persists service keys and OAuth grants, never campus credentials.
package auth

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	_ "modernc.org/sqlite"

	"sad/mcp/internal/httpx"
)

type Store struct{ DB *sql.DB }

func Hash(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;
 CREATE TABLE IF NOT EXISTS api_keys(id TEXT PRIMARY KEY,name TEXT NOT NULL,key_hash TEXT NOT NULL UNIQUE,created_at INTEGER NOT NULL,expires_at INTEGER,revoked_at INTEGER);
 CREATE TABLE IF NOT EXISTS oauth_clients(id TEXT PRIMARY KEY,name TEXT NOT NULL,redirects TEXT NOT NULL,auth_method TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS oauth_requests(id TEXT PRIMARY KEY,client_id TEXT NOT NULL,redirect_uri TEXT NOT NULL,scope TEXT NOT NULL,resource TEXT NOT NULL,state TEXT NOT NULL,challenge TEXT NOT NULL,expires_at INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS oauth_codes(code_hash TEXT PRIMARY KEY,user_id TEXT NOT NULL,client_id TEXT NOT NULL,redirect_uri TEXT NOT NULL,scope TEXT NOT NULL,resource TEXT NOT NULL,challenge TEXT NOT NULL,expires_at INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS oauth_tokens(token_hash TEXT PRIMARY KEY,user_id TEXT NOT NULL,client_id TEXT NOT NULL,scope TEXT NOT NULL,resource TEXT NOT NULL,expires_at INTEGER NOT NULL,revoked_at INTEGER);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}
func (s *Store) Close() error { return s.DB.Close() }
func (s *Store) CreateKey(name string, expires *time.Time) (id, key string, err error) {
	id, key = httpx.Token()[:16], httpx.Token()
	var expiry any
	if expires != nil {
		expiry = expires.Unix()
	}
	_, err = s.DB.Exec("INSERT INTO api_keys(id,name,key_hash,created_at,expires_at) VALUES(?,?,?,?,?)", id, name, Hash(key), time.Now().Unix(), expiry)
	return
}

// ImportKey registers a configured key once, preserving existing expiry and revocation.
func (s *Store) ImportKey(name, key string) error {
	if len(key) < 32 {
		return errors.New("MCP_SERVICE_KEY 至少需要 32 个字符")
	}
	_, err := s.DB.Exec(`INSERT INTO api_keys(id,name,key_hash,created_at) VALUES(?,?,?,?)
 ON CONFLICT(key_hash) DO NOTHING`, httpx.Token()[:16], name, Hash(key), time.Now().Unix())
	if err != nil {
		return err
	}
	ok, err := s.Service(key)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("MCP_SERVICE_KEY 已撤销或已过期，请配置新的服务 Key")
	}
	return nil
}

func (s *Store) RevokeKey(id string) error {
	res, err := s.DB.Exec("UPDATE api_keys SET revoked_at=? WHERE id=? AND revoked_at IS NULL", time.Now().Unix(), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return errors.New("key not found or already revoked")
	}
	return err
}
func (s *Store) Service(key string) (bool, error) {
	var n int
	err := s.DB.QueryRow("SELECT count(*) FROM api_keys WHERE key_hash=? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>?)", Hash(key), time.Now().Unix()).Scan(&n)
	return n == 1, err
}

type Client struct {
	ID         string   `json:"client_id"`
	Name       string   `json:"client_name"`
	Redirects  []string `json:"redirect_uris"`
	AuthMethod string   `json:"token_endpoint_auth_method"`
}

func (s *Store) Register(name string, redirects []string) (Client, error) {
	c := Client{httpx.Token(), name, redirects, "none"}
	data, _ := json.Marshal(redirects)
	_, err := s.DB.Exec("INSERT INTO oauth_clients VALUES(?,?,?,?)", c.ID, c.Name, string(data), c.AuthMethod)
	return c, err
}
func (s *Store) Client(id string) (Client, error) {
	var c Client
	var data string
	err := s.DB.QueryRow("SELECT id,name,redirects,auth_method FROM oauth_clients WHERE id=?", id).Scan(&c.ID, &c.Name, &data, &c.AuthMethod)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal([]byte(data), &c.Redirects)
	return c, err
}

type Request struct {
	ID        string `json:"requestId"`
	ClientID  string `json:"clientId"`
	Redirect  string `json:"redirectUri"`
	Scope     string `json:"scope"`
	Resource  string `json:"resource"`
	State     string `json:"-"`
	Challenge string `json:"-"`
	Expires   int64  `json:"expiresAt"`
}

func (s *Store) NewRequest(v Request) (string, error) {
	v.ID = httpx.Token()
	v.Expires = time.Now().Add(5 * time.Minute).Unix()
	_, err := s.DB.Exec("INSERT INTO oauth_requests VALUES(?,?,?,?,?,?,?,?)", v.ID, v.ClientID, v.Redirect, v.Scope, v.Resource, v.State, v.Challenge, v.Expires)
	return v.ID, err
}
func (s *Store) Request(id string) (Request, error) {
	var v Request
	err := s.DB.QueryRow("SELECT id,client_id,redirect_uri,scope,resource,state,challenge,expires_at FROM oauth_requests WHERE id=? AND expires_at>?", id, time.Now().Unix()).Scan(&v.ID, &v.ClientID, &v.Redirect, &v.Scope, &v.Resource, &v.State, &v.Challenge, &v.Expires)
	return v, err
}
func (s *Store) Approve(id, user string, allow bool) (Request, string, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return Request{}, "", err
	}
	defer tx.Rollback()
	var v Request
	err = tx.QueryRow("DELETE FROM oauth_requests WHERE id=? AND expires_at>? RETURNING id,client_id,redirect_uri,scope,resource,state,challenge,expires_at", id, time.Now().Unix()).Scan(&v.ID, &v.ClientID, &v.Redirect, &v.Scope, &v.Resource, &v.State, &v.Challenge, &v.Expires)
	if err != nil {
		return v, "", err
	}
	code := ""
	if allow {
		code = httpx.Token()
		_, err = tx.Exec("INSERT INTO oauth_codes VALUES(?,?,?,?,?,?,?,?)", Hash(code), user, v.ClientID, v.Redirect, v.Scope, v.Resource, v.Challenge, time.Now().Add(time.Minute).Unix())
		if err != nil {
			return v, "", err
		}
	}
	return v, code, tx.Commit()
}

type Grant struct {
	UserID, ClientID, Scope, Resource string
	Expires                           int64
}

func (s *Store) Exchange(code, client, redirect, challenge, resource string) (string, Grant, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return "", Grant{}, err
	}
	defer tx.Rollback()
	var g Grant
	var actual string
	err = tx.QueryRow("DELETE FROM oauth_codes WHERE code_hash=? AND client_id=? AND redirect_uri=? AND resource=? AND expires_at>? RETURNING user_id,client_id,scope,resource,challenge", Hash(code), client, redirect, resource, time.Now().Unix()).Scan(&g.UserID, &g.ClientID, &g.Scope, &g.Resource, &actual)
	if err != nil {
		return "", g, err
	}
	if actual != challenge {
		return "", g, errors.New("invalid PKCE")
	}
	token := httpx.Token()
	g.Expires = time.Now().Add(8 * time.Hour).Unix()
	_, err = tx.Exec("INSERT INTO oauth_tokens VALUES(?,?,?,?,?,?,NULL)", Hash(token), g.UserID, g.ClientID, g.Scope, g.Resource, g.Expires)
	if err != nil {
		return "", g, err
	}
	return token, g, tx.Commit()
}
func (s *Store) Authorize(token, resource string) (Grant, error) {
	var g Grant
	err := s.DB.QueryRow("SELECT user_id,client_id,scope,resource,expires_at FROM oauth_tokens WHERE token_hash=? AND resource=? AND expires_at>? AND revoked_at IS NULL", Hash(token), resource, time.Now().Unix()).Scan(&g.UserID, &g.ClientID, &g.Scope, &g.Resource, &g.Expires)
	if errors.Is(err, sql.ErrNoRows) {
		return g, httpx.NewFault(401, "TOKEN_EXPIRED", "OAuth 授权已失效，请重新授权")
	}
	return g, err
}
func (s *Store) Revoke(token, client string) error {
	_, err := s.DB.Exec("UPDATE oauth_tokens SET revoked_at=? WHERE token_hash=? AND client_id=?", time.Now().Unix(), Hash(token), client)
	return err
}
func (s *Store) Cleanup() error {
	_, err := s.DB.Exec("DELETE FROM oauth_requests WHERE expires_at<=?; DELETE FROM oauth_codes WHERE expires_at<=?", time.Now().Unix(), time.Now().Unix())
	return err
}

// RevokeClient removes registration and every grant belonging to the client.
func (s *Store) RevokeClient(id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"oauth_tokens", "oauth_codes", "oauth_requests"} {
		if _, err = tx.Exec("DELETE FROM "+table+" WHERE client_id=?", id); err != nil {
			return err
		}
	}
	result, err := tx.Exec("DELETE FROM oauth_clients WHERE id=?", id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("OAuth client not found")
	}
	return tx.Commit()
}
