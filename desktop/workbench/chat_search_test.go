package workbench

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChatSearchFindsVisibleMessagesInCurrentProject(t *testing.T) {
	project, other := t.TempDir(), t.TempDir()
	s := &Service{data: storage{
		Repository: project,
		Chats: []storedChat{
			{Repository: project, Chat: Chat{ID: "first", Title: "版本与校验", Messages: []Message{
				{Role: "user", Text: strings.Repeat("文", 60) + " SHA256 " + strings.Repeat("验", 100)},
				{Role: "assistant", Text: "SHA256 text before tool"},
				{Role: "tool", Text: "SHA256 command output"},
				{Role: "assistant", Text: "SHA256 progress", Progress: true},
				{Role: "assistant", Text: "SHA256 verification completed"},
				{Role: "assistant", Text: "SHA256 checksum verified"},
				{Role: "user", Text: "SHA256 internal continuation", Continuation: true},
			}}},
			{Repository: project, Chat: Chat{ID: "archived", Title: "SHA256 旧记录", Archived: true}},
			{Repository: other, Chat: Chat{ID: "unrelated", Title: "SHA256 from other project"}},
		},
	}}
	result, err := s.SearchChats(" sha256 ", true)
	if err != nil || result.Limited || len(result.Hits) != 3 {
		t.Fatalf("unexpected matches: %+v, %v", result, err)
	}
	title, reply, user := result.Hits[0], result.Hits[1], result.Hits[2]
	if !title.Archived || title.ChatID != "archived" || title.Kind != "title" || title.Turn != -1 {
		t.Fatalf("archived title: %+v", title)
	}
	if reply.Kind != "reply" || reply.Turn != 0 || reply.After != " checksum verified" {
		t.Fatalf("incorrect reply anchor or duplicate matches: %+v", reply)
	}
	if user.Kind != "user" || user.Turn != 0 || user.Match != "SHA256" || !utf8.ValidString(user.Before+user.After) ||
		!strings.HasPrefix(user.Before, "…") || !strings.HasSuffix(user.After, "…") {
		t.Fatalf("incorrect user anchor or snippet: %+v", user)
	}
	active, err := s.SearchChats("SHA256", false)
	if err != nil || len(active.Hits) != 2 || active.Hits[0].ChatID != "first" || active.Hits[1].ChatID != "first" {
		t.Fatalf("excluded chats entered search: %+v, %v", active, err)
	}
	if title, err := s.SearchChats("版本与校验", false); err != nil || len(title.Hits) != 1 || title.Hits[0].Match != "版本与校验" {
		t.Fatalf("Chinese title match failed: %+v, %v", title, err)
	}
}

func TestChatSearchCapsResultsAndTreatsQueryLiterally(t *testing.T) {
	project := t.TempDir()
	messages := make([]Message, 100)
	for i := range messages {
		messages[i] = Message{Role: "user", Text: "config.* 在这里"}
	}
	s := &Service{data: storage{Repository: project, Chats: []storedChat{
		{Repository: project, Chat: Chat{ID: "long", Messages: messages}},
	}}}
	result, err := s.SearchChats("config.*", true)
	if err != nil || !result.Limited || len(result.Hits) != chatSearchLimit || result.Hits[0].Turn != 99 {
		t.Fatalf("result cap or ordering failed: %+v, %v", result, err)
	}
	none, err := s.SearchChats("^config", true)
	if err != nil || len(none.Hits) != 0 {
		t.Fatalf("query was treated as a regex: %+v, %v", none, err)
	}
}
