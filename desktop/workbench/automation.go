package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

type DesktopRequest struct {
	Operation string `json:"op"`
	Target    string `json:"target,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Element   string `json:"element,omitempty"`
	URL       string `json:"url,omitempty"`
	Value     string `json:"value,omitempty"`
	Scope     string `json:"scope,omitempty"`
}

type DesktopHost interface {
	Call(context.Context, DesktopRequest) (json.RawMessage, error)
	Close()
}

type DesktopWindow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type BrowserPermission string

const (
	browserAsk   BrowserPermission = "ask"
	browserAllow BrowserPermission = "allow"
	browserOff   BrowserPermission = "off"
)

type DesktopAccess struct {
	Available bool              `json:"available"`
	Browser   BrowserPermission `json:"browser"`
	Window    DesktopWindow     `json:"window"`
}

func ConfigureDesktop(s *Service, host DesktopHost) {
	s.desktopHost = host
	s.desktopTargets = make(map[string]DesktopWindow)
}

func (s *Service) currentDesktopHost() (DesktopHost, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.desktopHost == nil {
		return nil, errors.New("当前无法启动桌面工具")
	}
	return s.desktopHost, nil
}

func (s *Service) DesktopWindows() ([]DesktopWindow, error) {
	host, err := s.currentDesktopHost()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	data, err := host.Call(ctx, DesktopRequest{Operation: "desktop_windows"})
	if err != nil {
		return nil, err
	}
	windows := []DesktopWindow{}
	err = json.Unmarshal(data, &windows)
	return windows, err
}

func (s *Service) DesktopAccess(id string) DesktopAccess {
	s.mu.Lock()
	defer s.mu.Unlock()
	return DesktopAccess{
		Available: s.desktopHost != nil && !s.closed,
		Browser:   s.browserPermission(id),
		Window:    s.desktopTargets[id],
	}
}

// The caller holds s.mu. Chats created before this preference default to asking.
func (s *Service) browserPermission(id string) BrowserPermission {
	if chat, err := s.chat(id); err == nil && (chat.BrowserPermission == browserAllow || chat.BrowserPermission == browserOff) {
		return chat.BrowserPermission
	}
	return browserAsk
}

func (s *Service) SetDesktopAccess(id string, browser BrowserPermission, target string) error {
	if browser != browserAsk && browser != browserAllow && browser != browserOff {
		return errors.New("无效的浏览器权限选项")
	}
	var window DesktopWindow
	if target != "" {
		windows, err := s.DesktopWindows()
		if err != nil {
			return err
		}
		index := slices.IndexFunc(windows, func(item DesktopWindow) bool { return item.ID == target })
		if index < 0 {
			return errors.New("目标窗口已关闭或改变，请刷新窗口列表")
		}
		window = windows[index]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.active != nil || (s.checking != nil && s.checking.browserCheck) || s.desktopHost == nil {
		return errors.New("请先结束当前任务")
	}
	chat, err := s.chat(id)
	if err != nil {
		return err
	}
	if chat.Archived || chat.Merged {
		return errors.New("当前对话无法启用桌面工具")
	}
	if browser == browserAsk {
		browser = ""
	}
	if previous := chat.BrowserPermission; previous != browser {
		chat.BrowserPermission = browser
		if err := s.save(); err != nil {
			chat.BrowserPermission = previous
			return err
		}
	}
	if browser == browserOff {
		s.stopPreviewLocked(id)
	}
	if target == "" {
		delete(s.desktopTargets, id)
	} else {
		s.desktopTargets[id] = window
	}
	return nil
}

type surfaceSnapshot struct {
	Revision string           `json:"revision"`
	Title    string           `json:"title"`
	URL      string           `json:"url"`
	Text     string           `json:"text"`
	Elements []surfaceElement `json:"elements"`
}

type surfaceElement struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Action string `json:"action"`
}

func (s *Service) desktopTools(run *execution, approve func(string, string) bool) []agent.DesktopTool {
	host, window := s.desktopHost, s.desktopTargets[run.id]
	if host == nil {
		return nil
	}
	permission := s.browserPermission(run.id)
	var tools []agent.DesktopTool
	type capability struct {
		name, description string
		fields            []string
	}
	for _, surface := range []string{"browser", "desktop"} {
		if surface == "browser" && permission == browserOff || surface == "desktop" && window.ID == "" {
			continue
		}
		var latest surfaceSnapshot
		approvedOrigins := make(map[string]bool)
		browserPermission := permission
		requestBrowserPermission := func(ctx context.Context, description string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			approved := approve("browser_access", description)
			if err := ctx.Err(); err != nil {
				return err
			}
			if !approved {
				browserPermission = browserOff
				return errors.New("用户拒绝了本轮的浏览器授权")
			}
			browserPermission = browserAllow
			return nil
		}
		capabilities := []capability{
			{"read", "Read the current " + surface + " surface and its available element IDs.", nil},
			{"click", "Activate a button or link from the latest " + surface + " snapshot. Requires user approval.", []string{"element"}},
			{"type", "Replace text in a field from the latest " + surface + " snapshot. Requires user approval.", []string{"element", "value"}},
		}
		if surface == "browser" {
			capabilities = append(capabilities, capability{"navigate", "Open an HTTP or HTTPS URL in BoltCode's browser panel. Use this for a user-requested browser task even if access has not been granted yet. The user confirms access and new origins in the conversation. Stop using the browser if the user denies access.", []string{"url"}})
			if run.workdir != "" && managedPreviewAvailable {
				tools = append(tools, s.previewTool(run, approve, func() bool { return browserPermission != browserOff }))
			}
			tools = append(tools, s.browserCheckTool(run, approve, func() bool { return browserPermission != browserOff }))
		}
		for _, capability := range capabilities {
			operation := surface + "_" + capability.name
			properties := map[string]any{}
			for _, field := range capability.fields {
				properties[field] = map[string]string{"type": "string"}
			}
			tools = append(tools, agent.DesktopTool{
				Definition: map[string]any{"name": operation, "description": capability.description,
					"input_schema": map[string]any{"type": "object", "properties": properties, "required": append([]string{}, capability.fields...)}},
				ReadOnly: capability.name == "read",
				Run: func(ctx context.Context, fields map[string]string) (string, error) {
					if surface == "browser" && browserPermission == browserOff {
						return "", errors.New("用户拒绝了本轮的浏览器授权")
					}
					request := DesktopRequest{Operation: operation}
					call := func() (json.RawMessage, error) {
						if surface == "browser" {
							return s.callBrowser(ctx, run, request)
						}
						return desktopCall(ctx, host, request)
					}
					if surface == "desktop" {
						request.Target = window.ID
					}
					if capability.name == "read" {
						if surface == "browser" && browserPermission != browserAllow {
							s.mu.Lock()
							owner := s.browserOwner
							s.mu.Unlock()
							if owner != run.id {
								return "", errors.New("当前对话没有已打开的网页，请先用 browser_navigate 打开网址")
							}
							if err := requestBrowserPermission(ctx, "查看本对话已打开的 Agent 网页"); err != nil {
								return "", err
							}
						}
						latest = surfaceSnapshot{}
						raw, err := call()
						if err != nil {
							return "", err
						}
						if err := json.Unmarshal(raw, &latest); err != nil {
							return "", err
						}
						return string(raw), nil
					}
					var description, origin string
					if capability.name == "navigate" {
						address, err := url.Parse(strings.TrimSpace(fields["url"]))
						if err != nil || address.Hostname() == "" || address.User != nil || (address.Scheme != "http" && address.Scheme != "https") || len(fields["url"]) > 2048 {
							return "", errors.New("请输入不含登录凭据的 HTTP 或 HTTPS 地址")
						}
						request.URL = address.String()
						origin = address.Scheme + "://" + strings.ToLower(address.Host)
						description = "允许本轮访问 " + origin + "\n打开 " + request.URL
					} else {
						index := slices.IndexFunc(latest.Elements, func(item surfaceElement) bool { return item.ID == fields["element"] })
						if latest.Revision == "" || index < 0 || !strings.Contains(" "+latest.Elements[index].Action+" ", " "+capability.name+" ") {
							return "", errors.New("请重新读取页面或窗口，并使用支持该操作的元素")
						}
						request.Element, request.Revision = fields["element"], latest.Revision
						location := latest.URL
						if surface == "desktop" {
							location = window.Title
						}
						label := displayActionText(latest.Elements[index].Label)
						description = "点击 " + label + " · " + displayActionText(location)
						if capability.name == "type" {
							value, present := fields["value"]
							if !present || utf8.RuneCountInString(value) > 2000 || strings.ContainsRune(value, 0) {
								return "", errors.New("请输入 2000 字符以内的文本")
							}
							request.Value = value
							description = fmt.Sprintf("填写 %s · %s\n%s", label, displayActionText(location), value)
						}
					}
					if err := ctx.Err(); err != nil {
						return "", err
					}
					if origin != "" && browserPermission != browserAllow {
						if err := requestBrowserPermission(ctx, description); err != nil {
							return "", err
						}
						approvedOrigins[origin] = true
					}
					if !approvedOrigins[origin] && !approve(surface, description) {
						return "", errors.New("用户未允许此操作")
					}
					if err := ctx.Err(); err != nil {
						return "", err
					}
					if origin != "" {
						approvedOrigins[origin] = true
					}
					latest = surfaceSnapshot{}
					raw, err := call()
					return string(raw), err
				},
			})
		}
	}
	return tools
}

func (s *Service) callBrowser(ctx context.Context, run *execution, request DesktopRequest) (json.RawMessage, error) {
	for {
		run.browserMu.Lock()
		resume := run.browserResume
		if resume == nil {
			break
		}
		run.browserMu.Unlock()
		select {
		case <-resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer run.browserMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if run.browserEnded {
		return nil, errors.New("浏览器任务已结束")
	}
	if !run.browserStarted {
		_, err := desktopCall(ctx, s.desktopHost, DesktopRequest{Operation: "browser_begin", Scope: run.id})
		if err != nil {
			return nil, err
		}
		run.browserStarted = true
		s.mu.Lock()
		s.browserRun, s.browserOwner = run.id, run.id
		s.mu.Unlock()
		s.publish(Event{ChatID: run.id, Kind: "browser_started"})
	}
	return desktopCall(ctx, s.desktopHost, request)
}

func (s *Service) SetBrowserTakeover(ctx context.Context, id string, takeOver bool) error {
	s.mu.Lock()
	run := s.active
	s.mu.Unlock()
	if run == nil || run.id != id {
		return errors.New("此对话没有正在运行的浏览器任务")
	}
	run.browserMu.Lock()
	defer run.browserMu.Unlock()
	if !run.browserStarted || run.browserEnded || ctx.Err() != nil {
		return errors.New("浏览器任务不再可用")
	}
	if takeOver == (run.browserResume != nil) {
		return nil
	}
	operation := "browser_resume"
	if takeOver {
		operation = "browser_pause"
	}
	if _, err := desktopCall(ctx, s.desktopHost, DesktopRequest{Operation: operation}); err != nil {
		return err
	}
	if takeOver {
		run.browserResume = make(chan struct{})
	} else {
		close(run.browserResume)
		run.browserResume = nil
	}
	return nil
}

func (s *Service) finishBrowser(run *execution) {
	run.browserMu.Lock()
	defer run.browserMu.Unlock()
	run.browserEnded = true
	if run.browserResume != nil {
		close(run.browserResume)
		run.browserResume = nil
	}
	if run.browserStarted {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = s.desktopHost.Call(ctx, DesktopRequest{Operation: "browser_pause"})
		s.mu.Lock()
		if s.browserRun == run.id {
			s.browserRun = ""
		}
		s.mu.Unlock()
	}
}

func desktopCall(ctx context.Context, host DesktopHost, request DesktopRequest) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return host.Call(ctx, request)
}

func displayActionText(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, value)
	return limitNote(value)
}
