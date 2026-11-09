package account

import (
	"context"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSMTPDelivery(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	received := make(chan string, 1)
	failures := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			failures <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		protocol := textproto.NewConn(conn)
		_ = protocol.PrintfLine("220 fake.test SMTP")
		recipient := ""
		for {
			line, err := protocol.ReadLine()
			if err != nil {
				failures <- err
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"), strings.HasPrefix(line, "MAIL FROM:"):
				_ = protocol.PrintfLine("250 fake.test")
			case strings.HasPrefix(line, "RCPT TO:"):
				recipient = line
				_ = protocol.PrintfLine("250 accepted")
			case line == "DATA":
				_ = protocol.PrintfLine("354 send message")
				data, err := protocol.ReadDotBytes()
				if err != nil {
					failures <- err
					return
				}
				received <- recipient + "\n" + string(data)
				_ = protocol.PrintfLine("250 queued")
			case line == "QUIT":
				_ = protocol.PrintfLine("221 bye")
				return
			default:
				failures <- fmt.Errorf("unexpected SMTP command %q", line)
				return
			}
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	mailer, err := NewSMTPMailer(SMTPConfig{Host: host, Port: port, From: "Site <site@example.test>", TLSMode: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if err := mailer.SendCode(context.Background(), "20990001@tongji.edu.cn", "123456"); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-received:
		if !strings.Contains(message, "RCPT TO:<20990001@tongji.edu.cn>") || !strings.Contains(message, "123456") || !strings.Contains(message, "10 分钟") {
			t.Fatalf("incorrect SMTP message: %s", message)
		}
	case err := <-failures:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("SMTP delivery timed out")
	}
}

func TestSMTPConfiguration(t *testing.T) {
	mailer, err := NewSMTPMailer(SMTPConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if err := mailer.SendCode(context.Background(), "20990001@tongji.edu.cn", "123456"); err == nil {
		t.Fatal("missing SMTP must not report success")
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "fake.test", From: "invalid", TLSMode: "starttls"}); err == nil {
		t.Fatal("invalid sender must be rejected")
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "fake.test", From: "site@example.test", TLSMode: "invalid"}); err == nil {
		t.Fatal("invalid TLS mode must be rejected")
	}
}
