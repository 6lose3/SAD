package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"sad/be/internal/store"
)

func readState(t *testing.T, f *fixture, cookie *http.Cookie) workspaceResponse {
	t.Helper()
	rr := f.request("GET", "/api/workspace", nil, cookie)
	wantStatus(t, rr, 200)
	var result struct{ Data workspaceResponse }
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Data
}

func TestWorkspaceOnlyAcceptsOfficialServiceSettings(t *testing.T) {
	f := setup(t)
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	const legacyService = `{"id":"fictional-custom","owned":true,"review":"已公开","url":"https://mcp.example.test"}`
	f.sql(t, `INSERT INTO workspaces (user_id, body)
		VALUES (?, jsonb_build_object('services', ?::jsonb, 'enabledServices', '["campus"]'::jsonb))`, testID, "["+legacyService+"]")

	before := readState(t, f, cookie)
	wantIDs := []string{"academic", "canvas", "mail", "news", "library"}
	if len(before.Services) != len(wantIDs) || !slices.Equal(before.EnabledServices, wantIDs) {
		t.Fatalf("legacy service setting did not expand to all five services: %+v", before.Services)
	}
	for i, service := range before.Services {
		if service.ID != wantIDs[i] || !service.Enabled {
			t.Fatalf("unexpected service in the expanded list: %+v", service)
		}
	}
	for _, body := range []string{
		`{"services":[` + legacyService + `]}`,
		`{"enabledServices":["fictional-custom"]}`,
		`{"enabledServices":["canvas","canvas"]}`,
		`{"enabledServices":["campus","library"]}`,
	} {
		wantStatus(t, f.request("PUT", "/api/workspace", json.RawMessage(body), cookie), 400)
	}

	body := store.Empty().Workspace
	body.EnabledServices = []string{"canvas", "library"}
	wantStatus(t, f.request("PUT", "/api/workspace", body, cookie), 200)
	for _, service := range readState(t, f, cookie).Services {
		if service.Enabled != slices.Contains(body.EnabledServices, service.ID) {
			t.Fatalf("service preference was not saved independently: %+v", service)
		}
	}
	secondCookie := cookieNamed(t, f.register(t, "20990002"), "sad_session")
	if len(readState(t, f, secondCookie).EnabledServices) != 0 {
		t.Fatal("service preference leaked across accounts")
	}
	var legacyID string
	if err := f.db.NewRaw("SELECT body->'services'->0->>'id' FROM workspaces WHERE user_id = ?", testID).Scan(context.Background(), &legacyID); err != nil {
		t.Fatal(err)
	}
	if legacyID != "fictional-custom" {
		t.Fatal("saving preferences changed the legacy service record")
	}
	body.EnabledServices = []string{}
	wantStatus(t, f.request("PUT", "/api/workspace", body, cookie), 200)
	if len(readState(t, f, cookie).EnabledServices) != 0 || f.campus.begins != 0 {
		t.Fatal("all services should be disabled without a campus login")
	}
}

func TestSettingsPersistenceAndIsolation(t *testing.T) {
	f := setup(t)
	rr := f.register(t, testID)
	wantStatus(t, rr, 200)
	cookie := cookieNamed(t, rr, "sad_session")
	stale := readState(t, f, cookie)
	profile := map[string]string{"name": "测试同学", "department": "虚构学院", "grade": "2026 级"}
	wantStatus(t, f.request("PUT", "/api/settings/profile", profile), 401)
	wantStatus(t, f.request("PUT", "/api/settings/profile", profile, cookie), 200)
	wantStatus(t, f.request("PUT", "/api/settings/preferences", store.Preferences{Tasks: true, Mail: true}, cookie), 200)
	wantStatus(t, f.request("PUT", "/api/settings/usage-threshold", map[string]int{"usageThreshold": 63}, cookie), 200)
	// An old background save must not overwrite settings saved independently.
	wantStatus(t, f.request("PUT", "/api/workspace", stale.Workspace, cookie), 200)
	state := readState(t, f, cookie)
	if state.Profile.Name != profile["name"] || state.Profile.Department != profile["department"] || state.Profile.Grade != profile["grade"] || !state.Preferences.Tasks || !state.Preferences.Mail || state.UsageThreshold != 63 {
		t.Fatalf("settings did not survive stale workspace save: %+v", state)
	}
	wantStatus(t, f.request("PUT", "/api/settings/profile", map[string]string{"name": " ", "department": "", "grade": ""}, cookie), 400)
	wantStatus(t, f.request("PUT", "/api/settings/profile", map[string]string{"name": "测试", "email": "other@example.test"}, cookie), 400)
	for _, value := range []any{0, 101, 1.5} {
		wantStatus(t, f.request("PUT", "/api/settings/usage-threshold", map[string]any{"usageThreshold": value}, cookie), 400)
	}
	wantStatus(t, f.request("PUT", "/api/settings/preferences", map[string]any{"mail": "true"}, cookie), 400)
	if readState(t, f, cookie).UsageThreshold != 63 {
		t.Fatal("invalid save changed stored threshold")
	}
	second := f.register(t, "20990002")
	secondCookie := cookieNamed(t, second, "sad_session")
	secondState := readState(t, f, secondCookie)
	if secondState.Profile.Name == profile["name"] || secondState.Preferences.Tasks || secondState.UsageThreshold != 80 {
		t.Fatal("settings leaked across accounts")
	}
	// Read after a new site login, rather than relying on frontend state.
	login := f.request("POST", "/api/auth/login", map[string]string{"studentId": testID, "password": sitePassword})
	wantStatus(t, login, 200)
	if readState(t, f, cookieNamed(t, login, "sad_session")).Profile.Name != profile["name"] {
		t.Fatal("profile was not persisted")
	}
	if f.campus.begins != 0 {
		t.Fatal("settings must not contact campus")
	}
}

