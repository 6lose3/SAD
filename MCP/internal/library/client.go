package library

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"sad/mcp/internal/httpx"
	"sad/mcp/internal/iam"
)

const (
	baseURL           = "https://space.tongji.edu.cn"
	seminarCategoryID = "2"
)

type Client struct {
	http   *http.Client
	token  string
	mobile string
}

func Login(ctx context.Context, client *http.Client, studentID, password string) (*Client, error) {
	page, err := iam.LoginURL(ctx, client, baseURL+"/api/Oauth3/login", studentID, password)
	if err != nil {
		return nil, err
	}
	_, query, _ := strings.Cut(page.EscapedFragment(), "?")
	params, err := url.ParseQuery(query)
	if err != nil || params.Get("cas") == "" {
		return nil, fmt.Errorf("library SSO returned without a CAS ticket")
	}

	c := &Client{http: client}
	var response struct {
		Code   int
		Msg    string
		Member struct {
			Token  string
			Mobile string
		}
	}
	if err := c.request(ctx, "/api/cas/user", map[string]any{"cas": params.Get("cas")}, &response); err != nil {
		return nil, err
	}
	if response.Code != 1 || response.Member.Token == "" {
		return nil, fmt.Errorf("library CAS login (code %d): %s", response.Code, response.Msg)
	}
	c.token = response.Member.Token
	c.mobile = response.Member.Mobile
	c.http = httpx.SessionClient(client, func(u *url.URL) bool {
		return u.Hostname() == "iam.tongji.edu.cn" ||
			u.Hostname() == "space.tongji.edu.cn" && u.Path == "/api/Oauth3/login"
	})
	return c, nil
}

type Room struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	FullName    string `json:"nameMerge"`
	BuildingID  string `json:"topId"`
	FloorID     string `json:"parentId"`
	Type        string `json:"type_name"`
	FullyBooked string `json:"Fully_Booked"`
}

type RoomDetails struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	FullName    string         `json:"nameMerge"`
	BuildingID  string         `json:"topId"`
	FloorID     string         `json:"parentId"`
	Type        string         `json:"type_name"`
	FullyBooked int            `json:"Fully_Booked"`
	MaxPeople   int            `json:"maxPerson,string"`
	Description string         `json:"contents"`
	Images      []string       `json:"img"`
	TitleMode   string         `json:"readonlyTitle"`
	Titles      []BookingTitle `json:"title"`
}

type BookingTitle struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (c *Client) ListRooms(ctx context.Context, day string, people int) ([]Room, error) {
	var data struct {
		Rooms []Room `json:"area"`
	}
	err := c.post(ctx, "/reserve/index/quickSelect", map[string]any{
		"id": seminarCategoryID, "date": day, "members": people,
	}, 0, &data)
	return data.Rooms, err
}

func (c *Client) GetRoomDetails(ctx context.Context, roomID string) (RoomDetails, error) {
	var data RoomDetails
	err := c.post(ctx, "/reserve/index/detail", map[string]any{
		"areaId": roomID, "id": seminarCategoryID,
	}, 0, &data)
	return data, err
}

type Reservation struct {
	ID       string `json:"id"`
	Room     string `json:"nameMerge"`
	Day      string `json:"day"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Title    string `json:"title"`
	Status   string `json:"statusname"`
	SignedAt string `json:"signInTime"`
}

type ReservationPage struct {
	Total int           `json:"total"`
	Limit int           `json:"per_page"`
	Page  int           `json:"current_page"`
	Pages int           `json:"last_page"`
	Items []Reservation `json:"data"`
}

func (c *Client) ListMyReservations(ctx context.Context, page, limit int) (ReservationPage, error) {
	var data ReservationPage
	err := c.post(ctx, "/api/Member/seminar", map[string]any{"page": page, "limit": limit}, 1, &data)
	return data, err
}

func (c *Client) post(ctx context.Context, path string, body map[string]any, successCode int, result any) error {
	response := struct {
		Code *int
		Msg  string
		Data json.RawMessage
	}{}
	if err := c.request(ctx, path, body, &response); err != nil {
		return err
	}
	if response.Code == nil {
		return fmt.Errorf("%s: missing response code", path)
	}
	if *response.Code != successCode {
		switch strings.TrimSpace(response.Msg) {
		case "未登录", "请先登录", "登录已失效", "登录已过期":
			return httpx.ErrSessionExpired
		}
		if *response.Code == http.StatusUnauthorized {
			return httpx.ErrSessionExpired
		}
		return fmt.Errorf("%s (code %d): %s", path, *response.Code, response.Msg)
	}
	if result != nil {
		if err := json.Unmarshal(response.Data, result); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

func (c *Client) request(ctx context.Context, path string, body map[string]any, result any) error {
	authorization := ""
	if c.token != "" {
		authorization = "bearer" + c.token
		body["authorization"] = authorization
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", baseURL)
	req.Header.Set("Referer", baseURL+"/h5/")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
		req.Header.Set("lang", "zh")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return httpx.ErrSessionExpired
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", path, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(result); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
