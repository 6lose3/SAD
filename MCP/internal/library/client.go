package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"sad/mcp/internal/httpx"
	"sad/mcp/internal/iam"
)

const (
	baseURL           = "https://" + Host
	seminarCategoryID = "2"
	JiadingBuildingID = "1"
	jiadingFloorID    = "37"
	jiadingRoomPrefix = "嘉定校区图书馆-二楼-"
)

type Client struct {
	http     *http.Client
	token    string
	memberID string
	mobile   string
}

func Login(ctx context.Context, client *http.Client, studentID, password string) (*Client, error) {
	if client.Transport == nil {
		transport, err := defaultLibraryTransport()
		if err != nil {
			return nil, loginFault("无法初始化图书馆 TLS 证书")
		}
		session := *client
		session.Transport = transport
		client = &session
	}
	if err := openLibrary(ctx, client); err != nil {
		return nil, loginFault("无法打开图书馆空间预约入口")
	}
	page, err := iam.LoginRedirect(ctx, client, baseURL+"/api/Oauth3/login", studentID, password, func(u *url.URL) bool {
		route, _, _ := strings.Cut(u.EscapedFragment(), "?")
		return u.Scheme == "https" && u.Host == Host && u.Path == "/h5/" && route == "/cas"
	})
	if err != nil {
		switch {
		case errors.Is(err, iam.ErrCaptcha):
			return nil, err
		case errors.Is(err, iam.ErrLoginRejected):
			return nil, loginFault("同济统一认证拒绝了登录，请检查已保存的校园账号和密码")
		default:
			return nil, loginFault("图书馆统一认证未完成，未取得 CAS 回跳")
		}
	}
	_, query, _ := strings.Cut(page.EscapedFragment(), "?")
	params, err := url.ParseQuery(query)
	ticket := params.Get("cas")
	if err != nil || ticket == "" {
		return nil, loginFault("图书馆 CAS 回跳未包含有效票据")
	}

	c := &Client{http: client}
	var response struct {
		Code   int
		Member struct {
			ID     string
			Token  string
			Mobile string
		}
	}
	if err := c.request(ctx, "/api/cas/user", map[string]any{"cas": ticket}, &response); err != nil {
		return nil, loginFault("图书馆 CAS 票据兑换请求失败")
	}
	if response.Code != 1 || response.Member.Token == "" || response.Member.ID == "" {
		return nil, loginFault("图书馆 CAS 票据兑换未返回登录会话")
	}
	c.token = response.Member.Token
	c.memberID = response.Member.ID
	c.mobile = response.Member.Mobile
	c.http = httpx.SessionClient(client, func(u *url.URL) bool {
		return u.Hostname() == "iam.tongji.edu.cn" ||
			u.Hostname() == Host && u.Path == "/api/Oauth3/login"
	})
	return c, nil
}

func openLibrary(ctx context.Context, client *http.Client) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Request.URL.Host != req.URL.Host || res.Request.URL.Path != "/h5/" {
		return errors.New("library entry did not open the H5 page")
	}
	return nil
}

func loginFault(message string) *httpx.Fault {
	return httpx.NewFault(http.StatusBadGateway, "LIBRARY_LOGIN_FAILED", message)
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
	data.Rooms = slices.DeleteFunc(data.Rooms, func(room Room) bool {
		return !isJiadingRoom(room.BuildingID, room.FloorID)
	})
	return data.Rooms, err
}

func (c *Client) GetRoomDetails(ctx context.Context, roomID string) (RoomDetails, error) {
	var data RoomDetails
	if err := c.post(ctx, "/reserve/index/detail", map[string]any{
		"areaId": roomID, "id": seminarCategoryID,
	}, 0, &data); err != nil {
		return RoomDetails{}, err
	}
	if !isJiadingRoom(data.BuildingID, data.FloorID) {
		return RoomDetails{}, BookingRestriction("目前仅支持同济大学嘉定图书馆二楼研习室")
	}
	return data, nil
}

func isJiadingRoom(buildingID, floorID string) bool {
	return buildingID == JiadingBuildingID && floorID == jiadingFloorID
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
