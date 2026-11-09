package tongji

import (
	"context"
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

var ErrCaptchaRequired = errors.New("campus captcha required")

const iamURL = "https://iam.tongji.edu.cn"

type LoginFlow struct {
	NeedsCaptcha bool

	client *Client
	page   *url.URL
	action *url.URL
	fields url.Values
}

// BeginLogin 从教务登录入口跳转到 IAM，读取本次认证参数并检查验证码。
func (c *Client) BeginLogin(ctx context.Context, studentID string) (*LoginFlow, error) {
	c.debugf("[login] stage=IAM_page")
	resp, err := c.authRequest(ctx, http.MethodGet, BaseURL+"/api/ssoservice/system/loginIn", nil, BaseURL+"/ssologin")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	page, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	flow, err := parseLoginPage(string(page), resp.Request.URL)
	if err != nil {
		return nil, err
	}

	flow.client = c
	flow.fields.Set("j_username", studentID)
	c.debugf("[login] stage=IAM_form action=%s authnLcKey_present=%t chain_present=%t", debugURL(flow.action), flow.fields.Get("authnLcKey") != "", flow.fields.Get("spAuthChainCode") != "")

	resp, err = c.authRequest(ctx, http.MethodPost, iamURL+"/idp/displayVerificationCode.do", url.Values{
		"j_username":      {studentID},
		"j_authMethodID":  {"1"},
		"spAuthChainCode": {flow.fields.Get("spAuthChainCode")},
	}, flow.page.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	flow.NeedsCaptcha, err = strconv.ParseBool(strings.TrimSpace(string(result)))
	if err != nil {
		return nil, err
	}
	c.debugf("[login] stage=captcha_check required=%t", flow.NeedsCaptcha)

	return flow, nil
}

// Submit 用密码完成 IAM 认证、OAuth 跳转及教务会话交换。

func (f *LoginFlow) Submit(ctx context.Context, password string) (Session, error) {
	f.client.debugf("[login] stage=IAM_password captcha_required=%t", f.NeedsCaptcha)
	encrypted, err := encryptPassword(password, passwordPublicKey)
	if err != nil {
		return Session{}, err
	}

	f.fields.Set("j_password", encrypted)
	if f.NeedsCaptcha {
		return Session{}, ErrCaptchaRequired
	}

	authURL := iamURL + "/idp/authcenter/ActionAuthChain?" + url.Values{
		"authnLcKey": {f.fields.Get("authnLcKey")},
	}.Encode()

	resp, err := f.client.authRequest(ctx, http.MethodPost, authURL, f.fields, f.page.String())
	if err != nil {
		return Session{}, err
	}

	var result struct {
		LoginFailed   string `json:"loginFailed"`
		AuthnErrorTip string `json:"authnErrorTip"`
		View          string `json:"view"`
	}

	err = json.NewDecoder(resp.Body).Decode(&result)
	resp.Body.Close()
	if err != nil {
		return Session{}, err
	}
	f.client.debugf("[login] stage=IAM_result loginFailed=%q view=%q", result.LoginFailed, result.View)

	if strings.Contains(strings.ToLower(result.View), "kaptcha") || strings.Contains(strings.ToLower(result.View), "captcha") || strings.Contains(result.AuthnErrorTip, "验证码") {
		return Session{}, ErrCaptchaRequired
	}
	if result.LoginFailed == "true" {
		return Session{}, fmt.Errorf("IAM 认证失败：%s（view=%s）", result.AuthnErrorTip, result.View)
	}
	f.client.debugf("[login] stage=OAuth_redirects")

	resp, err = f.client.authRequest(ctx, http.MethodPost, f.action.String(), f.fields, f.page.String())
	if err != nil {
		return Session{}, err
	}
	resp.Body.Close()

	callback := resp.Request.URL
	if callback.Path != "/ssologin" {
		return Session{}, fmt.Errorf("认证未进入 /ssologin，当前路径：%s", callback.Path)
	}

	query := callback.Query()
	f.client.debugf("[login] stage=SSO_callback url=%s uid_present=%t token_present=%t ts_present=%t", debugURL(callback), query.Get("uid") != "", query.Get("token") != "", query.Get("ts") != "")
	referer := f.client.Referer
	f.client.Referer = callback.String()
	defer func() { f.client.Referer = referer }()

	return f.client.LoginWithToken(ctx, LoginParams{
		UID:   query.Get("uid"),
		Token: query.Get("token"),
		TS:    query.Get("ts"),
	})
}

func (c *Client) authRequest(ctx context.Context, method, target string, form url.Values, referer string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Referer", referer)
	setBrowserHeaders(req)
	setNavigationHeaders(req, referer)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", iamURL)
		if req.URL.Path != "/idp/AuthnEngine" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
			req.Header.Set("Accept", "*/*")
			req.Header.Set("X-Requested-With", "XMLHttpRequest")
			req.Header.Set("Sec-Fetch-Dest", "empty")
			req.Header.Set("Sec-Fetch-Mode", "cors")
		} else {
			req.Header.Set("Sec-Fetch-User", "?1")
		}
	}

	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}

	decoded, err := decodeResponse(resp)
	if err != nil {
		resp.Body.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		err := httpStatusError(resp, decoded)
		decoded.Close()
		resp.Body.Close()
		return nil, err
	}
	resp.Body = &authResponseBody{Reader: decoded, decoded: decoded, original: resp.Body}

	return resp, nil
}

