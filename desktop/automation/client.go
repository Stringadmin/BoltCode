package automation

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
	"github.com/Stringadmin/BoltCode/internal/subprocess"
)

type Client struct {
	assets fs.FS
	gate   chan struct{}
	mu     sync.Mutex
	worker *worker
	closed bool
}

type worker struct {
	input  io.WriteCloser
	output *bufio.Scanner
	cancel context.CancelFunc
	done   chan struct{}
	stop   sync.Once
}

type response struct {
	Value json.RawMessage `json:"value"`
	Error string          `json:"error"`
}

func New(assets fs.FS) *Client {
	return &Client{assets: assets, gate: make(chan struct{}, 1)}
}

func (c *Client) Call(ctx context.Context, request workbench.DesktopRequest) (json.RawMessage, error) {
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, err := c.current()
	if err != nil {
		return nil, err
	}
	type result struct {
		reply response
		err   error
	}
	replies := make(chan result, 1)
	go func() {
		if err := json.NewEncoder(w.input).Encode(request); err != nil {
			replies <- result{err: err}
			return
		}
		if !w.output.Scan() {
			err := w.output.Err()
			if err == nil {
				err = io.EOF
			}
			replies <- result{err: err}
			return
		}
		var reply response
		err := json.Unmarshal(w.output.Bytes(), &reply)
		replies <- result{reply: reply, err: err}
	}()
	select {
	case <-ctx.Done():
		w.shutdown(true)
		return nil, ctx.Err()
	case result := <-replies:
		if result.err != nil {
			w.shutdown(true)
			return nil, fmt.Errorf("桌面工具已断开：%w", result.err)
		}
		if result.reply.Error != "" {
			return nil, errors.New(result.reply.Error)
		}
		return result.reply.Value, nil
	}
}

func (c *Client) current() (*worker, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || runtime.GOOS != "windows" {
		return nil, errors.New("桌面工具仅在 Windows 桌面版提供")
	}
	if c.worker != nil {
		select {
		case <-c.worker.done:
		default:
			return c.worker, nil
		}
	}
	w, err := start(c.assets)
	if err == nil {
		c.worker = w
	}
	return w, err
}

func start(assets fs.FS) (*worker, error) {
	dir, err := os.MkdirTemp("", "BoltCode-Automation-")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	started := false
	defer func() {
		if !started {
			cancel()
			_ = os.RemoveAll(dir)
		}
	}()
	for _, name := range []string{"BoltCode.Automation.exe", "BoltCode.Automation.exe.config", "Microsoft.Web.WebView2.Core.dll", "Microsoft.Web.WebView2.WinForms.dll", "WebView2Loader.dll"} {
		data, err := fs.ReadFile(assets, name)
		if err != nil {
			return nil, fmt.Errorf("桌面组件未正确安装：%w", err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(name)), data, 0o600); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "BoltCode.Automation.exe"), filepath.Join(dir, "profile"), strconv.Itoa(os.Getpid()))
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	subprocess.HideConsole(cmd)
	subprocess.CancelCommandTree(cmd)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	started = true
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 256<<10)
	w := &worker{input: input, output: scanner, cancel: cancel, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		cancel()
		for attempt := 0; attempt < 4; attempt++ {
			if os.RemoveAll(dir) == nil {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		close(w.done)
	}()
	return w, nil
}

func (w *worker) shutdown(force bool) {
	if force {
		w.cancel()
	}
	w.stop.Do(func() {
		_ = w.input.Close()
		select {
		case <-w.done:
		case <-time.After(time.Second):
			w.cancel()
			<-w.done
		}
	})
}

func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	w := c.worker
	c.mu.Unlock()
	if w != nil {
		w.shutdown(false)
	}
}
