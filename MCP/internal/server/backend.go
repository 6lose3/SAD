package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"sad/mcp/internal/httpx"
)

// The backend sends saved credentials to the existing connection endpoint;
// this callback neither receives credentials nor retries a business operation.
func (s *Server) ensureConnection(ctx context.Context, userID string) error {
	if s.config.BackendURL == "" {
		return httpx.NewFault(409, "CAMPUS_NOT_CONNECTED", "未配置后端教务连接管理服务")
	}
	body, _ := json.Marshal(map[string]string{"userId": userID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(s.config.BackendURL, "/")+"/internal/campus/ensure", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-SAD-Service-Key", s.config.ServiceKey)
	client := &http.Client{Timeout: 100 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return httpx.NewFault(502, "BACKEND_UNAVAILABLE", "后端教务连接管理服务不可用")
	}
	defer resp.Body.Close()
	var envelope struct {
		Data struct {
			Ready bool `json:"ready"`
		} `json:"data"`
		Error *httpx.Fault `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return httpx.NewFault(502, "BACKEND_INVALID_RESPONSE", "后端教务连接管理响应无效")
	}
	if envelope.Error != nil {
		envelope.Error.Status = resp.StatusCode
		return envelope.Error
	}
	if resp.StatusCode != http.StatusOK || !envelope.Data.Ready {
		return httpx.NewFault(502, "BACKEND_INVALID_RESPONSE", "后端未确认教务连接成功")
	}
	return nil
}
