package api

import (
	"context"
	"net/http"
	"slices"

	"sad/be/internal/httpx"
	"sad/be/internal/store"
)

const legacyCampusServiceID = "campus"

type workspaceService struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Icon         string   `json:"icon"`
	Color        string   `json:"color"`
	Description  string   `json:"description"`
	Enabled      bool     `json:"enabled"`
	AgentEnabled bool     `json:"agentEnabled"`
	Tools        []string `json:"tools"`
	Permission   string   `json:"permission"`
}

type workspaceResponse struct {
	store.State
	Services []workspaceService `json:"services"`
}

var campusServices = [...]workspaceService{
	{
		ID:          "academic",
		Name:        "教务",
		Icon:        "graduation",
		Color:       "blue",
		Description: "查询课表、成绩、学期和培养计划。",
		Tools:       []string{"课表", "成绩、学分和绩点", "学期查询", "培养方案和计划"},
		Permission:  "读取当前账号的教务信息。",
	},
	{
		ID:          "canvas",
		Name:        "Canvas",
		Icon:        "book",
		Color:       "purple",
		Description: "查看尚未提交的作业和测验及其截止时间。",
		Tools:       []string{"作业和测验待办"},
		Permission:  "读取当前账号的 Canvas 待办。",
	},
	{
		ID:          "mail",
		Name:        "同济邮箱",
		Icon:        "mail",
		Color:       "blue",
		Description: "查看收件箱中的邮件摘要，也可应请求发送邮件。",
		Tools:       []string{"未读邮件", "按时间查询收件", "发送邮件"},
		Permission:  "访问当前账号的同济邮箱。发送邮件需要明确指示。",
	},
	{
		ID:          "news",
		Name:        "校内要闻",
		Icon:        "megaphone",
		Color:       "orange",
		Description: "按日期回溯同济大学新闻网的要闻。",
		Tools:       []string{"按日期查询要闻"},
		Permission:  "读取同济大学新闻网的公开要闻。",
	},
	{
		ID:          "library",
		Name:        "图书馆研习室",
		Icon:        "library",
		Color:       "green",
		Description: "查找嘉定图书馆二楼的空闲研习室，管理预约。",
		Tools:       []string{"查询房间和可用时段", "查看预约", "提交和取消预约"},
		Permission:  "查看和管理当前账号的研习室预约。提交或取消预约需要明确指示。",
	},
}

func expandLegacyEnabledServices(enabled []string) []string {
	if len(enabled) == 1 && enabled[0] == legacyCampusServiceID {
		ids := make([]string, len(campusServices))
		for i, service := range campusServices {
			ids[i] = service.ID
		}
		return ids
	}
	return enabled
}

func validEnabledServices(enabled []string) bool {
	for i, id := range enabled {
		if slices.Contains(enabled[:i], id) || !knownCampusService(id) {
			return false
		}
	}
	return true
}

func knownCampusService(id string) bool {
	return slices.ContainsFunc(campusServices[:], func(service workspaceService) bool {
		return service.ID == id
	})
}

func agentServiceEnabled(overrides map[string]bool, id string) bool {
	enabled, set := overrides[id]
	return !set || enabled
}

func (s *Server) agentGrant(ctx context.Context, userID string) (string, error) {
	state, err := s.state.Load(ctx, userID)
	if err != nil {
		return "", err
	}
	var enabled []string
	for _, service := range campusServices {
		if agentServiceEnabled(state.AgentServices, service.ID) {
			enabled = append(enabled, service.ID)
		}
	}
	if len(enabled) == 0 {
		return "", nil
	}
	var grant struct {
		Token string `json:"token"`
	}
	err = s.campus.Call(ctx, "POST", "/internal/agent/grants", "", map[string]any{"userId": userID, "services": enabled}, &grant)
	if err != nil {
		return "", err
	}
	if grant.Token == "" {
		return "", httpx.NewFault(502, "MCP_INVALID_RESPONSE", "MCP 未返回本轮工具授权")
	}
	return grant.Token, nil
}

func (s *Server) saveAgentService(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	id := r.PathValue("id")
	if !knownCampusService(id) {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_SERVICE", "未知的 MCP 服务"))
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !httpx.Decode(w, r, &input, 1024) {
		return
	}
	if input.Enabled == nil {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "请指定是否允许聊天使用此服务"))
		return
	}
	if err := s.state.SaveAgentService(r.Context(), user.Identity.ID, id, *input.Enabled); err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, map[string]bool{"enabled": *input.Enabled})
}

func workspaceView(state store.State) workspaceResponse {
	state.EnabledServices = expandLegacyEnabledServices(state.EnabledServices)
	services := slices.Clone(campusServices[:])
	for i := range services {
		services[i].Enabled = slices.Contains(state.EnabledServices, services[i].ID)
		services[i].AgentEnabled = agentServiceEnabled(state.AgentServices, services[i].ID)
	}
	return workspaceResponse{State: state, Services: services}
}

func (s *Server) workspace(w http.ResponseWriter, r *http.Request) {
	user := s.browser(w, r)
	if user == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		state, err := s.state.Load(r.Context(), user.Identity.StudentID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, workspaceView(state))
	case http.MethodPut:
		var body store.Workspace
		if !httpx.Decode(w, r, &body, 64<<10) {
			return
		}
		body.EnabledServices = expandLegacyEnabledServices(body.EnabledServices)
		if !validEnabledServices(body.EnabledServices) {
			httpx.Fail(w, r, httpx.NewFault(400, "INVALID_SERVICE", "只能启用平台提供的 MCP 服务"))
			return
		}
		agentServices, err := s.state.Save(r.Context(), user.Identity.StudentID, body)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, workspaceView(store.State{Workspace: body, AgentServices: agentServices}))
	default:
		w.Header().Set("Allow", "GET, PUT")
		httpx.Fail(w, r, httpx.NewFault(405, "METHOD_NOT_ALLOWED", "不支持该请求方法"))
	}
}
