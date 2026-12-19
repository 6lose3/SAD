package agent

import (
	"context"
	"io"

	"github.com/cloudwego/eino-ext/components/model/agenticopenai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/cloudwego/eino/schema/openai"
	"sad/be/internal/httpx"
)

// responsesModel configures function schemas and validates Responses at the model boundary.
type responsesModel struct{ *agenticopenai.ResponsesModel }

func (m *responsesModel) Stream(ctx context.Context, input []*schema.AgenticMessage, opts ...model.Option) (*schema.StreamReader[*schema.AgenticMessage], error) {
	common := model.GetCommonOptions(&model.Options{}, opts...)
	tools, err := functionTools(common.Tools)
	if err != nil {
		return nil, err
	}
	options := append([]model.Option{}, opts...)
	options = append(options, agenticopenai.WithExtraFields(map[string]any{"tools": tools}))
	upstream, err := m.ResponsesModel.Stream(ctx, input, options...)
	if err != nil {
		return nil, err
	}
	reader, writer := schema.Pipe[*schema.AgenticMessage](1)
	go func() {
		defer writer.Close()
		defer upstream.Close()
		var chunks []*schema.AgenticMessage
		for {
			chunk, err := upstream.Recv()
			if err == io.EOF {
				message, err := schema.ConcatAgenticMessages(chunks)
				if err == nil {
					err = validateModelResponse(message)
				}
				if err != nil {
					writer.Send(nil, err)
				}
				return
			}
			if err != nil {
				writer.Send(nil, err)
				return
			}
			chunks = append(chunks, chunk)
			if writer.Send(chunk, nil) {
				return
			}
		}
	}()
	return reader, nil
}

func functionTools(infos []*schema.ToolInfo) ([]map[string]any, error) {
	tools := make([]map[string]any, 0, len(infos))
	for _, info := range infos {
		parameters, err := info.ParamsOneOf.ToJSONSchema()
		if err != nil {
			return nil, err
		}
		// Keep MCP's optional arguments optional. The MCP server validates them.
		tools = append(tools, map[string]any{
			"type": "function", "name": info.Name, "description": info.Desc,
			"parameters": parameters, "strict": false,
		})
	}
	return tools, nil
}

func validateModelResponse(message *schema.AgenticMessage) error {
	if message.ResponseMeta == nil || message.ResponseMeta.OpenAIExtension == nil {
		return invalidModelResponse()
	}
	meta := message.ResponseMeta.OpenAIExtension
	if meta.Status != openai.ResponseStatusCompleted || meta.Error != nil {
		return invalidModelResponse()
	}
	usable := false
	for _, block := range message.ContentBlocks {
		switch block.Type {
		case schema.ContentBlockTypeFunctionToolCall:
			if block.FunctionToolCall.CallID == "" || block.FunctionToolCall.Name == "" {
				return invalidModelResponse()
			}
			usable = true
		case schema.ContentBlockTypeAssistantGenText:
			text := block.AssistantGenText
			if text.Text != "" || (text.OpenAIExtension != nil && text.OpenAIExtension.Refusal != nil && text.OpenAIExtension.Refusal.Reason != "") {
				usable = true
			}
		}
	}
	if !usable {
		return invalidModelResponse()
	}
	return nil
}

func invalidModelResponse() *httpx.Fault {
	return httpx.NewFault(502, "MODEL_RESPONSE_INVALID", "模型响应不完整或无法解析")
}
