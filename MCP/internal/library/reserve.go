package library

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

type Booking struct {
	RoomID         string
	Day            string
	Start          string
	End            string
	Title          string
	Purpose        string
	Mobile         string
	TeamStudentIDs []string
}

type BookingRestriction string

func (e BookingRestriction) Error() string { return string(e) }

func (c *Client) ReserveRoom(ctx context.Context, booking Booking) error {
	window, err := parseBookingInterval(booking.Day, booking.Start, booking.End)
	if err != nil {
		return err
	}
	booking.Start = window.Start.Format("15:04")
	booking.End = window.End.Format("15:04")
	if booking.Mobile == "" {
		booking.Mobile = c.mobile
	}
	if booking.Purpose == "" || booking.Mobile == "" {
		return BookingRestriction("预约需要用途和联系电话")
	}
	room, err := c.GetRoomDetails(ctx, booking.RoomID)
	if err != nil {
		return err
	}
	availability, err := c.GetRoomAvailability(ctx, booking.RoomID, room.BuildingID, booking.Day)
	if err != nil {
		return err
	}
	if availability.RequiresFile {
		return BookingRestriction("该预约需要附件，请在图书馆页面提交")
	}
	if !availability.canBook(window, len(booking.TeamStudentIDs)+1) {
		return BookingRestriction("所选时段不可用，或超出房间预约限制")
	}

	body := map[string]any{
		"id": 2, "room": booking.RoomID,
		"day": booking.Day, "start_time": booking.Start, "end_time": booking.End,
		"title": booking.Title, "content": booking.Purpose, "mobile": booking.Mobile,
		"open": "1", "file_name": "", "file_url": "",
	}
	if room.TitleMode == "1" && len(room.Titles) > 0 {
		for _, option := range room.Titles {
			if booking.Title == option.Title || booking.Title == option.ID {
				body["title"] = option.Title
				body["titleId"] = option.ID
				break
			}
		}
		if body["titleId"] == nil {
			return BookingRestriction("请选择房间详情列出的预约标题")
		}
	} else if room.TitleMode == "2" && booking.Title == "" {
		return BookingRestriction("该房间要求填写预约标题")
	}
	if len(booking.TeamStudentIDs) > 0 {
		members, err := c.lookupTeam(ctx, booking)
		if err != nil {
			return err
		}
		body["teamusers"] = strings.Join(members, ",")
	}
	var devices []json.RawMessage
	if err := c.post(ctx, "/reserve/device/deviceInfoByTime", map[string]any{
		"areaId": booking.RoomID, "lang": 1, "day": booking.Day,
		"startTime": booking.Start, "endTime": booking.End,
	}, 0, &devices); err != nil {
		return err
	}
	if len(devices) > 0 {
		body["device"] = []any{}
		body["device_agree"] = 0
	}
	encoded, err := encodeBooking(body, time.Now())
	if err != nil {
		return err
	}
	return c.post(ctx, "/reserve/index/confirm", map[string]any{"aesjson": encoded}, 1, nil)
}

func (c *Client) lookupTeam(ctx context.Context, booking Booking) ([]string, error) {
	members := make([]string, 0, len(booking.TeamStudentIDs))
	for _, studentID := range booking.TeamStudentIDs {
		var data struct{ ID string }
		err := c.post(ctx, "/api/Seminar/group", map[string]any{
			"card": studentID, "area": booking.RoomID,
			"beginTime": booking.Day + " " + booking.Start,
			"endTime":   booking.Day + " " + booking.End,
		}, 1, &data)
		if err != nil {
			return nil, err
		}
		members = append(members, data.ID)
	}
	return members, nil
}

func encodeBooking(body map[string]any, now time.Time) (string, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	// Match the H5 request format, whose key uses the submission day.
	day := []byte(now.In(campusTime).Format("20060102"))
	key := append([]byte{}, day...)
	for i := len(day) - 1; i >= 0; i-- {
		key = append(key, day[i])
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	padding := aes.BlockSize - len(payload)%aes.BlockSize
	payload = append(payload, bytes.Repeat([]byte{byte(padding)}, padding)...)
	cipher.NewCBCEncrypter(block, []byte("ZZWBKJ_ZHIHUAWEI")).CryptBlocks(payload, payload)
	return base64.StdEncoding.EncodeToString(payload), nil
}
