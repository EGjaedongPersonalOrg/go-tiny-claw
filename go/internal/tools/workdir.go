package tools

import (
	"context"
	"fmt"
)

type workDirKey struct{}

// WithWorkDir attaches the current session workspace to ctx.
// Tools read it at execution time, so one registry can serve many sessions.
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
