package tongji

import (
	"context"
	"encoding/json"
	"net/http"
)

type Session struct {
	SessionID string          `json:"sessionid"`
	UID       string          `json:"uid"`
	AESKey    string          `json:"aesKey"`
	AESIV     string          `json:"aesIv"`
	User      json.RawMessage `json:"user"`
}

// LoginParams 来自统一认证回调 /ssologin 的查询参数，不是账号密码。
type LoginParams struct {
	UID   string `json:"uid"`
	Token string `json:"token"`
	TS    string `json:"ts"`
}

func (c *Client) UseSession(session Session) {
	c.Session = session
	c.Token = session.SessionID
}

func (c *Client) LoginWithToken(ctx context.Context, params LoginParams) (Session, error) {
	c.debugf("[login] stage=session_exchange uid_present=%t token_present=%t ts_present=%t", params.UID != "", params.Token != "", params.TS != "")
	data, err := c.Do(ctx, http.MethodPost, "/api/sessionservice/session/login", nil, params)
	if err != nil {
		return Session{}, err
	}

	return c.loadSession(data)
}

func (c *Client) SessionUser(ctx context.Context) (Session, error) {
	data, err := c.Do(ctx, http.MethodGet, "/api/sessionservice/session/getSessionUser", nil, nil)
	if err != nil {
		return Session{}, err
	}

	return c.loadSession(data)
}

func (c *Client) loadSession(data json.RawMessage) (Session, error) {
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, err
	}

	c.UseSession(session)
	c.debugf("[session] loaded sessionid_present=%t uid_present=%t aesKey_bytes=%d aesIv_bytes=%d", session.SessionID != "", session.UID != "", len(session.AESKey), len(session.AESIV))

	return session, nil
}

func (c *Client) CurrentAuth(ctx context.Context, authID int) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPost, "/api/sessionservice/session/currentAuthId", nil, map[string]int{"authId": authID})
}

func (c *Client) SetLanguage(ctx context.Context, language string) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPut, "/api/sessionservice/session/setLanguage", nil, map[string]string{"language": language})
}
