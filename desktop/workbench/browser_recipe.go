package workbench

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

type BrowserRecipeMemory struct {
	ID         string    `json:"id"`
	Route      string    `json:"route"`
	Count      int       `json:"count"`
	VerifiedAt time.Time `json:"verifiedAt"`
}

func retainedRecipe(c *BrowserCheck) bool {
	return c != nil && !c.Forgotten && c.First.Status == "failed" && c.Latest != nil && c.Latest.Status == "passed"
}

// Called with the service lock held. Archived and deleted sources leave the index.
func (s *Service) retainedBrowserRecipes(yield func(*Message) bool) {
	for i := range s.data.Chats {
		chat := &s.data.Chats[i]
		if chat.Archived || !sameProject(chat.Repository, s.data.Repository) {
			continue
		}
		for j := range chat.Messages {
			m := &chat.Messages[j]
			if retainedRecipe(m.BrowserCheck) && !yield(m) {
				return
			}
		}
	}
}

func (s *Service) projectRecipeMessage(id string) *Message {
	for m := range s.retainedBrowserRecipes {
		if m.BrowserCheck.ID == id {
			return m
		}
	}
	return nil
}

func (s *Service) projectBrowserRecipes() []BrowserRecipeMemory {
	var items []BrowserRecipeMemory
	for m := range s.retainedBrowserRecipes {
		c := m.BrowserCheck
		if u, err := url.Parse(c.URL); err == nil {
			route := u.EscapedPath()
			if route == "" {
				route = "/"
			}
			items = append(items, BrowserRecipeMemory{c.ID, route, len(c.Steps), c.Latest.At})
		}
	}
	slices.SortStableFunc(items, func(a, b BrowserRecipeMemory) int { return b.VerifiedAt.Compare(a.VerifiedAt) })
	return items
}

func recipesForTurn(items []BrowserRecipeMemory, prompt string) []BrowserRecipeMemory {
	prompt = strings.ToLower(prompt)
	generic := containsPhrase(prompt, "网页验收", "回归", "浏览器验收", "browser check", "regression", "browser verification")
	var selected []BrowserRecipeMemory
	for _, item := range items {
		if !generic && (item.Route == "/" || !strings.Contains(prompt, strings.ToLower(item.Route))) {
			continue
		}
		selected = append(selected, item)
		if len(selected) == 3 {
			break
		}
	}
	return selected
}

func (s *Service) copyBrowserRecipe(chatID, id, address string) (BrowserCheck, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.chat(chatID); err != nil {
		return BrowserCheck{}, err
	}
	source := s.projectRecipeMessage(id)
	if source == nil {
		return BrowserCheck{}, errors.New("当前项目中没有可用的已验证用例")
	}
	steps, err := json.Marshal(source.BrowserCheck.Steps)
	if err != nil {
		return BrowserCheck{}, err
	}
	return browserCheckRecipe(address, string(steps))
}
