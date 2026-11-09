package tongji

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// HAR 中三个菜单各自的权限编号，不是学号或培养方案 id。
const (
	GradesAuthID         = 12174
	TrainingSchemeAuthID = 9091
	TrainingPlanAuthID   = 9092
)

type GradesResult struct {
	CourseTags json.RawMessage `json:"courseTags"`
	Grades     json.RawMessage `json:"grades"`
}

// TrainingSchemeResult 保留所有关联方案，以及选定方案的完整内容。
type TrainingSchemeResult struct {
	Schemes     json.RawMessage `json:"schemes"`
	Scheme      json.RawMessage `json:"scheme"`
	Details     json.RawMessage `json:"details"`
	CourseRules json.RawMessage `json:"courseRules"`
	SchoolTerms json.RawMessage `json:"schoolTerms"`
	Courses     json.RawMessage `json:"courses"`
}

type TrainingPlanResult struct {
	StudentInfo            json.RawMessage `json:"studentInfo"`
	Plans                  json.RawMessage `json:"plans"`
	Courses                json.RawMessage `json:"courses"`
	SelectableCourseLabels json.RawMessage `json:"selectableCourseLabels"`
	CreditStats            json.RawMessage `json:"creditStats"`
	Scheme                 json.RawMessage `json:"scheme"`
}

// enterAcademicPage 沿用当前页面作为菜单切换来源，再进入 HAR 对应页面。
// Client 包含可变会话和页面状态，同一实例应顺序调用。
func (c *Client) enterAcademicPage(ctx context.Context, authID int, page string) error {
	_, err := c.academicRequest(ctx, http.MethodPost, "/api/sessionservice/session/currentAuthId", nil,
		map[string]int{"authId": authID})
	if err != nil {
		return err
	}
	c.Referer = BaseURL + page
	return nil
}

func (c *Client) academicRequest(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, error) {
	return c.doAPI(ctx, method, path, query, body, c.Referer, "application/json;charset=utf-8")
}

func (c *Client) academicGet(ctx context.Context, path, key, value string) (json.RawMessage, error) {
	return c.academicRequest(ctx, http.MethodGet, path, url.Values{key: {value}}, nil)
}

// Grades 对应“我的成绩”：切换菜单后返回课程标签和按学期分组的成绩原始 data。
// studentID 是登录响应的 Session.UID，按 HAR 明文发送，不做 AES 加密。
func (c *Client) Grades(ctx context.Context, studentID string) (GradesResult, error) {
	var result GradesResult
	if err := c.enterAcademicPage(ctx, GradesAuthID, "/oldStysteMyGrades"); err != nil {
		return result, err
	}
	var err error
	result.CourseTags, err = c.academicGet(ctx, "/api/scoremanagementservice/studentScoreBk/queryCourseTag", "studentId", studentID)
	if err != nil {
		return result, err
	}
	result.Grades, err = c.academicGet(ctx, "/api/scoremanagementservice/scoreGrades/getMyGrades", "studentId", studentID)
	return result, err
}

// TrainingScheme 对应“我的培养方案”。schemeID=0 与 HAR 页面一致，选中关联列表第一项；
// 非零时查询指定方案。不把 templateId 当成方案 id。
func (c *Client) TrainingScheme(ctx context.Context, studentID string, schemeID int) (TrainingSchemeResult, error) {
	var result TrainingSchemeResult
	page := "/myBclCultureScheme?t=" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	if err := c.enterAcademicPage(ctx, TrainingSchemeAuthID, page); err != nil {
		return result, err
	}
	var err error
	result.Schemes, err = c.academicGet(ctx, "/api/cultureservice/bclStudentCultureRel/queryStudentCultureScheme", "stuid", studentID)
	if err != nil {
		return result, err
	}
	var schemes []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(result.Schemes, &schemes); err != nil {
		return result, err
	}
	if schemeID == 0 {
		if len(schemes) == 0 {
			return result, nil
		}
		schemeID = schemes[0].ID
	}
	id := strconv.Itoa(schemeID)
	result.Scheme, err = c.academicGet(ctx, "/api/cultureservice/bclCultureScheme/findCultureSchemeById", "id", id)
	if err != nil {
		return result, err
	}
	result.Details, err = c.academicGet(ctx, "/api/cultureservice/bclCultureSchemeDetail/findCultScheDetailOrTemplateList", "cultureId", id)
	if err != nil {
		return result, err
	}
	result.CourseRules, err = c.academicGet(ctx, "/api/cultureservice/bclCultureTemplate/coursesLabelList/"+id, "type", "2")
	if err != nil {
		return result, err
	}
	result.SchoolTerms, err = c.academicGet(ctx, "/api/cultureservice/bclCultureScheme/getSchemeSchoolTerm", "id", id)
	if err != nil {
		return result, err
	}
	result.Courses, err = c.academicGet(ctx, "/api/cultureservice/bclCourseLabelRelation/list/"+id, "type", "2")
	return result, err
}

// StudentPlans 查询培养计划的一页。先进入 TrainingPlan 页面，或由调用方设置菜单和 Referer。
// 保留 pageNum_/pageSize_/total_/list，不自动遍历分页。
func (c *Client) StudentPlans(ctx context.Context, studentID string, pageNum, pageSize int) (json.RawMessage, error) {
	return c.academicRequest(ctx, http.MethodPost, "/api/cultureservice/bclCulturePlan/findStudentPlanList", nil, struct {
		Condition string `json:"condition"`
		PageNum   int    `json:"pageNum_"`
		PageSize  int    `json:"pageSize_"`
	}{studentID, pageNum, pageSize})
}

// TrainingPlan 对应“我的培养计划”，按 HAR 查询第一页（100 条）、课程和学分统计。
// 关联方案 id 取本次 findStudentInfo 的 cultureID，不复用抓包中的个人值。
func (c *Client) TrainingPlan(ctx context.Context, studentID string) (TrainingPlanResult, error) {
	var result TrainingPlanResult
	page := "/traningPlanMy?t=" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	if err := c.enterAcademicPage(ctx, TrainingPlanAuthID, page); err != nil {
		return result, err
	}
	var err error
	result.StudentInfo, err = c.academicGet(ctx, "/api/cultureservice/bclCulturePlan/findStudentInfo", "studentID", studentID)
	if err != nil {
		return result, err
	}
	result.Plans, err = c.StudentPlans(ctx, studentID, 1, 100)
	if err != nil {
		return result, err
	}
	result.Courses, err = c.academicGet(ctx, "/api/cultureservice/bclCulturePlan/findPlanCourseTab", "studentID", studentID)
	if err != nil {
		return result, err
	}
	result.SelectableCourseLabels, err = c.academicGet(ctx, "/api/cultureservice/ghplan/specificConfig/getSelectableCourseLabels", "type", "1")
	if err != nil {
		return result, err
	}
	result.CreditStats, err = c.academicGet(ctx, "/api/cultureservice/bclCulturePlan/statsCredit", "studentId", studentID)
	if err != nil {
		return result, err
	}
	var student struct {
		CultureID int `json:"cultureID"`
	}
	if err := json.Unmarshal(result.StudentInfo, &student); err != nil {
		return result, err
	}
	// 未关联方案是正常业务状态，此时没有可查询的方案详情。
	if student.CultureID != 0 {
		result.Scheme, err = c.academicGet(ctx, "/api/cultureservice/bclCultureScheme/findCultureSchemeById", "id", strconv.Itoa(student.CultureID))
	}
	return result, err
}
