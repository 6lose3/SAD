package tongji

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fictionalTransport struct{ calls []string }

func (t *fictionalTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.calls = append(t.calls, r.URL.Path)
	var body string
	switch r.URL.Path {
	case "/api/ssoservice/system/loginIn":
		body = `<form id="authen1Form" action="/fictional-action"><input name="authnLcKey" value="fictional"></form><script>$("#spAuthChainCode1").val("fictional-chain")</script>`
	case "/idp/displayVerificationCode.do":
		body = "true"
	default:
		panic("unexpected request in fictional transport")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}
func TestCaptchaStopsBeforePasswordSubmission(t *testing.T) {
	transport := &fictionalTransport{}
	client := NewClient("", "")
	client.HTTPClient.Transport = transport
	flow, err := client.BeginLogin(context.Background(), "20990001")
	if err != nil {
		t.Fatal(err)
	}
	if !flow.NeedsCaptcha {
		t.Fatal("captcha challenge not recognized")
	}
	_, err = flow.Submit(context.Background(), "fictional-password")
	if !errors.Is(err, ErrCaptchaRequired) {
		t.Fatalf("got %v", err)
	}
	if len(transport.calls) != 2 {
		t.Fatal("captcha must stop without fetching an image or submitting credentials")
	}
}
