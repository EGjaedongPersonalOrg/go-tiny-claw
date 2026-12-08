package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
	"github.com/EGjaedong/go-tiny-claw/internal/util"
	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

type ClaudeProvider struct {
	client anthropic.Client
	model  string
}

func NewDashscopeClaudeProvider(model string) *ClaudeProvider {
	util.LoadDotEnv()

	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		panic("please set the DEEPSEEK_API_KEY environment variable")
	}

	// Core: replace the official SDK base URL with the target compatible host
	apiHost := os.Getenv("DEEPSEEK_API_HOST")
	return &ClaudeProvider{
		client: anthropic.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(apiHost)),
		model:  model,
	}
}

func (provider *ClaudeProvider) Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, error) {
	var anthropicMessages []anthropic.MessageParam
	var systemPrompt string

	// 1. Translate messages
	for _, msg := range messages {
		switch msg.Role {
		case schema.RoleSystem:
			systemPrompt = msg.Content
		case schema.RoleUser:
			if msg.ToolCallID != "" {
				anthropicMessages = append(anthropicMessages, anthropic.NewUserMessage(
					anthropic.NewToolResultBlock(msg.ToolCallID, msg.Content, false),
				))
			} else {
				anthropicMessages = append(anthropicMessages, anthropic.NewUserMessage(
					anthropic.NewTextBlock(msg.Content),
				))
			}
		case schema.RoleAssistant:
			var blocks []anthropic.ContentBlockParamUnion
			if msg.Content != "" {
				blocks = append(blocks, anthropic.NewTextBlock(msg.Content))
			}

			// Send historical tool calls back as Claude's ToolUseBlockParam
			for _, toolCall := range msg.ToolCalls {
				var inputMap map[string]any
				_ = json.Unmarshal(toolCall.Arguments, &inputMap)
				blocks = append(blocks, anthropic.ContentBlockParamUnion{
					OfToolUse: &anthropic.ToolUseBlockParam{
						ID:    toolCall.ID,
						Name:  toolCall.Name,
						Input: inputMap,
					},
				})
			}
			if len(blocks) > 0 {
				anthropicMessages = append(anthropicMessages, anthropic.NewAssistantMessage(blocks...))
			}
		}
	}

	// 2. Translate tool schemas
	var anthropicTools []anthropic.ToolUnionParam
	for _, toolDef := range availableTools {
		// ToolInputSchemaParam is a struct; fill it precisely via the Properties field
		var properties map[string]any
		var required []string

		if m, ok := toolDef.InputSchema.(map[string]any); ok {
			if p, ok := m["properties"].(map[string]any); ok {
				properties = p
			}
			if r, ok := m["required"].([]string); ok {
				required = r
			}
		}

		toolParam := anthropic.ToolParam{
			Name:        toolDef.Name,
			Description: anthropic.String(toolDef.Description),
			InputSchema: anthropic.ToolInputSchemaParam{
				Properties: properties,
				Required:   required,
			},
		}
		anthropicTools = append(anthropicTools, anthropic.ToolUnionParam{OfTool: &toolParam})
	}

	// 3. Build the request and send it
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(provider.model),
		MaxTokens: 4096,
		Messages:  anthropicMessages,
	}

	if systemPrompt != "" {
		params.System = []anthropic.TextBlockParam{
			{Text: systemPrompt},
		}
	}

	if len(anthropicTools) > 0 {
		params.Tools = anthropicTools
	}

	responses, err := provider.client.Messages.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("Claude provider API request failed: %w", err)
	}

	// Parse the response back
	resultMessage := &schema.Message{
		Role: schema.RoleAssistant,
	}

	for _, block := range responses.Content {
		switch block.Type {
		case "text":
			resultMessage.Content += block.Text
		case "tool_use":
			argsBytes, _ := json.Marshal(block.Input)
			resultMessage.ToolCalls = append(resultMessage.ToolCalls, schema.ToolCall{
				ID:        block.ID,
				Name:      block.Name,
				Arguments: argsBytes,
			})
		}
	}

	return resultMessage, nil
}
