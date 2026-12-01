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
	Status       string            `json:"status"`
	Steps        []BrowserCheckLog `json:"steps"`
	Error        string            `json:"error,omitempty"`
	Screenshot   string            `json:"screenshot,omitempty"`
	CaptureError string            `json:"captureError,omitempty"`
	At           time.Time         `json:"at"`
}

type BrowserCheckLog struct {
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type BrowserCheck struct {
	PreviewKey string              `json:"previewKey,omitempty"`
	Forgotten  bool                `json:"forgotten,omitempty"`
	ID         string              `json:"id"`
	URL        string              `json:"url"`
	Steps      []BrowserCheckStep  `json:"steps"`
	First      BrowserCheckResult  `json:"first"`
	Latest     *BrowserCheckResult `json:"latest,omitempty"`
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
	properties := map[string]any{
		"url": map[string]string{"type": "string", "description": "Starting HTTP(S) URL on localhost, 127.0.0.1 or [::1]. Required for a new check."},
		"steps": map[string]any{
			"type": "array", "minItems": 1, "maxItems": 10,
			"description": "Ordered actions. CSS selectors must identify actual DOM elements. Visible-browser handles like b1 are local to that other browser. Include fill/click/reload if testing persistence. assert_value is exact and assert_text matches a substring.",
			"items": map[string]any{"type": "object", "required": []string{"action"}, "additionalProperties": false, "properties": map[string]any{
				"action":   map[string]any{"type": "string", "enum": []string{"fill", "click", "reload", "assert_value", "assert_text"}},
				"selector": map[string]string{"type": "string", "description": "Required except for reload."},
				"value":    map[string]string{"type": "string", "description": "Input or expected value for fill and assertions."},
			}},
		},
		"id": map[string]string{"type": "string", "description": "Rerun a saved check in this chat. Pass only id to reuse exactly the same steps."},
	}
	if len(s.projectBrowserRecipes()) != 0 {
		properties["recipe"] = map[string]string{"type": "string", "description": "Use only a verified ID explicitly listed in project memory. Pass recipe and the current URL to copy that case."}
	}
	return agent.DesktopTool{
		ArrayArgument: "steps",
		Definition: map[string]any{
			"name":         "browser_verify",
			"description":  "Start a fresh independent browser at url. For a new case pass url and steps together. Include the entire interaction (fill, click, reload, assert), even if it was already performed in the visible browser. Use CSS selectors from project source, including the # prefix for an element ID. On failed assertion, fix the app and rerun the identical case using only its returned id. On selector or setup error, correct the steps and start a NEW case.",
			"input_schema": map[string]any{"type": "object", "properties": properties},
		},
		Run: func(ctx context.Context, input map[string]string) (string, error) {
			if !allowed() {
				return "", errors.New("本轮浏览器访问未获允许")
			}
			id := input["id"]
			var check BrowserCheck
			var err error
			if source := input["recipe"]; source != "" {
				if id != "" || input["steps"] != "" {
					return "", errors.New("使用项目验收记忆时只需提供 recipe 和当前开发地址")
				}
				check, err = s.copyBrowserRecipe(run.id, source, input["url"])
			} else if id != "" {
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
			if !approve("browser_verify", check.URL+"\n将保存本地页面截图\n"+string(steps)) {
				return "", errors.New("用户未允许网页验收")
			}
			check, err = s.runBrowserCheck(ctx, run.id, check, id != "")
			if err != nil {
				return "", err
			}
			latest := check.First
			if check.Latest != nil {
				latest = *check.Latest
			}
			if run.browserOutcomes == nil {
				run.browserOutcomes = make(map[string]string)
			}
			run.browserOutcomes[check.ID] = latest.Status
			run.browserResultRecorded = true
			if latest.Status == "error" {
				detail := latest.Error
				if n := len(latest.Steps); n > 0 && latest.Steps[n-1].Status == "error" {
					detail = latest.Steps[n-1].Detail
				}
				return "", fmt.Errorf("网页验收 %s 执行异常：%s。核对本机服务和源码里的 CSS 选择器。修改步骤时请提交 url 和完整 steps 新建验收。", check.ID, detail)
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
	_, err := browserCheckRecipe(check.URL, string(steps))
	if err != nil {
		return BrowserCheck{}, err
	}
	if err := ctx.Err(); err != nil {
		return BrowserCheck{}, err
	}
	result := BrowserCheckResult{Steps: []BrowserCheckLog{}}
	preview, err := s.verifyPreviewOwner(chatID, &check)
	var raw json.RawMessage
	if err == nil {
		err = preview.checkListener()
	}
	if err == nil {
		raw, err = desktopCall(ctx, s.desktopHost, DesktopRequest{Operation: "browser_verify", URL: check.URL, Value: string(steps)})
		if err == nil {
			err = preview.checkListener()
		}
	}
	if ctx.Err() != nil {
		return BrowserCheck{}, ctx.Err()
	}
	if err != nil {
		result.Status, result.Error = "error", toolOutput(err.Error())
	} else {
		if json.Unmarshal(raw, &result) != nil || !validBrowserResult(result, len(check.Steps)) {
			return BrowserCheck{}, errors.New("验收浏览器返回了无效结果")
		}
		if result.Screenshot != "" {
			result.Screenshot, err = s.storeBrowserScreenshot(chatID, result.Screenshot)
			if err != nil {
				result.CaptureError = "无法保存页面截图"
			}
		}
	}
	previousImage := ""
	if check.Latest != nil {
		previousImage = check.Latest.Screenshot
	}
	result.At = time.Now()
	if replay {
		check.Latest = &result
	} else {
		check.First = result
	}
	if err := s.saveBrowserCheck(chatID, check, replay); err != nil {
		s.removeBrowserScreenshot(chatID, result.Screenshot)
		return BrowserCheck{}, err
	}
	if replay {
		s.removeBrowserScreenshot(chatID, previousImage)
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
