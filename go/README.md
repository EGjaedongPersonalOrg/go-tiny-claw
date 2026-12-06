# go-tiny-claw

一个用 Go 从零手写的**微型 Coding Agent 引擎**（约 1300 行）。

它不是框架封装，而是把「大模型 + 工具 + 工作区 + 循环」这件事拆到最小可运行单元：
一个 ReAct 主循环、一个工具注册表、一层 Provider 适配、一个飞书接入层。
用来学习 Agent 到底是怎么跑起来的，以及 harness（护栏）该往哪里加。

```
用户消息 →  [ 飞书 Webhook ] → AgentEngine.Run()
                                    │
                            ┌───────┴────────┐
                            │   ReAct Loop   │
                            │                │
                    Phase 1 │ 思考(无工具)    │
                    Phase 2 │ 行动(有工具)    │
                            │   ↓ 并行执行    │
                            │ ToolCall × N   │
                            └───────┬────────┘
                                    │
                             Reporter → 飞书回消息
```

---

## 特性

| 能力 | 说明 |
| --- | --- |
| **ReAct 主循环** | Reason → Action → Observation 的标准闭环，直到模型不再请求工具才退出 |
| **两阶段慢思考** | Phase 1 传入 `nil` 工具集，逼迫模型先输出纯文本计划；Phase 2 恢复工具，让模型顺着自己的计划动手 |
| **并行工具调用** | 同一次回复里的多个 ToolCall 各自 fork 一个 goroutine 执行，`WaitGroup` 汇合后按原顺序装填 Observation |
| **多 Provider** | 同一份内部 `schema.Message`，可翻译成 OpenAI 兼容协议或 Anthropic 兼容协议；OpenAI、DeepSeek、DashScope、MiniMax 都能接 |
| **工作区物理边界** | 所有文件类工具都注入 `WorkDir`，只允许在指定目录下读写 |
| **四道 harness 护栏** | 时间预算（30s 超时）、输出截断（8000 字节）、错误原样回传（自愈）、路径约束 |
| **Reporter 解耦** | 引擎不关心输出到哪，实现 `Reporter` 接口即可对接飞书 / 终端 / WebSocket |

### 内置工具

| 工具 | 作用 | 关键防护 |
| --- | --- | --- |
| `read_file` | 读取工作区内文件 | 超长内容截断到 8000 字节，防止 Context 爆炸 |
| `write_file` | 创建或覆盖写入文件 | 自动 `MkdirAll` 父目录，限制在 WorkDir 内 |
| `edit_file` | 局部字符串替换 | **四级容错匹配**：精确 → 换行归一化 → TrimSpace → 逐行缩进无关匹配 |
| `bash` | 执行 shell 命令 | 30s 超时强杀、`bash -c` 支持管道/`&&`、非零退出码不中断程序而是回传给模型 |

> `edit_file` 的四级降级是为了对抗大模型「复制代码时漏了缩进」的幻觉：
> 精确定位不到时逐行去掉首尾空白再做滑动窗口匹配，只有匹配到**唯一**一处才执行替换，多处匹配则报错要求模型补充上下文。

---

## 快速开始

### 1. 环境要求

- Go **1.26+**（`go.mod` 中声明 `go 1.26.0`）
- 一个 OpenAI 兼容协议的 API Key（默认走 DeepSeek）
- 接入飞书时需要飞书开放平台的自建应用

### 2. 配置环境变量

在**项目根目录**（即包含 `.env` 的目录）创建 `.env`，`util.LoadDotEnv()` 会依次尝试 `.env` 与 `go/.env`，
且**不会覆盖**已经存在的环境变量（方便在 CI / 容器里用真实环境变量接管）。

