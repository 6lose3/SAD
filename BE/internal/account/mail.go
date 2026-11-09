// Package account owns site accounts, email verification and stored campus credentials.
package account

import (
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"sad/be/internal/httpx"
)

type Mailer interface {
	SendCode(context.Context, string, string) error
}

type SMTPConfig struct{ Host, Port, Username, Password, From, TLSMode string }
type SMTPMailer struct{ config SMTPConfig }

func NewSMTPMailer(cfg SMTPConfig) (*SMTPMailer, error) {
	if cfg.Host != "" {
		if _, err := mail.ParseAddress(cfg.From); err != nil {
			return nil, fmt.Errorf("SMTP_FROM 无效: %w", err)
		}
		if cfg.TLSMode != "starttls" && cfg.TLSMode != "tls" && cfg.TLSMode != "none" {
			return nil, fmt.Errorf("SMTP_TLS 必须是 starttls、tls 或 none")
		}
	}
	return &SMTPMailer{cfg}, nil
}

func (m *SMTPMailer) SendCode(ctx context.Context, recipient, code string) error {
	cfg := m.config
	if cfg.Host == "" {
		return httpx.NewFault(503, "MAIL_NOT_CONFIGURED", "注册邮件服务尚未配置，请联系管理员")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(cfg.Host, cfg.Port))
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	rawConn := conn
	stop := context.AfterFunc(ctx, func() { _ = rawConn.Close() })
	defer stop()
	tlsConfig := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	if cfg.TLSMode == "tls" {
		secure := tls.Client(conn, tlsConfig)
		if err := secure.HandshakeContext(ctx); err != nil {
			return err
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if cfg.TLSMode == "starttls" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return err
		}
	}
	from, _ := mail.ParseAddress(cfg.From)
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := strings.Join([]string{
		"From: " + from.String(), "To: " + recipient,
		"Subject: " + mime.BEncoding.Encode("UTF-8", "济事通注册验证码"),
		"MIME-Version: 1.0", "Content-Type: text/plain; charset=UTF-8", "",
		"你的济事通注册验证码是：" + code,
		"验证码 10 分钟内有效。如非本人操作，请忽略此邮件。", "",
	}, "\r\n")
	if _, err := writer.Write([]byte(message)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
