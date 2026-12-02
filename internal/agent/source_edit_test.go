package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sourceFixture(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

func readSourceFixture(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func callSourceTool(t *testing.T, a *Agent, name string, args any) ToolResult {
	t.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return a.ExecTool(ToolCall{ID: name, Name: name, Input: data})
}

func TestTextEditKeepsWindowsLineEndings(t *testing.T) {
	path := sourceFixture(t, "source.txt", "\ufeffheader\r\n\t原文\r\n\tvalue\r\nending\n")
	a := &Agent{ExecEnv: ExecEnv{Workdir: filepath.Dir(path)}}
	result := callSourceTool(t, a, "edit_file", map[string]string{
		"path": "source.txt", "old_string": "\t原文\n\tvalue", "new_string": "\tnew\n\textra\n\tvalue",
	})
	if result.IsError || readSourceFixture(t, path) != "\ufeffheader\r\n\tnew\r\n\textra\r\n\tvalue\r\nending\n" {
		t.Fatalf("edit = %+v", result)
	}
	if _, err := findSourceEdit("old\r\nx\nold\nx\n", "old\r\nx", "replacement"); err == nil {
		t.Fatal("a byte-exact match must not hide a second logical match")
	}
	if _, err := findSourceEdit("aaaa", "aaa", "b"); err == nil {
		t.Fatal("overlapping string occurrences must be ambiguous")
	}
}

func TestMultiEditValidatesOriginalSpansBeforeWriting(t *testing.T) {
	const original = "start\r\nmiddle\r\nlast\r\n"
	path := sourceFixture(t, "source.txt", original)
	a := &Agent{ExecEnv: ExecEnv{Workdir: filepath.Dir(path)}}
	multi := func(edits []map[string]string) ToolResult {
		return callSourceTool(t, a, "multi_edit", map[string]any{"path": "source.txt", "edits": edits})
	}
	left := map[string]string{"old_string": "start\nmiddle", "new_string": "first"}
	for _, old := range []string{"missing", "middle\nlast"} {
		res := multi([]map[string]string{left, {"old_string": old, "new_string": "second"}})
		if !res.IsError || readSourceFixture(t, path) != original {
			t.Fatalf("batch with %q partially wrote: %+v", old, res)
		}
	}
	res := multi([]map[string]string{{"old_string": "last", "new_string": "end\nadded"}, left})
	if res.IsError || readSourceFixture(t, path) != "first\r\nend\r\nadded\r\n" {
		t.Fatalf("valid disjoint edits: %+v", res)
	}
}

func TestGoFunctionEditBindsPathAndRevisionAndSupportsUndo(t *testing.T) {
	const source = "package sample\r\n\r\ntype Store[T any] struct{}\r\n\r\nfunc (s *Store[T]) Save(v T) T {\r\n\treturn v\r\n}\r\n\r\nfunc Other() {}\r\n"
	path := sourceFixture(t, "store.go", source)
	root := filepath.Dir(path)
	a := &Agent{ExecEnv: ExecEnv{Workdir: root}}
	read := callSourceTool(t, a, "read_go_function", map[string]string{"symbol": "Store.Save"})
	if read.IsError || !strings.Contains(read.Content, "Path: store.go\nSymbol: Store.Save") ||
		strings.Contains(read.Content, "func Other") {
		t.Fatalf("look up method: %+v", read)
	}
	revision := strings.SplitN(strings.SplitN(read.Content, "Revision: ", 2)[1], "\n", 2)[0]
	args := map[string]string{
		"path": "store.go", "symbol": "Store.Save", "revision": revision,
		"operation": "insert_start", "content": "\t_ = s",
	}
	if err := os.WriteFile(filepath.Join(root, "copy.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	args["path"] = "copy.go"
	res := callSourceTool(t, a, "edit_go_function", args)
	if !res.IsError || readSourceFixture(t, filepath.Join(root, "copy.go")) != source {
		t.Fatalf("same bytes under another name accepted: %+v", res)
	}
	args["path"] = "store.go"
	res = callSourceTool(t, a, "edit_go_function", args)
	want := strings.Replace(source, "\treturn v", "\t_ = s\r\n\treturn v", 1)
	if res.IsError || res.Diff == "" || readSourceFixture(t, path) != want {
		t.Fatalf("checked Go edit: %+v", res)
	}
	res = callSourceTool(t, a, "edit_go_function", args)
	if !res.IsError || !strings.Contains(res.Content, "revision changed") || readSourceFixture(t, path) != want {
		t.Fatalf("stale edit: %+v", res)
	}
	if _, err := a.undoLastCheckpoint(); err != nil || readSourceFixture(t, path) != source {
		t.Fatalf("undo checked Go edit: %v", err)
	}
	args["content"] = "}\nfunc Escaped() {"
	res = callSourceTool(t, a, "edit_go_function", args)
	if !res.IsError || readSourceFixture(t, path) != source {
		t.Fatalf("Go edit escaped its scope: %+v", res)
	}
	a.Mode = ModeAsk
	args["content"] = "\t_ = s"
	if res := callSourceTool(t, a, "edit_go_function", args); !res.IsError {
		t.Fatal("Ask mode performed a Go write")
	}
	if res := callSourceTool(t, a, "read_go_function", map[string]string{"path": "store.go", "symbol": "Save"}); res.IsError {
		t.Fatalf("Go read should be available in Ask mode: %+v", res)
	}
	if res := callSourceTool(t, a, "read_go_function", map[string]string{"symbol": "Save"}); !res.IsError || !strings.Contains(res.Content, "ambiguous") {
		t.Fatalf("ambiguous workspace lookup: %+v", res)
	}
}
