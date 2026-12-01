package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"sad/mcp/internal/httpx"
	"sad/mcp/internal/iam"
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
	BuildingID string `json:"buildingId,omitempty" jsonschema:"楼栋 ID，来自房间的 topId 字段，留空时自动查询"`
	Date       string `json:"date,omitempty" jsonschema:"查询日期，格式 YYYY-MM-DD，默认北京时间当天"`
}

type libraryScheduleArgs struct {
	RoomID     string `json:"roomId" jsonschema:"房间 ID，来自房间列表的 id 字段"`
	BuildingID string `json:"buildingId,omitempty" jsonschema:"楼栋 ID，来自房间的 topId 字段，留空时自动查询"`
}

type libraryFindArgs struct {
	Date       string `json:"date,omitempty" jsonschema:"查询日期，格式 YYYY-MM-DD，默认北京时间当天"`
	Start      string `json:"start" jsonschema:"北京时间开始时刻，格式 HH:MM"`
	End        string `json:"end" jsonschema:"北京时间结束时刻，格式 HH:MM"`
	BuildingID string `json:"buildingId,omitempty" jsonschema:"楼栋 ID，来自房间的 topId 字段，留空时搜索全部楼栋"`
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

func (c serviceClients) libraryTools() []serviceTool {
	return []serviceTool{
		libraryTool(c, "tongji_library_rooms", "按日期和人数列出图书馆研习室，返回房间及楼栋 ID。", false, (*libraryRoomsArgs).prepare, listLibraryRooms),
		libraryTool(c, "tongji_library_available", "查询指定研习室当天的开放、空闲和占用时段。", false, (*libraryAvailableArgs).prepare, libraryRoomAvailability),
		libraryTool(c, "tongji_library_schedule", "查询指定研习室未来多天的预约时段。", false, (*libraryScheduleArgs).prepare, libraryRoomSchedule),
		libraryTool(c, "tongji_library_find", "查找指定时段全程空闲且符合人数要求的研习室。", false, (*libraryFindArgs).prepare, findLibraryRooms),
		libraryTool(c, "tongji_library_detail", "查询研习室的位置、人数上限、房间说明和可选预约标题。", false, (*libraryRoomArgs).prepare, libraryRoomDetails),
		libraryTool(c, "tongji_library_mine", "分页查看当前用户的图书馆研习室预约。", false, (*libraryMineArgs).prepare, listLibraryReservations),
		libraryTool(c, "tongji_library_reserve", "为当前用户实际提交研习室预约。提交前核对房间、时段和人数。", true, (*libraryReserveArgs).prepare, reserveLibraryRoom),
	}
}

func libraryTool[In any](c serviceClients, name, description string, writes bool, prepare func(*In) error, run func(context.Context, *library.Client, In) (any, error)) serviceTool {
	return defineServiceTool(name, description, librarySource, writes, func(ctx context.Context, studentID, password string, in In) (any, error) {
		if err := prepare(&in); err != nil {
			return nil, err
		}
		client, err := library.Login(ctx, c.session(30*time.Second), studentID, password)
		if err != nil {
			if errors.Is(err, iam.ErrCaptcha) {
				return nil, err
			}
			return nil, httpx.NewFault(502, "LIBRARY_LOGIN_FAILED", "图书馆登录失败")
		}
		return run(ctx, client, in)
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
	return libraryDate(&in.Date)
}

func (in *libraryScheduleArgs) prepare() error { return requireRoom(in.RoomID) }

func (in *libraryFindArgs) prepare() error {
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

func listLibraryRooms(ctx context.Context, client *library.Client, in libraryRoomsArgs) (any, error) {
	return client.ListRooms(ctx, in.Date, in.People)
}

func libraryRoomBuilding(ctx context.Context, client *library.Client, roomID, buildingID string) (string, error) {
	if buildingID != "" {
		return buildingID, nil
	}
	room, err := client.GetRoomDetails(ctx, roomID)
	return room.BuildingID, err
}

func libraryRoomAvailability(ctx context.Context, client *library.Client, in libraryAvailableArgs) (any, error) {
	buildingID, err := libraryRoomBuilding(ctx, client, in.RoomID, in.BuildingID)
	if err != nil {
		return nil, err
	}
	return client.GetRoomAvailability(ctx, in.RoomID, buildingID, in.Date)
}

func libraryRoomSchedule(ctx context.Context, client *library.Client, in libraryScheduleArgs) (any, error) {
	buildingID, err := libraryRoomBuilding(ctx, client, in.RoomID, in.BuildingID)
	if err != nil {
		return nil, err
	}
	return client.GetRoomSchedule(ctx, in.RoomID, buildingID)
}

func findLibraryRooms(ctx context.Context, client *library.Client, in libraryFindArgs) (any, error) {
	return client.FindAvailableRooms(ctx, in.Date, in.Start, in.End, in.BuildingID, in.People)
}

func libraryRoomDetails(ctx context.Context, client *library.Client, in libraryRoomArgs) (any, error) {
	return client.GetRoomDetails(ctx, in.RoomID)
}

func listLibraryReservations(ctx context.Context, client *library.Client, in libraryMineArgs) (any, error) {
	return client.ListMyReservations(ctx, in.Page, in.Limit)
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
	var restriction library.BookingRestriction
	if errors.As(err, &restriction) {
		return nil, httpx.NewFault(409, "LIBRARY_BOOKING_RESTRICTED", restriction.Error())
	}
	if err != nil {
		return nil, err
	}
	return map[string]bool{"reserved": true}, nil
}
