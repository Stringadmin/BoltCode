package workbench

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/fio"
	"github.com/Stringadmin/BoltCode/internal/idgen"
)

type turnJournal struct {
	Index        int             `json:"index"`
	History      []agent.Message `json:"history"`
	Messages     []Message       `json:"messages"`
	Skipped      int             `json:"skipped,omitempty"`
	PendingTools int             `json:"pendingTools,omitempty"`
}

func (s *Service) turnJournalPath(id string) string {
	return filepath.Join(s.root, "running", id+".json")
}

func (s *Service) checkpointTurn(id string, index int, history []agent.Message, recorder *folderRecorder, turnID string, pendingTools int) error {
	if !idgen.Validate(id) {
		return errors.New("对话编号无效")
	}
	journal := turnJournal{Index: index, History: history, PendingTools: pendingTools}
	if recorder != nil {
		journal.Skipped = len(recorder.skipped)
		if recorder.dirty {
			if _, err := recorder.save(folderCheckpointPath(s.root, id, turnID)); err != nil {
				return err
			}
			recorder.dirty = false
		}
	}
	s.mu.Lock()
	chat, err := s.chat(id)
	if err == nil {
		journal.Messages = slices.Clone(chat.Messages[index:])
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	data, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	return fio.WriteFileAtomic(s.turnJournalPath(id), data, 0600)
}

func (s *Service) recoverTurn(chat *storedChat) {
	chat.RunState = "interrupted"
	index := -1
	for i := len(chat.Messages) - 1; i >= 0; i-- {
		if chat.Messages[i].Role == "user" {
			index = i
			break
		}
	}
	if index < 0 || !idgen.Validate(chat.ID) {
		return
	}
	var journal turnJournal
	raw, err := os.ReadFile(s.turnJournalPath(chat.ID))
	if err == nil && json.Unmarshal(raw, &journal) == nil && journal.Index == index && len(journal.Messages) > 0 && len(journal.History) > 0 {
		chat.History = journal.History
		chat.Messages[index].PendingTools = journal.PendingTools
		if len(journal.Messages) >= len(chat.Messages)-index {
			chat.Messages[index].Plan = journal.Messages[0].Plan
		}
		// A browser result can have independently committed a newer transcript.
		if saved := len(chat.Messages) - index; saved < len(journal.Messages) {
			chat.Messages = append(chat.Messages, journal.Messages[saved:]...)
		}
	}
	user := &chat.Messages[index]
	user.Recovered = true
	if chat.FolderWorkspace && idgen.Validate(user.TurnID) {
		if changes, err := s.readFolderChanges(chat, user.TurnID); err == nil && len(changes) > 0 {
			result := &TurnResult{Folder: true, Status: "interrupted", Files: len(changes), Skipped: journal.Skipped}
			for _, change := range changes {
				result.FolderFiles = append(result.FolderFiles, folderUndoItem(change))
			}
			user.Undoable, user.TurnResult = true, result
		}
	}
}
