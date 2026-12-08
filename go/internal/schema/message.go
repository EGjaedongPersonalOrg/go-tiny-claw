package schema

import "encoding/json"

// Role defines a message role, the foundation of talking to a large language model
type Role string

const (
	RoleSystem    Role = "system"    // system prompt: sets the Agent's personality and red lines
	RoleUser      Role = "user"      // user input / tool execution result (Observation)
	RoleAssistant Role = "assistant" // model output: reasoning plus tool calls (ToolCall)
)

// Message is a single message passed through the context
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"` // plain-text content

	// Filled when the model decides to call tools (multiple tools may be called in parallel)
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`

	// Required when this message is the response to a tool call, so the model can associate the context
	ToolCallID string `json:"tool_call_id,omitempty"`
}

// ToolCall is the model's request to invoke a specific tool
type ToolCall struct {
	ID   string `json:"id"`   // unique id of the tool call
	Name string `json:"name"` // name of the tool to call (for example "bash")
	// Arguments holds the JSON parameters. RawMessage defers parsing so each tool owns that responsibility
	Arguments json.RawMessage `json:"arguments"`
}

// ToolResult is the physical result returned after a tool finishes locally
type ToolResult struct {
	ToolCallID string `json:"tool_call_id"`
	Output     string `json:"output"`   // console output or error stack from the tool
	IsError    bool   `json:"is_error"` // marks failure so a later harness can self-heal
}

// ToolDefinition describes metadata for a tool the model can call (so the model understands what it is for)
type ToolDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema interface{} `json:"input_schema"` // corresponding JSON Schema
}
