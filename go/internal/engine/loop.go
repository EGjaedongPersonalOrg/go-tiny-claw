package engine

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/EGjaedong/go-tiny-claw/internal/provider"
	"github.com/EGjaedong/go-tiny-claw/internal/schema"
	"github.com/EGjaedong/go-tiny-claw/internal/tools"
	ctxpkg "github.com/EGjaedong/go-tiny-claw/internal/context"
)

// AgentEngine is the core driver of this tiny OS
type AgentEngine struct {
	provider provider.LLMProvider
	registry tools.Registry

	// WorkDir is the process workspace. Every session in this process shares it.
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

// Run starts the Agent lifecycle
func (agent *AgentEngine) Run(ctx context.Context, session *Session, repoter Reporter) error {
	log.Printf("[Engine] engine started, workspace locked: %s\n", agent.WorkDir)

	// 1. Dynamically assemble the latest System Prompt based on the process workspace
	composer := ctxpkg.NewPromptComposer(agent.WorkDir)
	systemMessage := composer.Build()

	// 2. The Main Loop: heartbeat starts (standard ReAct loop) (ReAct = Reason + Action)
	for {
		// [Context assembly]: System Prompt + the latest 6 messages retrieved as Working Memory
		// In real-world business scenarios, tool outputs can be quite lengthy, so a short-term working memroy of 6-10 entries is usually sufficient to maintain coherent conversations.
		workingMemory := session.GetWorkingMemroy(6)

		var contextHistory []schema.Message
		contextHistory = append(contextHistory, systemMessage)
		contextHistory = append(contextHistory, workingMemory...)

		// Fetch every currently mounted tool definition
		availableTools := agent.registry.GetAvailableTools()

		// Phase 1: Thinking Phase - strip tools and force planning
		if agent.EnableThinking {
			if repoter != nil {
				// Trigger the reporter: thinking
				repoter.OnThinking(ctx)
			}

			// Core mechanism: availableTools is passed as nil!
			// The model sees no JSON Schema and is forced to output a plain-text thought process
			thinkResp, err := agent.provider.Generate(ctx, contextHistory, nil)
			if err != nil {
				return fmt.Errorf("thinking phase generation failed: %w", err)
			}

			// If the model produced a thought process, append it to the context as an assistant message
			if thinkResp.Content != "" {
				// Store thinking response in session
				session.Append(*thinkResp)
				contextHistory = append(contextHistory, *thinkResp)
			}
		}

		// Phase 2: Action Phase - restore tool access and act
		// contextHistory already contains the model's own thinking trace from the previous phase.
		// The model follows its own logic and, with availableTools restored, issues precise tool calls
		actionResp, err := agent.provider.Generate(ctx, contextHistory, availableTools)
		if err != nil {
			return fmt.Errorf("action phase generation failed: %w", err)
		}

		// Store LLM action response in session
		session.Append(*actionResp)
		contextHistory = append(contextHistory, *actionResp)

		if actionResp.Content != "" && repoter != nil {
			// Trigger the reporter: emit an intermediate summary or the final reply
			repoter.OnMessage(ctx, actionResp.Content)
		}

		// 3. Exit condition
		// If the model requested no tool calls, it considers the task done, so leave the loop
		if len(actionResp.ToolCalls) == 0 {
			break
		}

		// 4. Act (Action) and collect observations (Observation)
		// Parallel tool calls: evolved from sequential to parallel

		// 1. Preallocate a fixed-length slice to safely store each concurrent tool's observation
		// Length matches the number of tool calls exactly
		observationMsgs := make([]schema.Message, len(actionResp.ToolCalls))

		// 2. WaitGroup blocks until every goroutine finishes
		var wg sync.WaitGroup

		// Bind the process workspace onto ctx so every tool reads and writes inside it.
		toolCtx := tools.WithWorkDir(ctx, agent.WorkDir)

		// 3. Walk every tool the model requested and fork one goroutine per tool
		for i, toolCall := range actionResp.ToolCalls {
			wg.Add(1) // increment the counter

			// Start a goroutine. Pass index i and toolCall into the closure to avoid the loop-variable capture bug
			go func(idx int, call schema.ToolCall) {
				defer wg.Done() // decrement the counter when the goroutine ends

				if repoter != nil {
					// Trigger the reporter: report the tool about to run underneath
					repoter.OnToolCall(ctx, call.Name, string(call.Arguments))
				}

				// Call the underlying registry to execute the tool (physical operation)
				result := agent.registry.Execute(toolCtx, call)

				if repoter != nil {
					// To keep Feishu from truncating messages after a large file read, we only report tool status.
					// Note: observationMsgs sent to the model are still the full data; humans see the short version.
				}
				if result.IsError {
					displayOutput := result.Output
					if len(displayOutput) > 200 {
						displayOutput = displayOutput[:200] + "...(truncated)"
					}
					// Trigger the reporter: report the physical tool result
					repoter.OnToolResult(ctx, call.Name, displayOutput, result.IsError)
				}

				// Wrap the result as a user message (RoleUser)
				obsMsg := schema.Message{
					Role:       schema.RoleUser,
					Content:    result.Output,
					ToolCallID: call.ID,
				}

				// Thread safety: each goroutine writes a different index of the preallocated slice,
				// so no mutex is required and this stays fast.
				observationMsgs[idx] = obsMsg
			}(i, toolCall) // pass values into the closure
		}

		// 4. Join and block: the main loop waits until every concurrent goroutine has finished
		wg.Wait()
		log.Printf("[Engine] all concurrent tools finished, aggregating observations...")

		// 5. Aggregate: append the parallel results to the context timeline in the original order
		session.Append(observationMsgs...)

		// Loop back to the start. The model continues the next round of thinking with the new observations...
	}

	return nil
}
