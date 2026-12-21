package tools

import (
	"context"
	"fmt"
)

type workDirKey struct{}

// WithWorkDir attaches the process workspace to ctx.
// Tools read it at execution time. Every session in this process shares the same directory.
func WithWorkDir(ctx context.Context, workDir string) context.Context {
	return context.WithValue(ctx, workDirKey{}, workDir)
}

// WorkDirFrom returns the workspace previously stored by WithWorkDir.
func WorkDirFrom(ctx context.Context) (string, error) {
	workDir, ok := ctx.Value(workDirKey{}).(string)
	if !ok || workDir == "" {
		return "", fmt.Errorf("workspace directory is missing from context")
	}
	return workDir, nil
}
