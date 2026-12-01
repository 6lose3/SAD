package coremail

import (
	"context"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
)

type Delivery struct {
	Code      string `json:"code"`
	SentTInfo string `json:"sentTInfo"`
}

func (c *Client) Send(ctx context.Context, to, subject, content string) (Delivery, error) {
	var draft struct {
		Info struct {
			ID      string `json:"id"`
			Account string `json:"account"`
		} `json:"var"`
	}
	form := url.Values{"ctype": {"normal"}, "mboxa": {""}}
	err := c.post(ctx, "/coremail/XT/jsp/compose.jsp", url.Values{}, formType+"; charset=UTF-8", strings.NewReader(form.Encode()), &draft)
	if err != nil {
		return Delivery{}, err
	}
	if draft.Info.ID == "" || draft.Info.Account == "" {
		return Delivery{}, fmt.Errorf("Coremail 创建草稿后未返回草稿 ID 或发件账号")
	}
	account, err := mail.ParseAddress(draft.Info.Account)
	if err != nil {
		return Delivery{}, fmt.Errorf("解析 Coremail 发件账号: %w", err)
	}
	from := account.Address
	if account.Name != "" {
		from = fmt.Sprintf("%q <%s>", account.Name, account.Address)
	}
	payload := map[string]any{
		"id": draft.Info.ID,
		"attrs": map[string]any{
			"account": from, "from": from, "to": []string{to},
			"cc": []string{}, "bcc": []string{}, "showOneRcpt": false,
			"smimeSign": false, "smimeEncrypt": false, "smimeEnvelopId": "",
			"saveSentCopy": true, "requestReadReceipt": false, "scheduleDate": nil,
			"forbidDownload": false, "subject": subject, "isHtml": false,
			"content": content, "ctrls": map[string]string{"at": ""}, "attachments": []string{},
		},
		"returnInfo": true, "reorder": true, "encryptPassword": "",
		"autosaveHitCounter": true, "action": "deliver",
	}
	var result Delivery
	query := url.Values{"isUserConfirmed": {"true"}}
	err = c.postJSON(ctx, "/coremail/common/mbox/compose.jsp", query, payload, &result)
	return result, err
}
