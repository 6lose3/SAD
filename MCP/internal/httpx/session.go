package httpx

import (
	"errors"
	"net/http"
	"net/url"
)

var ErrSessionExpired = errors.New("upstream session expired")

// SessionClient stops an API request at a sign-in redirect.
func SessionClient(client *http.Client, isLogin func(*url.URL) bool) *http.Client {
	apiClient := *client
	apiClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if isLogin(req.URL) {
			return ErrSessionExpired
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &apiClient
}
