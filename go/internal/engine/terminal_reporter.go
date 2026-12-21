// internal/engine/terminal_reporter.go
package engine

import (
	"context"
	"fmt"
	"strings"
)

type TerminalReporter struct{}

func NewTerminalReporter() *TerminalReporter {
	return &TerminalReporter{}
}

func (reporter *TerminalReporter) OnThinking(ctx context.Context) {
	fmt.Printf("\n[🤔 思考中] 模型正在推理...\n")
}

func (reporter *TerminalReporter) OnToolCall(ctx context.Context, toolName string, args string) {
	fmt.Printf("[🛠️ 调用工具] %s\n", toolName)
	displayArgs := strings.ReplaceAll(args, "\n", "\\n")
	displayArgs = strings.ReplaceAll(displayArgs, "\r", "\\r")
	if len(displayArgs) > 150 {
		displayArgs = displayArgs[:150] + "...(truncated)"
	}
	fmt.Printf("  args: %s\n", displayArgs)
}

func (reporter *TerminalReporter) OnToolResult(ctx context.Context, toolName string, result string, isError bool) {
	if isError {
		fmt.Printf("[❌ 执行失败] %s\n", toolName)
		// Display error infos
		if result != "" {
			fmt.Printf("  errors: %s\n", result)
		}
	} else {
		fmt.Printf("[✅ 执行成功] %s\n", toolName)
	}
}

func (reporter *TerminalReporter) OnMessage(ctx context.Context, content string) {
	if content == "" {
		return
	}
	fmt.Printf("\n🤖 Agent reply:\n%s\n\n", content)
}
