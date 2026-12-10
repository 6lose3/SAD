package api

import (
	"net/http"
	"slices"

	"sad/be/internal/httpx"
	"sad/be/internal/store"
)

const campusServiceID = "campus"

type workspaceService struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Icon        string   `json:"icon"`
	Color       string   `json:"color"`
	Description string   `json:"description"`
	Enabled     bool     `json:"enabled"`
	Author      string   `json:"author"`
	Tools       []string `json:"tools"`
	Permission  string   `json:"permission"`
}

type workspaceResponse struct {
	store.State
	Services []workspaceService `json:"services"`
}

func workspaceView(state store.State) workspaceResponse {
	return workspaceResponse{State: state, Services: []workspaceService{{
		ID:          campusServiceID,
		Name:        "同济校园服务",
		Category:    "校园服务",
		Icon:        "shapes",
		Color:       "purple",
		Description: "在济事通使用教务、Canvas、同济邮箱、校内要闻和图书馆研习室工具。",
		Enabled:     slices.Contains(state.EnabledServices, campusServiceID),
		Author:      "济事通官方",
		Tools:       []string{"教务查询", "Canvas 待办", "同济邮箱", "同济要闻", "研习室预约"},
		Permission:  "个人校园数据通过当前账号的同济认证访问。服务开关用于工作空间的关联任务。",
	}}}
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
		if len(body.EnabledServices) > 1 || (len(body.EnabledServices) == 1 && body.EnabledServices[0] != campusServiceID) {
			httpx.Fail(w, r, httpx.NewFault(400, "INVALID_SERVICE", "只能启用平台提供的 MCP 服务"))
			return
		}
		state := store.State{Workspace: body}
		if err := s.state.Save(r.Context(), user.Identity.StudentID, state); err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, r, workspaceView(state))
	default:
		w.Header().Set("Allow", "GET, PUT")
		httpx.Fail(w, r, httpx.NewFault(405, "METHOD_NOT_ALLOWED", "不支持该请求方法"))
	}
}
