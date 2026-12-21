// cmd/claw/main.go
package main

import (
	"context"
	"log"
	"sync"
	"time"

	// "net/http"
	"os"

	"github.com/EGjaedong/go-tiny-claw/internal/engine"
	"github.com/EGjaedong/go-tiny-claw/internal/schema"

	// "github.com/EGjaedong/go-tiny-claw/internal/feishu"
	"github.com/EGjaedong/go-tiny-claw/internal/provider"
	"github.com/EGjaedong/go-tiny-claw/internal/tools"
	"github.com/EGjaedong/go-tiny-claw/internal/util"

	// "github.com/larksuite/oapi-sdk-go/v3/core/httpserverext"
	engpkg "github.com/EGjaedong/go-tiny-claw/internal/engine"
)

func main() {
	// Make sure ENV can be loaded
	util.LoadDotEnv()

	if os.Getenv("DEEPSEEK_API_KEY") == "" {
		log.Fatal("failed to load environment variables")
	}

	// Use the current working directory as the WorkDir physical boundary
	// workDir, _ := os.Getwd()

	// 1. Initialize a real Provider
	// Try swapping providers; currently only OpenAI-compatible and Anthropic are available
	llmProvider := provider.NewDashscopeOpenAIProvider("deepseek-flash")
	// llmProvider := provider.NewDashscopeClaudeProvider("qwen3.8-max")

	registry := tools.NewRegistry()
	registry.Register(tools.NewReadFileTool())

	eng := engine.NewAgentEngine(llmProvider, registry, false)
	reporter := engine.NewTerminalReporter()
	
	var wg sync.WaitGroup

	wg.Add(1)
	go func ()  {
		defer wg.Done()
		sessionA := engpkg.GlobeSessionManager.GetOrCreateSession("chat_front_001", "/tmp/project_front")

		log.Println("\n>>> 🙋‍♂️ [Session A / Turn 1]: Help me check what secrets are recorded in README.md?")
		sessionA.Append(schema.Message{Role: schema.RoleUser, Content: "Help me check what secrets are recorded in README.md?"})
		_ = eng.Run(context.Background(), sessionA, reporter)

		// Deliberately generate a large number of "filler" conversations to flush out memory (assuming Working Memory Limit = 6)
		for i := 0; i < 6; i++ {
			sessionA.Append(schema.Message{Role: schema.RoleUser, Content: "This is just a placeholder for casual chat."})
			sessionA.Append(schema.Message{Role: schema.RoleAssistant, Content: "Okay, received your casual message."})
		}

		// 回合 2：验证记忆截断 (此时第一轮的密钥已经被挤出 Working Memory 了！)
		log.Println("\n>>> 🙋‍♂️ [Session A / Turn 2]: Please tell me directly what the key you found in the first round was.")
		sessionA.Append(schema.Message{Role: schema.RoleUser, Content: "Please tell me directly what the key you found in the first round was. Do not call any tools!"})
		_ = eng.Run(context.Background(), sessionA, reporter)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		time.Sleep(1*time.Second)
		sessionB := engpkg.GlobeSessionManager.GetOrCreateSession("chat_back_002", "/tmp/project_back")

		log.Println("\n>>> 🙋‍♂️ [Session B]: Can you see a secret key that someone else retrieved?")
		sessionB.Append(schema.Message{Role: schema.RoleUser, Content: "Can you see a secret key that someone else retrieved?"})
		_ = eng.Run(context.Background(), sessionB, reporter)
	}()

	wg.Wait()
}
