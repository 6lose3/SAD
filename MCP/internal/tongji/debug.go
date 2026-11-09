package tongji

import (
	"net/http"
	"net/url"
	"time"
)

func (c *Client) debugf(format string, args ...any) {
	if c.DebugLog != nil {
		c.DebugLog.Printf(format, args...)
	}
}

// 复制本次使用的 HTTP 配置，包裹调用方的 Transport；不改动共享配置。
// 记录点位于 Cookie Jar 之后，因此能看到每一跳实际发送的 Cookie 名称。
func (c *Client) do(req *http.Request) (*http.Response, error) {
	if c.DebugLog == nil {
		return c.HTTPClient.Do(req)
	}
	client := *c.HTTPClient
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = debugTransport{client: c, base: base}
	return client.Do(req)
}

type debugTransport struct {
	client *Client
	base   http.RoundTripper
}

func (t debugTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	id := t.client.debugSeq.Add(1)
	headers := make(http.Header)
	for _, name := range []string{"User-Agent", "Accept", "Accept-Language", "Accept-Encoding", "Content-Type", "Origin", "X-Requested-With", "Sec-Fetch-Dest", "Sec-Fetch-Mode", "Sec-Fetch-Site", "Sec-Fetch-User"} {
		if value := req.Header.Get(name); value != "" {
			headers.Set(name, value)
		}
	}
	if referer := req.Referer(); referer != "" {
		u, err := url.Parse(referer)
		if err == nil {
			headers.Set("Referer", debugURL(u))
		}
	}
	cookieNames := []string{}
	for _, cookie := range req.Cookies() {
		cookieNames = append(cookieNames, cookie.Name)
	}
	t.client.debugf("[http #%d] request method=%s url=%s bytes=%d cookies=%v x_token_present=%t headers=%v", id, req.Method, debugURL(req.URL), req.ContentLength, cookieNames, req.Header.Get("X-Token") != "", headers)
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		// 不转储传输错误原文；某些 Transport 的错误可能带原始 URL。
		t.client.debugf("[http #%d] transport_error=%T elapsed=%s", id, err, time.Since(start))
		return resp, err
	}
	t.client.debugf("[http #%d] response status=%d protocol=%q elapsed=%s content_type=%q content_encoding=%q server=%q", id, resp.StatusCode, resp.Proto, time.Since(start), resp.Header.Get("Content-Type"), resp.Header.Get("Content-Encoding"), resp.Header.Get("Server"))
	if location := resp.Header.Get("Location"); location != "" {
		u, err := req.URL.Parse(location)
		if err == nil {
			t.client.debugf("[http #%d] redirect location=%s", id, debugURL(u))
		}
	}
	for _, cookie := range resp.Cookies() {
		t.client.debugf("[http #%d] set_cookie name=%q domain=%q path=%q secure=%t http_only=%t deleted=%t", id, cookie.Name, cookie.Domain, cookie.Path, cookie.Secure, cookie.HttpOnly, cookie.MaxAge < 0)
	}
	return resp, nil
}

func debugURL(u *url.URL) string {
	masked := *u
	masked.User = nil
	masked.Fragment = ""
	masked.RawFragment = ""
	query := masked.Query()
	for key := range query {
		query.Set(key, "[redacted]")
	}
	masked.RawQuery = query.Encode()
	return masked.String()
}
