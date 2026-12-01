package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

type PreviewStatus struct {
	State   string `json:"state"`
	URL     string `json:"url,omitempty"`
	Command string `json:"command,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Output  string `json:"output,omitempty"`
}

type projectPreview struct {
	mu      sync.Mutex
	info    PreviewStatus
	dir     string
	port    int
	process *previewProcess
	done    chan struct{}
	tail    []byte
}

// Retain a bounded tail even when a compiler streams a large build log.
func (p *projectPreview) Write(data []byte) (int, error) {
	const limit = 4096
	n := len(data)
	p.mu.Lock()
	defer p.mu.Unlock()
	if n >= limit {
		p.tail = append(p.tail[:0], data[n-limit:]...)
	} else {
		if excess := len(p.tail) + n - limit; excess > 0 {
			p.tail = p.tail[:copy(p.tail, p.tail[excess:])]
		}
		p.tail = append(p.tail, data...)
	}
	return n, nil
}

func (p *projectPreview) snapshot() PreviewStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	info := p.info
	info.Output = strings.TrimSpace(strings.ToValidUTF8(string(p.tail), "�"))
	return info
}

// Callers hold s.mu when changing the set of previews. The process reaper uses
// only the preview mutex, so stop may join it without acquiring the service lock again.
func (s *Service) stopPreviewLocked(id string) {
	if p := s.previews[id]; p != nil {
		delete(s.previews, id)
		p.process.stop()
		<-p.done
	}
}
func (s *Service) stopAllPreviewsLocked() {
	for id := range s.previews {
		s.stopPreviewLocked(id)
	}
}

func (s *Service) StopPreview(id string) error {
	s.mu.Lock()
	if _, err := s.chat(id); err != nil {
		s.mu.Unlock()
		return err
	}
	s.stopPreviewLocked(id)
	s.mu.Unlock()
	s.publish(Event{ChatID: id, Kind: "preview_changed"})
	return nil
}

func (s *Service) PreviewStatus(id string) PreviewStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.previews[id]; p != nil {
		return p.snapshot()
	}
	return PreviewStatus{State: "stopped"}
}

func (s *Service) startPreview(ctx context.Context, run *execution, command string, port int, approve func(string, string) bool) (PreviewStatus, error) {
	address := "http://127.0.0.1:" + strconv.Itoa(port)
	s.mu.Lock()
	existing := s.previews[run.id]
	s.mu.Unlock()
	if existing != nil {
		current := existing.snapshot()
		if current.State != "exited" {
			if current.Command != command || current.URL != address || run.workdir != existing.dir {
				return current, errors.New("请先停止当前预览，再更换启动命令或端口")
			}
			return existing.awaitReady(ctx)
		}
	}
	if ctx.Err() != nil {
		return PreviewStatus{}, ctx.Err()
	}
	if !approve("preview_start", command+"\n"+run.workdir+"\n"+address) {
		return PreviewStatus{}, errors.New("用户未允许启动预览")
	}
	s.mu.Lock()
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return PreviewStatus{}, err
	}
	if s.closed || s.active != run || s.browserPermission(run.id) == browserOff || s.previews[run.id] != existing {
		s.mu.Unlock()
		return PreviewStatus{}, errors.New("对话或预览状态已改变")
	}
	// Fail fast if another server already uses the port. Ownership is checked
	// again on the actual listener after launch and before accepting evidence.
	probe, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		s.mu.Unlock()
		return PreviewStatus{}, fmt.Errorf("端口 %d 无法用于预览：%w", port, err)
	}
	probe.Close()
	p := &projectPreview{info: PreviewStatus{State: "starting", URL: address, Command: command}, dir: run.workdir, port: port, done: make(chan struct{})}
	p.process, err = launchPreview(p.dir, command, run.commandEnv, p)
	if err != nil {
		s.mu.Unlock()
		return PreviewStatus{}, err
	}
	if s.previews == nil {
		s.previews = make(map[string]*projectPreview)
	}
	s.previews[run.id] = p
	go func() {
		err := p.process.wait()
		p.process.stop()
		p.mu.Lock()
		p.info.State = "exited"
		if p.info.Detail == "" {
			p.info.Detail = "启动命令已退出"
			if err != nil {
				p.info.Detail += " · " + err.Error()
			}
		}
		p.mu.Unlock()
		close(p.done)
		s.publish(Event{ChatID: run.id, Kind: "preview_changed"})
	}()
	s.mu.Unlock()
	s.publish(Event{ChatID: run.id, Kind: "preview_changed"})
	info, err := p.awaitReady(ctx)
	if err != nil {
		p.mu.Lock()
		p.info.Detail = err.Error()
		p.mu.Unlock()
		p.process.stop()
		<-p.done
		info = p.snapshot()
	}
	s.publish(Event{ChatID: run.id, Kind: "preview_changed"})
	return info, err
}

func (p *projectPreview) awaitReady(parent context.Context) (PreviewStatus, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	last := ""
	for {
		info := p.snapshot()
		if info.State == "exited" {
			return info, errors.New(info.Detail)
		}
		owned, err := p.process.ownsListener(p.port)
		if err != nil {
			return info, err
		}
		if owned {
			req, _ := http.NewRequestWithContext(ctx, http.MethodHead, info.URL, nil)
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
				last = resp.Status
				if resp.StatusCode < 500 {
					if ok, err := p.process.ownsListener(p.port); err != nil {
						return info, err
					} else if ok {
						p.mu.Lock()
						if p.info.State == "starting" {
							p.info.State = "ready"
						}
						p.mu.Unlock()
						info = p.snapshot()
						if info.State == "ready" {
							return info, nil
						}
					}
				}
			} else {
				last = err.Error()
			}
		}
		select {
		case <-ctx.Done():
			if parent.Err() != nil {
				return info, parent.Err()
			}
			return info, fmt.Errorf("等待本地 HTTP 服务超时 %s", last)
		case <-p.done:
			info = p.snapshot()
			return info, errors.New(info.Detail)
		case <-ticker.C:
		}
	}
}

func (s *Service) previewTool(run *execution, approve func(string, string) bool, allowed func() bool) agent.DesktopTool {
	return agent.DesktopTool{
		Definition: map[string]any{"name": "project_preview", "description": "Manage this chat's local web development server in its actual workspace. Before browser_verify, start the project's foreground Windows cmd command bound to 127.0.0.1 and a fixed port. Start waits for HTTP readiness and reuses the same server across turns. Use status for output or stop to release it. No shell background operators.", "input_schema": map[string]any{"type": "object", "required": []string{"action"}, "additionalProperties": false, "properties": map[string]any{
			"action":  map[string]any{"type": "string", "enum": []string{"start", "status", "stop"}},
			"command": map[string]string{"type": "string", "description": "Foreground cmd.exe command to start the project's server. Required for start."},
			"port":    map[string]string{"type": "string", "description": "Fixed TCP port for start, e.g. 5173."},
		}}},
		Run: func(ctx context.Context, fields map[string]string) (string, error) {
			if !allowed() {
				return "", errors.New("本轮浏览器访问未获允许")
			}
			var info PreviewStatus
			switch fields["action"] {
			case "start":
				command := strings.TrimSpace(fields["command"])
				port, err := strconv.Atoi(fields["port"])
				if command == "" || len(command) > 4096 || strings.ContainsAny(command, "\r\n\x00") || err != nil || port < 1 || port > 65535 {
					return "", errors.New("请提供单行启动命令和 1 至 65535 之间的固定端口")
				}
				info, err = s.startPreview(ctx, run, command, port, approve)
				if err != nil {
					return "", fmt.Errorf("%w\n%s", err, info.Output)
				}
			case "stop":
				if err := s.StopPreview(run.id); err != nil {
					return "", err
				}
				info = PreviewStatus{State: "stopped"}
			case "status":
				info = s.PreviewStatus(run.id)
			default:
				return "", errors.New("未知预览操作")
			}
			data, err := json.Marshal(info)
			return string(data), err
		},
	}
}

// Bind managed evidence to the chat and launch configuration. A manual replay
// after restart must never silently accept an unrelated app using the old port.
func (s *Service) verifyPreviewOwner(chatID string, check *BrowserCheck) (*projectPreview, error) {
	u, err := url.Parse(check.URL)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	port := u.Port()
	if port == "" && u.Scheme == "http" {
		port = "80"
	}
	if port == "" && u.Scheme == "https" {
		port = "443"
	}
	for id, p := range s.previews {
		if port != strconv.Itoa(p.port) || (u.Hostname() != "127.0.0.1" && !strings.EqualFold(u.Hostname(), "localhost")) {
			continue
		}
		info := p.snapshot()
		if id != chatID {
			if info.State == "exited" {
				continue
			}
			return nil, errors.New("该端口属于另一个对话的预览")
		}
		identity := fmt.Sprintf("%x", sha256.Sum256([]byte(p.dir+"\x00"+info.Command+"\x00"+info.URL)))
		if check.PreviewKey != "" && check.PreviewKey != identity {
			return nil, errors.New("当前服务和原网页验收使用的预览配置不同")
		}
		check.PreviewKey = identity
		if info.State != "ready" {
			return nil, errors.New("请先启动原对话的项目预览")
		}
		if u.Scheme != "http" {
			return nil, errors.New("托管项目预览使用 HTTP")
		}
		u.Host = "127.0.0.1:" + strconv.Itoa(p.port)
		check.URL = u.String()
		return p, nil
	}
	if check.PreviewKey != "" {
		return nil, errors.New("原项目预览已停止，请先在此对话重新启动后复跑")
	}
	return nil, nil
}

func (p *projectPreview) checkListener() error {
	if p == nil {
		return nil
	}
	ok, err := p.process.ownsListener(p.port)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("原预览服务已释放该端口")
	}
	return nil
}
