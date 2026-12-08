# go-tiny-claw

A **tiny coding-agent engine** written from scratch in Go (about 1300 lines).

This is not a framework wrapper. It breaks "model + tools + workspace + loop" down to the smallest runnable unit:
one ReAct main loop, one tool registry, one provider adapter layer, and one Feishu ingress.
It is for learning how an Agent actually runs, and where the harness (guardrails) should go.

```
user message →  [ Feishu Webhook ] → AgentEngine.Run()
                                    │
                            ┌───────┴────────┐
                            │   ReAct Loop   │
                            │                │
                    Phase 1 │ think (no tools) │
                    Phase 2 │ act (with tools) │
                            │   ↓ run in parallel │
                            │ ToolCall × N   │
                            └───────┬────────┘
                                    │
                             Reporter → reply on Feishu
```

---

## Features

| Capability | Description |
| --- | --- |
| **ReAct main loop** | The standard Reason → Action → Observation loop, which exits only when the model stops requesting tools |
| **Two-phase slow thinking** | Phase 1 passes a `nil` tool set and forces a plain-text plan; Phase 2 restores tools so the model acts along its own plan |
| **Parallel tool calls** | Each ToolCall in one reply forks its own goroutine; a `WaitGroup` joins them and observations are filled in the original order |
| **Multiple providers** | The same internal `schema.Message` can be translated to an OpenAI-compatible or Anthropic-compatible protocol; OpenAI, DeepSeek, DashScope, and MiniMax all work |
| **Workspace physical boundary** | Every file tool is injected with `WorkDir` and may only read and write under that directory |
| **Four harness guardrails** | Time budget (30s timeout), output truncation (8000 bytes), errors returned as-is (self-healing), and path constraints |
| **Decoupled Reporter** | The engine does not care where output goes. Implement the `Reporter` interface to plug in Feishu / a terminal / WebSocket |

### Built-in tools

| Tool | Purpose | Key guard |
| --- | --- | --- |
| `read_file` | Read a file inside the workspace | Truncate oversized content to 8000 bytes so the context does not explode |
| `write_file` | Create or overwrite a file | `MkdirAll` for parent directories, confined to WorkDir |
| `edit_file` | Partial string replacement | **Four-level tolerant matching**: exact → newline normalization → TrimSpace → line-by-line indentation-insensitive match |
| `bash` | Run a shell command | 30s hard kill, `bash -c` supports pipes/`&&`, non-zero exit codes are returned to the model instead of aborting the program |

> The four-level fallback in `edit_file` fights the model's habit of dropping indentation when it copies code:
> if an exact match fails, leading and trailing whitespace is stripped line by line and a sliding window is used. Replacement runs only when there is a **unique** match. Multiple matches return an error asking the model for more context.

---

## Quick start

### 1. Requirements

- Go **1.26+** (`go 1.26.0` is declared in `go.mod`)
- An API key for an OpenAI-compatible protocol (DeepSeek by default)
- A custom app on the Feishu open platform when connecting Feishu

### 2. Environment variables

Create a `.env` in the **project root** (the directory that contains `.env`). `util.LoadDotEnv()` tries `.env` and then `go/.env`,
and **does not overwrite** environment variables that already exist (so CI / containers can take over with real environment variables).

```dotenv
# Required: key and host read by the default provider
DEEPSEEK_API_KEY=sk-xxxxxxxxxxxxxxxx
DEEPSEEK_API_HOST=https://api.deepseek.com/v1

# Required for Feishu
FEISHU_APP_ID=cli_xxxxxxxxxxxx
FEISHU_APP_SECRET=xxxxxxxxxxxxxxxxxxxx
FEISHU_ENCRYPT_KEY=
FEISHU_VERIFY_TOKEN=xxxxxxxxxxxxxxxx

# Other optional providers (fill in as needed)
OPENAI_API_KEY=
OPENAI_API_HOST=
OPENAI_MODEL=
DASHSCOPE_API_KEY=
DASHSCOPE_OPENAI_HOST=
DASHSCOPE_ANTHROPIC_HOST=
```

> ⚠️ `.env` is in the repo. **Do not commit real keys.** Add it to `.gitignore`.

### 3. Run

```bash
go build -o claw ./cmd/claw
./claw
```

On success it listens on `:48080`:

```
🚀 go-tiny-claw Feishu server started, listening on port :48080
```

### 4. Configure Feishu event subscriptions

In the Feishu open platform → Event subscriptions, set the request URL to:

```
http://<your-public-address>/webhook/event
```

Subscribe to **Receive message v2.0** (`im.message.receive_v1`) and enable the permission to send messages.
Then @ the bot in a group and state the request. The bot reports progress live:

```
🤔 Model is thinking slowly (Thinking)...
🛠️ Running tool: read_file
Args: {"path":"cmd/claw/main.go"}
✅ Succeeded (read_file)
<final answer>
```

---

## Project layout