```dotenv
# 必填：默认 Provider 读取的 Key 与 Host
DEEPSEEK_API_KEY=sk-xxxxxxxxxxxxxxxx
DEEPSEEK_API_HOST=https://api.deepseek.com/v1

# 飞书接入必填
FEISHU_APP_ID=cli_xxxxxxxxxxxx
FEISHU_APP_SECRET=xxxxxxxxxxxxxxxxxxxx
FEISHU_ENCRYPT_KEY=
FEISHU_VERIFY_TOKEN=xxxxxxxxxxxxxxxx

# 其他可选 Provider（按需填写）
OPENAI_API_KEY=
OPENAI_API_HOST=
OPENAI_MODEL=
DASHSCOPE_API_KEY=
DASHSCOPE_OPENAI_HOST=
DASHSCOPE_ANTHROPIC_HOST=
```

> ⚠️ `.env` 已在仓库中，**请勿把真实 Key 提交到版本库**，建议加入 `.gitignore`。

### 3. 启动

```bash
go build -o claw ./cmd/claw
./claw
```

启动成功后监听 `:48080`：

```
🚀 go-tiny-claw 飞书服务端已启动，正在监听 :48080 端口
```

### 4. 配置飞书事件订阅

在飞书开放平台 → 事件订阅中，将请求地址填为：

```
http://<你的公网地址>/webhook/event
```

订阅**接收消息 v2.0**（`im.message.receive_v1`）事件，并开通发送消息权限。
之后在群里 @机器人 说出需求即可，机器人会实时回报：

```
🤔 模型正在慢思考 (Thinking)...
🛠️ 正在执行工具：read_file
参数：{"path":"cmd/claw/main.go"}
✅ 执行成功 (read_file)
<最终回答>
```

---

## 项目结构

```
.
├── cmd/claw/main.go            # 入口：装配 Provider → 工具集 → 引擎 → 飞书 Bot
├── internal/
│   ├── engine/
│   │   ├── loop.go             # AgentEngine：ReAct 主循环 + 并行工具执行
│   │   └── reporter.go         # Reporter 接口：引擎向外观测点
│   ├── provider/
│   │   ├── interface.go        # LLMProvider 统一契约
│   │   ├── openai.go           # OpenAI 兼容协议适配（DeepSeek / DashScope）
│   │   └── claude.go           # Anthropic 兼容协议适配
│   ├── tools/
│   │   ├── registry.go         # BaseTool 接口 + 按名 O(1) 路由的注册表
│   │   ├── read_file.go
│   │   ├── write_file.go
│   │   ├── edit_file.go        # 含四级模糊替换算法
│   │   └── bash.go
│   ├── schema/message.go       # Message / ToolCall / ToolResult / ToolDefinition
│   ├── feishu/bot.go           # 飞书事件调度 + FeishuReporter 实现
│   └── util/env.go             # .env 加载
├── helloworld.go               # 练习用脚手架（不属于引擎）
├── server.go                   # 练习用脚手架（不属于引擎）
└── a.txt / b.txt / c.txt / hello.txt  # Agent 练手用的测试文件
```

---

## 核心设计说明

### 一次 `Run()` 里发生了什么

1. **装配上下文**：`system` 提示词 + `user` 输入（真实场景这里应由动态 Prompt 组装器加载 `AGENTS.md`）。
2. **Phase 1｜思考**：`Generate(ctx, history, nil)` —— 工具列表为 `nil`，模型看不到任何 JSON Schema，只能输出纯文本计划。
3. **Phase 2｜行动**：`Generate(ctx, history, availableTools)` —— 恢复工具，模型带着上一步的计划发起精准 ToolCall。
4. **退出判断**：`len(ToolCalls) == 0` 即认为任务完成，跳出循环。
5. **并行执行**：每个 ToolCall 一个 goroutine，结果写入预分配切片的对应下标（**无需加锁**），`WaitGroup` 汇合。
6. **装填 Observation**：按原始顺序把结果作为 `role=user` + `tool_call_id` 的消息追加回上下文，回到第 2 步。

**为什么思考阶段要剥夺工具？**
DeepSeek 的思考模式默认开启，若一条不带 `reasoning_content` 的 assistant 消息进入下一轮带 tools 的请求，会直接 400。
先用纯文本固化成计划、再恢复工具执行，是当前最省事的绕法。
更正规的做法是引入 Middleware：思考时模型**看得到**工具，但执行被拦截。

