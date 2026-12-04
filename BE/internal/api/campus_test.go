package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"sad/be/internal/campus"
	"sad/be/internal/httpx"
)

func TestAutomaticCampusConnectionLifecycle(t *testing.T) {
	f := setup(t)
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	f.campus.needsCaptcha = false
	wantStatus(t, f.request("PUT", "/api/campus/credentials", map[string]string{"password": campusPassword}, cookie), 200)
	query := func() { wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 200) }
	query()
	query()
	if f.campus.begins != 1 {
		t.Fatal("queries must reuse an active connection")
	}
	connection := f.server.connections[testID]
	connection.ExpiresAt = time.Now().Add(-time.Second)
	f.server.connections[testID] = connection
	query()
	if f.campus.begins != 2 {
		t.Fatal("expired connection must be established before the next query")
	}
	// A restarted MCP has lost the record even if BE's cached token is unexpired.
	delete(f.campus.connections, testID)
	query()
	if f.campus.begins != 3 {
		t.Fatal("lost MCP connection must be reestablished before querying")
	}
	f.server.connections = make(map[string]campus.Connection)
	query()
	if f.campus.begins != 4 {
		t.Fatal("lost BE cache must be rebuilt from saved credentials")
	}
	f.campus.statusErr = httpx.NewFault(502, "MCP_UNAVAILABLE", "fictional unavailable MCP")
	queries := f.campus.queries
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 502)
	if f.campus.begins != 4 || f.campus.queries != queries {
		t.Fatal("status errors must fail without reconnecting or querying")
	}
	rr := f.request("GET", "/api/campus/credentials", nil, cookie)
	wantStatus(t, rr, 200)
	if strings.Contains(rr.Body.String(), campusPassword) || strings.Contains(rr.Body.String(), "token") {
		t.Fatal("settings must not return credentials or depend on MCP availability")
	}
	f.campus.statusErr = nil
	f.campus.queryErr = httpx.NewFault(409, "CAMPUS_SESSION_EXPIRED", "fictional expired session")
	wantStatus(t, f.request("POST", "/api/tools/tongji_grades", map[string]any{}, cookie), 409)
	if f.campus.begins != 4 || f.campus.queries != queries+1 {
		t.Fatal("failed business requests must not be retried")
	}
}

func TestConcurrentCampusConnectionCreation(t *testing.T) {
	f := setup(t)
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	f.campus.needsCaptcha = false
	wantStatus(t, f.request("PUT", "/api/campus/credentials", map[string]string{"password": campusPassword}, cookie), 200)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if _, err := f.server.campusToken(context.Background(), testID); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if f.campus.begins != 1 {
		t.Fatal("concurrent requests must share one connection")
	}
}

func TestMCPConnectionCallbackRequiresServiceKey(t *testing.T) {
	f := setup(t)
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	f.campus.needsCaptcha = false
	wantStatus(t, f.request("PUT", "/api/campus/credentials", map[string]string{"password": campusPassword}, cookie), 200)
	request := func(key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/internal/campus/ensure", bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-SAD-Service-Key", key)
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		return w
	}
	wantStatus(t, request("", `{"userId":"20990001"}`), http.StatusUnauthorized)
	wantStatus(t, request("wrong", `{"userId":"20990001"}`), http.StatusUnauthorized)
	wantStatus(t, request(f.server.config.ServiceKey, `{"userId":"not-a-student"}`), http.StatusBadRequest)
	if f.campus.begins != 0 {
		t.Fatal("invalid callbacks must not establish a connection")
	}
	rr := request(f.server.config.ServiceKey, `{"userId":"20990001"}`)
	wantStatus(t, rr, http.StatusOK)
	if !strings.Contains(rr.Body.String(), `"ready":true`) || strings.Contains(rr.Body.String(), campusPassword) || strings.Contains(rr.Body.String(), "token") {
		t.Fatal("callback may acknowledge readiness only, without returning credentials")
	}
	if f.campus.begins != 1 || f.campus.studentID != testID {
		t.Fatal("callback must establish the authorized user's connection")
	}
}
