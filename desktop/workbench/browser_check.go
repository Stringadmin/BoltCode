package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/idgen"
)

type BrowserCheckStep struct {
	Action   string `json:"action"`
	Selector string `json:"selector,omitempty"`
	Value    string `json:"value,omitempty"`
}

type BrowserCheckResult struct {
	Status string            `json:"status"`
	Steps  []BrowserCheckLog `json:"steps"`
	Error  string            `json:"error,omitempty"`
	At     time.Time         `json:"at"`
}

type BrowserCheckLog struct {
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type BrowserCheck struct {
	ID     string              `json:"id"`
	URL    string              `json:"url"`
	Steps  []BrowserCheckStep  `json:"steps"`
	First  BrowserCheckResult  `json:"first"`
	Latest *BrowserCheckResult `json:"latest,omitempty"`
}

func browserCheckRecipe(address, input string) (BrowserCheck, error) {
	address = strings.TrimSpace(address)
	parsed, err := url.Parse(address)
	if err != nil || len(address) > 2048 || parsed.User != nil || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return BrowserCheck{}, errors.New("请输入本机 HTTP 或 HTTPS 开发地址")
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
	default:
		return BrowserCheck{}, errors.New("网页验收仅支持 localhost、127.0.0.1 或 [::1]")
	}
	var steps []BrowserCheckStep
	decoder := json.NewDecoder(strings.NewReader(input))
	decoder.DisallowUnknownFields()
	if len(input) > 8192 || decoder.Decode(&steps) != nil || decoder.Decode(new(any)) != io.EOF || len(steps) < 1 || len(steps) > 10 {
		return BrowserCheck{}, errors.New("请提供包含 1 至 10 个步骤的 JSON 数组")
	}
	assertions := 0
	for i, step := range steps {
		selectorOK := strings.TrimSpace(step.Selector) != "" && len(step.Selector) <= 240
		valid := false
		switch step.Action {
		case "fill":
			valid = selectorOK && len(step.Value) <= 512
		case "click":
			valid = selectorOK && step.Value == ""
		case "reload":
			valid = step.Selector == "" && step.Value == ""
		case "assert_value":
			valid = selectorOK && len(step.Value) <= 512
			assertions++
		case "assert_text":
			valid = selectorOK && strings.TrimSpace(step.Value) != "" && len(step.Value) <= 512
			assertions++
		}
		if !valid {
			return BrowserCheck{}, fmt.Errorf("第 %d 步的动作或参数无效", i+1)
		}
	}
	if assertions == 0 {
		return BrowserCheck{}, errors.New("请至少添加一条网页检查条件")
	}
	return BrowserCheck{ID: idgen.New("bc"), URL: parsed.String(), Steps: steps}, nil
}

func (s *Service) browserCheckTool(run *execution, approve func(string, string) bool, allowed func() bool) agent.DesktopTool {
	return agent.DesktopTool{
		Definition: map[string]any{
			"name":        "browser_verify",
			"description": "Run a repeatable acceptance check against a local development page using test data. Run it before the fix, then reuse the returned id after the fix. Results are saved in the current chat. Start the app first if needed. A failed assertion is a result, not a tool error.",
			"input_schema": map[string]any{"type": "object", "properties": map[string]any{
				"url":   map[string]string{"type": "string", "description": "Starting HTTP(S) URL on localhost, 127.0.0.1 or [::1]. Required for a new check."},
				"steps": map[string]string{"type": "string", "description": `A JSON array encoded as a string. Use stable CSS selectors and one or more assertions. Actions: fill, click, reload, assert_value (exact), assert_text (contains). Example: [{"action":"fill","selector":"#name","value":"demo"},{"action":"click","selector":"#save"},{"action":"reload"},{"action":"assert_value","selector":"#name","value":"demo"}]`},
				"id":    map[string]string{"type": "string", "description": "Rerun a saved check in this chat. Pass only id to reuse exactly the same steps."},
			}},
		},
		Run: func(ctx context.Context, input map[string]string) (string, error) {
			if !allowed() {
				return "", errors.New("本轮浏览器访问未获允许")
			}
			id := input["id"]
			var check BrowserCheck
			var err error
			if id != "" {
				if input["url"] != "" || input["steps"] != "" {
					return "", errors.New("复跑时请只提供已保存的验收 ID")
				}
				check, err = s.loadBrowserCheck(run.id, id)
			} else {
				check, err = browserCheckRecipe(input["url"], input["steps"])
			}
			if err != nil {
				return "", err
			}
			steps, _ := json.MarshalIndent(check.Steps, "", "  ")
			if !approve("browser_verify", check.URL+"\n"+string(steps)) {
				return "", errors.New("用户未允许网页验收")
			}
			check, err = s.runBrowserCheck(ctx, run.id, check, id != "")
			if err != nil {
				return "", err
			}
			data, err := json.Marshal(check)
			return string(data), err
		},
	}
}

