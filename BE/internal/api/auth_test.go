package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"

	"sad/be/internal/account"
	"sad/be/internal/campus"
	"sad/be/internal/httpx"
	"sad/be/internal/store"
)

const testID = "20990001"
const sitePassword = "fictional-site-password"
const campusPassword = "fictional-campus-password"

type fakeMail struct {
	codes map[string]string
	calls int
	fail  bool
}

func (m *fakeMail) SendCode(_ context.Context, recipient, code string) error {
	m.calls++
	if m.fail {
		return errors.New("fictional SMTP failure")
	}
	m.codes[recipient] = code
	return nil
}

type fakeCampus struct {
	begins       int
	studentID    string
	password     string
	needsCaptcha bool
	connections  map[string]campus.Connection
	queries      int
	queryErr     error
	statusErr    error
}

func (c *fakeCampus) Connect(_ context.Context, id, password string) (campus.Connection, error) {
	c.begins++
	c.studentID = id
	c.password = password
	if c.needsCaptcha {
		return campus.Connection{}, httpx.NewFault(409, "CAPTCHA_REQUIRED", "fictional captcha required")
	}
	connection := campus.Connection{Token: "fictional-connection-token", Connected: true, ExpiresAt: time.Now().Add(time.Hour)}
	c.connections[id] = connection
	return connection, nil
}
func (c *fakeCampus) Status(_ context.Context, id string) (campus.Connection, error) {
	return c.connections[id], c.statusErr
}
func (c *fakeCampus) Disconnect(_ context.Context, id string) error {
	delete(c.connections, id)
	return nil
}
func (c *fakeCampus) Call(context.Context, string, string, string, any, any) error {
	return errors.New("unexpected fake MCP management request")
}
func (c *fakeCampus) Query(context.Context, string, string, campus.Arguments) (any, error) {
	c.queries++
	return map[string]string{"source": "fictional-campus"}, c.queryErr
}

type fixture struct {
	db      *bun.DB
	server  *Server
	mail    *fakeMail
	campus  *fakeCampus
	handler http.Handler
}

