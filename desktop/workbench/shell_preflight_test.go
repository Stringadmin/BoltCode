package workbench

import (
	"strings"
	"testing"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

func TestShellPreflightNeedsCurrentProjectEvidence(t *testing.T) {
	s := &Service{}
	s.data.Repository = t.TempDir()
	cfg := agent.Config{Provider: "openai", Model: "fixture", BaseURL: "http://127.0.0.1:8000"}
	lesson := agent.ToolLesson{Tool: "run_command", Kind: "windows_shell"}
	base := []agent.ToolLesson{lesson}
	s.rememberToolLessons(base, cfg, "chat", 0)
	selected, ok := s.toolLessonsForTurn(base, cfg, "check the release marker", nil)
	if len(selected) != 0 || !ok {
		t.Fatal("command-time evidence should work without a prompt keyword")
	}
	for _, policy := range []toolMemoryPolicy{toolMemoryOff, toolMemoryHintsOnly, toolMemoryEnvironment, toolMemoryBaseline} {
		s.toolMemory = policy
		if _, ok := s.toolLessonsForTurn(base, cfg, "PowerShell", nil); ok {
			t.Fatal("control arm enabled preflight")
		}
	}
	s.toolMemory = toolMemoryScoped
	if _, ok := s.toolLessonsForTurn(nil, cfg, "PowerShell", nil); ok {
		t.Fatal("removed lesson still active")
	}
	other := cfg
	other.Model = "other"
	if _, ok := s.toolLessonsForTurn(base, other, "PowerShell", nil); ok {
		t.Fatal("another model inherited the correction")
	}
	prefs := s.projectSettings()
	prefs.ToolRecovery[0].Environment = strings.Repeat("0", 64)
	s.setProjectSettings(prefs)
	if _, ok := s.toolLessonsForTurn(base, cfg, "PowerShell", nil); ok {
		t.Fatal("obsolete fingerprint activated preflight")
	}
	s.data.Repository = t.TempDir()
	if _, ok := s.toolLessonsForTurn(base, cfg, "PowerShell", nil); ok {
		t.Fatal("other project's lesson leaked")
	}
}
