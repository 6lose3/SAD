package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/mail"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/mcp/internal/campus"
	"sad/mcp/internal/coremail"
	"sad/mcp/internal/httpx"
	"sad/mcp/internal/iam"
	"sad/mcp/internal/news"
)

type serviceTool struct {
	service  string
	name     string
	writes   bool
	register func(*Server, *mcp.Server, string)
}

type serviceAction int

const (
	serviceRead serviceAction = iota
	serviceWrite
	serviceDestructive
)

func (s *Server) toolScopes(includeWrites bool) []string {
	scopes := make([]string, 0, len(campus.Tools)+len(s.services))
	for _, tool := range campus.Tools {
		scopes = append(scopes, tool.Name)
	}
	for _, tool := range s.services {
		if includeWrites || !tool.writes {
			scopes = append(scopes, tool.name)
		}
	}
	return scopes
}

func defineServiceTool[In any](service, name, description string, action serviceAction, run func(context.Context, *campus.Record, In) (httpx.Result, error)) serviceTool {
	writes := action != serviceRead
	return serviceTool{service: service, name: name, writes: writes, register: func(s *Server, protocol *mcp.Server, token string) {
		annotations := &mcp.ToolAnnotations{ReadOnlyHint: !writes, IdempotentHint: !writes}
		if writes {
			destructive := action == serviceDestructive
			annotations.DestructiveHint = &destructive
		}
		mcp.AddTool(protocol, &mcp.Tool{Name: name, Description: description, Annotations: annotations},
			func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
				var record *campus.Record
				var err error
				if service == serviceNews {
					_, _, err = s.authorizeTool(token, name)
				} else {
					record, err = s.authorizedRecord(ctx, token, name)
				}
				if err != nil {
					return serviceToolFault(err, false)
				}
				ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
				result, err := run(ctx, record, in)
				if err != nil {
					return serviceToolFault(err, writes)
				}
				return nil, result, nil
			})
	}}
}

func serviceToolFault(err error, writes bool) (*mcp.CallToolResult, any, error) {
	var fault *httpx.Fault
	switch {
	case errors.As(err, &fault):
	case errors.Is(err, iam.ErrCaptcha):
		fault = httpx.NewFault(409, "CAPTCHA_REQUIRED", "同济认证触发验证码，请通过校园网页完成操作")
	case writes:
		fault = httpx.NewFault(502, "CAMPUS_WRITE_UNCONFIRMED", "校园服务未确认操作结果，请先核对结果再重试")
	case errors.Is(err, httpx.ErrSessionExpired):
		fault = httpx.NewFault(409, "CAMPUS_SERVICE_SESSION_EXPIRED", "校园服务会话已失效，请重新发起查询")
	case errors.Is(err, context.DeadlineExceeded):
		fault = httpx.NewFault(504, "TIMEOUT", "校园服务请求超时")
	default:
		fault = httpx.NewFault(502, "CAMPUS_QUERY_FAILED", "校园服务查询失败")
	}
	return toolFault(fault)
}

type serviceClients struct{ transport http.RoundTripper }

func (c serviceClients) sessionFactory(timeout time.Duration) func() *http.Client {
	return func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Transport: c.transport, Timeout: timeout, Jar: jar}
	}
}

func newServiceTools(transport http.RoundTripper) []serviceTool {
	clients := serviceClients{transport: transport}
	tools := []serviceTool{
		defineServiceTool(serviceCanvas, "tongji_canvas_todos", "查询当前用户从今天起未提交、未免除的 Canvas 作业和测验，包含截止时间及链接。", serviceRead, clients.canvasTodos),
		defineServiceTool(serviceNews, "tongji_news_before", "从最新同济要闻向前查到 before 指定日期，包含当天。", serviceRead, clients.newsBefore),
		defineServiceTool(serviceMail, "tongji_mail_unread", "查询当前用户的同济邮箱收件箱未读邮件和摘要。", serviceRead, clients.mailUnread),
		defineServiceTool(serviceMail, "tongji_mail_before", "从最新收件往前查到 before 指定的收到时间，包含该时刻。", serviceRead, clients.mailBefore),
		defineServiceTool(serviceMail, "tongji_mail_send", "使用当前用户的同济邮箱实际发送一封纯文本邮件，返回投递结果。", serviceWrite, clients.mailSend),
	}
	return append(tools, clients.libraryTools()...)
}

type newsBeforeArgs struct {
	Before string `json:"before" jsonschema:"回溯截止日期，格式 YYYY-MM-DD，包含当天"`
}

type mailBeforeArgs struct {
	Before string `json:"before" jsonschema:"收到时间下限，格式 YYYY-MM-DD、YYYY-MM-DD HH:MM:SS 或 RFC3339，无时区时按北京时间"`
}

type mailSendArgs struct {
	To      string `json:"to" jsonschema:"一个收件人邮箱地址"`
	Subject string `json:"subject" jsonschema:"邮件主题"`
	Content string `json:"content" jsonschema:"邮件纯文本正文"`
}

func (c serviceClients) canvasTodos(ctx context.Context, record *campus.Record, _ noArgs) (httpx.Result, error) {
	return record.CanvasTodos(ctx, c.sessionFactory(60*time.Second))
}

func (c serviceClients) newsBefore(ctx context.Context, _ *campus.Record, in newsBeforeArgs) (httpx.Result, error) {
	cutoff, err := time.Parse(time.DateOnly, in.Before)
	if err != nil {
		return httpx.Result{}, invalidServiceArguments("before 必须使用 YYYY-MM-DD 格式")
	}
	data, err := news.Fetch(ctx, &http.Client{Transport: c.transport, Timeout: 30 * time.Second}, cutoff)
	if err != nil {
		return httpx.Result{}, err
	}
	return httpx.Result{Mode: "live", Source: "同济大学新闻网", FetchedAt: time.Now().UTC(), Data: data}, nil
}

func (c serviceClients) mailUnread(ctx context.Context, record *campus.Record, _ noArgs) (httpx.Result, error) {
	return c.inbox(ctx, record, true, time.Time{})
}

func (c serviceClients) mailBefore(ctx context.Context, record *campus.Record, in mailBeforeArgs) (httpx.Result, error) {
	cutoff, err := coremail.ParseCutoff(in.Before)
	if err != nil {
		return httpx.Result{}, invalidServiceArguments(err.Error())
	}
	return c.inbox(ctx, record, false, cutoff)
}

func (c serviceClients) inbox(ctx context.Context, record *campus.Record, unread bool, cutoff time.Time) (httpx.Result, error) {
	return record.ExecuteMail(ctx, c.sessionFactory(30*time.Second), func(ctx context.Context, client *coremail.Client) (any, error) {
		return client.Inbox(ctx, unread, cutoff)
	})
}

func (c serviceClients) mailSend(ctx context.Context, record *campus.Record, in mailSendArgs) (httpx.Result, error) {
	address, err := mail.ParseAddress(in.To)
	if err != nil || strings.TrimSpace(in.Subject) == "" || strings.TrimSpace(in.Content) == "" {
		return httpx.Result{}, invalidServiceArguments("发送邮件需要有效的收件人地址、主题和正文")
	}
	return record.ExecuteMail(ctx, c.sessionFactory(30*time.Second), func(ctx context.Context, client *coremail.Client) (any, error) {
		return client.Send(ctx, address.Address, in.Subject, in.Content)
	})
}

func invalidServiceArguments(message string) *httpx.Fault {
	return httpx.NewFault(400, "INVALID_ARGUMENTS", message)
}
