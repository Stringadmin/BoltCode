package agent

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestDesktopDropsIncompleteProviderReplies(t *testing.T) {
	a := Agent{structuredTurn: true}
	for _, spec := range []struct {
		name, prefix, cutoff, success string
		parse                         func(string) error
	}{
		{"chat", `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"write_file","arguments":"{}"}}]}}]}`, `data: {"choices":[{"finish_reason":"length"}]}`, `data: {"choices":[{"finish_reason":"tool_calls"}]}`, func(s string) error { _, _, err := a.parseOpenAIStream(strings.NewReader(s)); return err }},
		{"messages", `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"a","name":"write_file"}}`, `data: {"type":"message_delta","delta":{"stop_reason":"max_tokens"}}`, `data: {"type":"message_stop"}`, func(s string) error { _, _, err := a.parseStream(strings.NewReader(s)); return err }},
		{"responses", `data: {"type":"response.output_text.delta","delta":"unfinished"}`, `data: {"type":"response.incomplete"}`, `data: {"type":"response.completed","response":{"status":"completed"}}`, func(s string) error { _, _, err := a.parseResponsesStream(strings.NewReader(s)); return err }},
	} {
		t.Run(spec.name, func(t *testing.T) {
			if err := spec.parse(spec.prefix + "\n"); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("partial reply accepted: %v", err)
			}
			if err := spec.parse(spec.prefix + "\n" + spec.cutoff + "\n"); !errors.Is(err, errIncompleteReply) {
				t.Fatalf("provider cutoff was not surfaced: %v", err)
			}
			if err := spec.parse(spec.prefix + "\n" + spec.success + "\n"); err != nil {
				t.Fatalf("completed reply rejected: %v", err)
			}
		})
	}
}

func TestDesktopArrayArgumentCompatibility(t *testing.T) {
	tool := DesktopTool{ArrayArgument: "steps"}
	for _, raw := range []string{`{"steps":[{"action":"reload"}]}`, `{"steps":"[{\"action\":\"reload\"}]"}`} {
		args, err := tool.arguments([]byte(raw))
		if err != nil || args["steps"] != `[{"action":"reload"}]` {
			t.Fatalf("unsupported recipe input: %v, %v", args, err)
		}
	}
	if _, err := tool.arguments([]byte(`{"url":["unexpected"]}`)); err == nil {
		t.Fatal("accepted array for URL")
	}
}
