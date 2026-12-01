// internal/engin/reporter.go
package engine

import "context"

// Reporter 定义了 Agent 引擎向外界输出信息的接口
// 具体实现方式实现接口即可对接不同的输出端
type Reporter interface {
	// OnThinking 当模型开始进行满思考（Reasoning）时调用
	OnThinking(ctx context.Context)

	// OnToolCall 当模型决定并行调用工具时调用
	OnToolCall(ctx context.Context, toolName string, args string)

	// OnToolResult 当工具在底层执行完毕并返回结果时调用
	OnToolResult(ctx context.Context, toolName string, result string, isError bool)

	// OnMessage 当模型宣告任务完成，向用户输出最终文本回答时调用
	OnMessage(ctx context.Context, content string)
}