// Package campus calls MCP; it never logs in to upstream services.
package campus

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"sad/be/internal/httpx"
)

type Connection struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	Connected bool      `json:"connected"`
}
type Client struct {
	base, key string
	http      *http.Client
}

func New(endpoint, key string) *Client {
	return &Client{strings.TrimSuffix(endpoint, "/mcp"), key, &http.Client{Timeout: 100 * time.Second}}
}
func (c *Client) Call(ctx context.Context, method, path, token string, input, output any) error {
	var body bytes.Buffer
	if input != nil {
		if err := json.NewEncoder(&body).Encode(input); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, &body)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("X-SAD-Service-Key", c.key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return httpx.NewFault(502, "MCP_UNAVAILABLE", "MCP 服务暂时不可用")
	}
	if err = httpx.Remote(resp, output); err != nil {
		if _, ok := err.(*httpx.Fault); ok {
			return err
		}
		return httpx.NewFault(502, "MCP_INVALID_RESPONSE", "MCP 响应无效")
	}
	return nil
}
func (c *Client) Connect(ctx context.Context, id, password string) (Connection, error) {
	var v Connection
	err := c.Call(ctx, "POST", "/internal/connections", "", map[string]string{"userId": id, "studentId": id, "password": password}, &v)
	return v, err
}
func (c *Client) Status(ctx context.Context, id string) (Connection, error) {
	var v Connection
	err := c.Call(ctx, "POST", "/internal/connections/status", "", map[string]string{"userId": id}, &v)
	return v, err
}
func (c *Client) Disconnect(ctx context.Context, id string) error {
	var v any
	return c.Call(ctx, "POST", "/internal/connections/revoke", "", map[string]string{"userId": id}, &v)
}
func (c *Client) Query(ctx context.Context, token, name string, args Arguments) (any, error) {
	var v httpx.Result
	err := c.Call(ctx, "POST", "/internal/tools/"+name, token, args, &v)
	return v, err
}
