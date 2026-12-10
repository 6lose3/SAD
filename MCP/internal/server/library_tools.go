package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"sad/mcp/internal/campus"
	"sad/mcp/internal/httpx"
	"sad/mcp/internal/library"
)

type libraryRoomsArgs struct {
	Date   string `json:"date,omitempty" jsonschema:"查询日期，格式 YYYY-MM-DD，默认北京时间当天"`
	People int    `json:"people,omitempty" jsonschema:"使用人数，默认 0 表示不限人数"`
}

type libraryRoomArgs struct {
	RoomID string `json:"roomId" jsonschema:"房间 ID，来自房间列表的 id 字段"`
}

type libraryAvailableArgs struct {
	RoomID     string `json:"roomId" jsonschema:"房间 ID，来自房间列表的 id 字段"`
	BuildingID string `json:"buildingId,omitempty" jsonschema:"嘉定图书馆楼栋 ID 1，可留空"`
	Date       string `json:"date,omitempty" jsonschema:"查询日期，格式 YYYY-MM-DD，默认北京时间当天"`
}

type libraryScheduleArgs struct {
	RoomID     string `json:"roomId" jsonschema:"房间 ID，来自房间列表的 id 字段"`
	BuildingID string `json:"buildingId,omitempty" jsonschema:"嘉定图书馆楼栋 ID 1，可留空"`
}

type libraryFindArgs struct {
	Date       string `json:"date,omitempty" jsonschema:"查询日期，格式 YYYY-MM-DD，默认北京时间当天"`
	Start      string `json:"start" jsonschema:"北京时间开始时刻，格式 HH:MM"`
	End        string `json:"end" jsonschema:"北京时间结束时刻，格式 HH:MM"`
	BuildingID string `json:"buildingId,omitempty" jsonschema:"嘉定图书馆楼栋 ID 1，可留空"`
	People     int    `json:"people,omitempty" jsonschema:"使用人数，默认 1"`
}

type libraryReserveArgs struct {
	RoomID         string   `json:"roomId" jsonschema:"房间 ID，来自房间列表的 id 字段"`
	Date           string   `json:"date" jsonschema:"预约日期，格式 YYYY-MM-DD"`
	Start          string   `json:"start" jsonschema:"北京时间开始时刻，格式 HH:MM"`
	End            string   `json:"end" jsonschema:"北京时间结束时刻，格式 HH:MM"`
	Title          string   `json:"title,omitempty" jsonschema:"预约标题或房间详情返回的标题 ID"`
	Purpose        string   `json:"purpose" jsonschema:"预约用途"`
	Mobile         string   `json:"mobile,omitempty" jsonschema:"联系电话，留空时使用图书馆个人资料中的号码"`
	TeamStudentIDs []string `json:"teamStudentIds,omitempty" jsonschema:"共同预约的同学学号，不包含当前用户"`
}

type libraryMineArgs struct {
	Page  int `json:"page,omitempty" jsonschema:"页码，默认 1"`
	Limit int `json:"limit,omitempty" jsonschema:"每页条数，默认 10"`
}

type libraryCancelArgs struct {
	ReservationID string `json:"reservationId" jsonschema:"预约记录 ID，来自 tongji_library_mine 返回的可取消记录的 id 字段"`
}

func (c serviceClients) libraryTools() []serviceTool {
	return []serviceTool{
		libraryTool(c, "tongji_library_rooms", "按日期和人数列出嘉定图书馆二楼研习室。", serviceRead, (*libraryRoomsArgs).prepare, listLibraryRooms),
		libraryTool(c, "tongji_library_available", "查询嘉定图书馆二楼指定研习室某天的开放、空闲和占用时段。", serviceRead, (*libraryAvailableArgs).prepare, libraryRoomAvailability),
		libraryTool(c, "tongji_library_schedule", "查询嘉定图书馆二楼指定研习室未来多天的预约时段。", serviceRead, (*libraryScheduleArgs).prepare, libraryRoomSchedule),
		libraryTool(c, "tongji_library_find", "在嘉定图书馆二楼查找指定时段全程空闲且符合人数要求的研习室。", serviceRead, (*libraryFindArgs).prepare, findLibraryRooms),
		libraryTool(c, "tongji_library_detail", "查询嘉定图书馆二楼研习室的位置、人数上限、房间说明和可选预约标题。", serviceRead, (*libraryRoomArgs).prepare, libraryRoomDetails),
		libraryTool(c, "tongji_library_mine", "分页查看当前用户的嘉定图书馆二楼研习室预约及可取消状态。按图书馆系统的原始页码翻页。", serviceRead, (*libraryMineArgs).prepare, listLibraryReservations),
		libraryTool(c, "tongji_library_reserve", "实际提交嘉定图书馆二楼研习室预约。仅在用户明确要求预约时调用，提交前核对房间、时段和人数。", serviceWrite, (*libraryReserveArgs).prepare, reserveLibraryRoom),
		libraryTool(c, "tongji_library_cancel", "实际取消当前用户的嘉定图书馆二楼研习室预约。仅在用户明确要求取消且已确认目标预约记录时调用。", serviceDestructive, (*libraryCancelArgs).prepare, cancelLibraryReservation),
	}
}

