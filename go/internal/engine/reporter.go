// internal/engin/reporter.go
package engine

import "context"

// Reporter is the interface the Agent engine uses to emit information outward.
// Implement the interface to plug in a different output sink.
type Reporter interface {
	// OnThinking is called when the model starts slow thinking (Reasoning)
	OnThinking(ctx context.Context)

	// OnToolCall is called when the model decides to call tools in parallel
	OnToolCall(ctx context.Context, toolName string, args string)

	// OnToolResult is called when a tool finishes executing underneath and returns a result
	OnToolResult(ctx context.Context, toolName string, result string, isError bool)

	// OnMessage is called when the model declares the task done and emits the final text answer
	OnMessage(ctx context.Context, content string)
}
