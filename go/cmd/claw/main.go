// cmd/claw/main.go
package main

import (
	"context"
	"log"
	// "net/http"
	"os"

	"github.com/EGjaedong/go-tiny-claw/internal/engine"
	// "github.com/EGjaedong/go-tiny-claw/internal/feishu"
	"github.com/EGjaedong/go-tiny-claw/internal/provider"
	"github.com/EGjaedong/go-tiny-claw/internal/tools"
	"github.com/EGjaedong/go-tiny-claw/internal/util"
	// "github.com/larksuite/oapi-sdk-go/v3/core/httpserverext"
)

func main() {
	// Make sure ENV can be loaded
	util.LoadDotEnv()

	if os.Getenv("DEEPSEEK_API_KEY") == "" {
		log.Fatal("failed to load environment variables")
	}

	// Use the current working directory as the WorkDir physical boundary
	workDir, _ := os.Getwd()

	// 1. Initialize a real Provider
	// Try swapping providers; currently only OpenAI-compatible and Anthropic are available
	llmProvider := provider.NewDashscopeOpenAIProvider("deepseek-flash")
	// llmProvider := provider.NewDashscopeClaudeProvider("qwen3.8-max")

	// 2. Register the tool set
	registry := tools.NewRegistry()
	registry.Register(tools.NewReadFileTool(workDir))
	registry.Register(tools.NewWriteFileTool(workDir))
	registry.Register(tools.NewBashTool(workDir))
	registry.Register(tools.NewEditFileTool(workDir))

	// 3. Thinking phase is forced off for now.
	// Phase 1 passes a nil tool list, so the model cannot see the legal tools, yet it still writes a plan first.
	// Once that plan enters the Phase 2 context, the model follows it and often never actually calls tools.
	// DeepSeek thinking mode is on by default. If this assistant message has no tool_calls and does not
	// carry reasoning_content, the next request that includes tools returns 400 immediately.
	// Once Middleware is in place, change this so the model can see tools while thinking, but execution is intercepted.
	eng := engine.NewAgentEngine(llmProvider, registry, workDir, false)
	reporter := engine.NewTerminalReporter()

	prompt := `
	Create a ping.go in the current directory that provides a simple HTTP ping endpoint. After you finish writing it, commit the code with git.
	`

	err := eng.Run(context.Background(), prompt, reporter)

	// bot := feishu.NewFeiishuBot(eng)
	// handler := httpserverext.NewEventHandlerFunc(bot.GetEventDispatcher())

	// http.HandleFunc("/webhook/event", handler)

	// port := ":48080"
	// log.Printf("🚀 go-tiny-claw Feishu server started, listening on port %s\n", port)
	// err := http.ListenAndServe(port, nil)

	if err != nil {
		log.Fatalf("server failed to start: %v", err)
	}
}
