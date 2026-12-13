// internal/context/skill.go
package context

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultSkillName          = "Unknow Skill"
	defaultSkillDescription   = "No Description provided."
	yamlFrontmatterDelimiter  = "---"
	yamlFrontmatterPrefixLF   = "---\n"
	yamlFrontmatterPrefixCRLF = "---\r\n"
	skillNameKeyPrefix        = "name:"
	skillDescriptionKeyPrefix = "description:"
)

// Skill defines the standardized Skill structure parsed from Skill.md
type Skill struct {
	Name        string
	Description string
	Body        string // markdown 正文指令
}

// SkillLoader is responsible for loading and parsing skill templates
// that comply with the specification from the local file system
type SkillLoader struct {
	workdir string
}

func NewSkillLoader(workdir string) *SkillLoader {
	return &SkillLoader{workdir: workdir}
}

// LoadAll scan all files in .claw/skills package and parse all skill.md.
// then format them to string and inject into context
func (skillLoader *SkillLoader) LoadAll() string {
	skillBasedir := filepath.Join(skillLoader.workdir, ".claw", "skills")

	// if package not exists, means that there are no skills. direct return
	if _, err := os.Stat(skillBasedir); os.IsNotExist(err) {
		return ""
	}

	var skillsBuilder strings.Builder
	skillsBuilder.WriteString("\n### available agent skills")
	skillCommand := "The following are the standardized add-on skills at your disposal. " +
		"Please strictly follow the instructions provided within each skill whenever the corresponding secnario-" +
		"as defined in its descrption-aries: \n\n"
	skillsBuilder.WriteString(skillCommand)

	// Loop search SKILL.md
	err := filepath.WalkDir(skillBasedir, func(path string, dirEntry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Only hanle filed named SKILL.md or skill.md
		if !dirEntry.IsDir() && (dirEntry.Name() == "SKILL.md" || dirEntry.Name() == "skill.md") {
			content, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			skill := parseSkillMD(string(content))

			// Inject parsed skill into context
			fmt.Fprintf(&skillsBuilder, "### Skill name: %s\n", skill.Name)
			fmt.Fprintf(&skillsBuilder, "**Triger condition %s\n\n", skill.Description)
			fmt.Fprintf(&skillsBuilder, "**Execution guide**:\n")
			skillsBuilder.WriteString(skill.Body)
			fmt.Fprintf(&skillsBuilder, "\n\n---\n")
		}
		return nil
	})

	if err != nil || skillsBuilder.Len() < 100 {
		return ""
	}

	return skillsBuilder.String()
}

// parseSkillMD: A minimalist parser for Markdown content with YAML frontmatter.
func parseSkillMD(content string) Skill {
	skill := Skill{
		Name:        defaultSkillName,
		Description: defaultSkillDescription,
		Body:        content,
	}

	// parse YAML Frontmatter wrapped with ---
	if strings.HasPrefix(content, yamlFrontmatterPrefixLF) || strings.HasPrefix(content, yamlFrontmatterPrefixCRLF) {
		documentSections := strings.SplitN(content, yamlFrontmatterDelimiter, 3)
		if len(documentSections) == 3 {
			yamlFrontmatter := documentSections[1]
			markdownBody := documentSections[2]
			skill.Body = strings.TrimSpace(markdownBody)

			for frontmatterLine := range strings.SplitSeq(yamlFrontmatter, "\n") {
				frontmatterLine = strings.TrimSpace(frontmatterLine)
				if nameValue, hasNamePrefix := strings.CutPrefix(frontmatterLine, skillNameKeyPrefix); hasNamePrefix {
					skill.Name = strings.TrimSpace(nameValue)
				} else if descriptionValue, hasDescriptionPrefix := strings.CutPrefix(frontmatterLine, skillDescriptionKeyPrefix); hasDescriptionPrefix {
					skill.Description = strings.TrimSpace(descriptionValue)
				}
			}
		}
	}

	return skill
}
