package workbench

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFolderWorkspaceConversation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	folder, stateDir := t.TempDir(), t.TempDir()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Tools    []struct{ Function struct{ Name string } }
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		for _, tool := range request.Tools {
			if strings.HasPrefix(tool.Function.Name, "git_") {
				t.Errorf("folder workspace advertised Git tool %s", tool.Function.Name)
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch calls.Add(1) {
		case 1:
			if len(request.Messages) == 0 || !strings.Contains(request.Messages[0].Content, "directly to the selected folder") {
				t.Error("missing folder workspace instructions")
			}
			toolResponse(w, "call_write", "write_file", `{"path":"hello.md","content":"fixture ready\n"}`)
		case 2:
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Created.\"}}]}\n\ndata: [DONE]\n\n")
		case 3:
			last := request.Messages[len(request.Messages)-1]
			if last.Role != "user" || !strings.Contains(last.Content, "hello.md") || !strings.Contains(last.Content, "fixture ready") {
				t.Error("model did not receive the referenced file")
			}
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Read.\"}}]}\n\ndata: [DONE]\n\n")
		default:
			t.Error("unexpected model request")
		}
	}))
	defer provider.Close()

	service, err := New(stateDir, func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if chosen, err := service.ChooseRepository(); !chosen || err != nil {
		t.Fatalf("open empty folder: chosen=%t, err=%v", chosen, err)
	}
	if err := service.SaveModel("openai", "test-model", provider.URL, ""); err != nil {
		t.Fatal(err)
	}
	chat, err := service.NewChat()
	if err != nil || !chat.FolderWorkspace {
		t.Fatalf("create folder conversation: folder=%t, err=%v", chat.FolderWorkspace, err)
	}
	if path, err := service.WorktreePath(chat.ID); err != nil || path != folder {
		t.Fatalf("workspace path = %q, err = %v", path, err)
	}
	if err := service.SendQueuedMessage(chat.ID, "Write a file in this folder", "build", nil, "fixture-message"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(folder, "hello.md")); err != nil || string(data) != "fixture ready\n" {
		t.Fatalf("file in selected folder = %q, err = %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".git")); !os.IsNotExist(err) {
		t.Fatalf("unexpected Git metadata: %v", err)
	}
	thread := service.State().Chats[0]
	if thread.Branch != "" || !thread.Messages[0].Undoable || thread.RunState != "done" {
		t.Fatalf("unexpected folder conversation state: branch=%q undo=%t state=%q", thread.Branch, thread.Messages[0].Undoable, thread.RunState)
	}

	reopened, err := New(stateDir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := reopened.State()
	if !state.FolderWorkspace || len(state.Chats) != 1 || !state.Chats[0].FolderWorkspace {
		t.Fatal("folder workspace mode did not survive restart")
	}
	if err := reopened.SendQueuedMessage(chat.ID, "Write a file in this folder", "build", nil, "fixture-message"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || len(reopened.State().Chats[0].Messages) != len(state.Chats[0].Messages) {
		t.Fatal("retry of an accepted queued message produced a duplicate turn")
	}
	if paths, err := reopened.SearchFiles(chat.ID, "hello"); err != nil || !slices.Equal(paths, []string{"hello.md"}) {
		t.Fatalf("search in folder = %v, err = %v", paths, err)
	}
	if err := reopened.SendWithReferences(chat.ID, "Read the referenced file", "ask", []string{"hello.md"}); err != nil {
		t.Fatal(err)
	}
	turnID := thread.Messages[0].TurnID
	diff, err := reopened.FolderDiff(chat.ID, turnID, "hello.md")
	if err != nil || diff.BeforeExists || !diff.AfterExists || diff.After != "fixture ready\n" {
		t.Fatalf("saved folder diff = %+v, err = %v", diff, err)
	}
	if err := reopened.UndoFolderFiles(chat.ID, turnID, []string{"hello.md"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "hello.md")); !os.IsNotExist(err) {
		t.Fatalf("created file was not removed: %v", err)
	}
}

func TestFolderUndoLeavesSubsequentUserEditsAlone(t *testing.T) {
	folder := t.TempDir()
	service, err := New(t.TempDir(), func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := service.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	write := func(name, contents string) {
		t.Helper()
		if err := root.WriteFile(name, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("first.txt", "original")
	write("second.txt", "original")
	recorder := folderRecorder{root: root, changes: map[string]folderFileChange{}, skipped: map[string]bool{}}
	finish := recorder.observe([]string{"first.txt", "second.txt"})
	write("first.txt", "agent edit")
	write("second.txt", "agent edit")
	finish()
	const turn = "r_1234abcd"
	if files, err := recorder.save(folderCheckpointPath(service.root, chat.ID, turn)); err != nil || len(files) != 2 {
		t.Fatalf("save two edits: count=%d, err=%v", len(files), err)
	}
	write("second.txt", "user edit")
	preview, err := service.PreviewUndo(chat.ID, turn)
	if err != nil || !preview.Partial || len(preview.Files) != 2 || preview.Files[1].Block == "" {
		t.Fatalf("missing conflict: %+v, %v", preview, err)
	}
	if err := service.UndoFolderFiles(chat.ID, turn, []string{"first.txt", "second.txt"}); err == nil {
		t.Fatal("conflicting selection was accepted")
	}
	if err := service.UndoFolderFiles(chat.ID, turn, []string{"first.txt"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"first.txt": "original", "second.txt": "user edit"} {
		if data, err := root.ReadFile(name); err != nil || string(data) != want {
			t.Fatalf("%s = %q, want %q, err = %v", name, data, want, err)
		}
	}
}

func TestOpenFolderInsideRepository(t *testing.T) {
	parent := t.TempDir()
	if _, err := gitText(parent, "init"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(parent, "notes")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	service, err := New(t.TempDir(), func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if chosen, err := service.ChooseRepository(); !chosen || err != nil {
		t.Fatalf("open nested folder: chosen=%t, err=%v", chosen, err)
	}
	state := service.State()
	if state.Repository != folder || !state.FolderWorkspace {
		t.Fatalf("workspace = %q, folder mode = %t", state.Repository, state.FolderWorkspace)
	}
}
