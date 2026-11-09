package campus

import (
	"fmt"
)

type Arguments struct {
	SchemeID   int `json:"schemeId,omitempty"`
	CalendarID int `json:"calendarId,omitempty"`
	PageNum    int `json:"pageNum,omitempty"`
	PageSize   int `json:"pageSize,omitempty"`
}

type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

var Tools = []Tool{
	{"tongji_grades", "查询当前登录学生的成绩、学分和绩点，保留教务原始字段。"},
	{"tongji_training_scheme", "查询当前学生的培养方案；schemeId 留空时选择关联方案第一项。"},
	{"tongji_training_plan", "查询当前学生的培养计划、课程和学分统计，计划默认第一页 100 条。"},
	{"tongji_student_plans", "分页查询当前学生培养计划；pageNum 默认 1，pageSize 默认 100，最多 100。"},
	{"tongji_current_term", "查询当前学期，固定使用抓包中的 flag=0。"},
	{"tongji_calendars", "查询可用学期列表。"},
	{"tongji_timetable", "按 calendarId 查询当前登录学生课表；先用学期工具取得该编号。"},
}

func Validate(name string, args Arguments) error {
	switch name {
	case "tongji_grades", "tongji_training_plan", "tongji_current_term", "tongji_calendars":
		if args != (Arguments{}) {
			return fmt.Errorf("该工具不接受参数")
		}
	case "tongji_training_scheme":
		if args.SchemeID < 0 || args.CalendarID != 0 || args.PageNum != 0 || args.PageSize != 0 {
			return fmt.Errorf("仅接受非负 schemeId")
		}
	case "tongji_student_plans":
		if args.PageNum < 0 || args.PageSize < 0 || args.PageSize > 100 || args.CalendarID != 0 || args.SchemeID != 0 {
			return fmt.Errorf("仅接受正数 pageNum 和 1–100 的 pageSize；留空使用默认值")
		}
	case "tongji_timetable":
		if args.CalendarID <= 0 || args.SchemeID != 0 || args.PageNum != 0 || args.PageSize != 0 {
			return fmt.Errorf("仅接受正数 calendarId")
		}
	default:
		return fmt.Errorf("未知工具")
	}
	return nil
}
