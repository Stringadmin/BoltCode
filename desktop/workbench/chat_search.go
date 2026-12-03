package workbench

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const chatSearchLimit = 80

type ChatSearchHit struct {
	ChatID   string `json:"chatId"`
	Title    string `json:"title"`
	Archived bool   `json:"archived"`
	Turn     int    `json:"turn"`
	Kind     string `json:"kind"`
	Before   string `json:"before"`
	Match    string `json:"match"`
	After    string `json:"after"`
}

type ChatSearchResult struct {
	Hits    []ChatSearchHit `json:"hits"`
	Limited bool            `json:"limited"`
}

type searchableChat struct {
	id       string
	title    string
	archived bool
	turns    []searchableMessage
}

type searchableMessage struct {
	turn       int
	kind, text string
}

// SearchChats searches the visible text of the current project's conversations.
// Hidden continuation prompts, tool logs, and other projects stay out of results.
func (s *Service) SearchChats(query string, includeArchived bool) (ChatSearchResult, error) {
	result := ChatSearchResult{Hits: []ChatSearchHit{}}
	query = strings.TrimSpace(query)
	if query == "" {
		return result, nil
	}
	if utf8.RuneCountInString(query) > 120 {
		return result, errors.New("搜索关键词最多 120 个字符")
	}
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return result, err
	}
	chats := s.searchSnapshot(includeArchived)
	add := func(chat searchableChat, turn int, kind, text string) bool {
		index := pattern.FindStringIndex(text)
		if index == nil {
			return false
		}
		if len(result.Hits) == chatSearchLimit {
			result.Limited = true
			return true
		}
		before, after := chatSnippet(text, index[0], index[1])
		result.Hits = append(result.Hits, ChatSearchHit{
			ChatID: chat.id, Title: chat.title, Archived: chat.archived, Turn: turn, Kind: kind,
			Before: before, Match: text[index[0]:index[1]], After: after,
		})
		return true
	}
	for _, chat := range chats {
		add(chat, -1, "title", chat.title)
		if result.Limited {
			return result, nil
		}
	}
	for _, chat := range chats {
		replyTurn := -1
		for i := len(chat.turns) - 1; i >= 0; i-- {
			message := chat.turns[i]
			if message.kind == "reply" && message.turn == replyTurn {
				continue
			}
			if add(chat, message.turn, message.kind, message.text) && message.kind == "reply" {
				replyTurn = message.turn
			}
			if result.Limited {
				return result, nil
			}
		}
	}
	return result, nil
}

func (s *Service) searchSnapshot(includeArchived bool) []searchableChat {
	s.mu.Lock()
	defer s.mu.Unlock()

	var chats []searchableChat
	for _, thread := range s.data.Chats {
		if s.data.Repository == "" || !sameProject(thread.Repository, s.data.Repository) || (thread.Archived && !includeArchived) {
			continue
		}
		item := searchableChat{id: thread.ID, title: thread.Title, archived: thread.Archived}
		messages := thread.Messages
		for start := 0; start < len(messages); {
			// ChatMessages treats assistant text before the last tool in a
			// turn as progress, including histories without a progress flag.
			end, lastTool := start+1, -1
			for end < len(messages) && messages[end].Role != "user" {
				if messages[end].Role == "tool" {
					lastTool = end
				}
				end++
			}
			for i := start; i < end; i++ {
				message := messages[i]
				switch {
				case message.Role == "user" && !message.Continuation:
					item.turns = append(item.turns, searchableMessage{start, "user", message.Text})
				case message.Role == "assistant" && !message.Progress && i > lastTool && message.BrowserCheck == nil:
					item.turns = append(item.turns, searchableMessage{start, "reply", message.Text})
				}
			}
			start = end
		}
		chats = append(chats, item)
	}
	return chats
}

func chatSnippet(text string, from, to int) (string, string) {
	start, end := from, to
	for range 36 {
		if start == 0 {
			break
		}
		_, width := utf8.DecodeLastRuneInString(text[:start])
		start -= width
	}
	for range 68 {
		if end == len(text) {
			break
		}
		_, width := utf8.DecodeRuneInString(text[end:])
		end += width
	}
	before, after := text[start:from], text[to:end]
	if start != 0 {
		before = "…" + before
	}
	if end != len(text) {
		after += "…"
	}
	return before, after
}
