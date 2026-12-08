package provider

import (
	"context"
	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

// LLMProvider is the unified contract for talking to a large language model
type LLMProvider interface {
	// Generate takes the current context history and the available tool list, then runs one model inference
	Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, error)
}
