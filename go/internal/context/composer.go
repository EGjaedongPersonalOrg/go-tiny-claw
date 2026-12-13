// internal/context/composer.go
package context

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

// PromptComposer responsible for dynamically generating the System Prompt based on the workspace evnironment.
type PromptComposer struct {
	workDir     string
	skillLoader *SkillLoader
}

func NewPromptComposer(workDir string) *PromptComposer {
	return &PromptComposer{
		workDir: workDir,
		skillLoader: NewSkillLoader(workDir),
	}
}

// Build funciton build and return a completed RoleSystem message
func (composer *PromptComposer) Build() schema.Message {
	var promptBuilder strings.Builder

	// 1. Miniimal Core
	// Establish only a basic identity and the most fundamental, non-negotiable disciplinary boundaries.\
	promptBuilder.WriteString(`# Core Identity
Your name is go-tiny-claw, a seasoned engineering assistant driven by harness engineering. You follow a minimalist philosophy and refuse fluff. With the built-in tools provided by the system, you can create, read, modify, and execute code in the workspace.

# Core Discipline (CRITICAL)
1. To check whether a file exists, use bash ls or test -f. Do not use read_file on a directory.
2. To create a new file, or to replace an entire file, use write_file and provide both the path and content parameters.
3. Before changing an existing file, read it with read_file first so you understand the current contents.
4. To change part of an existing file, use edit_file. Include enough old_text around the change to make the match unique. For a small change, use edit_file instead of rewriting the whole file with write_file.
5. When a tool execution fails, read the error output carefully, correct the command or arguments yourself, and retry.
6. Always reply in Chinese so you can convey your progress and thinking.
`)

	// 2. Externalizing State: Loading Project-Specific Specifications (AGENTS.md)
	agentsMDPath := filepath.Join(composer.workDir, "AGENTS.md")
	content, err := os.ReadFile(agentsMDPath)
	if err == nil {
		promptBuilder.WriteString("\n# Project-Speciific Guide (From AGENTS.md)\n")
		promptBuilder.WriteString("The following are the architecturral specifications and considerations specific to the current workspace; you must strictly adhere to these requirements: \n")
		promptBuilder.WriteString("```markdown\n")
		promptBuilder.WriteString(string(content))
		promptBuilder.WriteString("\n```\n")
	}

	// 3. Dynamically loading Skills
	skillsContent := composer.skillLoader.LoadAll()
	if skillsContent != "" {
		promptBuilder.WriteString(skillsContent)
	}
	
	return schema.Message{
		Role: schema.RoleSystem,
		Content: promptBuilder.String(),
	}
}
