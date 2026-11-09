package campus

import (
	"context"
	"fmt"

	"sad/mcp/internal/tongji"
)

// Query runs under the caller's per-session lock. Never accept a student ID from a tool argument.
func (s *Service) Query(ctx context.Context, client *tongji.Client, name string, args Arguments) (any, error) {
	uid := client.Session.UID
	switch name {
	case "tongji_grades":
		return client.Grades(ctx, uid)
	case "tongji_training_scheme":
		return client.TrainingScheme(ctx, uid, args.SchemeID)
	case "tongji_training_plan":
		return client.TrainingPlan(ctx, uid)
	case "tongji_student_plans":
		// A page request must also establish its menu: another tool may have changed it.
		client.Referer = tongji.BaseURL + "/traningPlanMy"
		if _, err := client.CurrentAuth(ctx, tongji.TrainingPlanAuthID); err != nil {
			return nil, err
		}
		page, size := args.PageNum, args.PageSize
		if page == 0 {
			page = 1
		}
		if size == 0 {
			size = 100
		}
		return client.StudentPlans(ctx, uid, page, size)
	case "tongji_current_term":
		return client.CurrentTerm(ctx, 0)
	case "tongji_calendars":
		return client.Calendars(ctx)
	case "tongji_timetable":
		client.Referer = tongji.BaseURL + "/GraduateStudentTimeTable"
		if _, err := client.CurrentAuth(ctx, 9096); err != nil {
			return nil, err
		}
		return client.Timetable(ctx, args.CalendarID, uid)
	}
	return nil, fmt.Errorf("未知工具")
}
