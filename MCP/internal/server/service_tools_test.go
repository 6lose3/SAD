package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"sad/mcp/internal/campus"
)

type serviceTestTransport func(*http.Request) (*http.Response, error)

func (f serviceTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func serviceTestSession(t *testing.T, s *Server, token string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	serverSession, err := s.protocol(token, "*").Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "service-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestServiceToolsUseCurrentCampusAccount(t *testing.T) {
	ctx := context.Background()
	s := New(Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.connections = campus.NewConnections(&fictionalCampus{})
	connection, err := s.connections.Connect(ctx, "fictional-site-user", "20990001", "fictional-password")
	if err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	var expireOnDelivery atomic.Bool
	s.services = newServiceTools(serviceTestTransport(func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		if req.URL.Hostname() != "mail.tongji.edu.cn" {
			return nil, fmt.Errorf("unexpected service host %s", req.URL.Hostname())
		}
		res := &http.Response{StatusCode: http.StatusOK, Request: req, Header: make(http.Header)}
		var body string
		switch req.URL.Path {
		case "/coremail/index.jsp":
			if err := req.ParseForm(); err != nil {
				return nil, err
			}
			if req.PostForm.Get("uid") != "20990001" || req.PostForm.Get("password") != "fictional-password" {
				t.Error("Coremail must use the current connection's credentials")
			}
			inboxURL, _ := url.Parse("https://mail.tongji.edu.cn/coremail/XT/index.jsp?sid=mock-session")
			res.Request = req.Clone(req.Context())
			res.Request.URL = inboxURL
		case "/coremail/s/json":
			body = `{"code":"S_OK","total":2,"var":[{"id":"1","subject":"Fictional unread","receivedDate":"2026-11-30 11:00:00","flags":{"read":false}},{"id":"2","subject":"Fictional read","receivedDate":"2026-11-30 10:00:00","flags":{"read":true}}]}`
		case "/coremail/XT/jsp/compose.jsp":
			body = `{"code":"S_OK","var":{"id":"mock-draft","account":"fictional@example.test"}}`
		case "/coremail/common/mbox/compose.jsp":
			var delivery struct {
				Action string `json:"action"`
				Attrs  struct {
					To      []string `json:"to"`
					Subject string   `json:"subject"`
					Content string   `json:"content"`
				} `json:"attrs"`
			}
			if err := json.NewDecoder(req.Body).Decode(&delivery); err != nil {
				return nil, err
			}
			if delivery.Action != "deliver" || len(delivery.Attrs.To) != 1 || delivery.Attrs.To[0] != "recipient@example.test" ||
				delivery.Attrs.Subject != "Fictional subject" || delivery.Attrs.Content != "Fictional message" {
				t.Error("delivery used unexpected content")
			}
			body = `{"code":"S_OK","sentTInfo":"mock-delivery"}`
			if expireOnDelivery.Load() {
				body = `{"code":"FA_INVALID_SESSION"}`
			}
		default:
			return nil, fmt.Errorf("unexpected Coremail route %s", req.URL.Path)
		}
		res.Body = io.NopCloser(strings.NewReader(body))
		return res, nil
	}))

	session := serviceTestSession(t, s, connection.Token)

	catalog, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]*mcp.Tool{}
	for _, tool := range catalog.Tools {
		registered[tool.Name] = tool
	}
	expected := []string{
		"tongji_canvas_todos", "tongji_news_before", "tongji_mail_unread", "tongji_mail_before", "tongji_mail_send",
		"tongji_library_rooms", "tongji_library_available", "tongji_library_schedule", "tongji_library_find",
		"tongji_library_detail", "tongji_library_mine", "tongji_library_reserve", "tongji_library_cancel",
	}
	for _, name := range expected {
		tool := registered[name]
		if tool == nil {
			t.Fatalf("missing MCP tool %s", name)
		}
		write := name == "tongji_mail_send" || name == "tongji_library_reserve" || name == "tongji_library_cancel"
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint == write || tool.Annotations.IdempotentHint == write {
			t.Errorf("incorrect annotations for %s", name)
		}
		if !contains(s.toolScopes(true), name) || contains(s.toolScopes(false), name) == write {
			t.Errorf("incorrect OAuth scopes for %s", name)
		}
		if name == "tongji_library_cancel" && (tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint) {
			t.Error("library cancellation must be annotated as destructive")
		}
	}

	call := func(name string, args any, wantError bool) string {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError != wantError {
			t.Fatalf("%s: got %v, error %v", name, result, err)
		}
		payload, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		return string(payload)
	}

	reply := call("tongji_mail_unread", nil, false)
	if !strings.Contains(reply, "Fictional unread") || strings.Contains(reply, "Fictional read") {
		t.Fatalf("unexpected unread response: %s", reply)
	}
	message := map[string]string{
		"to": "recipient@example.test", "subject": "Fictional subject", "content": "Fictional message",
	}
	reply = call("tongji_mail_send", message, false)
	if !strings.Contains(reply, "mock-delivery") {
		t.Fatalf("missing delivery response: %s", reply)
	}
	reply = call("tongji_library_reserve", map[string]string{
		"roomId": "fictional-room", "date": "2026-12-01", "start": "13:00", "end": "12:00", "purpose": "fictional-study",
	}, true)
	if !strings.Contains(reply, "INVALID_ARGUMENTS") || requests.Load() != 4 {
		t.Fatalf("invalid reservation should fail locally, got %s with %d requests", reply, requests.Load())
	}
	reply = call("tongji_library_cancel", map[string]string{"reservationId": " "}, true)
	if !strings.Contains(reply, "INVALID_ARGUMENTS") || requests.Load() != 4 {
		t.Fatalf("invalid cancellation should fail locally, got %s with %d requests", reply, requests.Load())
	}
	expireOnDelivery.Store(true)
	if reply := call("tongji_mail_send", message, true); !strings.Contains(reply, "CAMPUS_WRITE_UNCONFIRMED") || requests.Load() != 6 {
		t.Fatalf("expired mail delivery must not log in or resend, got %s with %d requests", reply, requests.Load())
	}
	call("tongji_mail_unread", nil, false)
	if requests.Load() != 8 {
		t.Fatalf("next mailbox call must log in with a new session, got %d requests", requests.Load())
	}
}

