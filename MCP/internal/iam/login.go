package iam

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const iamURL = "https://iam.tongji.edu.cn"

// The same public key and PKCS#1 v1.5 encryption used by MCP/internal/tongji/password.go.
const passwordPublicKey = "MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQC9t16RqQWUE/J1IyOfoNHc4r/h6RPnXcWTJ4IbhQVUsEqMMm65F0hiytAgozXmVw68yPJywbpblDrx9zl1wdRcdHCoUvmPdr9/oCQtpQyVc7BXZIN6wJlD6MTeMeni+N0toNPxfXjiAawjNHGZZuT8wQpNEMwsVyJ/lonXaVdGZwIDAQAB"

var (
	ErrCaptcha       = errors.New("IAM requires a picture captcha; stop and log in manually")
	ErrLoginRejected = errors.New("IAM rejected the login")
)

type loginForm struct {
	page   *url.URL
	action *url.URL
	fields url.Values
}

// Login follows the service's entry URL through IAM, then returns to that service.
// The caller retains the same HTTP client and cookie jar for subsequent requests.
func Login(ctx context.Context, client *http.Client, entryURL, studentID, password string) error {
	_, err := loginURL(ctx, client, entryURL, studentID, password)
	return err
}

// LoginRedirect returns the service callback without loading its browser page.
func LoginRedirect(ctx context.Context, client *http.Client, entryURL, studentID, password string, isCallback func(*url.URL) bool) (*url.URL, error) {
	loginClient := *client
	stop := errors.New("reached SSO callback")
	var callback *url.URL
	loginClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if client.CheckRedirect != nil {
			if err := client.CheckRedirect(req, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if isCallback(req.URL) {
			callback = req.URL
			return stop
		}
		return nil
	}
	_, err := loginURL(ctx, &loginClient, entryURL, studentID, password)
	if errors.Is(err, stop) {
		return callback, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, errors.New("SSO did not return the expected service callback")
}

func loginURL(ctx context.Context, client *http.Client, entryURL, studentID, password string) (*url.URL, error) {
	entry, err := url.Parse(entryURL)
	if err != nil {
		return nil, err
	}
	page, body, err := getPage(ctx, client, entryURL)
	if err != nil {
		return nil, err
	}
	if page.Hostname() != "iam.tongji.edu.cn" {
		return nil, fmt.Errorf("login did not open IAM (current page: %s)", page.Hostname())
	}
	form, err := parseLoginForm(body, page)
	if err != nil {
		return nil, err
	}
	form.fields.Set("j_username", studentID)

	check := url.Values{
		"j_username":      {studentID},
		"j_authMethodID":  {"1"},
		"spAuthChainCode": {form.fields.Get("spAuthChainCode")},
	}
	resp, err := postForm(ctx, client, iamURL+"/idp/displayVerificationCode.do", check, page.String(), true)
	if err != nil {
		return nil, err
	}
	checkBody, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	needsCaptcha, err := strconv.ParseBool(strings.TrimSpace(string(checkBody)))
	if err != nil {
		return nil, fmt.Errorf("IAM captcha check: %w", err)
	}
	if needsCaptcha {
		return nil, ErrCaptcha
	}

	encrypted, err := encryptPassword(password)
	if err != nil {
		return nil, err
	}
	form.fields.Set("j_password", encrypted)
	authURL := iamURL + "/idp/authcenter/ActionAuthChain?" + url.Values{
		"authnLcKey": {form.fields.Get("authnLcKey")},
	}.Encode()
	resp, err = postForm(ctx, client, authURL, form.fields, page.String(), true)
	if err != nil {
		return nil, err
	}
	var result struct {
		LoginFailed   string `json:"loginFailed"`
		AuthnErrorTip string `json:"authnErrorTip"`
		View          string `json:"view"`
	}
	err = json.NewDecoder(resp.Body).Decode(&result)
	resp.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("IAM login response: %w", err)
	}
	if strings.Contains(strings.ToLower(result.View), "captcha") || strings.Contains(strings.ToLower(result.View), "kaptcha") || strings.Contains(result.AuthnErrorTip, "验证码") {
		return nil, ErrCaptcha
	}
	if result.LoginFailed == "true" {
		return nil, ErrLoginRejected
	}
	if result.LoginFailed != "false" {
		return nil, errors.New("IAM did not confirm the login")
	}

	// The AJAX password check alone does not complete SSO. Submit the original
	// form so the identity provider can redirect back to the service.
	resp, err = postForm(ctx, client, form.action.String(), form.fields, page.String(), false)
	if err != nil {
		return nil, err
	}
	endPage := resp.Request.URL
	endBody, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if endPage.Hostname() == "iam.tongji.edu.cn" {
		// SAML sometimes finishes with a browser auto-submit form rather than 302.
		saml, parseErr := parseNamedForm(string(endBody), endPage, "SAMLResponse")
		if parseErr != nil {
			return nil, fmt.Errorf("IAM did not return to %s: %w", entry.Hostname(), parseErr)
		}
		resp, err = postForm(ctx, client, saml.action.String(), saml.fields, endPage.String(), false)
		if err != nil {
			return nil, err
		}
		endPage = resp.Request.URL
		resp.Body.Close()
	}
	if endPage.Hostname() != entry.Hostname() {
		return nil, fmt.Errorf("SSO ended on %s instead of %s", endPage.Hostname(), entry.Hostname())
	}
	return endPage, nil
}

func getPage(ctx context.Context, client *http.Client, target string) (*url.URL, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("login page: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	return resp.Request.URL, string(data), err
}

func postForm(ctx context.Context, client *http.Client, target string, values url.Values, referer string, ajax bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("Origin", iamURL)
	req.Header.Set("Referer", referer)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if ajax {
		req.Header.Set("Accept", "*/*")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("IAM %s: HTTP %d", req.URL.Path, resp.StatusCode)
	}
	return resp, nil
}

func parseLoginForm(page string, pageURL *url.URL) (loginForm, error) {
	formHTML := regexp.MustCompile(`(?s)<form\b[^>]*\bid=["']authen1Form["'][^>]*>.*?</form>`).FindString(page)
	if formHTML == "" {
		return loginForm{}, errors.New("IAM login form authen1Form not found")
	}
	form, err := parseForm(formHTML, pageURL)
	if err != nil {
		return loginForm{}, err
	}
	chain := regexp.MustCompile(`\$\(["']#spAuthChainCode1["']\)\.val\(\s*["']([^"']+)["']\s*\)`).FindStringSubmatch(page)
	if len(chain) == 0 {
		return loginForm{}, errors.New("IAM spAuthChainCode not found")
	}
	form.fields.Set("spAuthChainCode", chain[1])
	return form, nil
}

func parseNamedForm(page string, pageURL *url.URL, field string) (loginForm, error) {
	for _, formHTML := range regexp.MustCompile(`(?s)<form\b[^>]*>.*?</form>`).FindAllString(page, -1) {
		form, err := parseForm(formHTML, pageURL)
		if err == nil && form.fields.Has(field) {
			return form, nil
		}
	}
	return loginForm{}, fmt.Errorf("form with %s not found", field)
}

func parseForm(formHTML string, pageURL *url.URL) (loginForm, error) {
	opening := formHTML[:strings.Index(formHTML, ">")]
	action, err := pageURL.Parse(attribute(opening, "action"))
	if err != nil {
		return loginForm{}, err
	}
	fields := url.Values{}
	for _, input := range regexp.MustCompile(`<input\b[^>]*>`).FindAllString(formHTML, -1) {
		if name := attribute(input, "name"); name != "" {
			fields.Set(name, attribute(input, "value"))
		}
	}
	return loginForm{page: pageURL, action: action, fields: fields}, nil
}

func attribute(tag, name string) string {
	match := regexp.MustCompile(`\b` + name + `\s*=\s*(?:"([^"]*)"|'([^']*)')`).FindStringSubmatch(tag)
	if len(match) == 0 {
		return ""
	}
	return html.UnescapeString(match[1] + match[2])
}

func encryptPassword(password string) (string, error) {
	der, err := base64.StdEncoding.DecodeString(passwordPublicKey)
	if err != nil {
		return "", err
	}
	public, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return "", err
	}
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, public.(*rsa.PublicKey), []byte(password))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(encrypted), nil
}
