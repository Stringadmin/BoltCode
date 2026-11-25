package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
)

type BrowserDock struct {
	host   *Client
	parent func() uintptr
}

type BrowserState struct {
	URL     string `json:"url"`
	Back    bool   `json:"back"`
	Forward bool   `json:"forward"`
	Loading bool   `json:"loading"`
	Error   string `json:"error"`
}

func NewBrowserDock(host *Client, parent func() uintptr) *BrowserDock {
	return &BrowserDock{host: host, parent: parent}
}

func (d *BrowserDock) Available() bool { return d.host != nil }

func (d *BrowserDock) Layout(ctx context.Context, x, y, width, height int) (BrowserState, error) {
	parent := d.parent()
	if !d.Available() || parent == 0 {
		return BrowserState{}, errors.New("无法打开浏览器面板")
	}
	return d.call(ctx, workbench.DesktopRequest{
		Operation: "dock_layout",
		Target:    strconv.FormatUint(uint64(parent), 10),
		Value:     fmt.Sprintf("%d,%d,%d,%d", x, y, width, height),
	})
}

func (d *BrowserDock) Navigate(ctx context.Context, address string) (BrowserState, error) {
	if len(address) > 8192 {
		return BrowserState{}, errors.New("网址过长")
	}
	return d.call(ctx, workbench.DesktopRequest{Operation: "dock_navigate", URL: address})
}

func (d *BrowserDock) Move(ctx context.Context, action string) (BrowserState, error) {
	switch action {
	case "back", "forward", "reload", "stop":
		return d.call(ctx, workbench.DesktopRequest{Operation: "dock_" + action})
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

func (d *BrowserDock) ServiceShutdown() error {
	if d.host != nil {
		d.host.Close()
	}
	return nil
}