func findBrowserCheck(thread *storedChat, id string) int {
	for i := range thread.Messages {
		if check := thread.Messages[i].BrowserCheck; check != nil && check.ID == id {
			return i
		}
	}
	return -1
}

func (s *Service) loadBrowserCheck(chatID, id string) (BrowserCheck, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(chatID)
	if err != nil {
		return BrowserCheck{}, err
	}
	if i := findBrowserCheck(thread, id); i >= 0 {
		return *thread.Messages[i].BrowserCheck, nil
	}
	return BrowserCheck{}, errors.New("当前对话中找不到此网页验收")
}

func (s *Service) runBrowserCheck(ctx context.Context, chatID string, check BrowserCheck, replay bool) (BrowserCheck, error) {
	steps, _ := json.Marshal(check.Steps)
	validated, err := browserCheckRecipe(check.URL, string(steps))
	if err != nil {
		return BrowserCheck{}, err
	}
	if err := ctx.Err(); err != nil {
		return BrowserCheck{}, err
	}
	result := BrowserCheckResult{Steps: []BrowserCheckLog{}}
	raw, err := desktopCall(ctx, s.desktopHost, DesktopRequest{Operation: "browser_verify", URL: validated.URL, Value: string(steps)})
	if ctx.Err() != nil {
		return BrowserCheck{}, ctx.Err()
	}
	if err != nil {
		result.Status, result.Error = "error", toolOutput(err.Error())
	} else if json.Unmarshal(raw, &result) != nil || (result.Status != "passed" && result.Status != "failed" && result.Status != "error") ||
		len(result.Steps) > len(check.Steps)+1 || (result.Status == "passed" && len(result.Steps) != len(check.Steps)+1) {
		return BrowserCheck{}, errors.New("验收浏览器返回了无效结果")
	}
	result.At = time.Now()
	if replay {
		check.Latest = &result
	} else {
		check.First = result
	}
	if err := s.saveBrowserCheck(chatID, check, replay); err != nil {
		return BrowserCheck{}, err
	}
	s.publish(Event{ChatID: chatID, Kind: "browser_check", BrowserCheck: &check})
	return check, nil
}

func (s *Service) saveBrowserCheck(chatID string, check BrowserCheck, replay bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(chatID)
	if err != nil {
		return err
	}
	if replay {
		i := findBrowserCheck(thread, check.ID)
		if i < 0 {
			return errors.New("找不到原网页验收记录")
		}
		previous := thread.Messages[i].BrowserCheck
		thread.Messages[i].BrowserCheck = &check
		if err := s.save(); err != nil {
			thread.Messages[i].BrowserCheck = previous
			return err
		}
		return nil
	}
	previous := thread.Messages
	thread.Messages = append(thread.Messages, Message{Role: "browser_check", BrowserCheck: &check})
	if err := s.save(); err != nil {
		thread.Messages = previous
		return err
	}
	return nil
}

func (s *Service) RerunBrowserCheck(chatID, id string) error {
	s.mu.Lock()
	if s.closed || s.active != nil || s.checking != nil || s.desktopHost == nil {
		s.mu.Unlock()
		return errors.New("当前无法复跑网页验收，请等待正在执行的任务结束")
	}
	thread, err := s.chat(chatID)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	index := findBrowserCheck(thread, id)
	if index < 0 || thread.Archived || thread.BrowserPermission == browserOff {
		s.mu.Unlock()
		return errors.New("此对话的网页验收当前不可复跑")
	}
	check := *thread.Messages[index].BrowserCheck
	ctx, cancel := context.WithCancel(context.Background())
	run := &verificationRun{id: idgen.New("v"), chatID: chatID, browserCheck: true, cancel: cancel, done: make(chan struct{})}
	s.checking = run
	s.mu.Unlock()
	defer cancel()
	defer close(run.done)
	s.publish(Event{ChatID: chatID, Kind: "checks_started", CheckRunID: run.id})
	_, err = s.runBrowserCheck(ctx, chatID, check, true)
	s.mu.Lock()
	s.checking = nil
	s.mu.Unlock()
	s.publish(Event{ChatID: chatID, Kind: "checks_finished", CheckRunID: run.id})
	return err
}
