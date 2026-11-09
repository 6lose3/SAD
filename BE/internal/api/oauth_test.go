package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"
)

type approvalCampus struct {
	fakeCampus
	user     string
	approved bool
}

func (c *approvalCampus) Call(_ context.Context, method, path, token string, input, output any) error {
	if method != "POST" || path != "/internal/oauth/approve" || token != "" {
		return errors.New("unexpected management call")
	}
	data := input.(map[string]any)
	c.user = data["userId"].(string)
	c.approved = data["approve"].(bool)
	*output.(*any) = map[string]string{"redirect": "http://127.0.0.1/callback?code=fictional"}
	return nil
}
func TestOAuthApprovalUsesSiteIdentity(t *testing.T) {
	server := New(Config{PublicOrigin: "http://site.test"}, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	campus := &approvalCampus{}
	server.campus = campus
	token, _ := server.sessions.Create(testID)
	f := &fixture{server: server, handler: server.Handler()}
	cookie := &http.Cookie{Name: "sad_session", Value: token}
	wantStatus(t, f.request("POST", "/api/oauth/authorize", map[string]any{"requestId": "fictional-request", "approve": true}), 401)
	wantStatus(t, f.request("POST", "/api/oauth/authorize", map[string]any{"requestId": "fictional-request", "approve": true, "userId": "someone-else"}, cookie), 400)
	wantStatus(t, f.request("POST", "/api/oauth/authorize", map[string]any{"requestId": "fictional-request", "approve": true}, cookie), 200)
	if campus.user != testID || !campus.approved {
		t.Fatal("MCP approval must use verified site identity")
	}
}
