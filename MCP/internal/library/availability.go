package library

import (
	"context"
	"fmt"
	"slices"
	"time"
)

var campusTime = time.FixedZone("Asia/Shanghai", 8*60*60)

const timeStep = 15 * time.Minute

type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type Availability struct {
	Day          string     `json:"day"`
	Open         Interval   `json:"open"`
	Occupied     []Interval `json:"occupied"`
	Free         []Interval `json:"free"`
	MinMinutes   int        `json:"min_minutes"`
	MaxMinutes   int        `json:"max_minutes"`
	MinPeople    int        `json:"min_people"`
	MaxPeople    int        `json:"max_people"`
	FullyBooked  bool       `json:"fully_booked"`
	RequiresFile bool       `json:"requires_file"`
}

type occupiedSlot struct {
	BeginTime int64
	EndTime   int64
}

func (c *Client) GetRoomAvailability(ctx context.Context, roomID, day string) (Availability, error) {
	if _, err := c.GetRoomDetails(ctx, roomID); err != nil {
		return Availability{}, err
	}
	return c.getRoomAvailability(ctx, roomID, day)
}

func (c *Client) getRoomAvailability(ctx context.Context, roomID, day string) (Availability, error) {
	var data struct {
		StartTime   int64
		EndTime     int64
		MinTime     int `json:",string"`
		MaxTime     int `json:",string"`
		MinPerson   int `json:",string"`
		MaxPerson   int `json:",string"`
		IsMouldShow string
		List        []occupiedSlot
	}
	if err := c.post(ctx, "/api/Seminar/seminar", map[string]any{
		"room": roomID, "area": JiadingBuildingID, "day": day,
	}, 1, &data); err != nil {
		return Availability{}, err
	}
	availability := Availability{
		Day:          day,
		Open:         unixInterval(data.StartTime, data.EndTime),
		MinMinutes:   data.MinTime,
		MaxMinutes:   data.MaxTime,
		MinPeople:    data.MinPerson,
		MaxPeople:    data.MaxPerson,
		RequiresFile: data.IsMouldShow == "1",
	}
	availability.setSlots(data.List, time.Now())
	return availability, nil
}

func (c *Client) GetRoomSchedule(ctx context.Context, roomID string) ([]Availability, error) {
	if _, err := c.GetRoomDetails(ctx, roomID); err != nil {
		return nil, err
	}
	return c.getRoomSchedule(ctx, roomID)
}

func (c *Client) getRoomSchedule(ctx context.Context, roomID string) ([]Availability, error) {
	var data struct {
		List []struct {
			Date string
			Info struct {
				StartTime   int
				EndTime     int
				MinTime     int
				MaxTime     int
				MinPerson   int    `json:",string"`
				MaxPerson   int    `json:",string"`
				FullyBooked string `json:"Fully_Booked"`
				List        []occupiedSlot
			}
		}
	}
	if err := c.post(ctx, "/api/Seminar/v1seminar", map[string]any{
		"room": roomID, "area": JiadingBuildingID,
	}, 1, &data); err != nil {
		return nil, err
	}

	schedule := make([]Availability, 0, len(data.List))
	now := time.Now()
	for _, row := range data.List {
		day, err := time.ParseInLocation(time.DateOnly, row.Date, campusTime)
		if err != nil {
			return nil, err
		}
		info := row.Info
		availability := Availability{
			Day: row.Date,
			Open: Interval{
				Start: day.Add(time.Duration(info.StartTime) * time.Minute),
				End:   day.Add(time.Duration(info.EndTime) * time.Minute),
			},
			MinMinutes:  info.MinTime,
			MaxMinutes:  info.MaxTime,
			MinPeople:   info.MinPerson,
			MaxPeople:   info.MaxPerson,
			FullyBooked: info.FullyBooked == "1",
		}
		availability.setSlots(info.List, now)
		schedule = append(schedule, availability)
	}
	return schedule, nil
}

func (c *Client) FindAvailableRooms(ctx context.Context, day, start, end string, people int) ([]Room, error) {
	window, err := parseBookingInterval(day, start, end)
	if err != nil {
		return nil, err
	}
	rooms, err := c.ListRooms(ctx, day, people)
	if err != nil {
		return nil, err
	}

	available := make([]Room, 0)
	for _, room := range rooms {
		if room.FullyBooked == "1" {
			continue
		}
		schedule, err := c.getRoomSchedule(ctx, room.ID)
		if err != nil {
			return nil, fmt.Errorf("room %s: %w", room.ID, err)
		}
		for _, slots := range schedule {
			if slots.Day == day && slots.canBook(window, people) {
				available = append(available, room)
				break
			}
		}
	}
	return available, nil
}

func unixInterval(start, end int64) Interval {
	return Interval{Start: time.Unix(start, 0).In(campusTime), End: time.Unix(end, 0).In(campusTime)}
}

func (a *Availability) setSlots(slots []occupiedSlot, now time.Time) {
	a.Occupied = make([]Interval, 0, len(slots))
	a.Free = []Interval{}
	for _, slot := range slots {
		a.Occupied = append(a.Occupied, unixInterval(slot.BeginTime, slot.EndTime))
	}
	slices.SortFunc(a.Occupied, func(left, right Interval) int {
		return left.Start.Compare(right.Start)
	})
	today := now.In(campusTime).Format(time.DateOnly)
	if a.FullyBooked || a.Day < today {
		return
	}

	cursor := a.Open.Start
	if a.Day == today {
		cursor = laterTime(cursor, now.Truncate(timeStep).Add(timeStep).In(campusTime))
	}
	for _, slot := range a.Occupied {
		a.addFree(cursor, earlierTime(slot.Start, a.Open.End))
		cursor = laterTime(cursor, slot.End)
	}
	a.addFree(cursor, a.Open.End)
}

func (a *Availability) addFree(start, end time.Time) {
	if round := start.Truncate(timeStep); !round.Equal(start) {
		start = round.Add(timeStep)
	}
	end = end.Truncate(timeStep)
	if start.Before(end) && end.Sub(start) >= time.Duration(a.MinMinutes)*time.Minute {
		a.Free = append(a.Free, Interval{Start: start, End: end})
	}
}

func (a Availability) canBook(window Interval, people int) bool {
	duration := int(window.End.Sub(window.Start) / time.Minute)
	if duration < a.MinMinutes || (a.MaxMinutes > 0 && duration > a.MaxMinutes) ||
		people < a.MinPeople || (a.MaxPeople > 0 && people > a.MaxPeople) {
		return false
	}
	for _, free := range a.Free {
		if !window.Start.Before(free.Start) && !window.End.After(free.End) {
			return true
		}
	}
	return false
}

func ValidateBookingInterval(day, start, end string) error {
	_, err := parseBookingInterval(day, start, end)
	return err
}

func parseBookingInterval(day, start, end string) (Interval, error) {
	const layout = time.DateOnly + " 15:04"
	from, startErr := time.ParseInLocation(layout, day+" "+start, campusTime)
	to, endErr := time.ParseInLocation(layout, day+" "+end, campusTime)
	if startErr != nil || endErr != nil || !from.Before(to) {
		return Interval{}, fmt.Errorf("provide a day (YYYY-MM-DD) and ascending times (HH:MM)")
	}
	if from.Minute()%15 != 0 || to.Minute()%15 != 0 {
		return Interval{}, fmt.Errorf("booking times must be on 15-minute boundaries")
	}
	return Interval{Start: from, End: to}, nil
}

func earlierTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func laterTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