func libraryTool[In any](c serviceClients, name, description string, action serviceAction, prepare func(*In) error, run func(context.Context, *library.Client, In) (any, error)) serviceTool {
	return defineServiceTool(serviceLibrary, name, description, action, func(ctx context.Context, record *campus.Record, in In) (httpx.Result, error) {
		if err := prepare(&in); err != nil {
			return httpx.Result{}, err
		}
		return record.ExecuteLibrary(ctx, c.sessionFactory(30*time.Second), func(ctx context.Context, client *library.Client) (any, error) {
			result, err := run(ctx, client, in)
			var restriction library.BookingRestriction
			if errors.As(err, &restriction) {
				return nil, httpx.NewFault(409, "LIBRARY_BOOKING_RESTRICTED", restriction.Error())
			}
			return result, err
		})
	})
}

func libraryDate(date *string) error {
	if *date == "" {
		*date = time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format(time.DateOnly)
	}
	if _, err := time.Parse(time.DateOnly, *date); err != nil {
		return invalidServiceArguments("date 必须使用 YYYY-MM-DD 格式")
	}
	return nil
}

func requireRoom(id string) error {
	if strings.TrimSpace(id) == "" {
		return invalidServiceArguments("请提供房间 ID")
	}
	return nil
}

func requireLibraryBuilding(id string) error {
	if id != "" && id != library.JiadingBuildingID {
		return invalidServiceArguments("目前仅支持同济大学嘉定图书馆二楼研习室")
	}
	return nil
}

func requireLibraryWindow(date, start, end string) error {
	if err := library.ValidateBookingInterval(date, start, end); err != nil {
		return invalidServiceArguments("请提供 YYYY-MM-DD 日期和 HH:MM 时段。起止时间须对齐到 15 分钟，结束时间须晚于开始时间")
	}
	return nil
}

func (in *libraryRoomsArgs) prepare() error {
	if in.People < 0 {
		return invalidServiceArguments("people 必须为非负整数")
	}
	return libraryDate(&in.Date)
}

func (in *libraryRoomArgs) prepare() error { return requireRoom(in.RoomID) }

func (in *libraryAvailableArgs) prepare() error {
	if err := requireRoom(in.RoomID); err != nil {
		return err
	}
	if err := requireLibraryBuilding(in.BuildingID); err != nil {
		return err
	}
	return libraryDate(&in.Date)
}

func (in *libraryScheduleArgs) prepare() error {
	if err := requireRoom(in.RoomID); err != nil {
		return err
	}
	return requireLibraryBuilding(in.BuildingID)
}

func (in *libraryFindArgs) prepare() error {
	if err := requireLibraryBuilding(in.BuildingID); err != nil {
		return err
	}
	if in.People < 0 {
		return invalidServiceArguments("people 必须为正整数")
	}
	if in.People == 0 {
		in.People = 1
	}
	if err := libraryDate(&in.Date); err != nil {
		return err
	}
	return requireLibraryWindow(in.Date, in.Start, in.End)
}

func (in *libraryReserveArgs) prepare() error {
	if err := requireRoom(in.RoomID); err != nil {
		return err
	}
	if strings.TrimSpace(in.Purpose) == "" {
		return invalidServiceArguments("请提供预约用途")
	}
	return requireLibraryWindow(in.Date, in.Start, in.End)
}

func (in *libraryMineArgs) prepare() error {
	if in.Page < 0 || in.Limit < 0 {
		return invalidServiceArguments("page 和 limit 必须为正整数")
	}
	if in.Page == 0 {
		in.Page = 1
	}
	if in.Limit == 0 {
		in.Limit = 10
	}
	return nil
}

func (in *libraryCancelArgs) prepare() error {
	in.ReservationID = strings.TrimSpace(in.ReservationID)
	if in.ReservationID == "" {
		return invalidServiceArguments("请提供预约记录 ID")
	}
	return nil
}

func listLibraryRooms(ctx context.Context, client *library.Client, in libraryRoomsArgs) (any, error) {
	return client.ListRooms(ctx, in.Date, in.People)
}

func libraryRoomAvailability(ctx context.Context, client *library.Client, in libraryAvailableArgs) (any, error) {
	return client.GetRoomAvailability(ctx, in.RoomID, in.Date)
}

func libraryRoomSchedule(ctx context.Context, client *library.Client, in libraryScheduleArgs) (any, error) {
	return client.GetRoomSchedule(ctx, in.RoomID)
}

func findLibraryRooms(ctx context.Context, client *library.Client, in libraryFindArgs) (any, error) {
	return client.FindAvailableRooms(ctx, in.Date, in.Start, in.End, in.People)
}

func libraryRoomDetails(ctx context.Context, client *library.Client, in libraryRoomArgs) (any, error) {
	return client.GetRoomDetails(ctx, in.RoomID)
}

func listLibraryReservations(ctx context.Context, client *library.Client, in libraryMineArgs) (any, error) {
	return client.ListMyReservations(ctx, in.Page, in.Limit)
}

func cancelLibraryReservation(ctx context.Context, client *library.Client, in libraryCancelArgs) (any, error) {
	if err := client.CancelReservation(ctx, in.ReservationID); err != nil {
		return nil, err
	}
	return map[string]bool{"cancelled": true}, nil
}

func reserveLibraryRoom(ctx context.Context, client *library.Client, in libraryReserveArgs) (any, error) {
	var team []string
	for _, id := range in.TeamStudentIDs {
		if id = strings.TrimSpace(id); id != "" {
			team = append(team, id)
		}
	}
	err := client.ReserveRoom(ctx, library.Booking{
		RoomID: in.RoomID, Day: in.Date, Start: in.Start, End: in.End, Title: in.Title,
		Purpose: in.Purpose, Mobile: in.Mobile, TeamStudentIDs: team,
	})
	if err != nil {
		return nil, err
	}
	return map[string]bool{"reserved": true}, nil
}
