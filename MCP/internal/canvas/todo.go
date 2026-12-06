package canvas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"sad/mcp/internal/httpx"
)

const BaseURL = "https://canvas.tongji.edu.cn"

func SessionClient(client *http.Client) *http.Client {
	return httpx.SessionClient(client, func(u *url.URL) bool {
		return u.Hostname() == "iam.tongji.edu.cn" ||
			u.Hostname() == "canvas.tongji.edu.cn" && (u.Path == "/login" || strings.HasPrefix(u.Path, "/login/"))
	})
}

type Item struct {
	ContextName   string `json:"context_name"`
	HTMLURL       string `json:"html_url"`
	PlannableType string `json:"plannable_type"`
	PlannableDate string `json:"plannable_date"`
	Plannable     struct {
		Title string `json:"title"`
		DueAt string `json:"due_at"`
	} `json:"plannable"`
	Submissions struct {
		Submitted bool `json:"submitted"`
		Excused   bool `json:"excused"`
	} `json:"submissions"`
	DueAt string `json:"due_at"`
}

func FetchTodos(ctx context.Context, client *http.Client, now time.Time) ([]Item, error) {
	shanghai := time.FixedZone("CST", 8*60*60)
	local := now.In(shanghai)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, shanghai)
	query := url.Values{
		"start_date": {start.UTC().Format("2006-01-02T15:04:05.000Z")},
		"order":      {"asc"},
		"per_page":   {"100"},
	}
	next := BaseURL + "/api/v1/planner/items?" + query.Encode()
	todos := []Item{}
	for next != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Referer", BaseURL+"/")
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized {
			resp.Body.Close()
			return nil, httpx.ErrSessionExpired
		}
		if resp.Request.URL.Hostname() != "canvas.tongji.edu.cn" || resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("Canvas planner: HTTP %d (current host: %s)", resp.StatusCode, resp.Request.URL.Hostname())
		}
		var items []Item
		err = json.NewDecoder(resp.Body).Decode(&items)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("Canvas planner JSON: %w", err)
		}
		for _, item := range items {
			if item.PlannableType != "assignment" && item.PlannableType != "quiz" {
				continue
			}
			if item.Submissions.Submitted || item.Submissions.Excused {
				continue
			}
			item.DueAt = item.Plannable.DueAt
			if item.DueAt == "" {
				item.DueAt = item.PlannableDate
			}
			if due, err := time.Parse(time.RFC3339, item.DueAt); err == nil {
				item.DueAt = due.In(shanghai).Format("2006-01-02 15:04")
			}
			todos = append(todos, item)
		}
		next = nextPage(resp.Header.Get("Link"))
	}
	return todos, nil
}

func nextPage(link string) string {
	for _, part := range strings.Split(link, ",") {
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		match := regexp.MustCompile(`<([^>]+)>`).FindStringSubmatch(part)
		if len(match) != 0 {
			return match[1]
		}
	}
	return ""
}
