package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

type WriteFileTool struct{}

func NewWriteFileTool() *WriteFileTool {
	return &WriteFileTool{}
}

func (tool *WriteFileTool) Name() string {
	return "write_file"
}

func (tool *WriteFileTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        tool.Name(),
		Description: "Create or overwrite a file. Missing directories are created automatically. Provide a path relative to the workspace.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path of the file to write, e.g. src/main.go",
				},
				"content": map[string]interface{}{
					"type":        "string",
					"description": "Full file contents to write",
				},
			},
			"required": []string{"path", "content"},
		},
	}
}

type writeFileArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (tool *WriteFileTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input writeFileArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("failed to parse arguments: %w", err)
	}

	workDir, err := WorkDirFrom(ctx)
	if err != nil {
		return "", err
	}

	// Safety boundary: stay under the session workspace so the model cannot modify system files
	fullPath := filepath.Join(workDir, input.Path)

	// Create missing parent directories
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return "", fmt.Errorf("failed to create parent directories: %w", err)
	}

	// Write the file contents with mode 0644
	err = os.WriteFile(fullPath, []byte(input.Content), 0644)
	if err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	return fmt.Sprintf("successfully wrote contents to file: %s", input.Path), nil
}

// Unix permissions are three octal digits: owner / group / others.
// Each digit is r=4 + w=2 + x=1. A directory needs x to be entered, so MkdirAll uses 0755 (rwxr-xr-x);
// ordinary files usually should not be executable, so WriteFile uses 0644 (rw-r--r--). The leading 0 marks an octal literal.
