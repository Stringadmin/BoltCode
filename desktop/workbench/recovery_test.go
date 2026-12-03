package workbench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Terminate our own worker without letting it finalize the conversation.
func TestColdResumeAfterCompletedEdit(t *testing.T) {
	if root := os.Getenv("BOLTCODE_TEST_CRASH_ROOT"); root != "" {
		endpoint := os.Getenv("BOLTCODE_TEST_CRASH_URL")
		s, err := New(root, func() (string, error) { return filepath.Join(root, "project"), nil }, func(event Event) {
			if event.Kind == "confirm" {
				response, err := http.Post(endpoint+"/confirming", "text/plain", nil)
				if err != nil {
					t.Fatal(err)
				}
				_ = response.Body.Close()
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.ChooseRepository(); err != nil {
			t.Fatal(err)
		}
		if err = s.SaveModel("openai", "fixture", endpoint, ""); err != nil {
			t.Fatal(err)
		}
		chat, err := s.NewChat()
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Send(chat.ID, "create a recovery marker", "build"); err != nil {
			t.Fatal(err)
		}
		t.Fatal("worker unexpectedly finished")
	}
	t.Run("between batches", func(t *testing.T) { verifyColdResumeAfterEdit(t, false) })
	t.Run("within a batch", func(t *testing.T) { verifyColdResumeAfterEdit(t, true) })
}

func verifyColdResumeAfterEdit(t *testing.T, withinBatch bool) {
	root := t.TempDir()
	repo := filepath.Join(root, "project")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	waiting := make(chan struct{})
	var calls atomic.Int32
	pending := 0
	if withinBatch {
		pending = 1
	}
	resumeCall := int32(4 - pending)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/confirming" {
			close(waiting)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch calls.Add(1) {
		case 1:
			toolResponse(w, "plan1", "todo_write", `{"todos":[{"content":"Write marker","status":"in_progress"}]}`)
		case 2:
			if withinBatch {
				delta := map[string]any{"tool_calls": []map[string]any{
					{"index": 0, "id": "write1", "type": "function", "function": map[string]string{
						"name": "write_file", "arguments": `{"path":"marker.txt","content":"saved"}`,
					}},
					{"index": 1, "id": "command1", "type": "function", "function": map[string]string{
						"name": "run_command", "arguments": `{"command":"echo should-not-run"}`,
					}},
				}}
				data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
				fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
			} else {
				toolResponse(w, "write1", "write_file", `{"path":"marker.txt","content":"saved"}`)
			}
		case resumeCall:
			for _, want := range []string{"create a recovery marker", "write1", "wrote marker.txt", "软件上次意外退出"} {
				if !strings.Contains(string(body), want) {
					t.Errorf("missing recovery context %q", want)
				}
			}
			if withinBatch && (!strings.Contains(string(body), `"tool_call_id":"command1"`) || !strings.Contains(string(body), "No confirmed result was saved")) {
				t.Error("unconfirmed call was not identified in the provider history")
			}
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"verified\"}}]}\n\ndata: [DONE]\n\n")
		default:
			if !withinBatch && calls.Load() == 3 {
				close(waiting)
				<-r.Context().Done()
			} else {
				t.Error("unexpected request")
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	worker := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestColdResumeAfterCompletedEdit$")
	worker.Env = append(os.Environ(), "BOLTCODE_TEST_CRASH_ROOT="+root, "BOLTCODE_TEST_CRASH_URL="+server.URL)
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if worker.ProcessState == nil {
			_ = worker.Process.Kill()
			_ = worker.Wait()
		}
	}()
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal("worker did not reach completed edit")
	}
	if err := worker.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = worker.Wait()
	s, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	chat := s.State().Chats[0]
	first := chat.Messages[0]
	if chat.RunState != "interrupted" || !first.Recovered || first.PendingTools != pending || !first.Undoable || len(first.Plan) != 1 || first.Plan[0].Status != "in_progress" {
		t.Fatalf("lost recovery metadata: %+v", first)
	}
	if diff, err := s.FolderDiff(chat.ID, first.TurnID, "marker.txt"); err != nil || diff.After != "saved" {
		t.Fatalf("lost file checkpoint: %+v, %v", diff, err)
	}
	if err := s.ResumeTask(chat.ID, "build"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != resumeCall || s.State().Chats[0].RunState != "done" {
		t.Fatal("did not finish resumed task")
	}
	if _, err := os.Stat(s.turnJournalPath(chat.ID)); !os.IsNotExist(err) {
		t.Fatal("stale active journal")
	}
}
