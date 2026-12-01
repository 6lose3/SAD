package news

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const listURL = "https://news.tongji.edu.cn/tjyw1.htm"

var (
	articlePath = regexp.MustCompile(`^/info/1002/[0-9]+\.htm$`)
	listPath    = regexp.MustCompile(`^/tjyw1(/[0-9]+)?\.htm$`)
	dateText    = regexp.MustCompile(`([0-9]{4})[-./年]([0-9]{1,2})[-./月]([0-9]{1,2})(?:日)?(?:[ T]+([0-9]{1,2}:[0-9]{2}(?::[0-9]{2})?))?`)
)

type Item struct {
	Title       string `json:"title"`
	PublishedAt string `json:"published_at"`
	URL         string `json:"url"`
}

// Fetch returns news published on or after cutoff, from newest to oldest.
func Fetch(ctx context.Context, client *http.Client, cutoff time.Time) ([]Item, error) {
	cutoffDay := cutoff.Format(time.DateOnly)
	items := []Item{}
	visited := map[string]bool{}
	dates := map[string]string{}

paging:
	for page := listURL; page != ""; {
		if visited[page] {
			return nil, fmt.Errorf("分页链接重复：%s", page)
		}
		visited[page] = true
		root, base, err := fetchHTML(ctx, client, page)
		if err != nil {
			return nil, err
		}
		pageItems, next, err := parsePage(root, base)
		if err != nil {
			return nil, fmt.Errorf("解析 %s：%w", page, err)
		}
		for index, item := range pageItems {
			date, seen := dates[item.URL]
			if !seen {
				date = item.PublishedAt
			}
			if date == "" {
				date, err = fetchArticleDate(ctx, client, item.URL)
				if err != nil {
					return nil, err
				}
			}
			dates[item.URL] = date
			day := date[:len(time.DateOnly)]
			if day < cutoffDay {
				// 首页首条可能比后续条目更早，其余条目按日期降序排列。
				if page == listURL && index == 0 {
					continue
				}
				break paging
			}
			if !seen {
				item.PublishedAt = date
				items = append(items, item)
			}
		}
		page = next
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].PublishedAt > items[j].PublishedAt
	})
	return items, nil
}

func fetchHTML(ctx context.Context, client *http.Client, address string) (*html.Node, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("读取 %s：HTTP %d", address, res.StatusCode)
	}
	root, err := html.Parse(res.Body)
	return root, res.Request.URL, err
}

func parsePage(root *html.Node, page *url.URL) ([]Item, string, error) {
	var items []Item
	var next string
	dates := map[string]string{}

	for anchor := range root.Descendants() {
		if anchor.Type != html.ElementNode || anchor.Data != "a" {
			continue
		}
		link := pageLink(page, anchor)
		if link == nil {
			continue
		}
		if inClass(anchor, "p_next") && listPath.MatchString(link.Path) {
			next = link.String()
		}
		if !articlePath.MatchString(link.Path) {
			continue
		}
		if inClass(anchor, "main-right") {
			dates[link.Path] = childDate(anchor, "span")
		}
		if inClass(anchor, "main-left") {
			title := strings.TrimSpace(attr(anchor, "title"))
			if title == "" {
				title = childText(anchor, "h3")
			}
			if title != "" {
				items = append(items, Item{Title: title, PublishedAt: childDate(anchor, "i"), URL: link.String()})
			}
		}
	}
	if len(items) == 0 {
		return nil, "", fmt.Errorf("未找到同济要闻正文条目")
	}
	for i := range items {
		if items[i].PublishedAt == "" {
			link, _ := url.Parse(items[i].URL)
			items[i].PublishedAt = dates[link.Path]
		}
	}
	return items, next, nil
}

func fetchArticleDate(ctx context.Context, client *http.Client, address string) (string, error) {
	root, _, err := fetchHTML(ctx, client, address)
	if err != nil {
		return "", err
	}
	if date := detailDate(root); date != "" {
		return date, nil
	}
	return "", fmt.Errorf("详情页未找到完整发布日期：%s", address)
}

func detailDate(root *html.Node) string {
	for node := range root.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		if node.Data == "meta" {
			for _, key := range []string{attr(node, "name"), attr(node, "property")} {
				switch strings.ToLower(key) {
				case "pubdate", "publishdate", "publish_date", "article:published_time", "article:published":
					if date := parseDate(attr(node, "content")); date != "" {
						return date
					}
				}
			}
		}
		if node.Data == "time" {
			if date := parseDate(attr(node, "datetime")); date != "" {
				return date
			}
			if date := parseDate(nodeText(node)); date != "" {
				return date
			}
		}
		if node.Data == "i" && inClass(node, "content-title") {
			if date := parseDate(nodeText(node)); date != "" {
				return date
			}
		}
	}
	for node := range root.Descendants() {
		if node.Type != html.TextNode {
			continue
		}
		for _, label := range []string{"发布时间", "发布日期", "发表时间", "发表日期", "时间"} {
			if strings.HasPrefix(strings.TrimSpace(node.Data), label) {
				if date := parseDate(node.Data); date != "" {
					return date
				}
				if date := parseDate(nodeText(node.Parent)); date != "" {
					return date
				}
			}
		}
	}
	return ""
}

func parseDate(value string) string {
	m := dateText.FindStringSubmatch(value)
	if m == nil {
		return ""
	}
	day, err := time.Parse("2006-1-2", strings.Join(m[1:4], "-"))
	if err != nil {
		return ""
	}
	if clock, err := time.Parse(time.TimeOnly, m[4]); err == nil {
		return day.Format(time.DateOnly) + " " + clock.Format(time.TimeOnly)
	}
	if clock, err := time.Parse("15:04", m[4]); err == nil {
		return day.Format(time.DateOnly) + " " + clock.Format("15:04")
	}
	return day.Format(time.DateOnly)
}

func pageLink(page *url.URL, anchor *html.Node) *url.URL {
	href := strings.TrimSpace(attr(anchor, "href"))
	if href == "" {
		return nil
	}
	link, err := page.Parse(href)
	if err != nil || !strings.EqualFold(link.Host, page.Host) || link.Scheme != page.Scheme {
		return nil
	}
	link.Fragment = ""
	return link
}

func inClass(node *html.Node, class string) bool {
	for node = node.Parent; node != nil; node = node.Parent {
		for _, name := range strings.Fields(attr(node, "class")) {
			if name == class {
				return true
			}
		}
	}
	return false
}

func attr(node *html.Node, key string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

func childText(node *html.Node, tag string) string {
	for child := range node.Descendants() {
		if child.Type == html.ElementNode && child.Data == tag {
			return nodeText(child)
		}
	}
	return ""
}

func childDate(node *html.Node, tag string) string {
	return parseDate(childText(node, tag))
}

func nodeText(node *html.Node) string {
	var parts []string
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			parts = append(parts, child.Data)
		}
	}
	return strings.TrimSpace(strings.Join(parts, ""))
}
