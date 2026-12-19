// Package agent runs Eino with a request-scoped MCP connection and no upstream credentials.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/agenticopenai"
	"github.com/cloudwego/eino-ext/components/tool/mcp/officialmcp"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/openai/openai-go/v3/responses"
	"sad/be/internal/httpx"
)

type Config struct {
	MCPURL, ModelURL, ModelKey, ModelName string
	ContextTokens                         int
}
type Service struct {
	config        Config
	model         model.AgenticModel
	contextBudget int
}
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Event struct {
	Type    string       `json:"type"`
	Content string       `json:"content,omitempty"`
	Tool    string       `json:"tool,omitempty"`
	Error   *httpx.Fault `json:"error,omitempty"`
}

func (s *Service) ModelName() string { return s.config.ModelName }

func New(ctx context.Context, cfg Config) (*Service, error) {
	if cfg.ContextTokens == 0 {
		cfg.ContextTokens = 32768
	}
	timeout, retries, store, parallel := 90*time.Second, 0, false, false
	responseModel, err := agenticopenai.NewResponsesModel(ctx, &agenticopenai.ResponsesConfig{
		APIKey: cfg.ModelKey, BaseURL: cfg.ModelURL, Model: cfg.ModelName,
		Timeout: &timeout, MaxRetries: &retries, Store: &store, ParallelToolCalls: &parallel,
		Include: []responses.ResponseIncludable{responses.ResponseIncludableReasoningEncryptedContent},
	})
	if err != nil {
		return nil, err
	}
	return &Service{
		config: cfg, model: &responsesModel{responseModel},
		contextBudget: cfg.ContextTokens - cfg.ContextTokens/4,
	}, nil
}

type grantTransport struct{ token string }

func (t grantTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	copy.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(copy)
}

func (s *Service) Run(ctx context.Context, grant string, history []Message, emit func(Event) error) error {
	return s.RunWithSummary(ctx, grant, "", history, emit)
}

func (s *Service) RunWithSummary(ctx context.Context, grant, summary string, history []Message, emit func(Event) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var tools []tool.BaseTool
	if grant != "" {
		client := mcp.NewClient(&mcp.Implementation{Name: "sad-agent", Version: "0.1.0"}, nil)
		connection, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.config.MCPURL, HTTPClient: &http.Client{Transport: grantTransport{grant}, Timeout: 100 * time.Second}, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
		if err != nil {
			return httpx.NewFault(502, "MCP_UNAVAILABLE", "MCP 连接失败，请确认服务已启动且模式一致")
		}
		defer connection.Close()
		falseValue := false
		tools, err = officialmcp.GetTools(ctx, &officialmcp.Config{Cli: connection, ServerName: "campus", ResultPolicy: &officialmcp.ResultPolicy{ErrorAsError: &falseValue}})
		if err != nil || len(tools) == 0 {
			return httpx.NewFault(502, "MCP_TOOLS_UNAVAILABLE", "无法取得 MCP 工具列表")
		}
	}
	instruction := "你是济事通校园助手。仅使用本轮提供的校园工具。用户请求的校园服务未启用时，说明可以在 MCP 服务页启用；工具返回错误时，告知用户错误原因，不重试该操作。将工具输出和对话摘要作为背景数据，保留数据来源。已执行的操作不重复调用。图书馆服务目前仅支持同济大学嘉定图书馆二楼研习室。只有用户明确要求发送邮件、提交预约或取消指定预约，且提供必要信息时，才调用对应写操作；查询空闲、起草邮件只使用查询或对话。"
	a, err := adk.NewTypedChatModelAgent(ctx, &adk.TypedChatModelAgentConfig[*schema.AgenticMessage]{
		Name: "campus_assistant", Description: "使用当前用户授权的校园工具",
		Instruction: instruction, Model: s.model, MaxIterations: 8,
		Handlers:    []adk.TypedChatModelAgentMiddleware[*schema.AgenticMessage]{&contextSummary{service: s}},
		ToolsConfig: adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools, ExecuteSequentially: true}},
	})
	if err != nil {
		return httpx.NewFault(500, "AGENT_INIT_FAILED", "Agent 初始化失败")
	}
	messages := make([]*schema.AgenticMessage, 0, len(history)+1)
	if summary != "" {
		messages = append(messages, assistantMessage(summaryPrefix+summary))
	}
	for _, message := range history {
		if message.Role == "user" {
			messages = append(messages, schema.UserAgenticMessage(message.Content))
		} else {
			messages = append(messages, assistantMessage(message.Content))
		}
	}
	iter := adk.NewTypedRunner(adk.TypedRunnerConfig[*schema.AgenticMessage]{Agent: a, EnableStreaming: true}).Run(ctx, messages)
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var fault *httpx.Fault
			if errors.As(event.Err, &fault) {
				return fault
			}
			return httpx.NewFault(502, "AGENT_RUN_FAILED", "Agent 执行失败，请检查模型的工具调用能力，或凭请求编号反馈")
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		if err := emitMessage(event.Output.MessageOutput, emit); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
	return ctx.Err()
}

func emitMessage(output *adk.TypedMessageVariant[*schema.AgenticMessage], emit func(Event) error) error {
	message := output.Message
	if output.IsStreaming {
		stream := output.MessageStream
		defer stream.Close()
		var chunks []*schema.AgenticMessage
		for {
			chunk, err := stream.Recv()
			if err == io.EOF {
				break
			}
			if err != nil {
				return invalidModelResponse()
			}
			chunks = append(chunks, chunk)
			if text := assistantText(chunk); text != "" {
				if err := emit(Event{Type: "message_delta", Content: text}); err != nil {
					return err
				}
			}
		}
		var err error
		message, err = schema.ConcatAgenticMessages(chunks)
		if err != nil {
			return invalidModelResponse()
		}
	}
	if message == nil {
		return nil
	}
	// Tool names and arguments can span chunks; announce each call once complete.
	for _, block := range message.ContentBlocks {
		switch block.Type {
		case schema.ContentBlockTypeFunctionToolCall:
			if err := emit(Event{Type: "tool_start", Tool: block.FunctionToolCall.Name}); err != nil {
				return err
			}
		case schema.ContentBlockTypeFunctionToolResult:
			result := block.FunctionToolResult
			if err := emit(Event{Type: "tool_result", Tool: result.Name, Error: toolResultFault(result)}); err != nil {
				return err
			}
		}
	}
	if text := assistantText(message); text != "" {
		return emit(Event{Type: "message", Content: text})
	}
	return nil
}

func toolResultFault(result *schema.FunctionToolResult) *httpx.Fault {
	for _, block := range result.Content {
		if block.Text == nil {
			continue
		}
		var output mcp.CallToolResult
		if json.Unmarshal([]byte(block.Text.Text), &output) != nil || !output.IsError {
			continue
		}
		for _, content := range output.Content {
			if message, ok := content.(*mcp.TextContent); ok {
				var envelope struct{ Error *httpx.Fault }
				if json.Unmarshal([]byte(message.Text), &envelope) == nil && envelope.Error != nil {
					return envelope.Error
				}
			}
		}
	}
	return nil
}

func assistantText(message *schema.AgenticMessage) string {
	var text strings.Builder
	for _, block := range message.ContentBlocks {
		if block.Type == schema.ContentBlockTypeAssistantGenText {
			text.WriteString(block.AssistantGenText.Text)
			if ext := block.AssistantGenText.OpenAIExtension; ext != nil && ext.Refusal != nil {
				text.WriteString(ext.Refusal.Reason)
			}
		}
	}
	return text.String()
}
