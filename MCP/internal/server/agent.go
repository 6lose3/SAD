package server

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"sad/mcp/internal/auth"
	"sad/mcp/internal/campus"
	"sad/mcp/internal/httpx"
)

const (
	agentTokenPrefix = "agent_"
	agentGrantTTL    = 2 * time.Minute
	serviceAcademic  = "academic"
	serviceCanvas    = "canvas"
	serviceMail      = "mail"
	serviceNews      = "news"
	serviceLibrary   = "library"
)

type agentGrant struct {
	userID, scope string
	expiresAt     time.Time
}

func (s *Server) issueAgentGrant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID   string   `json:"userId"`
		Services []string `json:"services"`
	}
	if !httpx.Decode(w, r, &in, 2048) {
		return
	}
	if in.UserID == "" || len(in.UserID) > 128 || len(in.Services) == 0 || len(in.Services) > 5 {
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "用户或 Agent 服务范围无效"))
		return
	}
	for i, service := range in.Services {
		switch service {
		case serviceAcademic, serviceCanvas, serviceMail, serviceNews, serviceLibrary:
			if !slices.Contains(in.Services[:i], service) {
				continue
			}
		}
		httpx.Fail(w, r, httpx.NewFault(400, "INVALID_ARGUMENTS", "Agent 服务范围无效"))
		return
	}

	var names []string
	if slices.Contains(in.Services, serviceAcademic) {
		for _, spec := range campus.Tools {
			names = append(names, spec.Name)
		}
	}
	for _, tool := range s.services {
		if slices.Contains(in.Services, tool.service) {
			names = append(names, tool.name)
		}
	}
	token := agentTokenPrefix + httpx.Token()
	s.agentGrants.Store(auth.Hash(token), agentGrant{in.UserID, strings.Join(names, " "), time.Now().Add(agentGrantTTL)})
	httpx.JSON(w, r, map[string]string{"token": token})
}

func (s *Server) agentGrant(token string) (agentGrant, error) {
	key := auth.Hash(token)
	if value, ok := s.agentGrants.Load(key); ok {
		grant := value.(agentGrant)
		if time.Now().Before(grant.expiresAt) {
			return grant, nil
		}
		s.agentGrants.Delete(key)
	}
	return agentGrant{}, httpx.NewFault(401, "AGENT_GRANT_EXPIRED", "本轮校园工具授权已失效")
}

func (s *Server) cleanupAgentGrants(now time.Time) {
	s.agentGrants.Range(func(key, value any) bool {
		if !now.Before(value.(agentGrant).expiresAt) {
			s.agentGrants.Delete(key)
		}
		return true
	})
}
