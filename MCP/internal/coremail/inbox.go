package coremail

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"time"
)

const timestamp = "2006-01-02 15:04:05"

// Coremail's timestamps in the captured session use Shanghai time.
var shanghai = time.FixedZone("Asia/Shanghai", 8*60*60)

type Message struct {
	ID         string    `json:"id"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Subject    string    `json:"subject"`
	ReceivedAt time.Time `json:"received_at"`
	Read       bool      `json:"read"`
	Summary    string    `json:"summary"`
}

func ParseCutoff(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, timestamp, time.DateOnly} {
		if cutoff, err := time.ParseInLocation(layout, value, shanghai); err == nil {
			return cutoff, nil
		}
	}
	return time.Time{}, fmt.Errorf("before 使用 YYYY-MM-DD、YYYY-MM-DD HH:MM:SS 或 RFC3339")
}

// Inbox returns unread messages or all messages received on or after cutoff.
func (c *Client) Inbox(ctx context.Context, unreadOnly bool, cutoff time.Time) ([]Message, error) {
	messages := []Message{}
	for start := 0; ; {
		var page struct {
			Total int `json:"total"`
			Items []struct {
				Message
				ReceivedDate string `json:"receivedDate"`
				Flags        struct {
					Read bool `json:"read"`
				} `json:"flags"`
			} `json:"var"`
		}
		payload := map[string]any{
			"start": start, "limit": 100, "mode": "count",
			"order": "date", "desc": true, "topFirst": false,
			"returnTotal": true, "returnTag": true, "summaryWindowSize": 100,
			"fid": 1, "mboxa": "",
		}
		query := url.Values{"func": {"mbox:listMessages"}}
		if err := c.postJSON(ctx, "/coremail/s/json", query, payload, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if unreadOnly && item.Flags.Read {
				continue
			}
			received, err := time.ParseInLocation(timestamp, item.ReceivedDate, shanghai)
			if err != nil {
				return nil, fmt.Errorf("解析邮件 %s 的收到时间: %w", item.ID, err)
			}
			if received.Before(cutoff) {
				continue
			}
			item.ReceivedAt = received
			item.Read = item.Flags.Read
			messages = append(messages, item.Message)
		}
		start += len(page.Items)
		if len(page.Items) == 0 || start >= page.Total {
			break
		}
	}
	sort.SliceStable(messages, func(i, j int) bool {
		return messages[i].ReceivedAt.After(messages[j].ReceivedAt)
	})
	return messages, nil
}
