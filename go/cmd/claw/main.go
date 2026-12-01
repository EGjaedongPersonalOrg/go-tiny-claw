// cmd/claw/main.go
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/EGjaedong/go-tiny-claw/internal/engine"
	"github.com/EGjaedong/go-tiny-claw/internal/feishu"
	"github.com/EGjaedong/go-tiny-claw/internal/provider"
	"github.com/EGjaedong/go-tiny-claw/internal/tools"
	"github.com/EGjaedong/go-tiny-claw/internal/util"
	"github.com/larksuite/oapi-sdk-go/v3/core/httpserverext"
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

	bot := feishu.NewFeiishuBot(eng)
	handler := httpserverext.NewEventHandlerFunc(bot.GetEventDispatcher())

	http.HandleFunc("/webhook/event", handler)

	port := ":48080"
	log.Printf("🚀 go-tiny-claw 飞书服务端已启动，正在监听 %s 端口\n", port)
	err := http.ListenAndServe(port, nil)

	if err != nil {
		log.Fatalf("服务器启动失败: %v", err)
	}
}
