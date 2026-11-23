package campus

import (
	"context"
	"errors"
	"net/http"

	"sad/mcp/internal/httpx"
	"sad/mcp/internal/tongji"
)

type Service struct{}

func New() *Service { return &Service{} }

type omitReferer struct{ base http.RoundTripper }

func (t omitReferer) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	copy.Header.Del("Referer")
	return t.base.RoundTrip(copy)
}
func (s *Service) Login(ctx context.Context, studentID, password string) (*tongji.Client, error) {
	client := tongji.NewClient("", "")
	client.HTTPClient.Transport = omitReferer{http.DefaultTransport}
	flow, err := client.BeginLogin(ctx, studentID)
	if err != nil {
		if errors.Is(err, tongji.ErrCaptchaRequired) {
			return nil, httpx.NewFault(409, "CAPTCHA_REQUIRED", "同济认证触发验证码，连接失败")
		}
		return nil, httpx.NewFault(502, "LOGIN_UNAVAILABLE", "无法初始化统一认证，请重新连接")
	}
	if _, err = flow.Submit(ctx, password); err != nil {
		if errors.Is(err, tongji.ErrCaptchaRequired) {
			return nil, httpx.NewFault(409, "CAPTCHA_REQUIRED", "同济认证触发验证码，连接失败")
		}
		return nil, httpx.NewFault(502, "LOGIN_FAILED", "统一认证失败，请检查账号密码后重新连接")
	}
	if client.Session.UID != studentID {
		return nil, httpx.NewFault(502, "CAMPUS_IDENTITY_MISMATCH", "教务返回的学号与授权账号不一致")
	}
	client.Referer = tongji.BaseURL + "/workbench"
	return client, nil
}
