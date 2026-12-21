package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

type BashTool struct{}

func NewBashTool() *BashTool {
	return &BashTool{}
}

func (tool *BashTool) Name() string {
	return "bash"
}

func (tool *BashTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        tool.Name(),
		Description: "Run an arbitrary bash command in the current workspace. Supports chained commands (such as &&). Returns stdout and stderr.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"command": map[string]interface{}{
					"type":        "string",
					"description": "The bash command to run, for example: ls -la or go test ./...",
				},
			},
			"required": []string{"command"},
		},
	}
}

type bashArgs struct {
	Command string `json:"command"`
}

func (tool *BashTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input bashArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("failed to parse arguments: %w", err)
	}

	// Harness floor 1: time budgeting (timeout control)
	// Give bash a maximum runtime so the model cannot hang the process (for example by running top or a long-lived web server)
	timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// On macOS/Linux, wrap the command in `bash -c` so environment variables, pipes, and logical AND (&&) work
	cmd := exec.CommandContext(timeoutCtx, "bash", "-c", input.Command)

	workDir, err := WorkDirFrom(ctx)
	if err != nil {
		return "", err
	}

	// Harness floor 2: bind execution to the current session workspace
	// Commands run in the session WorkDir, not the absolute path where the engine was started
	cmd.Dir = workDir

	// Run and capture CombinedOutput (stdout and stderr merged)
	out, err := cmd.CombinedOutput()
	outputStr := string(out)

	// If the command times out, return a warning so the model knows
	if timeoutCtx.Err() == context.DeadlineExceeded {
		return outputStr + "\n[Warning: command timed out (30s) and was killed by the system. If you are starting a long-running service, try moving it to the background.]", nil
	}

	// Harness floor 3: return errors as-is (self-correction)
	// When bash fails (err != nil), we must NOT return a Go error and abort the program!
	// Concatenate err and outputStr into a string so the model can analyze the failure and correct itself.
	if err != nil {
		return fmt.Sprintf("execution error: %v\noutput:\n%s", err, outputStr), nil
	}

	// If there is no terminal output (for example a bare mkdir), give the model a clear success signal
	if outputStr == "" {
		return "command succeeded with no terminal output.", nil
	}

	// Harness floor 4: output length truncation (OOM protection)
	const maxLen = 8000
	if len(outputStr) > maxLen {
		return fmt.Sprintf("%s\n\n...[terminal output too long, truncated to the first %d bytes]...", outputStr[:maxLen], maxLen), nil
	}

	return outputStr, nil
}