```
.
├── cmd/claw/main.go            # entry: wire Provider → tools → engine → Feishu bot
├── internal/
│   ├── engine/
│   │   ├── loop.go             # AgentEngine: ReAct main loop + parallel tool execution
│   │   └── reporter.go         # Reporter interface: the engine's outward observation point
│   ├── provider/
│   │   ├── interface.go        # LLMProvider unified contract
│   │   ├── openai.go           # OpenAI-compatible adapter (DeepSeek / DashScope)
│   │   └── claude.go           # Anthropic-compatible adapter
│   ├── tools/
│   │   ├── registry.go         # BaseTool interface + O(1) registry keyed by name
│   │   ├── read_file.go
│   │   ├── write_file.go
│   │   ├── edit_file.go        # includes the four-level fuzzy replace algorithm
│   │   └── bash.go
│   ├── schema/message.go       # Message / ToolCall / ToolResult / ToolDefinition
│   ├── feishu/bot.go           # Feishu event dispatch + FeishuReporter
│   └── util/env.go             # .env loading
├── helloworld.go               # practice scaffold (not part of the engine)
├── server.go                   # practice scaffold (not part of the engine)
└── a.txt / b.txt / c.txt / hello.txt  # sample files for the Agent to practice on
```

---

## Core design

### What happens inside one `Run()`

1. **Assemble context**: a `system` prompt plus the `user` input (in a real setup a dynamic prompt assembler should load `AGENTS.md` here).
2. **Phase 1 | Think**: `Generate(ctx, history, nil)` — the tool list is `nil`, the model sees no JSON Schema, and can only emit a plain-text plan.
3. **Phase 2 | Act**: `Generate(ctx, history, availableTools)` — tools are restored and the model issues precise ToolCalls carrying the previous plan.
4. **Exit check**: `len(ToolCalls) == 0` means the task is done, so the loop breaks.
5. **Parallel execution**: one goroutine per ToolCall. Results are written to the matching index of a preallocated slice (**no lock**), then a `WaitGroup` joins them.
6. **Fill observations**: append results back to the context in the original order as `role=user` messages with `tool_call_id`, then return to step 2.

**Why strip tools during the thinking phase?**
DeepSeek thinking mode is on by default. If an assistant message without `reasoning_content` enters the next request that includes tools, the API returns 400 immediately.
Freezing a plain-text plan first, then restoring tools to execute it, is the cheapest workaround for now.
The proper approach is Middleware: the model **can see** tools while thinking, but execution is intercepted.

### Provider layer

`LLMProvider` has a single method:

```go
Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, error)
```

Every difference is chewed up inside each `Generate`: the internal `schema` is the only source of truth.
The OpenAI side translates into `ChatCompletionMessageParamUnion`; the Anthropic side translates into `MessageParam` and `ToolUseBlockParam`.
Adding a vendor means writing one more file that implements `Generate`.

### Reporter layer

```go
type Reporter interface {
    OnThinking(ctx context.Context)
    OnToolCall(ctx context.Context, toolName string, args string)
    OnToolResult(ctx context.Context, toolName string, result string, isError bool)
    OnMessage(ctx context.Context, content string)
}
```

The engine only "shouts"; it does not care who is listening. `FeishuReporter` in `internal/feishu/bot.go` is one implementation.
A CLI version is just a struct that prints to the terminal.

---

## Extension guide

### Add a tool

```go
type MyTool struct{ workDir string }

func (t *MyTool) Name() string { return "my_tool" }

func (t *MyTool) Definition() schema.ToolDefinition {
    return schema.ToolDefinition{
        Name:        t.Name(),
        Description: "Tell the model what this tool does, including benefits and limits",
        InputSchema: map[string]interface{}{
            "type": "object",
            "properties": map[string]interface{}{
                "arg": map[string]interface{}{"type": "string", "description": "argument description"},
            },
            "required": []string{"arg"},
        },
    }
}

func (t *MyTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
    // Note: a returned error is captured by the Registry and sent back to the model, which triggers self-healing
    return "result", nil
}
```

Then call `registry.Register(tools.NewMyTool(workDir))` in `cmd/claw/main.go`.

### Swap the provider

```go
// OpenAI-compatible protocol (default)
llmProvider := provider.NewDashscopeOpenAIProvider("deepseek-flash")

// Anthropic-compatible protocol
llmProvider := provider.NewDashscopeClaudeProvider("qwen3.8-max")
```

---

## Known limits / TODO

- [ ] **No path-traversal guard**: `read_file` / `write_file` / `edit_file` only call `filepath.Join`.
  They never check that the joined result still lands inside `WorkDir`, so paths like `../../etc/passwd` can escape today.
- [x] **Inconsistent environment-variable checks**: `main.go` used to check `DASHSCOPE_API_KEY`, while the provider constructors read
  `DEEPSEEK_API_KEY`, so a missing config pointed the error at the wrong variable.
- [ ] **No context trimming**: after many ReAct turns `contextHistory` grows without a token budget or history summary.
- [ ] **Rough exit condition**: completion is "no ToolCall", with no max-turn limit (`MaxTurns`) and no infinite-loop detection.
- [ ] **Stateless sessions**: every Feishu message starts a fresh `contextHistory`. Follow-up turns are not supported.
- [ ] **Thinking and tools are mutually exclusive**: waiting on a Middleware design.
- [ ] `helloworld.go` / `server.go` are practice scaffolds. `server.go` is a heredoc of text rather than valid Go,
  so `go build ./...` / `go vet ./...` fail. Build with `go build ./cmd/claw`.
- [ ] No unit tests. The four-level matching algorithm in `edit_file` is the best place to start.

---

## References

- [ReAct: Synergizing Reasoning and Acting in Language Models](https://arxiv.org/abs/2210.03629)
- [anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go)
- [openai-go](https://github.com/openai/openai-go)
- [oapi-sdk-go (Feishu)](https://github.com/larksuite/oapi-sdk-go)

## License

Learning project. No license specified; all rights reserved by default.
