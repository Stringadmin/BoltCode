package agent

import "testing"

func TestToolRepairMustMatchOtherArguments(t *testing.T) {
	call := ToolCall{Name: "read_file", Input: []byte(`{"path":"one.md","limit":1}`)}
	lesson := validateToolInput(call)
	engine := &Agent{Stats: NewStats(), toolRepairAttempts: make(map[string]toolRepairAttempt)}
	engine.Stats.Rounds = 1
	engine.observeToolRepair(call, ToolResult{IsError: true, lesson: lesson})
	engine.Stats.Rounds++
	call.Input = []byte(`{"path":"another.md","limit":"1"}`)
	engine.observeToolRepair(call, ToolResult{})
	if len(engine.LearnedToolLessons) != 0 {
		t.Fatal("another file read was incorrectly recorded as a repair")
	}
	engine.Stats.Rounds++
	call.Input = []byte(`{"limit":"1","path":"one.md"}`)
	engine.observeToolRepair(call, ToolResult{})
	if len(engine.LearnedToolLessons) != 1 || engine.LearnedToolLessons[0] != lesson {
		t.Fatal("successful retry of the original file did not produce a lesson")
	}
}

func TestToolLessonEnvironmentTracksSchemaAndChannel(t *testing.T) {
	lesson := ToolLesson{Tool: "read_file", Kind: argumentType, Field: "limit", Type: "string"}
	config := Config{Provider: "openai", Model: "demo", BaseURL: "https://fixture.invalid/v1", APIKey: "old-key"}
	key := lesson.EnvironmentKey(config)
	config.APIKey = "new-key"
	if lesson.EnvironmentKey(config) != key {
		t.Fatal("credential rotation changed the environment")
	}
	other := config
	other.BaseURL = "https://other.invalid/v1"
	if lesson.EnvironmentKey(other) == key {
		t.Fatal("the environment did not change with the endpoint")
	}
	schema := toolSchema("read_file")
	original := schema["required"]
	schema["required"] = []string{"path", "offset"}
	t.Cleanup(func() { schema["required"] = original })
	if lesson.EnvironmentKey(config) == key {
		t.Fatal("the environment did not change with the tool contract")
	}
}
