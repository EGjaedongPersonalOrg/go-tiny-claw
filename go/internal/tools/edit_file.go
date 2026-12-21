package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

type EditFileTool struct{}

func NewEditFileTool() *EditFileTool {
	return &EditFileTool{}
}

func (tool *EditFileTool) Name() string {
	return "edit_file"
}

func (tool *EditFileTool) Definition() schema.ToolDefinition {
	return schema.ToolDefinition{
		Name:        tool.Name(),
		Description: "Replace a substring in an existing file. This is safer and faster than rewriting the whole file. Provide enough old_text context to make the match unique.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path of the file to modify",
				},
				"old_text": map[string]interface{}{
					"type":        "string",
					"deacription": "Existing text in the file. Include enough context (a few extra lines above and below is recommended) so the match is unique.",
				},
				"new_text": map[string]interface{}{
					"type":        "string",
					"description": "The new text to replace it with",
				},
			},
			"required": []string{"path", "old_text", "new_text"},
		},
	}
}

type editFileArgs struct {
	Path    string `json:"path"`
	OldText string `json:"old_text"`
	NewText string `json:"new_text"`
}

// fuzzyReplace implements a four-level tolerant fallback replacement
func fuzzyReplace(originalContent, oldText, newText string) (string, error) {
	// L1: exact match
	count := strings.Count(originalContent, oldText)
	if count == 1 {
		return strings.Replace(originalContent, oldText, newText, 1), nil
	}
	if count > 1 {
		return "", fmt.Errorf("old_text matched %d places; provide more surrounding context so the match is unique", count)
	}
	// L2: newline normalization (convert \r\n to \n)
	normalizedContent := strings.ReplaceAll(originalContent, "\r\n", "\n")
	normalizedOld := strings.ReplaceAll(oldText, "\r\n", "\n")

	count = strings.Count(normalizedContent, normalizedOld)
	if count == 1 {
		return strings.Replace(normalizedContent, normalizedOld, newText, 1), nil
	}

	// L3: trim-space match (ignore leading/trailing blank lines and spaces)
	trimmedOld := strings.TrimSpace(normalizedOld)
	if trimmedOld != "" {
		count = strings.Count(normalizedContent, trimmedOld)
		if count == 1 {
			// Note: we can only replace the trimmed portion. newText must not smash the original indentation.
			// To keep this column's code from getting too long, when L3/L4 triggers, if newText lacks the correct indentation
			// the result may look poorly formatted. That is still better than erroring and trapping the Agent in a loop.
			return strings.Replace(normalizedContent, trimmedOld, newText, 1), nil
		}
	}

	// L4: line-by-line indentation-insensitive match (strongest tolerance: undo the model's habit of dropping indentation)
	return lineByLineReplace(normalizedContent, trimmedOld, newText)
}

// lineByLineReplace splits text into lines, strips leading and trailing whitespace, then sliding-window matches
func lineByLineReplace(content, oldText, newText string) (string, error) {
	contentLines := strings.Split(content, "\n")
	oldLines := strings.Split(oldText, "\n")

	if len(oldLines) == 0 || len(contentLines) < len(oldLines) {
		return "", fmt.Errorf("code snippet not found")
	}

	// Trim leading and trailing whitespace on each old line
	for i := range oldLines {
		oldLines[i] = strings.TrimSpace(oldLines[i])
	}

	matchCount := 0
	matchStartIndex := -1
	matchEndIndex := -1

	// Sliding window looks for the matching block in the original file
	for i := 0; i <= len(contentLines)-len(oldLines); i++ {
		isMatch := true
		for j := 0; j < len(oldLines); j++ {
			if strings.TrimSpace(contentLines[i+j]) != oldLines[j] {
				isMatch = false
				break
			}
		}

		if isMatch {
			matchCount++
			matchStartIndex = i
			matchEndIndex = i + len(oldLines)
		}
	}

	if matchCount == 0 {
		return "", fmt.Errorf("old_text was not found in the file; call read_file first and carefully check the file contents and indentation")
	}
	if matchCount > 1 {
		return "", fmt.Errorf("fuzzy match found %d similar snippets; include more lines above and below to pinpoint the location", matchCount)
	}

	// Perform the replacement: swap the matched original line range for newText split into lines
	// (kept simple: newText is inserted as a whole)
	var newContentLines []string
	newContentLines = append(newContentLines, contentLines[:matchStartIndex]...)
	newContentLines = append(newContentLines, newText)
	newContentLines = append(newContentLines, contentLines[matchEndIndex:]...)

	return strings.Join(newContentLines, "\n"), nil
}

func (tool *EditFileTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var input editFileArgs
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("failed to parse arguments: %w", err)
	}

	workDir, err := WorkDirFrom(ctx)
	if err != nil {
		return "", err
	}

	fullPath := filepath.Join(workDir, input.Path)

	// 1. Read the original file contents
	contentBytes, err := os.ReadFile(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to read file, please check that the path is correct: %w", err)
	}
	originalContent := string(contentBytes)

	// 2. Run the multi-level fuzzy replacement
	newContent, err := fuzzyReplace(originalContent, input.OldText, input.NewText)
	if err != nil {
		// Harness philosophy: return the concrete error (for example multiple matches) as-is so the model can correct itself
		return "", err
	}

	// 3. Write the new contents back to disk safely
	if err := os.WriteFile(fullPath, []byte(newContent), 0644); err != nil {
		return "", fmt.Errorf("failed to write file back: %w", err)
	}

	return fmt.Sprintf("✅ successfully modified file: %s", input.Path), nil
}
