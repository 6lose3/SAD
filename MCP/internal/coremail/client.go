package coremail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"sad/mcp/internal/httpx"
)

const (
	BaseURL   = "https://mail.tongji.edu.cn"
	inboxPage = "/coremail/XT/index.jsp"
	formType  = "application/x-www-form-urlencoded"
	jsonType  = `text/x-json; tz="Asia/Shanghai"`
)

var loginRedirect = regexp.MustCompile(`location\.replace\(['"]([^'"]+)['"]\)`)

// Client uses an HTTP client with a cookie jar to maintain the Coremail session.
type Client struct {
	http *http.Client
	base string
	sid  string
}

func Login(ctx context.Context, client *http.Client, base, studentID, password string) (*Client, error) {
	c := &Client{http: client, base: base}
	form := url.Values{
		"locale":             {"zh_CN"},
		"nodetect":           {"false"},
		"destURL":            {""},
		"supportLoginDevice": {"true"},
		"accessToken":        {""},
		"timestamp":          {""},
		"signature":          {""},
		"nonce":              {""},
		"device":             {`{"uuid":"webmailwindows","imie":"webmailwindows","friendlyName":"webmail","model":"windows","os":"windows","osLanguage":"zh-CN","deviceType":"Webmail"}`},
		"supportDynamicPwd":  {"true"},
		"supportBind2FA":     {"true"},
		"authorizeDevice":    {""},
		"loginType":          {""},
		"lookupCallback":     {""},
		"uid":                {studentID},
		"password":           {password},
		"action:login":       {""},
	}
	query := url.Values{"cus": {"1"}}
	body, finalURL, err := c.request(ctx, http.MethodPost, "/coremail/index.jsp", query, formType, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	if finalURL.Path == inboxPage {
		c.sid = finalURL.Query().Get("sid")
	} else if match := loginRedirect.FindSubmatch(body); match != nil {
		target, err := url.Parse(string(match[1]))
		if err == nil && target.Path == inboxPage {
			c.sid = target.Query().Get("sid")
		}
		if c.sid != "" {
			if _, _, err := c.request(ctx, http.MethodGet, inboxPage, url.Values{"sid": {c.sid}}, "", nil); err != nil {
				return nil, err
			}
		}
	}
	if c.sid == "" {
		return nil, fmt.Errorf("Coremail 登录未返回会话，请检查邮箱账号、密码或网页登录验证")
	}
	loginHost := finalURL.Hostname()
	c.http = httpx.SessionClient(client, func(u *url.URL) bool {
		return u.Hostname() == loginHost && (u.Path == "/coremail/" || u.Path == "/coremail/index.jsp")
	})
	return c, nil
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, contentType string, body io.Reader) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path+"?"+query.Encode(), body)
	if err != nil {
		return nil, nil, err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Origin", c.base)
		referer := c.base + "/coremail/"
		if c.sid != "" {
			referer = c.base + inboxPage + "?" + url.Values{"sid": {c.sid}}.Encode()
			req.Header.Set("X-Requested-With", "XMLHttpRequest")
		}
		req.Header.Set("Referer", referer)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if requestErr, ok := err.(*url.Error); ok {
			err = requestErr.Err
		}
		return nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, nil, httpx.ErrSessionExpired
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("%s %s: HTTP %d", method, path, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	return data, resp.Request.URL, err
}

func (c *Client) post(ctx context.Context, path string, query url.Values, contentType string, body io.Reader, result any) error {
	query.Set("sid", c.sid)
	data, _, err := c.request(ctx, http.MethodPost, path, query, contentType, body)
	if err != nil {
		return err
	}
	var status struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(data, &status); err != nil {
		return fmt.Errorf("%s: 解析 Coremail 响应: %w", path, err)
	}
	if status.Code == "FA_INVALID_SESSION" || status.Code == "FA_SESSION_EXPIRED" {
		return httpx.ErrSessionExpired
	}
	if status.Code != "S_OK" {
		return fmt.Errorf("%s: Coremail 返回 %q", path, status.Code)
	}
	return json.Unmarshal(data, result)
}

func (c *Client) postJSON(ctx context.Context, path string, query url.Values, payload, result any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.post(ctx, path, query, jsonType, bytes.NewReader(body), result)
}
