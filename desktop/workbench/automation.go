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
}

type DesktopHost interface {
	Call(context.Context, DesktopRequest) (json.RawMessage, error)
	Close()
}

type DesktopWindow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type DesktopAccess struct {
	Available bool          `json:"available"`
	Browser   bool          `json:"browser"`
	Window    DesktopWindow `json:"window"`
}

func ConfigureDesktop(s *Service, host DesktopHost) {
	s.desktopHost = host
	s.desktopAccess = make(map[string]DesktopAccess)
}

func (s *Service) currentDesktopHost() (DesktopHost, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.desktopHost == nil {
		return nil, errors.New("当前无法启动桌面工具")
	}
	return s.desktopHost, nil
}

func (s *Service) OpenBuiltInBrowser() error {
	host, err := s.currentDesktopHost()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = host.Call(ctx, DesktopRequest{Operation: "browser_show"})
	return err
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
	access := s.desktopAccess[id]
	access.Available = s.desktopHost != nil && !s.closed
	return access
}

func (s *Service) SetDesktopAccess(id string, browser bool, target string) error {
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
	if s.closed || s.active != nil || s.desktopHost == nil {
		return errors.New("请先结束当前任务")
	}
	chat, err := s.chat(id)
	if err != nil {
		return err
	}
	if chat.Archived || chat.Merged {
		return errors.New("当前对话无法启用桌面工具")
	}
	if !browser && target == "" {
		delete(s.desktopAccess, id)
	} else {
		s.desktopAccess[id] = DesktopAccess{Available: true, Browser: browser, Window: window}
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

func (s *Service) desktopTools(id string, approve func(string, string) bool) []agent.DesktopTool {
	host, access := s.desktopHost, s.desktopAccess[id]
	if host == nil || (!access.Browser && access.Window.ID == "") {
		return nil
	}
	var tools []agent.DesktopTool
	type capability struct {
		name, description string
		fields            []string
	}
	for _, surface := range []string{"browser", "desktop"} {
		if surface == "browser" && !access.Browser || surface == "desktop" && access.Window.ID == "" {
			continue
		}
		var latest surfaceSnapshot
		capabilities := []capability{
			{"read", "Read the current " + surface + " surface and its available element IDs.", nil},
			{"click", "Activate a button or link from the latest " + surface + " snapshot. Requires user approval.", []string{"element"}},
			{"type", "Replace text in a field from the latest " + surface + " snapshot. Requires user approval.", []string{"element", "value"}},
		}
		if surface == "browser" {
			capabilities = append(capabilities, capability{"navigate", "Open an HTTP or HTTPS URL in the visible BoltCode browser. Requires user approval.", []string{"url"}})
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
					request := DesktopRequest{Operation: operation}
					if surface == "desktop" {
						request.Target = access.Window.ID
					}
					if capability.name == "read" {
						latest = surfaceSnapshot{}
						raw, err := desktopCall(ctx, host, request)
						if err != nil {
							return "", err
						}
						if err := json.Unmarshal(raw, &latest); err != nil {
							return "", err
						}
						return string(raw), nil
					}
					var description string
					if capability.name == "navigate" {
						address, err := url.Parse(strings.TrimSpace(fields["url"]))
						if err != nil || address.Hostname() == "" || address.User != nil || (address.Scheme != "http" && address.Scheme != "https") || len(fields["url"]) > 2048 {
							return "", errors.New("请输入不含登录凭据的 HTTP 或 HTTPS 地址")
						}
						request.URL = address.String()
						description = "打开网页 " + request.URL
					} else {
						index := slices.IndexFunc(latest.Elements, func(item surfaceElement) bool { return item.ID == fields["element"] })
						if latest.Revision == "" || index < 0 || !strings.Contains(" "+latest.Elements[index].Action+" ", " "+capability.name+" ") {
							return "", errors.New("请重新读取页面或窗口，并使用支持该操作的元素")
						}
						request.Element, request.Revision = fields["element"], latest.Revision
						location := latest.URL
						if surface == "desktop" {
							location = access.Window.Title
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
					if !approve(surface, description) || ctx.Err() != nil {
						return "", errors.New("用户未允许此操作")
					}
					latest = surfaceSnapshot{}
					raw, err := desktopCall(ctx, host, request)
					return string(raw), err
				},
			})
		}
	}
	return tools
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
