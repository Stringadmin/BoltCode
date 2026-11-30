package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
)

type BrowserDock struct {
	host   *Client
	parent func() uintptr
}

type BrowserState struct {
	URL          string `json:"url"`
	Back         bool   `json:"back"`
	Forward      bool   `json:"forward"`
	Loading      bool   `json:"loading"`
	Error        string `json:"error"`
	AgentControl bool   `json:"agentControl"`
}

func NewBrowserDock(host *Client, parent func() uintptr) *BrowserDock {
	return &BrowserDock{host: host, parent: parent}
}

func (d *BrowserDock) Available() bool { return d.host != nil }

func (d *BrowserDock) Layout(ctx context.Context, x, y, width, height int, scope string) (BrowserState, error) {
	parent := d.parent()
	if !d.Available() || parent == 0 {
		return BrowserState{}, errors.New("无法打开浏览器面板")
	}
	return d.call(ctx, workbench.DesktopRequest{
		Operation: "dock_layout",
		Target:    strconv.FormatUint(uint64(parent), 10),
		Value:     fmt.Sprintf("%d,%d,%d,%d", x, y, width, height),
		Scope:     scope,
	})
}

func (d *BrowserDock) Navigate(ctx context.Context, address, scope string) (BrowserState, error) {
	if len(address) > 8192 {
		return BrowserState{}, errors.New("网址过长")
	}
	return d.call(ctx, workbench.DesktopRequest{Operation: "dock_navigate", URL: address, Scope: scope})
}

func (d *BrowserDock) Move(ctx context.Context, action, scope string) (BrowserState, error) {
	switch action {
	case "back", "forward", "reload", "stop":
		return d.call(ctx, workbench.DesktopRequest{Operation: "dock_" + action, Scope: scope})
	default:
		return BrowserState{}, errors.New("未知的浏览器操作")
	}
}

func (d *BrowserDock) call(ctx context.Context, request workbench.DesktopRequest) (BrowserState, error) {
	var state BrowserState
	if !d.Available() {
		return state, errors.New("当前系统不支持内置浏览器")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := d.host.Call(ctx, request)
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

// Attach the Agent's browser even when the front-end panel is closed. Polling
// leaves the host free to process layout while the page is loading.
type DesktopBridge struct {
	Dock     *BrowserDock
	Verifier *Client
}

func (b DesktopBridge) Call(ctx context.Context, request workbench.DesktopRequest) (json.RawMessage, error) {
	if request.Operation == "browser_verify" {
		if b.Verifier == nil {
			return nil, errors.New("验收浏览器不可用")
		}
		return b.Verifier.Call(ctx, request)
	}
	d := b.Dock
	if request.Operation == "browser_begin" {
		request.Target = strconv.FormatUint(uint64(d.parent()), 10)
	}
	data, err := d.host.Call(ctx, request)
	if err != nil || request.Operation != "browser_navigate" {
		return data, err
	}
	ticker := time.NewTicker(125 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			state, err := d.call(ctx, workbench.DesktopRequest{Operation: "browser_status"})
			if err != nil {
				return nil, err
			}
			if state.Loading {
				continue
			}
			if state.Error != "" {
				return nil, errors.New(state.Error)
			}
			address, err := url.Parse(state.URL)
			if err != nil || address.Host == "" {
				return nil, errors.New("网页未打开")
			}
			address.RawQuery, address.Fragment, address.ForceQuery = "", "", false
			return json.Marshal(map[string]any{"opened": true, "url": address.String()})
		}
	}
}

func (b DesktopBridge) Close() {
	d := b.Dock
	if d.host != nil {
		d.host.Close()
	}
	if b.Verifier != nil {
		b.Verifier.Close()
	}
}