func TestAgentServiceSettingsSurviveWorkspaceSaves(t *testing.T) {
	f := setup(t)
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	stale := readState(t, f, cookie).Workspace
	const path = "/api/settings/agent-services/"
	wantStatus(t, f.request("PUT", path+"canvas", map[string]bool{"enabled": false}), 401)
	wantStatus(t, f.request("PUT", path+"unknown", map[string]bool{"enabled": false}, cookie), 400)
	wantStatus(t, f.request("PUT", path+"canvas", map[string]bool{}, cookie), 400)
	wantStatus(t, f.request("PUT", path+"canvas", map[string]bool{"enabled": false}, cookie), 200)
	wantStatus(t, f.request("PUT", path+"mail", map[string]bool{"enabled": false}, cookie), 200)
	wantStatus(t, f.request("PUT", "/api/workspace", stale, cookie), 200)
	wantStatus(t, f.request("PUT", "/api/workspace", map[string]any{"agentServices": map[string]bool{"canvas": true}}, cookie), 400)
	for _, service := range readState(t, f, cookie).Services {
		wantAgent := service.ID != "canvas" && service.ID != "mail"
		if service.AgentEnabled != wantAgent || service.Enabled {
			t.Fatalf("stale workspace save changed the independent setting: %+v", service)
		}
	}
	other := cookieNamed(t, f.register(t, "20990002"), "sad_session")
	for _, service := range readState(t, f, other).Services {
		if !service.AgentEnabled || service.Enabled {
			t.Fatalf("agent setting leaked to another account: %+v", service)
		}
	}
	if f.campus.begins != 0 {
		t.Fatal("changing Agent permissions must not log into campus")
	}
}

func avatarRequest(f *fixture, data []byte, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/settings/avatar", bytes.NewReader(data))
	req.Header.Set("Origin", "http://site.test")
	req.Header.Set("Content-Type", "image/png")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	f.handler.ServeHTTP(rr, req)
	return rr
}

func TestAvatarValidationAndStorageFailure(t *testing.T) {
	f := setup(t)
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	wantStatus(t, avatarRequest(f, []byte("image"), nil), 401)
	wantStatus(t, avatarRequest(f, []byte("not an image"), cookie), 400)
	wantStatus(t, avatarRequest(f, bytes.Repeat([]byte("x"), maxAvatarSize+1), cookie), 413)
	wantStatus(t, avatarRequest(f, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), cookie), 400)
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, avatarRequest(f, encoded.Bytes()[:40], cookie), 400)
	// A local fake S3 endpoint fails writes, with no external network requests.
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			w.WriteHeader(200)
			return
		}
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "application/xml")
			io.WriteString(w, `<LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/">us-east-1</LocationConstraint>`)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(503)
		io.WriteString(w, `<Error><Code>ServiceUnavailable</Code><Message>fictional storage outage</Message></Error>`)
	}))
	defer storage.Close()
	imageStore, err := store.NewImages(context.Background(), strings.TrimPrefix(storage.URL, "http://"), "fictional-access", "fictional-secret", "garage", "images")
	if err != nil {
		t.Fatal(err)
	}
	f.server.images = imageStore
	wantStatus(t, avatarRequest(f, encoded.Bytes(), cookie), 500)
	if readState(t, f, cookie).Profile.Avatar != "" {
		t.Fatal("failed upload must not change avatar")
	}
}

func TestAvatarS3RoundTrip(t *testing.T) {
	endpoint := os.Getenv("SAD_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("set SAD_TEST_S3_ENDPOINT for real S3 round-trip")
	}
	f := setup(t)
	imageStore, err := store.NewImages(context.Background(), endpoint, os.Getenv("SAD_TEST_S3_ACCESS_KEY"), os.Getenv("SAD_TEST_S3_SECRET_KEY"), "garage", os.Getenv("SAD_TEST_S3_BUCKET"))
	if err != nil {
		t.Fatal(err)
	}
	f.server.images = imageStore
	cookie := cookieNamed(t, f.register(t, testID), "sad_session")
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	// Incompressible, fictional image exceeds the old Nginx 64 KB limit.
	n := uint32(7)
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			n = 1664525*n + 1013904223
			img.SetRGBA(x, y, color.RGBA{uint8(n), uint8(n >> 8), uint8(n >> 16), 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if encoded.Len() <= 64<<10 {
		t.Fatal("test image must exceed 64 KB")
	}
	rr := avatarRequest(f, encoded.Bytes(), cookie)
	wantStatus(t, rr, 200)
	url := readState(t, f, cookie).Profile.Avatar
	if !strings.HasPrefix(url, "/api/images/") || strings.Contains(url, "base64") {
		t.Fatal("avatar must be an image URL")
	}
	download := f.request("GET", url, nil, cookie)
	wantStatus(t, download, 200)
	if !bytes.Equal(encoded.Bytes(), download.Body.Bytes()) || download.Header().Get("Content-Type") != "image/png" {
		t.Fatal("image round-trip mismatch")
	}
	wantStatus(t, f.request("GET", url, nil), 401)
	secondCookie := cookieNamed(t, f.register(t, "20990002"), "sad_session")
	wantStatus(t, f.request("GET", url, nil, secondCookie), 404)
	if f.campus.begins != 0 {
		t.Fatal("upload must not contact campus")
	}
}
