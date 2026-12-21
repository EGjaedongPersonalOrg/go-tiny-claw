// internal/feishu/bot.go
package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/EGjaedong/go-tiny-claw/internal/engine"
	"github.com/EGjaedong/go-tiny-claw/internal/schema"
	lark "github.com/larksuite/oapi-sdk-go/v3"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// FeishuBot wraps the Feishu bot configuration and the core business flow
type FeishuBot struct {
	client    *lark.Client
	appID     string
	appSecret string
	engine    *engine.AgentEngine // holds a reference to the core engine
}

func NewFeiishuBot(eng *engine.AgentEngine) *FeishuBot {
	appID := os.Getenv("FEISHU_APP_ID")
	appSecret := os.Getenv("FEISHU_APP_SECRET")

	if appID == "" || appSecret == "" {
		log.Fatal("please set FEISHU_APP_ID and FEISHU_APP_SECRET")
	}

	// Instantiate the Feishu client
	client := lark.NewClient(appID, appSecret)
	return &FeishuBot{
		client:    client,
		appID:     appID,
		appSecret: appSecret,
		engine:    eng,
	}
}

// GetEventDispatcher is registered on the HTTP server to handle POST events from Feishu
func (bot *FeishuBot) GetEventDispatcher() *dispatcher.EventDispatcher {
	encryptKey := os.Getenv("FEISHU_ENCRYPT_KEY")
	verifyToken := os.Getenv("FEISHU_VERIFY_TOKEN")

	// Build the dispatcher with the official SDK and listen for the "receive message" event
	handler := dispatcher.NewEventDispatcher(verifyToken, encryptKey).
		OnP2MessageReceiveV1(func(ctx context.Context, event *larkim.P2MessageReceiveV1) error {
			// Feishu message bodies are JSON, so we roughly extract the text content.
			// Simple handling: strip the wrapping escapes and the quoted bot name.
			contentStr := *event.Event.Message.Content
			contentStr = strings.TrimPrefix(contentStr, `{"text":"`)
			contentStr = strings.TrimSuffix(contentStr, `"}`)

			chatId := *event.Event.Message.ChatId
			log.Printf("[Feishu] received message in chat %s: %s\n", chatId, contentStr)

			// Do not block the HTTP callback.
			// Start an independent goroutine per request to run the Agent task.
			go bot.handleAgentRun(chatId, contentStr)

			return nil
		}).
		OnP2MessageReadV1(func(ctx context.Context, event *larkim.P2MessageReadV1) error {
			// Message-read event, ignore
			return nil
		})

	return handler
}

// handleAgentRun connects Feishu to the underlying Engine
func (bot *FeishuBot) handleAgentRun(chatId string, prompt string) {
	// Instantiate a reporter
	repoter := &FeishuReporter{
		client: bot.client,
		chatId: chatId,
	}

	// Reuse one session per Feishu chat so conversation history stays isolated.
	session := engine.GlobeSessionManager.GetOrCreateSession(chatId)
	session.Append(schema.Message{Role: schema.RoleUser, Content: prompt})

	err := bot.engine.Run(context.Background(), session, repoter)
	if err != nil {
		repoter.sendMsg(fmt.Sprintf("❌ Agent crashed: %v", err))
	}
}

// ==========================================
// FeishuReporter: formats engine output and sends it to Feishu
// ==========================================
type FeishuReporter struct {
	client *lark.Client
	chatId string
}

func (repoter *FeishuReporter) sendMsg(text string) {
	textContent := map[string]string{
		"text": text,
	}
	contentBytes, _ := json.Marshal(textContent)
	contentStr := string(contentBytes)

	msgReq := larkim.NewCreateMessageReqBuilder().
		ReceiveIdType(larkim.CreateMessageV1ReceiveIDTypeChatId).
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(repoter.chatId).
			MsgType(larkim.MsgTypeText).
			Content(contentStr).
			Build()).
		Build()
	_, _ = repoter.client.Im.Message.Create(context.Background(), msgReq)
}

func (r *FeishuReporter) OnThinking(ctx context.Context) {
	r.sendMsg("🤔 Model is thinking slowly (Thinking)...")
}

func (r *FeishuReporter) OnToolCall(ctx context.Context, toolName string, args string) {
	r.sendMsg(fmt.Sprintf("🛠️ **Running tool**: `%s`\nArgs: `%s`", toolName, args))
}

func (r *FeishuReporter) OnToolResult(ctx context.Context, toolName string, result string, isError bool) {
	if isError {
		r.sendMsg(fmt.Sprintf("⚠️ **Execution error** (%s):\n%s", toolName, result))
	} else {
		// On success, report success only and do not dump the full log
		r.sendMsg(fmt.Sprintf("✅ **Succeeded** (%s)", toolName))
	}
}

func (r *FeishuReporter) OnMessage(ctx context.Context, content string) {
	// Send the model's final plain-text answer to the user
	r.sendMsg(content)
}

// Compile-time check: FeishuReporter implements the Reporter interface
var _ engine.Reporter = (*FeishuReporter)(nil)