func setup(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("SAD_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set SAD_TEST_DATABASE_URL to a disposable database initialized with DB/init.sql")
	}
	db, err := store.OpenDatabase(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(context.Background(), "TRUNCATE users, registration_codes CASCADE"); err != nil {
		t.Fatal(err)
	}
	mail := &fakeMail{codes: make(map[string]string)}
	campus := &fakeCampus{needsCaptcha: true, connections: make(map[string]campus.Connection)}
	server := New(Config{PublicOrigin: "http://site.test", ServiceKey: "fictional-service-key"}, nil, store.NewWorkspaces(db), store.NewConversations(db), account.New(db, mail), slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.campus = campus
	return &fixture{db, server, mail, campus, server.Handler()}
}
func (f *fixture) request(method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var encoded []byte
	if body != nil {
		encoded, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	req.Header.Set("Origin", "http://site.test")
	req.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	f.handler.ServeHTTP(rr, req)
	return rr
}
func wantStatus(t *testing.T, rr *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rr.Code != want {
		t.Fatalf("HTTP %d, want %d: %s", rr.Code, want, rr.Body.String())
	}
}
func cookieNamed(t *testing.T, rr *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range rr.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("missing %s cookie", name)
	return nil
}
func (f *fixture) register(t *testing.T, id string) *httptest.ResponseRecorder {
	t.Helper()
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": id}), 200)
	return f.request("POST", "/api/auth/register", map[string]string{"studentId": id, "password": sitePassword, "code": f.mail.codes[account.Email(id)]})
}
func (f *fixture) sql(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestAccountLifecycle(t *testing.T) {
	f := setup(t)
	wantStatus(t, f.request("GET", "/api/campus/credentials", nil), 401)
	rr := f.register(t, testID)
	wantStatus(t, rr, 200)
	cookie := cookieNamed(t, rr, "sad_session")
	var identity struct {
		Data struct{ User account.Identity }
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &identity); err != nil {
		t.Fatal(err)
	}
	if identity.Data.User.ID != testID || identity.Data.User.StudentID != testID {
		t.Fatal("user identity must be the student ID")
	}
	var hash string
	if err := f.db.NewRaw("SELECT password_hash FROM users WHERE id = ?", testID).Scan(context.Background(), &hash); err != nil {
		t.Fatal(err)
	}
	if hash == sitePassword || bcrypt.CompareHashAndPassword([]byte(hash), []byte(sitePassword)) != nil {
		t.Fatal("site password must be bcrypt hashed")
	}
	if f.campus.begins != 0 {
		t.Fatal("registration must not contact campus")
	}
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID}), 409)
	wantStatus(t, f.request("POST", "/api/auth/register", map[string]string{"studentId": testID, "password": sitePassword, "code": f.mail.codes[account.Email(testID)]}), 400)
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 409)
	wantStatus(t, f.request("POST", "/api/campus/connect", map[string]any{}, cookie), 404)

	rr = f.request("GET", "/api/workspace", nil, cookie)
	wantStatus(t, rr, 200)
	var loaded struct{ Data workspaceResponse }
	if err := json.Unmarshal(rr.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Data.Profile.Email != account.Email(testID) || len(loaded.Data.Services) != 5 ||
		slices.ContainsFunc(loaded.Data.Services, func(service workspaceService) bool { return service.Enabled }) {
		t.Fatal("new account must have a verified profile and all five services disabled")
	}
	loaded.Data.Profile.Email = "other@example.test"
	loaded.Data.Profile.Name = "Fictional Student"
	wantStatus(t, f.request("PUT", "/api/workspace", loaded.Data.Workspace, cookie), 200)
	rr = f.request("GET", "/api/workspace", nil, cookie)
	if !strings.Contains(rr.Body.String(), account.Email(testID)) || strings.Contains(rr.Body.String(), "other@example.test") {
		t.Fatal("verified account email must be immutable")
	}
	if _, err := store.NewConversations(f.db).Create(context.Background(), testID, "fictional conversation", "fake-model"); err != nil {
		t.Fatal(err)
	}

	wantStatus(t, f.request("PUT", "/api/campus/credentials", map[string]string{"password": campusPassword}, cookie), 200)
	stored, err := f.server.accounts.CampusPassword(context.Background(), testID)
	if err != nil || stored != campusPassword {
		t.Fatalf("campus password must be stored as plaintext: %v", err)
	}
	rr = f.request("GET", "/api/campus/credentials", nil, cookie)
	wantStatus(t, rr, 200)
	if strings.Contains(rr.Body.String(), campusPassword) || strings.Contains(rr.Body.String(), hash) {
		t.Fatal("credentials must not be returned")
	}
	if f.campus.begins != 0 {
		t.Fatal("saving password must not contact campus")
	}
	wantStatus(t, f.request("POST", "/api/auth/login", map[string]string{"studentId": testID, "password": campusPassword}), 401)
	rr = f.request("POST", "/api/auth/login", map[string]string{"studentId": testID, "password": sitePassword})
	wantStatus(t, rr, 200)
	secondCookie := cookieNamed(t, rr, "sad_session")
	if f.campus.begins != 0 {
		t.Fatal("site login must not contact campus")
	}
	rr = f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie)
	wantStatus(t, rr, 409)
	if !strings.Contains(rr.Body.String(), "CAPTCHA_REQUIRED") {
		t.Fatal("captcha must directly fail")
	}
	if strings.Contains(rr.Body.String(), "captchaImage") || strings.Contains(rr.Body.String(), "needsCaptcha") {
		t.Fatal("captcha continuation must be removed")
	}
	f.campus.needsCaptcha = false
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 200)
	if f.campus.password != campusPassword {
		t.Fatal("campus connection must use stored campus password")
	}
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 200)
	if f.campus.begins != 2 {
		t.Fatal("successful queries must reuse the connection after one captcha failure and one successful login")
	}
	// Updating credentials invalidates all browser sessions' campus connections.
	f.campus.needsCaptcha = false
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, secondCookie), 200)
	wantStatus(t, f.request("PUT", "/api/campus/credentials", map[string]string{"password": "fictional-new-campus-password"}, cookie), 200)
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 200)
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, secondCookie), 200)
	if f.campus.begins != 3 || f.campus.password != "fictional-new-campus-password" {
		t.Fatal("updated credentials must be picked up automatically and shared by the user's browser sessions")
	}
	wantStatus(t, f.request("POST", "/api/auth/logout", map[string]any{}, cookie), 200)
	wantStatus(t, f.request("GET", "/api/workspace", nil, cookie), 401)
	wantStatus(t, f.request("GET", "/api/workspace", nil, secondCookie), 200)
}

