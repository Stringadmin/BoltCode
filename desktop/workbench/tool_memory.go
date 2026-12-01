package workbench

import (
	"slices"
	"strings"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

type toolMemoryPolicy uint8

const (
	toolMemoryScoped toolMemoryPolicy = iota
	toolMemoryOff
	toolMemoryBaseline
	toolMemoryEnvironment
	toolMemoryHintsOnly // historical scoped prompting, for the live comparison
)

type toolRecoveryRecord struct {
	Lesson       agent.ToolLesson `json:"lesson"`
	Environment  string           `json:"environment"`
	ChatID       string           `json:"chatId"`
	MessageIndex int              `json:"messageIndex"`
	Usage        lessonUsage      `json:"usage,omitzero"`
	RecordedAt   time.Time        `json:"recordedAt"`
}

func (s *Service) rememberToolLessons(learned []agent.ToolLesson, config agent.Config, chatID string, messageIndex int) {
	if len(learned) == 0 {
		return
	}
	const maxLessons = 8
	settings := s.projectSettings()
	lessons := slices.Clone(settings.ToolLessons)
	records := slices.Clone(settings.ToolRecovery)
	now := time.Now().UTC()
	for _, lesson := range learned {
		lessons = slices.DeleteFunc(lessons, func(previous agent.ToolLesson) bool { return previous == lesson })
		lessons = append(lessons, lesson)
		environment := lesson.EnvironmentKey(config)
		if environment == "" {
			continue
		}
		record := toolRecoveryRecord{Lesson: lesson, Environment: environment, ChatID: chatID, MessageIndex: messageIndex, RecordedAt: now}
		for _, previous := range records {
			if previous.Lesson == lesson && previous.Environment == environment {
				record.Usage = previous.Usage
			}
		}
		records = slices.DeleteFunc(records, func(previous toolRecoveryRecord) bool {
			return previous.Lesson == lesson && previous.Environment == environment
		})
		records = append(records, record)
	}
	settings.ToolLessons = slices.Clone(lessons[max(0, len(lessons)-maxLessons):])
	settings.ToolRecovery = slices.Clone(records[max(0, len(records)-maxLessons):])
	s.setProjectSettings(settings)
}

func (s *Service) toolLessonsForTurn(baseline []agent.ToolLesson, config agent.Config, prompt string, references []string) (selected []agent.ToolLesson, shellPreflight bool) {
	switch s.toolMemory {
	case toolMemoryOff:
		return nil, false
	case toolMemoryBaseline:
		return baseline, false
	}
	prompt = strings.ToLower(prompt)
	for _, record := range s.projectSettings().ToolRecovery {
		lesson := record.Lesson
		if !slices.Contains(baseline, lesson) || record.Environment != lesson.EnvironmentKey(config) {
			continue
		}
		// The command itself supplies the runtime relevance signal, even when the user
		// did not mention a shell in the request.
		if s.toolMemory == toolMemoryScoped && lesson.Tool == "run_command" && lesson.Kind == "windows_shell" {
			shellPreflight = true
		}
		if s.toolMemory == toolMemoryEnvironment || relevantToolLesson(lesson, prompt, len(references) > 0) {
			selected = append(selected, lesson)
		}
	}
	return selected, shellPreflight
}

func relevantToolLesson(lesson agent.ToolLesson, prompt string, hasReferences bool) bool {
	switch lesson.Tool {
	case "read_file":
		return hasReferences || containsPhrase(prompt, "read a file", "read the file", "read this file", "read_file", "读取", "阅读代码", "打开文件", "查看文件")
	case "search_code":
		return containsPhrase(prompt, "search the code", "search the repo", "search_code", "搜索代码", "全局搜索", "查找关键词")
	case "run_command":
		if lesson.Kind == "windows_shell" {
			return containsPhrase(prompt, "powershell", "get-childitem", "get-content", "select-string", "test-path")
		}
		return containsPhrase(prompt, "run the command", "run this command", "run_command", "执行命令", "运行命令")
	}
	return false
}

func containsPhrase(text string, phrases ...string) bool {
	return slices.ContainsFunc(phrases, func(phrase string) bool { return strings.Contains(text, phrase) })
}
