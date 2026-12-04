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
	"sad/mcp/internal/canvas"
	"sad/mcp/internal/coremail"
	"sad/mcp/internal/httpx"
	"sad/mcp/internal/iam"
	"sad/mcp/internal/news"
)

const (
	canvasSource  = "同济 Canvas"
	newsSource    = "同济大学新闻网"
	mailSource    = "同济邮箱"
	librarySource = "同济大学图书馆"
)

type serviceTool struct {
	name     string
	writes   bool
	register func(*Server, *mcp.Server, string)
}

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

func defineServiceTool[In any](name, description, source string, writes bool, run func(context.Context, string, string, In) (any, error)) serviceTool {
	return serviceTool{name: name, writes: writes, register: func(s *Server, protocol *mcp.Server, token string) {
		annotations := &mcp.ToolAnnotations{ReadOnlyHint: !writes, IdempotentHint: !writes}
		if writes {
			annotations.DestructiveHint = new(bool)
		}
		mcp.AddTool(protocol, &mcp.Tool{Name: name, Description: description, Annotations: annotations},
			func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
				record, err := s.authorizedRecord(ctx, token, name)
				if err != nil {
					return serviceToolFault(err, false)
				}
				ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
				result, err := record.ExecuteService(ctx, source, func(ctx context.Context, studentID, password string) (any, error) {
					return run(ctx, studentID, password, in)
				})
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
	case errors.Is(err, context.DeadlineExceeded):
		fault = httpx.NewFault(504, "TIMEOUT", "校园服务请求超时")
	default:
		fault = httpx.NewFault(502, "CAMPUS_QUERY_FAILED", "校园服务查询失败")
	}
	return toolFault(fault)
}

type serviceClients struct{ transport http.RoundTripper }

func (c serviceClients) session(timeout time.Duration) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Transport: c.transport, Timeout: timeout, Jar: jar}
}

func newServiceTools(transport http.RoundTripper) []serviceTool {
	clients := serviceClients{transport: transport}
	tools := []serviceTool{
		defineServiceTool("tongji_canvas_todos", "查询当前用户从今天起未提交、未免除的 Canvas 作业和测验，包含截止时间及链接。", canvasSource, false, clients.canvasTodos),
		defineServiceTool("tongji_news_before", "从最新同济要闻向前查到 before 指定日期，包含当天。", newsSource, false, clients.newsBefore),
		defineServiceTool("tongji_mail_unread", "查询当前用户的同济邮箱收件箱未读邮件和摘要。", mailSource, false, clients.mailUnread),
		defineServiceTool("tongji_mail_before", "从最新收件往前查到 before 指定的收到时间，包含该时刻。", mailSource, false, clients.mailBefore),
		defineServiceTool("tongji_mail_send", "使用当前用户的同济邮箱实际发送一封纯文本邮件，返回投递结果。", mailSource, true, clients.mailSend),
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

func (c serviceClients) canvasTodos(ctx context.Context, studentID, password string, _ noArgs) (any, error) {
	client := c.session(60 * time.Second)
	if err := iam.Login(ctx, client, canvas.BaseURL+"/login", studentID, password); err != nil {
		return nil, err
	}
	return canvas.FetchTodos(ctx, client, time.Now())
}

func (c serviceClients) newsBefore(ctx context.Context, _, _ string, in newsBeforeArgs) (any, error) {
	cutoff, err := time.Parse(time.DateOnly, in.Before)
	if err != nil {
		return nil, invalidServiceArguments("before 必须使用 YYYY-MM-DD 格式")
	}
	return news.Fetch(ctx, &http.Client{Transport: c.transport, Timeout: 30 * time.Second}, cutoff)
}

func (c serviceClients) mailUnread(ctx context.Context, studentID, password string, _ noArgs) (any, error) {
	return c.inbox(ctx, studentID, password, true, time.Time{})
}

func (c serviceClients) mailBefore(ctx context.Context, studentID, password string, in mailBeforeArgs) (any, error) {
	cutoff, err := coremail.ParseCutoff(in.Before)
	if err != nil {
		return nil, invalidServiceArguments(err.Error())
	}
	return c.inbox(ctx, studentID, password, false, cutoff)
}

func (c serviceClients) inbox(ctx context.Context, studentID, password string, unread bool, cutoff time.Time) (any, error) {
	client, err := coremail.Login(ctx, c.session(30*time.Second), coremail.BaseURL, studentID, password)
	if err != nil {
		return nil, httpx.NewFault(502, "MAIL_LOGIN_FAILED", "同济邮箱登录失败，请检查校园账号是否可用于邮箱")
	}
	return client.Inbox(ctx, unread, cutoff)
}

func (c serviceClients) mailSend(ctx context.Context, studentID, password string, in mailSendArgs) (any, error) {
	address, err := mail.ParseAddress(in.To)
	if err != nil || strings.TrimSpace(in.Subject) == "" || strings.TrimSpace(in.Content) == "" {
		return nil, invalidServiceArguments("发送邮件需要有效的收件人地址、主题和正文")
	}
	client, err := coremail.Login(ctx, c.session(30*time.Second), coremail.BaseURL, studentID, password)
	if err != nil {
		return nil, httpx.NewFault(502, "MAIL_LOGIN_FAILED", "同济邮箱登录失败，请检查校园账号是否可用于邮箱")
	}
	return client.Send(ctx, address.Address, in.Subject, in.Content)
}

func invalidServiceArguments(message string) *httpx.Fault {
	return httpx.NewFault(400, "INVALID_ARGUMENTS", message)
}
