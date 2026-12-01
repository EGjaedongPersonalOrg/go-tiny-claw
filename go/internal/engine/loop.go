package engine

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/EGjaedong/go-tiny-claw/internal/provider"
	"github.com/EGjaedong/go-tiny-claw/internal/schema"
	"github.com/EGjaedong/go-tiny-claw/internal/tools"
)

// AgentEngine 是微型 OS 的核心驱动
type AgentEngine struct {
	provider provider.LLMProvider
	registry tools.Registry

	// WorkDir （工作区）： 借鉴 OpenClaw 的理念，Agent 必须有一个明确的物理边界
	WorkDir        string
	EnableThinking bool
}

func NewAgentEngine(provider provider.LLMProvider, registry tools.Registry, workDir string, enableThinking bool) *AgentEngine {
	return &AgentEngine{
		provider:       provider,
		registry:       registry,
		WorkDir:        workDir,
		EnableThinking: enableThinking,
	}
}

// Run 启动 Agent 的生命周期
func (agent *AgentEngine) Run(ctx context.Context, userPrompt string, repoter Reporter) error {
	log.Printf("[Engine] 引擎启动，锁定工作区: %s\n", agent.WorkDir)

	// 1. 初始化会话的 Context
	// 在真实的场景中，这里会由动态 Prompt 组装器加载 AGENTS.md。目前先硬编码
	contextHistory := []schema.Message{
		{
			Role:    schema.RoleSystem,
			Content: "You are go-tiny-claw, an export coding assistant. You have full access to tools in the workspace.",
		},
		{
			Role:    schema.RoleUser,
			Content: userPrompt,
		},
	}

	turnCount := 0

	// 2. The Main Loop: 心跳开始 （标准的 ReAct 循环） (ReAct = Reason + Action)
	for {
		turnCount++

		// 获取当前挂载的所有工具定义
		availableTools := agent.registry.GetAvailableTools()

		// Phase 1: 思考阶段 (Thinking Phase) - 剥夺工具，强制规划
		if agent.EnableThinking {
			if repoter != nil {
				// 触发 repoter：的思考
				repoter.OnThinking(ctx)
			}

			// 核心机制：传入的 availableTools 为 nil!
			// 大模型看不到任何 JSON Schema，被迫只能输出纯文本的思考过程
			thinkResp, err := agent.provider.Generate(ctx, contextHistory, nil)
			if err != nil {
				return fmt.Errorf("Thinking 阶段生成失败: %w", err)
			}

			// 如果模型输出了思考过程，我们将其作为 Assistant 消息追加到上下文中
			if thinkResp.Content != "" {
				contextHistory = append(contextHistory, *thinkResp)
			}
		}

		// Phase 2: 行动阶段 (Action Phase) - 恢复工具访问权，执行行动
		// 此时的 contextHistory 中已经包含了上一阶段模型自己的 Thinking Trace.
		// 模型会顺着自己的逻辑，结合恢复的 availableTools 发起精准的工具调用
		actionResp, err := agent.provider.Generate(ctx, contextHistory, availableTools)
		if err != nil {
			return fmt.Errorf("Action 阶段生成失败: %w", err)
		}

		contextHistory = append(contextHistory, *actionResp)

		if actionResp.Content != "" && repoter != nil {
			// 触发 Repoter：输出阶段性总结或最终回复
			repoter.OnMessage(ctx, actionResp.Content)
		}

		// 3. 退出条件判断
		// 如果模型没有请求任何工具调用，说明它认为任务已经完成，跳出循环
		if len(actionResp.ToolCalls) == 0 {
			break
		}

		// 4. 执行行动 （Action） 与 获取观察结果 （Observation）
		// 并行工具调用开始：从串行（Sequential）演进为并行（Parallel）

		// 1. 预分配一个固定长度的切片，用于安全地存放各个并发工具的执行结果（Observation）
		// 长度与 Toolcalls 的数量完全一致
		observationMsgs := make([]schema.Message, len(actionResp.ToolCalls))

		// 2. 声明 WaitGroup 用于阻塞等待所有协程完成
		var wg sync.WaitGroup

		// 3. 遍历模型请求的所有工具，为每一个工具单独 Fork 出一个 Goroutine
		for i, toolCall := range actionResp.ToolCalls {
			wg.Add(1) // 增加计数器

			// 开启协程。注意：一定要将索引 i 和 toolCall 作为参数传入匿名函数，防止闭包
			go func(idx int, call schema.ToolCall) {
				defer wg.Done() // 协程结束时计数器减一

				if repoter != nil {
					// 触发 Repoter：报告将在底层执行的工具
					repoter.OnToolCall(ctx, call.Name, string(call.Arguments))
				}

				// 调用底层 Registry 执行工具（物理操作）
				result := agent.registry.Execute(ctx, call)

				if repoter != nil {
					// 为了防止大文件读取导致飞书消息过长被截断，我们仅汇报工具执行状态
					// 注意：传递给打模型的 observationMsgs 依然是完整数据，给人类看的是简略版
				}
				if result.IsError {
					displayOutput := result.Output
					if len(displayOutput) > 200 {
						displayOutput = displayOutput[:200] + "...（已截断）"
					}
					// 触发 Repoter：汇报工具物理执行的结果
					repoter.OnToolResult(ctx, call.Name, displayOutput, result.IsError)
				}

				// 将执行结果封装为一条用户消息（RoleUser）
				obsMsg := schema.Message{
					Role:       schema.RoleUser,
					Content:    result.Output,
					ToolCallID: call.ID,
				}

				// 【线程安全】：由于每个 Goroutine 操作的是与分配切片的不同索引，
				// 这里不需要加锁（Mutex），性能极高！
				observationMsgs[idx] = obsMsg
			}(i, toolCall) // 闭包传参
		}

		// 4. Join 阻塞等待：主循环刮挂起，直到所有的并发协程全部执行完毕
		wg.Wait()
		log.Printf("[Engine] 所有并发工具执行完毕，开始聚合观察结果 (Observation)...")

		// 5. 聚合装填：将并行的结果，按照原本的顺序，一次性追加到上下文时间线中
		contextHistory = append(contextHistory, observationMsgs...)

		// 循环回到开头，模型将带着新一批的 Observation 继续它的下一轮思考...
	}

	return nil
}
