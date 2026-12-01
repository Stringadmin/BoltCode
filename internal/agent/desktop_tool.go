package agent

import (
	"context"
	"encoding/json"
	"errors"
)

// DesktopTool is an opt-in capability supplied by an interactive desktop host.
type DesktopTool struct {
	Definition    map[string]any
	ReadOnly      bool
	ArrayArgument string // Optional structured array accepted alongside legacy string arguments.
	Run           func(context.Context, map[string]string) (string, error)
}

func (t DesktopTool) arguments(raw json.RawMessage) (map[string]string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, errors.New("Pass a JSON object matching the tool schema.")
	}
	args := make(map[string]string, len(fields))
	for key, value := range fields {
		if t.ArrayArgument != "" && key == t.ArrayArgument && len(value) > 0 && value[0] == '[' {
			args[key] = string(value)
			continue
		}
		var text string
		if len(value) == 0 || value[0] != '"' || json.Unmarshal(value, &text) != nil {
			return nil, errors.New("Argument " + key + " must match the declared tool schema.")
		}
		args[key] = text
	}
	return args, nil
}
