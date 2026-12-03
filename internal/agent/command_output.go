package agent

import (
	"bytes"
	"os/exec"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Stringadmin/BoltCode/internal/subprocess"
)

type commandOutputBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (buffer *commandOutputBuffer) Write(data []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.data.Write(data)
}

func (buffer *commandOutputBuffer) tail(previous int, key string) ([]byte, int) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	data := buffer.data.Bytes()
	if len(data) == previous {
		return nil, previous
	}
	if start := len(data) - (8 << 10); start > 0 {
		// Keep any key spanning the cutoff intact so the desktop can redact it.
		if key != "" {
			first := max(0, start-len(key)+1)
			last := min(len(data), start+len(key)-1)
			if index := bytes.LastIndex(data[first:last], []byte(key)); index >= 0 && first+index < start {
				start = first + index
			}
		}
		for start < len(data) && !utf8.RuneStart(data[start]) {
			start++
		}
		return bytes.Clone(data[start:]), len(data)
	}
	return bytes.Clone(data), len(data)
}

// streamCommandOutput coalesces bursts on the caller's goroutine. The complete
// output remains available for the tool result even when a live update is skipped.
func streamCommandOutput(cmd *exec.Cmd, key string, observe func(string, time.Duration)) ([]byte, error) {
	output := &commandOutputBuffer{}
	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	started := time.Now()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	observe("", 0)
	updates := time.NewTicker(150 * time.Millisecond)
	defer updates.Stop()
	length := 0
	for {
		select {
		case err := <-done:
			return output.data.Bytes(), err
		case <-updates.C:
			tail, size := output.tail(length, key)
			if size != length {
				length = size
				observe(subprocess.CommandText(tail), time.Since(started))
			}
		}
	}
}
