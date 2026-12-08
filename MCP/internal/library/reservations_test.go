package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestJiadingReservationWorkflow(t *testing.T) {
	ctx := context.Background()
	day := time.Now().In(campusTime).AddDate(0, 0, 1).Format(time.DateOnly)
	start, err := time.ParseInLocation(time.DateTime, day+" 08:00:00", campusTime)
	if err != nil {
		t.Fatal(err)
	}
	var bookings, cancellations int
	cancelled := false
	client := &Client{memberID: "test-member", token: "test-token", mobile: "00000000000"}
	client.http = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		var params map[string]any
		if err := json.NewDecoder(req.Body).Decode(&params); err != nil {
			return nil, err
		}
		if req.Method != http.MethodPost || params["authorization"] != "bearertest-token" || req.Header.Get("Authorization") != "bearertest-token" {
			t.Error("expected authenticated JSON POST")
		}
		var body string
		switch req.URL.Path {
		case "/reserve/index/quickSelect":
			body = `{"code":0,"data":{"area":[{"id":"test-room","topId":"1","parentId":"37"},{"id":"test-other-floor","topId":"1","parentId":"17"},{"id":"test-other-building","topId":"27","parentId":"37"}]}}`
		case "/reserve/index/detail":
			switch params["areaId"] {
			case "test-room":
				body = `{"code":0,"data":{"id":"test-room","topId":"1","parentId":"37","readonlyTitle":"1","title":[{"id":"test-title","title":"自习"}]}}`
			case "test-other-floor":
				body = `{"code":0,"data":{"id":"test-other-floor","topId":"1","parentId":"17"}}`
			default:
				return nil, errors.New("unexpected room detail request")
			}
		case "/api/Seminar/seminar":
			if params["room"] != "test-room" || params["area"] != "1" || params["day"] != day {
				t.Error("availability must use the verified room and Jiading building")
			}
			body = fmt.Sprintf(`{"code":1,"data":{"startTime":%d,"endTime":%d,"minTime":"60","maxTime":"240","minPerson":"1","maxPerson":"1","list":[]}}`, start.Unix(), start.Add(12*time.Hour).Unix())
		case "/reserve/device/deviceInfoByTime":
			if params["areaId"] != "test-room" || params["startTime"] != "09:00" || params["endTime"] != "10:00" || params["day"] != day {
				t.Error("device lookup used an unexpected booking interval")
			}
			body = `{"code":0,"data":[]}`
		case "/reserve/index/confirm":
			bookings++
			if encrypted, ok := params["aesjson"].(string); !ok || encrypted == "" || len(params) != 2 {
				t.Error("booking must use the encrypted H5 request envelope")
			}
			body = `{"code":1,"data":[]}`
		case "/api/Member/seminar":
			switch params["page"] {
			case float64(1):
				body = `{"code":1,"data":{"total":3,"per_page":10,"current_page":1,"last_page":2,"data":[
					{"id":"test-outside","nameMerge":"嘉定校区图书馆-十四楼-测试研习室","booker":"test-member","status":"2","oksign":1},
					{"id":"test-invited","nameMerge":"嘉定校区图书馆-二楼-测试研习室","booker":"other-member","status":"2","oksign":1}
				]}}`
			case float64(2):
				status, label := "2", "预约成功"
				if cancelled {
					status, label = "6", "用户取消"
				}
				body = fmt.Sprintf(`{"code":1,"data":{"total":3,"per_page":10,"current_page":2,"last_page":2,"data":[
					{"id":"test-booking","nameMerge":"嘉定校区图书馆-二楼-测试研习室","booker":"test-member","status":%q,"statusname":%q,"oksign":"1"}
				]}}`, status, label)
			default:
				return nil, errors.New("unexpected reservation page")
			}
		case "/api/space/seminarCancel":
			cancellations++
			if params["id"] != "test-booking" || len(params) != 2 {
				t.Error("cancellation must use only the verified reservation ID and authorization")
			}
			if cancellations == 1 {
				body = `{"code":0,"msg":"fictional refusal"}`
			} else {
				cancelled = true
				body = `{"code":1}`
			}
		default:
			return nil, fmt.Errorf("unexpected request to %s", req.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}

	rooms, err := client.ListRooms(ctx, day, 1)
	if err != nil || len(rooms) != 1 || rooms[0].ID != "test-room" {
		t.Fatalf("unexpected rooms: %+v, %v", rooms, err)
	}
	requireRestriction := func(err error) {
		t.Helper()
		var restriction BookingRestriction
		if !errors.As(err, &restriction) {
			t.Fatalf("expected a booking restriction, got %v", err)
		}
	}
	_, err = client.GetRoomAvailability(ctx, "test-other-floor", day)
	requireRestriction(err)
	booking := Booking{RoomID: "test-other-floor", Day: day, Start: "09:00", End: "10:00", Title: "test-title", Purpose: "测试预约"}
	requireRestriction(client.ReserveRoom(ctx, booking))
	booking.RoomID = "test-room"
	if err := client.ReserveRoom(ctx, booking); err != nil || bookings != 1 {
		t.Fatalf("expected one successful booking, got %d attempts and %v", bookings, err)
	}

	first, err := client.ListMyReservations(ctx, 1, 10)
	if err != nil || len(first.Items) != 1 || first.Items[0].ID != "test-invited" || first.Items[0].CanCancel || first.Pages != 2 {
		t.Fatalf("unexpected filtered page: %+v, %v", first, err)
	}
	second, err := client.ListMyReservations(ctx, 2, 10)
	if err != nil || len(second.Items) != 1 || second.Items[0].ID != "test-booking" || !second.Items[0].CanCancel {
		t.Fatalf("unexpected second page: %+v, %v", second, err)
	}
	requireRestriction(client.CancelReservation(ctx, "test-outside"))
	requireRestriction(client.CancelReservation(ctx, "test-invited"))
	if err := client.CancelReservation(ctx, "test-booking"); err == nil || cancellations != 1 {
		t.Fatalf("expected refused cancellation without retry, got %d attempts and %v", cancellations, err)
	}
	if err := client.CancelReservation(ctx, "test-booking"); err != nil || cancellations != 2 {
		t.Fatalf("expected confirmed cancellation, got %d attempts and %v", cancellations, err)
	}
	requireRestriction(client.CancelReservation(ctx, "test-booking"))
	second, err = client.ListMyReservations(ctx, 2, 10)
	if err != nil || len(second.Items) != 1 || second.Items[0].Status != "用户取消" || second.Items[0].CanCancel {
		t.Fatalf("unexpected cancelled record: %+v, %v", second, err)
	}
}
