package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

// ReadFileTool reads the contents of a local file.
// The workspace comes from ctx at execution time, so the same tool can serve every session.
type ReadFileTool struct{}

func NewReadFileTool() *ReadFileTool {
	return &ReadFileTool{}
}

func (t *ReadFileTool) Name() string {
	return "read_file"
}

// Definition describes the tool's purpose and argument format clearly to the model
func (t *ReadFileTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        t.Name(),
		Description: "Read the contents of a file at the given path. Provide a path relative to the workspace.",
		// Define parameters following the JSON Schema spec
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path of the file to read, e.g. cmd/claw/main.go",
				},
			},
			"required": []string{"path"},
		},
	}
}

// readFileArgs is the internal struct used for deserialization
type readFileArgs struct {
	Path string `json:"path"`
}

func (t *ReadFileTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	// 1. Deferred parse: turn the JSON arguments from the model into a typed struct
	var input readFileArgs
	if err := json.Unmarshal(args, &input); err != nil {
		// Returning an error is captured by the Registry and sent to the model, which then knows its JSON was malformed
		return "", fmt.Errorf("failed to parse arguments: %w", err)
	}

	workDir, err := WorkDirFrom(ctx)
	if err != nil {
		return "", err
	}

	// 2. Join the absolute path (production code must guard against path traversal such as ../../etc/passwd)
	fullPath := filepath.Join(workDir, input.Path)

	// 3. Perform the physical IO
	file, err := os.Open(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("failed to read file contents: %w", err)
	}

	// 4. Core guardrail: length truncation
	// Prevent the model from reading a hundreds-of-MB log and blowing up the context (OOM)
	// by truncating physically inside the tool
	const maxLen = 8000
	if len(content) > maxLen {
		truncatedMsg := fmt.Sprintf("%s\n\n...[content too long, truncated by the system to the first %d bytes...]", string(content[:maxLen]), maxLen)
		return truncatedMsg, nil
	}

	return string(content), nil
}
