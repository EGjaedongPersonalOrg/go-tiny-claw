package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
	"github.com/EGjaedong/go-tiny-claw/internal/util"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

type OpenAIProvider struct {
	client openai.Client // value type, not a pointer
	model  string
}

// NewDashscopeOpenAIProvider constructor: OpenAI V3 SDK pointed at a DashScope-compatible base
func NewDashscopeOpenAIProvider(model string) *OpenAIProvider {
	util.LoadDotEnv()

	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		panic("please set the DEEPSEEK_API_KEY environment variable")
	}

	// Core: replace the official SDK base URL with the target compatible host
	apiHost := os.Getenv("DEEPSEEK_API_HOST")

	return &OpenAIProvider{
		client: openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(apiHost)),
		model:  model,
	}
}

func (provider *OpenAIProvider) Generate(
	ctx context.Context,
	messages []schema.Message,
	availableTools []schema.ToolDefinition) (*schema.Message, error) {
	var openaiMessages []openai.ChatCompletionMessageParamUnion

	// 1. Translate context messages
	for _, msg := range messages {
		switch msg.Role {
		case schema.RoleSystem:
			openaiMessages = append(openaiMessages, openai.SystemMessage(msg.Content))

		case schema.RoleUser:
			if msg.ToolCallID != "" {
				// Note: V3 argument order is (content, toolCallID)
				openaiMessages = append(openaiMessages, openai.ToolMessage(msg.Content, msg.ToolCallID))
			} else {
				openaiMessages = append(openaiMessages, openai.UserMessage(msg.Content))
			}

		case schema.RoleAssistant:
			astParam := openai.ChatCompletionAssistantMessageParam{}
			if msg.Content != "" {
				astParam.Content = openai.ChatCompletionAssistantMessageParamContentUnion{
					OfString: openai.String(msg.Content),
				}
			}

			// Important: if history contains ToolCalls, they must be echoed back to preserve the model's logic chain
			if len(msg.ToolCalls) > 0 {
				var toolCalls []openai.ChatCompletionMessageToolCallUnionParam
				for _, tc := range msg.ToolCalls {
					// OfFunction corresponds to GetFunction(); field types must be pointers
					toolCalls = append(toolCalls, openai.ChatCompletionMessageToolCallUnionParam{
						OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
							ID:   tc.ID,
							Type: "function",
							Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
								Name:      tc.Name,
								Arguments: string(tc.Arguments),
							},
						},
					})
				}
				astParam.ToolCalls = toolCalls
			}

			openaiMessages = append(openaiMessages, openai.ChatCompletionMessageParamUnion{
				OfAssistant: &astParam,
			})
		}
	}

	// 2. Translate tool definitions (v3 API adaptation)
	var openaiTools []openai.ChatCompletionToolUnionParam
	for _, toolDef := range availableTools {
		var params shared.FunctionParameters

		// Try a direct assertion; if that fails, round-trip through JSON to match the type
		if m, ok := toolDef.InputSchema.(map[string]interface{}); ok {
			params = shared.FunctionParameters(m)
		} else {
			// fallback: JSON round-trip
			b, _ := json.Marshal(toolDef.InputSchema)
			_ = json.Unmarshal(b, &params)
		}

		openaiTools = append(openaiTools, openai.ChatCompletionFunctionTool(
			shared.FunctionDefinitionParam{
				Name:        toolDef.Name,
				Description: openai.String(toolDef.Description),
				Parameters:  params,
			},
		))
	}

	// 3. Build the request and send it
	params := openai.ChatCompletionNewParams{
		Model:    provider.model,
		Messages: openaiMessages,
	}

	// Slow-thinking support: attach Tools only when availableTools is present
	if len(openaiTools) > 0 {
		params.Tools = openaiTools
	}

	response, err := provider.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("OpenAI provider API request failed: %w", err)
	}
	if len(response.Choices) == 0 {
		return nil, fmt.Errorf("API returned empty Choices")
	}

	// 4. Translate the API response back into an internal schema.Message
	choice := response.Choices[0].Message
	resultMessage := &schema.Message{
		Role:    schema.RoleAssistant,
		Content: choice.Content,
	}

	for _, toolCall := range choice.ToolCalls {
		if toolCall.Type == "function" {
			resultMessage.ToolCalls = append(resultMessage.ToolCalls, schema.ToolCall{
				ID:        toolCall.ID,
				Name:      toolCall.Function.Name,
				Arguments: []byte(toolCall.Function.Arguments), // extract the JSON string bytes
			})
		}
	}

	return resultMessage, nil
}
