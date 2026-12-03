package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStreamCommandOutputBeforeCompletion(t *testing.T) {
	if path := os.Getenv("BOLTCODE_TEST_RELEASE_COMMAND"); path != "" {
		fmt.Fprintln(os.Stdout, "building")
		fmt.Fprintln(os.Stderr, "checking")
		for {
			if _, err := os.Stat(path); err == nil {
				fmt.Fprintln(os.Stdout, "finished")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	path := filepath.Join(t.TempDir(), "release")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStreamCommandOutputBeforeCompletion$")
	cmd.Env = append(os.Environ(), "BOLTCODE_TEST_RELEASE_COMMAND="+path)
	var snapshots []string
	var releaseErr error
	out, err := streamCommandOutput(cmd, "", func(snapshot string, _ time.Duration) {
		snapshots = append(snapshots, snapshot)
		if strings.Contains(snapshot, "building") && strings.Contains(snapshot, "checking") {
			releaseErr = os.WriteFile(path, nil, 0o600)
		}
	})
	if err != nil || releaseErr != nil || len(snapshots) < 2 || snapshots[0] != "" || !strings.Contains(string(out), "building\nchecking\nfinished") {
		t.Fatalf("snapshots = %q, final = %q, run error = %v, release error = %v", snapshots, out, err, releaseErr)
	}
}

func TestCommandOutputTailKeepsCredentialAtCutoff(t *testing.T) {
	var buffer commandOutputBuffer
	const key = "sample-key"
	input := "discarded-" + key + strings.Repeat(".", (8<<10)-4) + "end"
	_, _ = buffer.Write([]byte(input))
	tail, size := buffer.tail(0, key)
	if size != len(input) || !strings.HasPrefix(string(tail), key) || !strings.HasSuffix(string(tail), "end") {
		t.Fatalf("tail size = %d, snapshot size = %d, first bytes = %q", len(tail), size, tail[:min(20, len(tail))])
	}
	if repeated, _ := buffer.tail(size, key); repeated != nil {
		t.Fatal("unchanged output should not produce another snapshot")
	}
}
