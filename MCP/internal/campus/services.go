package campus

import (
	"context"
	"errors"
	"net/http"
	"time"

	"sad/mcp/internal/canvas"
	"sad/mcp/internal/coremail"
	"sad/mcp/internal/httpx"
	"sad/mcp/internal/iam"
	"sad/mcp/internal/library"
)

func (r *Record) CanvasTodos(ctx context.Context, newClient func() *http.Client) (httpx.Result, error) {
	return executeWithSession(ctx, r, "同济 Canvas", &r.canvasClient,
		func(ctx context.Context, studentID, password string) (*http.Client, error) {
			client := newClient()
			if err := iam.Login(ctx, client, canvas.BaseURL+"/login", studentID, password); err != nil {
				return nil, err
			}
			return canvas.SessionClient(client), nil
		},
		func(ctx context.Context, client *http.Client) (any, error) {
			return canvas.FetchTodos(ctx, client, time.Now())
		})
}

func (r *Record) ExecuteMail(ctx context.Context, newClient func() *http.Client, run func(context.Context, *coremail.Client) (any, error)) (httpx.Result, error) {
	return executeWithSession(ctx, r, "同济邮箱", &r.mailClient,
		func(ctx context.Context, studentID, password string) (*coremail.Client, error) {
			client, err := coremail.Login(ctx, newClient(), coremail.BaseURL, studentID, password)
			if err != nil {
				return nil, httpx.NewFault(502, "MAIL_LOGIN_FAILED", "同济邮箱登录失败，请检查校园账号是否可用于邮箱")
			}
			return client, nil
		}, run)
}

func (r *Record) ExecuteLibrary(ctx context.Context, newClient func() *http.Client, run func(context.Context, *library.Client) (any, error)) (httpx.Result, error) {
	return executeWithSession(ctx, r, "同济大学图书馆", &r.libraryClient,
		func(ctx context.Context, studentID, password string) (*library.Client, error) {
			client, err := library.Login(ctx, newClient(), studentID, password)
			if err != nil && !errors.Is(err, iam.ErrCaptcha) {
				return nil, httpx.NewFault(502, "LIBRARY_LOGIN_FAILED", "图书馆登录失败")
			}
			return client, err
		}, run)
}

func executeWithSession[Client any](ctx context.Context, r *Record, source string, session **Client,
	login func(context.Context, string, string) (*Client, error), run func(context.Context, *Client) (any, error)) (httpx.Result, error) {
	return r.ExecuteService(ctx, source, func(ctx context.Context, studentID, password string) (any, error) {
		r.mu.Lock()
		client := *session
		r.mu.Unlock()
		if client == nil {
			var err error
			client, err = login(ctx, studentID, password)
			if err != nil {
				return nil, err
			}
			r.mu.Lock()
			if r.revoked || !time.Now().Before(r.ExpiresAt) {
				r.mu.Unlock()
				return nil, httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "教务连接已失效，请再次发起请求")
			}
			*session = client
			r.mu.Unlock()
		}
		data, err := run(ctx, client)
		if errors.Is(err, httpx.ErrSessionExpired) {
			r.mu.Lock()
			*session = nil
			r.mu.Unlock()
		}
		return data, err
	})
}