func TestVerificationFailuresAndUniqueness(t *testing.T) {
	f := setup(t)
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": "fake@example.test"}), 400)
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID, "email": "other@example.test"}), 400)
	if f.mail.calls != 0 {
		t.Fatal("invalid recipients must not reach mailer")
	}
	f.mail.fail = true
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID}), 502)
	f.mail.fail = false
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID}), 200)
	if f.mail.codes[account.Email(testID)] == "" {
		t.Fatal("mail must go to student-ID campus address")
	}
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID}), 429)
	good := f.mail.codes[account.Email(testID)]
	wrong := "000000"
	if good == wrong {
		wrong = "111111"
	}
	for i := 0; i < 5; i++ {
		wantStatus(t, f.request("POST", "/api/auth/register", map[string]string{"studentId": testID, "password": sitePassword, "code": wrong}), 400)
	}
	wantStatus(t, f.request("POST", "/api/auth/register", map[string]string{"studentId": testID, "password": sitePassword, "code": good}), 400)
	f.sql(t, "UPDATE registration_codes SET sent_at = CURRENT_TIMESTAMP - INTERVAL '61 seconds' WHERE student_id = ?", testID)
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID}), 200)
	f.sql(t, "UPDATE registration_codes SET expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second' WHERE student_id = ?", testID)
	wantStatus(t, f.request("POST", "/api/auth/register", map[string]string{"studentId": testID, "password": sitePassword, "code": f.mail.codes[account.Email(testID)]}), 400)
	f.sql(t, "UPDATE registration_codes SET sent_at = CURRENT_TIMESTAMP - INTERVAL '61 seconds' WHERE student_id = ?", testID)
	wantStatus(t, f.request("POST", "/api/auth/register-code", map[string]string{"studentId": testID}), 200)
	good = f.mail.codes[account.Email(testID)]
	var wait sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			rr := f.request("POST", "/api/auth/register", map[string]string{"studentId": testID, "password": sitePassword, "code": good})
			results <- rr.Code
		}()
	}
	wait.Wait()
	close(results)
	successes := 0
	for status := range results {
		if status == 200 {
			successes++
		} else if status != 400 {
			t.Fatalf("unexpected concurrent registration status %d", status)
		}
	}
	if successes != 1 {
		t.Fatalf("want one registration success, got %d", successes)
	}
	var count int
	if err := f.db.NewRaw("SELECT count(*) FROM users WHERE id = ?", testID).Scan(context.Background(), &count); err != nil || count != 1 {
		t.Fatalf("student ID must uniquely identify user: %d %v", count, err)
	}
}

func TestExistingWorkspaceSurvivesRegistration(t *testing.T) {
	f := setup(t)
	f.sql(t, "INSERT INTO users (id, name, email, department, grade, avatar) VALUES (?, 'Existing Profile', '', '', '', '')", testID)
	old := store.Empty()
	old.Profile.Name = "Existing Profile"
	if err := store.NewWorkspaces(f.db).SaveUsageThreshold(context.Background(), testID, 67); err != nil {
		t.Fatal(err)
	}
	if _, err := store.NewWorkspaces(f.db).Save(context.Background(), testID, old.Workspace); err != nil {
		t.Fatal(err)
	}
	rr := f.register(t, testID)
	wantStatus(t, rr, 200)
	cookie := cookieNamed(t, rr, "sad_session")
	rr = f.request("GET", "/api/workspace", nil, cookie)
	wantStatus(t, rr, 200)
	var loaded struct{ Data store.State }
	if err := json.Unmarshal(rr.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Data.Profile.Name != "Existing Profile" || loaded.Data.UsageThreshold != 67 || loaded.Data.Profile.Email != account.Email(testID) {
		t.Fatal("registration must preserve existing workspace and bind verified email")
	}
}