### Provider 层

`LLMProvider` 只有一个方法：

```go
Generate(ctx context.Context, messages []schema.Message, availableTools []schema.ToolDefinition) (*schema.Message, error)
```

所有差异都被嚼碎在各自的 `Generate` 里：内部 `schema` 是唯一事实来源，
OpenAI 侧翻译成 `ChatCompletionMessageParamUnion`，Anthropic 侧翻译成 `MessageParam` 与 `ToolUseBlockParam`。
新增一家厂商，只需要再写一个实现 `Generate` 的文件。

### Reporter 层

```go
type Reporter interface {
    OnThinking(ctx context.Context)
    OnToolCall(ctx context.Context, toolName string, args string)
    OnToolResult(ctx context.Context, toolName string, result string, isError bool)
    OnMessage(ctx context.Context, content string)
}
```

引擎只管「喊」，不关心「喊给谁听」。`internal/feishu/bot.go` 里的 `FeishuReporter` 是其中一种实现；
想做 CLI 版，写个打印到终端的结构体就够了。

---

## 扩展指南

### 加一个工具

```go
type MyTool struct{ workDir string }

func (t *MyTool) Name() string { return "my_tool" }

func (t *MyTool) Definition() schema.ToolDefinition {
    return schema.ToolDefinition{
        Name:        t.Name(),
        Description: "告诉模型这个工具是干什么的，写清楚收益与限制",
        InputSchema: map[string]interface{}{
            "type": "object",
            "properties": map[string]interface{}{
                "arg": map[string]interface{}{"type": "string", "description": "参数说明"},
            },
            "required": []string{"arg"},
        },
    }
}

func (t *MyTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
    // 注意：返回 error 会被 Registry 捕获并回传给模型，触发自愈
    return "结果", nil
}
```

然后在 `cmd/claw/main.go` 里 `registry.Register(tools.NewMyTool(workDir))`。

### 换 Provider

```go
// OpenAI 兼容协议（默认）
llmProvider := provider.NewDashscopeOpenAIProvider("deepseek-flash")

// Anthropic 兼容协议
llmProvider := provider.NewDashscopeClaudeProvider("qwen3.8-max")
```

---

## 已知限制 / TODO

- [ ] **路径穿越未防护**：`read_file` / `write_file` / `edit_file` 只做了 `filepath.Join`，
  ```
  没有校验拼接结果仍落在 `WorkDir` 内，`../../etc/passwd` 这类路径目前能穿出去。
  ```
- [x] **环境变量校验不一致**：`main.go` 检查的是 `DASHSCOPE_API_KEY`，而 Provider 构造函数读取的是
  ```
  `DEEPSEEK_API_KEY`，配置缺失时报错信息会指错方向。
  ```
- [ ] **上下文无裁剪**：多轮 ReAct 后 `contextHistory` 无限增长，尚无 Token 预算与历史摘要。
- [ ] **退出条件粗糙**：仅靠「没有 ToolCall」判断完成，缺少最大轮次限制（`MaxTurns`）与死循环检测。
- [ ] **会话无状态**：每个飞书消息都是全新的 `contextHistory`，不支持多轮追问。
- [ ] **思考与工具互斥**：等待 Middleware 方案落地。
- [ ] `helloworld.go` **/** `server.go`：属练习用脚手架，`server.go` 的内容是一段 heredoc 文本而非合法 Go，
  ```
  因此 `go build ./...` / `go vet ./...` 会失败，请使用 `go build ./cmd/claw` 构建。
  ```
- [ ] 无单元测试。`edit_file` 的四级匹配算法是最值得先补测试的部分。

---

## 参考

- [ReAct: Synergizing Reasoning and Acting in Language Models](https://arxiv.org/abs/2210.03629)
- [anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go)
- [openai-go](https://github.com/openai/openai-go)
- [oapi-sdk-go（飞书）](https://github.com/larksuite/oapi-sdk-go)

## License

学习项目，未指定 License，默认保留所有权利。
