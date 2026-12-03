package workbench

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type MobileChat struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	RunState string `json:"runState,omitempty"`
	Review   bool   `json:"review"`
}

type MobileMessage struct {
	Role   string `json:"role"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Failed bool   `json:"failed,omitempty"`
}

type MobileState struct {
	Project         string          `json:"project"`
	Running         string          `json:"running"`
	Approval        *Confirmation   `json:"approval,omitempty"`
	ApprovalWorkdir string          `json:"approvalWorkdir,omitempty"`
	ChatID          string          `json:"chatId"`
	Chats           []MobileChat    `json:"chats"`
	Messages        []MobileMessage `json:"messages"`
}

// MobileProject captures the scope of a connection when the desktop authorizes it.
func (s *Service) MobileProject() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Repository
}

func (s *Service) MobileView(project, chatID string) (MobileState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if project == "" || !sameProject(project, s.data.Repository) || s.closed {
		return MobileState{}, errors.New("桌面已切换项目，请重新配对")
	}
	view := MobileState{Project: filepath.Base(project), Chats: []MobileChat{}, Messages: []MobileMessage{}}
	if s.active != nil {
		view.Running = s.active.id
		if prompt := s.active.prompt; prompt != nil && mobileShellApproval(prompt) {
			details := *prompt
			view.Approval = &details
			view.ApprovalWorkdir = s.active.workdir
		}
	}
	for i := len(s.data.Chats) - 1; i >= 0; i-- {
		chat := &s.data.Chats[i]
		if !chat.Archived && sameProject(chat.Repository, project) {
			view.Chats = append(view.Chats, MobileChat{chat.ID, chat.Title, chat.RunState, chat.Start != ""})
		}
	}
	if len(view.Chats) == 0 {
		return view, nil
	}
	if chatID == "" {
		chatID = view.Running
		if chatID == "" {
			chatID = view.Chats[0].ID
		}
	}
	chat, err := s.chat(chatID)
	if err != nil || chat.Archived {
		return view, nil
	}
	view.ChatID = chatID
	for _, message := range chat.Messages[max(0, len(chat.Messages)-90):] {
		if message.Continuation || (message.Role != "user" && message.Role != "assistant" && message.Role != "error" && message.Role != "tool") {
			continue
		}
		view.Messages = append(view.Messages, MobileMessage{
			message.Role, mobileExcerpt(message.Text, 8192), mobileExcerpt(message.Detail, 512), message.Failed,
		})
	}
	return view, nil
}

func mobileExcerpt(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return strings.TrimSpace(text[:end]) + "…"
}

func mobileShellApproval(prompt *Confirmation) bool {
	return prompt.Kind == "" || prompt.Kind == "shell_correction"
}

func (s *Service) MobileAnswer(project, id string, allowed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	run := s.active
	if !sameProject(project, s.data.Repository) || run == nil || run.prompt == nil || run.prompt.ID != id || !mobileShellApproval(run.prompt) {
		return errors.New("命令确认已失效")
	}
	run.decision <- allowed
	run.prompt = nil
	return nil
}
