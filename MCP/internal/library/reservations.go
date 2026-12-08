package library

import (
	"context"
	"encoding/json"
	"strings"
)

type Reservation struct {
	ID        string `json:"id"`
	Room      string `json:"nameMerge"`
	Day       string `json:"day"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Title     string `json:"title"`
	Status    string `json:"statusname"`
	SignedAt  string `json:"signInTime"`
	CanCancel bool   `json:"canCancel"`
}

type reservationPage[T any] struct {
	Total int `json:"total"`
	Limit int `json:"per_page"`
	Page  int `json:"current_page"`
	Pages int `json:"last_page"`
	Items []T `json:"data"`
}

type ReservationPage = reservationPage[Reservation]

type reservationRecord struct {
	Reservation
	StatusCode string      `json:"status"`
	Booker     string      `json:"booker"`
	CanManage  json.Number `json:"oksign"`
}

func (r reservationRecord) canCancel(memberID string) bool {
	return r.StatusCode == "2" && r.Booker == memberID && r.CanManage == "1"
}

func (c *Client) ListMyReservations(ctx context.Context, page, limit int) (ReservationPage, error) {
	records, err := c.myReservations(ctx, page, limit)
	if err != nil {
		return ReservationPage{}, err
	}
	result := ReservationPage{
		Total: records.Total, Limit: records.Limit, Page: records.Page, Pages: records.Pages,
		Items: make([]Reservation, 0, len(records.Items)),
	}
	for _, record := range records.Items {
		if strings.HasPrefix(record.Room, jiadingRoomPrefix) {
			item := record.Reservation
			item.CanCancel = record.canCancel(c.memberID)
			result.Items = append(result.Items, item)
		}
	}
	return result, nil
}

func (c *Client) CancelReservation(ctx context.Context, reservationID string) error {
	for page := 1; ; page++ {
		records, err := c.myReservations(ctx, page, 10)
		if err != nil {
			return err
		}
		for _, record := range records.Items {
			if record.ID != reservationID {
				continue
			}
			if !strings.HasPrefix(record.Room, jiadingRoomPrefix) {
				return BookingRestriction("目前仅支持取消同济大学嘉定图书馆二楼研习室的预约")
			}
			if !record.canCancel(c.memberID) {
				return BookingRestriction("当前预约不可取消")
			}
			return c.post(ctx, "/api/space/seminarCancel", map[string]any{"id": reservationID}, 1, nil)
		}
		if page >= records.Pages {
			return BookingRestriction("当前账号未找到该预约记录")
		}
	}
}

func (c *Client) myReservations(ctx context.Context, page, limit int) (reservationPage[reservationRecord], error) {
	var data reservationPage[reservationRecord]
	err := c.post(ctx, "/api/Member/seminar", map[string]any{"page": page, "limit": limit}, 1, &data)
	return data, err
}
