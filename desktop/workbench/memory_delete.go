package workbench

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/idgen"
)

func memoryEntryID(scope string, fields ...string) string {
	data, _ := json.Marshal(fields)
	return fmt.Sprintf("%s:%x", scope, sha256.Sum256(data))
}

func toolLessonID(lesson agent.ToolLesson) string {
	return memoryEntryID("lesson", lesson.Tool, lesson.Kind, lesson.Field, lesson.Type)
}

type memoryNoteField struct {
	kind  string
	value *string
}

func memoryNoteFields(mem *agent.ProjectMemory) []memoryNoteField {
	return []memoryNoteField{
		{"language", &mem.Language}, {"framework", &mem.Framework}, {"architecture", &mem.Architecture},
		{"build_cmd", &mem.BuildCmd}, {"test_cmd", &mem.TestCmd},
	}
}

func (s *Service) DeleteWorkspaceMemory(chatID, entryID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil || s.checking != nil || s.closed {
		return errors.New("请在任务和验证结束后删除记忆")
	}
	if !idgen.Validate(chatID) {
		return errors.New("对话编号无效")
	}
	if _, err := s.chat(chatID); err != nil {
		return err
	}
	missing := errors.New("这条记忆已变化或已删除，请重新打开记忆面板")
	if id, ok := strings.CutPrefix(entryID, "recipe:"); ok {
		message := s.projectRecipeMessage(id)
		if message == nil {
			return missing
		}
		original := message.BrowserCheck
		updated := *original
		updated.Forgotten = true
		message.BrowserCheck = &updated
		if err := s.save(); err != nil {
			message.BrowserCheck = original
			return err
		}
		return nil
	}
	if strings.HasPrefix(entryID, "lesson:") {
		settings := s.projectSettings()
		matches := func(lesson agent.ToolLesson) bool { return toolLessonID(lesson) == entryID }
		if !slices.ContainsFunc(settings.ToolLessons, matches) {
			return missing
		}
		settings.ToolLessons = slices.DeleteFunc(slices.Clone(settings.ToolLessons), matches)
		settings.ToolRecovery = slices.DeleteFunc(slices.Clone(settings.ToolRecovery), func(record toolRecoveryRecord) bool {
			return matches(record.Lesson)
		})
		return s.saveProjectSettings(settings)
	}
	if !strings.HasPrefix(entryID, "note:") {
		return missing
	}
	file := s.conversationMemoryPath(chatID)
	mem := agent.ReadProjectMemory(file)
	if !deleteConversationNote(mem, entryID) {
		return missing
	}
	return (&agent.Agent{MemoryFile: file}).SaveMemory(mem)
}

func deleteConversationNote(mem *agent.ProjectMemory, entryID string) bool {
	matches := func(kind, label, value string) bool {
		return strings.TrimSpace(value) != "" && memoryEntryID("note", kind, label, value) == entryID
	}
	for _, field := range memoryNoteFields(mem) {
		if matches(field.kind, "", *field.value) {
			*field.value = ""
			return true
		}
	}
	for name, value := range mem.FileMap {
		if matches("file", name, value) {
			delete(mem.FileMap, name)
			return true
		}
	}
	decisions, preferences := len(mem.Decisions), len(mem.Preferences)
	mem.Decisions = slices.DeleteFunc(mem.Decisions, func(decision agent.Decision) bool {
		return matches("decision", decision.Topic, decision.Choice)
	})
	mem.Preferences = slices.DeleteFunc(mem.Preferences, func(value string) bool { return matches("preference", "", value) })
	return decisions != len(mem.Decisions) || preferences != len(mem.Preferences)
}
