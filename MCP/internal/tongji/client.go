// Package tongji 封装 1.tongji.edu.cn 的登录、成绩、培养方案、培养计划和课程查询接口。
package tongji

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

var ErrSessionExpired = errors.New("campus session expired")

const BaseURL = "https://1.tongji.edu.cn"

const browserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:158.0) Gecko/20100101 Firefox/158.0"
const browserLanguage = "zh-CN,zh;q=0.9,zh-TW;q=0.8,zh-HK;q=0.7,en-US;q=0.6,en;q=0.5"

type Client struct {
	HTTPClient *http.Client
	Cookie     string
	Token      string
	Referer    string
	Session    Session
	// DebugLog 非空时记录各次请求（包括跳转）；不输出正文和凭据值。
	DebugLog *log.Logger
	debugSeq atomic.Uint64
}

func NewClient(cookie, token string) *Client {
	jar, _ := cookiejar.New(nil)

	return &Client{
		HTTPClient: &http.Client{Timeout: 90 * time.Second, Jar: jar, CheckRedirect: browserRedirect},
		Cookie:     cookie,
		Token:      token,
		Referer:    BaseURL + "/GraduateStudentTimeTable",
	}
}

// Do 返回响应的 data 字段。path 可以包含查询串，例如 ?profile。
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, error) {
	return c.doAPI(ctx, method, path, query, body, c.Referer, "application/json")
}

func (c *Client) doAPI(ctx context.Context, method, path string, query url.Values, body any, referer, contentType string) (json.RawMessage, error) {
	var payload bytes.Buffer

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload.Write(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, BaseURL+path, &payload)
	if err != nil {
		return nil, err
	}

	params := req.URL.Query()
	for name, values := range query {
		params[name] = values
	}

	if method == http.MethodGet {
		params.Set("_t", strconv.FormatInt(time.Now().UnixMilli(), 10))
	}

	req.URL.RawQuery = params.Encode()
	req.Header.Set("Cookie", c.Cookie)
	req.Header.Set("X-Token", c.Token)
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	setBrowserHeaders(req)
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	if body != nil {
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Origin", BaseURL)
	}

	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	responseBody, err := decodeResponse(resp)
	if err != nil {
		return nil, err
	}
	defer responseBody.Close()

	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, ErrSessionExpired
	}
	if resp.StatusCode != http.StatusOK {
		return nil, httpStatusError(resp, responseBody)
	}

	var result struct {
		Code json.Number     `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}

	if err := json.NewDecoder(responseBody).Decode(&result); err != nil {
		return nil, err
	}
	c.debugf("[api] path=%s code=%s", req.URL.Path, result.Code)

	if result.Code.String() == "401" || result.Code.String() == "403" {
		return nil, ErrSessionExpired
	}
	if result.Code.String() != "200" {
		return nil, fmt.Errorf("API %s: %s", result.Code, result.Msg)
	}

	return result.Data, nil
}

func setBrowserHeaders(req *http.Request) {
	req.Header.Set("User-Agent", browserUserAgent)
	req.Header.Set("Accept-Language", browserLanguage)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
}

// 显式设置 Accept-Encoding 后，Go 不再自动解压响应。
func decodeResponse(resp *http.Response) (io.ReadCloser, error) {
	switch resp.Header.Get("Content-Encoding") {
	case "gzip":
		return gzip.NewReader(resp.Body)
	case "deflate":
		return zlib.NewReader(resp.Body)
	case "br":
		return io.NopCloser(brotli.NewReader(resp.Body)), nil
	case "zstd":
		decoded, err := zstd.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		return decoded.IOReadCloser(), nil
	default:
		return io.NopCloser(resp.Body), nil
	}
}

func httpStatusError(resp *http.Response, body io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(body, 2048))
	if err != nil {
		return err
	}
	// 不记录查询串，避免把回调 token 和认证参数写入错误信息。
	return fmt.Errorf("%s %s%s: HTTP %d; Content-Type=%q; Server=%q; Body=%q",
		resp.Request.Method, resp.Request.URL.Host, resp.Request.URL.Path, resp.StatusCode,
		resp.Header.Get("Content-Type"), resp.Header.Get("Server"), strings.TrimSpace(string(data)))
}
