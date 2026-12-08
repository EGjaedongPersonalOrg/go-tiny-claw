package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

// BaseToll is the common interface every concrete tool must implement
type BaseTool interface {
	// Name returns the tool's globally unique name (the model calls it by this name)
	Name() string

	// Definition returns the tool metadata and parameter JSON Schema submitted to the model
	Definition() schema.ToolDefinition

	// Execute receives the JSON arguments emitted by the model and runs the concrete logic
	// Note: args is json.RawMessage; each tool deserializes it itself
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

// Registry defines tool registration and dispatch
type Registry interface {
	// Register mounts a new tool into the system
	Register(tool BaseTool)

	// GetAvaiablableTools returns the schema of every tool currently mounted
	GetAvailableTools() []schema.ToolDefinition

	// Execute runs the tool the model requested and returns the result
	Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult
}

// registryImpl is the default implementation of the Registry interface
type registryImpl struct {
	// map keyed by tool Name for O(1) routing
	tools map[string]BaseTool
}

func NewRegistry() Registry {
	return &registryImpl{
		tools: make(map[string]BaseTool),
	}
}

func (r *registryImpl) Register(tool BaseTool) {
	name := tool.Name()
	if _, exists := r.tools[name]; exists {
		log.Printf("[Warning] tool '%s' is already registered and will be overwritten.\n", name)
	}
	r.tools[name] = tool
	log.Printf("[Registry] mounted tool: %s\n", name)
}

func (r *registryImpl) GetAvailableTools() []schema.ToolDefinition {
	var defs []schema.ToolDefinition
	for _, tool := range r.tools {
		defs = append(defs, tool.Definition())
	}
	return defs
}

func (r *registryImpl) Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult {
	// 1. Route lookup: a missing tool is a model hallucination, so return an error to the model
	tool, exists := r.tools[call.Name]
	if !exists {
		errorMessage := fmt.Sprintf("Error: no tool named '%s' exists in the system.", call.Name)
		return schema.ToolResult{
			ToolCallID: call.ID,
			Output:     errorMessage,
			IsError:    true, // mark as an error so the model can try to correct itself
		}
	}

	// 2. Run the tool: hand the raw JSON bytes straight to the concrete tool
	output, err := tool.Execute(ctx, call.Arguments)

	// 3. Wrap the result: return the output or the underlying physical error to the main loop
	if err != nil {
		errMsg := fmt.Sprintf("Error executing %s: %v", call.Name, err)
		return schema.ToolResult{
			ToolCallID: call.ID,
			Output:     errMsg,
			IsError:    true,
		}
	}

	return schema.ToolResult{
		ToolCallID: call.ID,
		Output:     output,
		IsError:    false,
	}
}