func TestCanvasAndLibrarySessionLifecycle(t *testing.T) {
	for _, test := range []struct {
		name, host, entry, tool, api string
	}{
		{"Canvas", "canvas.tongji.edu.cn", "/login", "tongji_canvas_todos", "/api/v1/planner/items"},
		{"Library", "space.tongji.edu.cn", "/api/Oauth3/login", "tongji_library_mine", "/api/Member/seminar"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			s := New(Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
			s.connections = campus.NewConnections(&fictionalCampus{})
			var logins, queries, cancellations atomic.Int32
			var expire, rejectExchange, rejectLogin, requireCaptcha atomic.Bool
			s.services = newServiceTools(serviceTestTransport(func(req *http.Request) (*http.Response, error) {
				res := &http.Response{StatusCode: http.StatusOK, Request: req, Header: make(http.Header)}
				redirect := func(target string) {
					res.StatusCode = http.StatusFound
					res.Header.Set("Location", target)
				}
				var body string
				switch req.URL.Hostname() + req.URL.Path {
				case "space.tongji.edu.cn/":
					if req.Header.Get("Cookie") != "" {
						t.Error("new library login must start with a fresh cookie jar")
					}
					res.Header.Set("Set-Cookie", "PHPSESSID=fictional-php-session; Secure; Path=/")
					redirect("/h5/")
				case "space.tongji.edu.cn/h5/":
					if req.URL.Fragment != "" {
						t.Error("library login must hand the CAS callback to the API client")
					}
				case test.host + test.entry:
					if test.name == "Library" && req.URL.Query().Get("code") == "fictional-oauth-code" {
						if cookie, err := req.Cookie("PHPSESSID"); err != nil || cookie.Value != "fictional-php-session" {
							t.Error("OAuth callback must use the PHP session from library entry")
						}
						res.Header.Set("Set-Cookie", "fictional_session=fictional-cookie; Secure; Path=/")
						redirect("/h5/#/cas?cas=fictional%2Bticket%3D")
						break
					}
					logins.Add(1)
					if test.name == "Library" {
						if cookie, err := req.Cookie("PHPSESSID"); err != nil || cookie.Value != "fictional-php-session" {
							t.Error("library sign-in must use the PHP session from library entry")
						}
						redirect("https://iam.tongji.edu.cn/idp/oauth2/authorize")
						break
					}
					if req.Header.Get("Cookie") != "" {
						t.Error("new login must start with a fresh cookie jar")
					}
					redirect("https://iam.tongji.edu.cn/fictional-login")
				case "iam.tongji.edu.cn/fictional-login":
					body = `<form id="authen1Form" action="/fictional-finish"><input name="authnLcKey" value="fictional"></form><script>$("#spAuthChainCode1").val("fictional-chain")</script>`
				case "iam.tongji.edu.cn/idp/oauth2/authorize":
					redirect("/idp/AuthnEngine?authnLcKey=fictional&entityId=fictional-library")
				case "iam.tongji.edu.cn/idp/AuthnEngine":
					if req.Method == http.MethodGet {
						redirect("/idp/authcenter/ActionAuthChain?authnLcKey=fictional&entityId=fictional-library")
					} else {
						if req.URL.Query().Get("entityId") != "fictional-library" || req.URL.Query().Get("currentAuth") != "fictional-auth" {
							t.Error("library login must submit to the IAM form action")
						}
						redirect("/idp/profile/OAUTH2/AuthorizationCode/SSO")
					}
				case "iam.tongji.edu.cn/idp/profile/OAUTH2/AuthorizationCode/SSO":
					redirect("https://" + test.host + test.entry + "?code=fictional-oauth-code")
				case "iam.tongji.edu.cn/idp/displayVerificationCode.do":
					body = "false"
					if requireCaptcha.Load() {
						body = "true"
					}
				case "iam.tongji.edu.cn/idp/authcenter/ActionAuthChain":
					if req.Method == http.MethodGet {
						body = `<form id="authen1Form" action="/idp/AuthnEngine?currentAuth=fictional-auth&amp;authnLcKey=fictional&amp;entityId=fictional-library"><input name="authnLcKey" value="fictional"><input name="j_checkcode" value="请输入验证码"><input name="op" value="login"></form><script>$("#spAuthChainCode1").val("fictional-chain")</script>`
						break
					}
					if test.name == "Library" {
						if err := req.ParseForm(); err != nil {
							return nil, err
						}
						if requireCaptcha.Load() {
							t.Error("login must stop when IAM requires a captcha")
						}
						if req.PostForm.Get("j_password") == "fictional-password" || req.PostForm.Get("j_password") == "" || req.PostForm.Get("j_checkcode") != "请输入验证码" {
							t.Error("IAM must receive the encrypted password and the login form fields")
						}
					}
					body = `{"loginFailed":"false"}`
					if rejectLogin.Load() {
						body = `{"loginFailed":"true","authnErrorTip":"fictional-upstream-auth-detail"}`
					}
				case "iam.tongji.edu.cn/fictional-finish":
					redirect("https://" + test.host + "/fictional-return")
				case test.host + "/fictional-return":
					res.Header.Set("Set-Cookie", "fictional_session=fictional-cookie; Secure; Path=/")
				case test.host + "/api/cas/user":
					var exchange struct{ CAS string }
					if err := json.NewDecoder(req.Body).Decode(&exchange); err != nil {
						return nil, err
					}
					cookie, err := req.Cookie("fictional_session")
					if req.Method != http.MethodPost || exchange.CAS != "fictional+ticket=" || err != nil || cookie.Value != "fictional-cookie" {
						t.Error("CAS exchange must POST the decoded callback ticket with the callback cookie")
					}
					body = `{"code":1,"member":{"id":"fictional-member","token":"fictional-token"}}`
					if rejectExchange.Load() {
						body = `{"code":0,"msg":"fictional-upstream-detail"}`
					}
				case test.host + test.api:
					queries.Add(1)
					cookie, err := req.Cookie("fictional_session")
					if err != nil || cookie.Value != "fictional-cookie" {
						t.Error("API call must use the cookie from login")
					}
					if test.name == "Canvas" {
						body = "[]"
						if expire.Swap(false) {
							redirect("/login")
						}
					} else {
						if req.Header.Get("Authorization") != "bearerfictional-token" {
							t.Error("library request must use the token from the ticket exchange")
						}
						body = `{"code":1,"data":{"last_page":1,"data":[{"id":"fictional-booking","nameMerge":"嘉定校区图书馆-二楼-虚构研习室","booker":"fictional-member","status":"2","oksign":1}]}}`
						if expire.Swap(false) {
							res.StatusCode = http.StatusUnauthorized
						}
					}
				case "space.tongji.edu.cn/api/space/seminarCancel":
					var request struct {
						ID string
					}
					if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
						return nil, err
					}
					if request.ID != "fictional-booking" || req.Header.Get("Authorization") != "bearerfictional-token" {
						t.Error("cancellation must use the verified reservation and current session")
					}
					cancellations.Add(1)
					body = `{"code":1}`
				default:
					return nil, fmt.Errorf("unexpected fictional service request %s", req.URL.Path)
				}
				res.Body = io.NopCloser(strings.NewReader(body))
				return res, nil
			}))
			connect := func(id string) string {
				t.Helper()
				connection, err := s.connections.Connect(ctx, id, id, "fictional-password")
				if err != nil {
					t.Fatal(err)
				}
				return connection.Token
			}
			call := func(session *mcp.ClientSession, wantFault string) string {
				t.Helper()
				result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: test.tool})
				if err != nil {
					t.Fatal(err)
				}
				content, err := json.Marshal(result.Content)
				if err != nil {
					t.Fatal(err)
				}
				if result.IsError != (wantFault != "") || (wantFault != "" && !strings.Contains(string(content), wantFault)) {
					t.Fatalf("unexpected tool result: %s", content)
				}
				return string(content)
			}
			token := connect("20990001")
			first := serviceTestSession(t, s, token)
			call(first, "")
			call(serviceTestSession(t, s, token), "")
			if logins.Load() != 1 || queries.Load() != 2 {
				t.Fatalf("two calls for one user should log in once, got %d logins and %d queries", logins.Load(), queries.Load())
			}

			second := serviceTestSession(t, s, connect("20990002"))
			call(second, "")
			expire.Store(true)
			call(first, "CAMPUS_SERVICE_SESSION_EXPIRED")
			call(second, "")
			if logins.Load() != 2 || queries.Load() != 5 {
				t.Fatalf("session expiration must not retry or evict the other user, got %d logins and %d queries", logins.Load(), queries.Load())
			}
			call(first, "")
			s.connections.Revoke("20990001")
			call(serviceTestSession(t, s, connect("20990001")), "")
			if logins.Load() != 4 || queries.Load() != 7 {
				t.Fatalf("the next call and a replacement connection should each log in, got %d logins and %d queries", logins.Load(), queries.Load())
			}
			if test.name == "Library" {
				rejectExchange.Store(true)
				failure := call(serviceTestSession(t, s, connect("20990003")), "LIBRARY_LOGIN_FAILED")
				if !strings.Contains(failure, "CAS 票据兑换未返回登录会话") || strings.Contains(failure, "fictional-upstream-detail") {
					t.Fatalf("expected a safe CAS exchange error, got %s", failure)
				}
				if logins.Load() != 5 || queries.Load() != 7 {
					t.Fatalf("a failed CAS exchange must stop the login, got %d logins and %d queries", logins.Load(), queries.Load())
				}
				rejectLogin.Store(true)
				failure = call(serviceTestSession(t, s, connect("20990004")), "LIBRARY_LOGIN_FAILED")
				if !strings.Contains(failure, "同济统一认证拒绝了登录") || strings.Contains(failure, "fictional-upstream-auth-detail") {
					t.Fatalf("expected a safe IAM rejection error, got %s", failure)
				}
				requireCaptcha.Store(true)
				call(serviceTestSession(t, s, connect("20990005")), "CAPTCHA_REQUIRED")
				result, err := second.CallTool(ctx, &mcp.CallToolParams{
					Name: "tongji_library_cancel", Arguments: map[string]string{"reservationId": "fictional-booking"},
				})
				if err != nil || result.IsError || cancellations.Load() != 1 || logins.Load() != 7 {
					t.Fatalf("expected confirmed cancellation using the existing session, got %v, %v", result, err)
				}
			}
		})
	}
}