type authResponseBody struct {
	io.Reader
	decoded  io.Closer
	original io.Closer
}

func (b *authResponseBody) Close() error {
	b.decoded.Close()
	return b.original.Close()
}

// 对齐 HAR：浏览器将教务回调的 HTTP Location 升级到 HTTPS，并省略默认端口。
func browserRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	if req.URL.Scheme == "http" && req.URL.Host == "1.tongji.edu.cn" && req.URL.Path == "/ssologin" {
		req.URL.Scheme = "https"
	}
	if req.URL.Scheme == "https" && req.URL.Port() == "443" {
		req.URL.Host = req.URL.Hostname()
		req.Host = req.URL.Host
	}
	referer := via[0].Header.Get("Referer")
	if via[0].Header.Get("Sec-Fetch-Mode") == "navigate" {
		setNavigationHeaders(req, referer)
	}
	if req.Method == http.MethodGet {
		req.Header.Del("Origin")
	}
	return nil
}

func setNavigationHeaders(req *http.Request, referer string) {
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	source, _ := url.Parse(referer)
	if source.Host == req.URL.Host && source.Scheme == req.URL.Scheme {
		req.Header.Set("Referer", referer)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	} else {
		req.Header.Set("Referer", source.Scheme+"://"+source.Host+"/")
		req.Header.Set("Sec-Fetch-Site", "same-site")
	}
}

func parseLoginPage(page string, pageURL *url.URL) (*LoginFlow, error) {
	formPattern := regexp.MustCompile(`(?s)<form\b[^>]*\bid=["']authen1Form["'][^>]*>.*?</form>`)
	form := formPattern.FindString(page)
	if form == "" {
		return nil, fmt.Errorf("未找到学号密码登录表单 authen1Form")
	}

	action, err := pageURL.Parse(attribute(form[:strings.Index(form, ">")], "action"))
	if err != nil {
		return nil, err
	}

	fields := url.Values{}
	for _, input := range regexp.MustCompile(`<input\b[^>]*>`).FindAllString(form, -1) {
		name := attribute(input, "name")
		if name != "" {
			fields.Set(name, attribute(input, "value"))
		}
	}

	chainPattern := regexp.MustCompile(`\$\(["']#spAuthChainCode1["']\)\.val\(\s*["']([^"']+)["']\s*\)`)
	chain := chainPattern.FindStringSubmatch(page)
	if len(chain) == 0 {
		return nil, fmt.Errorf("未找到密码认证链 spAuthChainCode1")
	}
	fields.Set("spAuthChainCode", chain[1])

	return &LoginFlow{page: pageURL, action: action, fields: fields}, nil
}

func attribute(tag, name string) string {
	pattern := regexp.MustCompile(`\b` + name + `\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	match := pattern.FindStringSubmatch(tag)
	if len(match) == 0 {
		return ""
	}

	return html.UnescapeString(match[1] + match[2])
}
