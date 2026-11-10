// cmd/claw/main.go
package main

import (
	"context"
	"log"
	"os"

	"github.com/EGjaedong/go-tiny-claw/internal/engine"
	"github.com/EGjaedong/go-tiny-claw/internal/provider"
	"github.com/EGjaedong/go-tiny-claw/internal/tools"
	"github.com/EGjaedong/go-tiny-claw/internal/util"
)

func main() {
	// 确保能读取到 ENV
	util.LoadDotEnv()

	if os.Getenv("DASHSCOPE_API_KEY") == "" {
		log.Fatal("环境变量加载失败")
	}

	// 获取当前执行目录作为 WorkDir 物理边界
	workDir, _ := os.Getwd()

	// 1.初始化真实的 Provider
	// 可以切换不同的 Provider 试试，当然当前只有 openai 和 A畜 的两种
	llmProvider := provider.NewDashscopeOpenAIProvider("deepseek-flash")
	// llmProvider := provider.NewDashscopeClaudeProvider("qwen3.8-max")

	// 2. 注册工具集
	registry := tools.NewRegistry()
	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir))
	registry.Register(tools.NewEditFileTool(workDir))

	// 3. 现阶段强制关闭思考阶段。
	// Phase 1 把工具列表设为 nil，模型看不到合法工具，却会先写成一份计划。
	// 这份计划进入 Phase 2 的上下文后，模型会顺着它走，经常不再真正调用工具。
	// DeepSeek 思考模式默认开启，这条没有 tool_calls 的 assistant 消息若不带回 reasoning_content，
	// 下一轮带 tools 的请求会直接 400。
	// 等学到 Middleware，再改成「思考时看得到工具，但拦截执行」。
	eng := engine.NewAgentEngine(llmProvider, registry, workDir, false)

	// 下发一个需要收集多源信息的任务
	prompt := `
	我当前目录下有 a.txt, b.txt, c.txt 三个文件。
	为了节省时间，请你同时一次性读取这三个文件，并将它们的内容综合起来，告诉我它们分别记录了什么领域的信息。
	`

	// 发起任务指令
	err := eng.Run(context.Background(), prompt)
	if err != nil {
		log.Fatalf("引擎运行崩溃: %v", err)
	}
}
