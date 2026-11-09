package tongji

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

func (c *Client) CurrentTerm(ctx context.Context, flag int) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, "/api/baseresservice/schoolCalendar/currentTermCalendar", url.Values{
		"flag": {strconv.Itoa(flag)},
	}, nil)
}

func (c *Client) Calendars(ctx context.Context) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, "/api/baseresservice/schoolCalendar/list", nil, nil)
}

func (c *Client) Calendar(ctx context.Context, id int) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, "/api/baseresservice/schoolCalendar/detail", url.Values{
		"id": {strconv.Itoa(id)},
	}, nil)
}

func (c *Client) Timetable(ctx context.Context, calendarID int, studentID string) (json.RawMessage, error) {
	studentCode, err := Encrypt(studentID, c.Session.AESKey, c.Session.AESIV)
	if err != nil {
		return nil, err
	}

	return c.Do(ctx, http.MethodGet, "/api/electionservice/reportManagement/findStudentTimetab", url.Values{
		"calendarId":  {strconv.Itoa(calendarID)},
		"studentCode": {studentCode},
	}, nil)
}

func (c *Client) UserInfo(ctx context.Context, studentID, userType string) (json.RawMessage, error) {
	userID, err := Encrypt(studentID, c.Session.AESKey, c.Session.AESIV)
	if err != nil {
		return nil, err
	}

	typeCode, err := Encrypt(userType, c.Session.AESKey, c.Session.AESIV)
	if err != nil {
		return nil, err
	}

	return c.Do(ctx, http.MethodGet, "/api/studentservice/studentInfo/findUserInfoByType", url.Values{
		"userId": {userID},
		"type":   {typeCode},
	}, nil)
}

func (c *Client) StudentStatus(ctx context.Context, studentID string) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, "/api/studentservice/studentDetailInfo/getStatusInfoByStudentId", url.Values{
		"studentId": {studentID},
	}, nil)
}

func (c *Client) CourseCodeOption(ctx context.Context, studentID string) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, "/api/studentservice/studentInfo/showCourseCode", url.Values{
		"studentId": {studentID},
	}, nil)
}

func (c *Client) CanAuditOption(ctx context.Context, studentID string, calendarID int) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodGet, "/api/cultureservice/bclCulturePlan/canAuditOption", url.Values{
		"studentId":  {studentID},
		"calendarId": {strconv.Itoa(calendarID)},
	}, nil)
}

func (c *Client) ForceEvaluation(ctx context.Context, calendarID int) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPost, "/api/evaluationservice/questionnaireStudent/force", nil, map[string]int{
		"calendarId": calendarID,
	})
}

func (c *Client) Dictionary(ctx context.Context, query any) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPost, "/api/commonservice/dictionary/query", nil, query)
}

// Courses 只查询一页；query 沿用 get_course/payload.json 的结构。
func (c *Client) Courses(ctx context.Context, query any) (json.RawMessage, error) {
	return c.Do(ctx, http.MethodPost, "/api/arrangementservice/manualArrange/page?profile", nil, query)
}
