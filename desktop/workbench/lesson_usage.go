package workbench

import (
	"slices"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

// Detailed commands live with their chat. Project settings retain only counts and
// references, so deleting a chat also removes the command text from the inspector.
type recoveryStep struct {
	Lesson   agent.ToolLesson `json:"lesson"`
	ID       string           `json:"id,omitempty"`
	From     string           `json:"from,omitempty"`
	Original string           `json:"original,omitempty"`
	Outcome  string           `json:"outcome,omitempty"`
	At       time.Time        `json:"at,omitzero"`
}

func recoveryStepFromEvent(event agent.Event, key string) *recoveryStep {
	if event.Kind != agent.EventToolFinished {
		return nil
	}
	if event.CorrectionOutcome != "" {
		return &recoveryStep{Lesson: agent.ToolLesson{Tool: "run_command", Kind: "windows_shell"}, Original: redact(event.OriginalCommand, key), Outcome: event.CorrectionOutcome, At: time.Now().UTC()}
	}
	if event.Lesson.Kind != "" {
		return &recoveryStep{Lesson: event.Lesson, ID: event.ToolID, From: event.RepairedFrom}
	}
	return nil
}

type lessonUseRef struct {
	ChatID  string    `json:"chatId"`
	Index   int       `json:"index"`
	Outcome string    `json:"outcome"`
	At      time.Time `json:"at"`
}
type LessonCounts struct {
	Hinted      int `json:"hinted"`
	Succeeded   int `json:"succeeded"`
	Failed      int `json:"failed"`
	Denied      int `json:"denied"`
	Interrupted int `json:"interrupted"`
}
type lessonUsage struct {
	LessonCounts
	Last *lessonUseRef `json:"last,omitempty"`
}

func (s *Service) recordLessonUsage(thread *storedChat, start int, hints []agent.ToolLesson, cfg agent.Config) {
	prefs := s.projectSettings()
	records := slices.Clone(prefs.ToolRecovery)
	changed := false
	for i := range records {
		record := &records[i]
		if record.Environment != record.Lesson.EnvironmentKey(cfg) {
			continue
		}
		if slices.Contains(hints, record.Lesson) {
			record.Usage.Hinted++
			changed = true
		}
		for j := start + 1; j < len(thread.Messages); j++ {
			step := thread.Messages[j].Recovery
			if step == nil || step.Lesson != record.Lesson {
				continue
			}
			switch step.Outcome {
			case "succeeded":
				record.Usage.Succeeded++
			case "failed":
				record.Usage.Failed++
			case "denied":
				record.Usage.Denied++
			case "interrupted":
				record.Usage.Interrupted++
			default:
				continue
			}
			record.Usage.Last = &lessonUseRef{thread.ID, j, step.Outcome, step.At}
			changed = true
		}
	}
	if changed {
		prefs.ToolRecovery = records
		s.setProjectSettings(prefs)
	}
}

type LessonDetail struct {
	LessonCounts
	SourceTitle string    `json:"sourceTitle,omitempty"`
	RecordedAt  time.Time `json:"recordedAt"`
	Failure     string    `json:"failure,omitempty"`
	Repair      string    `json:"repair,omitempty"`
	LastOutcome string    `json:"lastOutcome,omitempty"`
	LastAt      time.Time `json:"lastAt,omitzero"`
	Original    string    `json:"original,omitempty"`
	Command     string    `json:"command,omitempty"`
}

func (s *Service) lessonDetails(records []toolRecoveryRecord) map[string]LessonDetail {
	if len(records) == 0 {
		return nil
	}
	details := make(map[string]LessonDetail)
	for _, record := range records {
		id := toolLessonID(record.Lesson)
		d := details[id]
		u := record.Usage
		d.Hinted += u.Hinted
		d.Succeeded += u.Succeeded
		d.Failed += u.Failed
		d.Denied += u.Denied
		d.Interrupted += u.Interrupted
		if record.RecordedAt.After(d.RecordedAt) {
			s.describeLearning(record, &d)
		}
		if ref := u.Last; ref != nil && ref.At.After(d.LastAt) {
			s.describeLastUse(record.Lesson, ref, &d)
		}
		details[id] = d
	}
	return details
}

func (s *Service) describeLearning(record toolRecoveryRecord, d *LessonDetail) {
	d.RecordedAt = record.RecordedAt
	d.SourceTitle, d.Failure, d.Repair = "", "", ""
	chat, err := s.chat(record.ChatID)
	if err != nil || record.MessageIndex < 0 || record.MessageIndex >= len(chat.Messages) || chat.Messages[record.MessageIndex].Role != "user" {
		return
	}
	d.SourceTitle = chat.Title
	failures := map[string]string{}
	for _, msg := range chat.Messages[record.MessageIndex+1:] {
		if msg.Role == "user" {
			break
		}
		step := msg.Recovery
		if step == nil || step.Lesson != record.Lesson {
			continue
		}
		if msg.Failed && step.ID != "" && step.Outcome == "" {
			failures[step.ID] = msg.Detail
			if failures[step.ID] == "" {
				failures[step.ID] = msg.Text
			}
		} else if failure, ok := failures[step.From]; ok && step.From != "" {
			d.Failure, d.Repair = failure, msg.Detail
			if d.Repair == "" {
				d.Repair = msg.Text
			}
			break
		}
	}
}

func (s *Service) describeLastUse(lesson agent.ToolLesson, ref *lessonUseRef, d *LessonDetail) {
	d.LastAt, d.LastOutcome = ref.At, ref.Outcome
	d.Command, d.Original = "", ""
	if chat, err := s.chat(ref.ChatID); err == nil && ref.Index >= 0 && ref.Index < len(chat.Messages) {
		msg := chat.Messages[ref.Index]
		if step := msg.Recovery; step != nil && step.Lesson == lesson && step.At.Equal(ref.At) && step.Outcome == ref.Outcome {
			d.Original, d.Command = step.Original, msg.Detail
		}
	}
}
