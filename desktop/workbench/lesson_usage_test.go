package workbench

import (
	"testing"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

func TestLessonUsageRetainsCountsWithoutDeletedChatContents(t *testing.T) {
	s := &Service{}
	repo := t.TempDir()
	s.data.Repository = repo
	cfg := agent.Config{Model: "fixture"}
	lesson := agent.ToolLesson{Tool: "run_command", Kind: "windows_shell"}
	lessons := []agent.ToolLesson{lesson}
	s.rememberToolLessons(lessons, cfg, "source", 0)
	chat := storedChat{Chat: Chat{ID: "use", Messages: []Message{{Role: "user"}}}, Repository: repo}
	for i, outcome := range []string{"denied", "failed", "interrupted", "succeeded"} {
		chat.Messages = append(chat.Messages, Message{Role: "tool", Text: "run_command", Detail: "corrected", Recovery: &recoveryStep{Lesson: lesson, Outcome: outcome, Original: "original", At: time.Unix(int64(i+1), 0)}})
	}
	s.data.Chats = []storedChat{chat}
	s.recordLessonUsage(&chat, 0, lessons, cfg)
	s.rememberToolLessons(lessons, cfg, "source", 0)
	detail := func() LessonDetail { return s.lessonDetails(s.projectSettings().ToolRecovery)[toolLessonID(lesson)] }
	d := detail()
	if d.Hinted != 1 || d.Denied != 1 || d.Failed != 1 || d.Interrupted != 1 || d.Succeeded != 1 || d.LastOutcome != "succeeded" || d.Original != "original" || d.Command != "corrected" {
		t.Fatalf("unexpected usage after relearning: %+v", d)
	}
	other := cfg
	other.Model = "different"
	s.recordLessonUsage(&chat, 0, lessons, other)
	if detail() != d {
		t.Fatal("mismatched model credited with usage")
	}
	s.data.Chats = nil
	d = detail()
	if d.SourceTitle != "" || d.Original != "" || d.Command != "" || d.Succeeded != 1 || d.LastOutcome != "succeeded" {
		t.Fatalf("deleted chat details: %+v", d)
	}
}
