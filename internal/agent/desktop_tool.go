package agent

import "context"

// DesktopTool is an opt-in capability supplied by an interactive desktop host.
type DesktopTool struct {
	Definition map[string]any
	ReadOnly   bool
	Run        func(context.Context, map[string]string) (string, error)
}
