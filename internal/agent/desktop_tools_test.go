package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDesktopToolMenuAcrossRequests(t *testing.T) {
	menus := make(chan []string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Tools []struct{ Function struct{ Name string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		var names []string
		for _, tool := range payload.Tools {
			names = append(names, tool.Function.Name)
		}
		menus <- names
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	a := &Agent{Config: Config{Provider: "openai", BaseURL: server.URL, Model: "fixture"}, Stats: NewStats(), structuredTurn: true, UIMode: true, TerminalFirst: true}
	menu := func() []string {
		t.Helper()
		if _, _, err := a.callAPI("test"); err != nil {
			t.Fatal(err)
		}
		return <-menus
	}
	if names := menu(); !slices.Equal(names, []string{"run_command"}) {
		t.Fatalf("first menu = %v", names)
	}
	a.Stats.Rounds++
	a.skipRedundantMemory = true
	if names := menu(); slices.Contains(names, "update_memory") || !slices.Contains(names, "read_file") {
		t.Fatalf("duplicate follow-up = %v", names)
	}
	if names := menu(); !slices.Contains(names, "update_memory") || !slices.Contains(names, "run_command") {
		t.Fatalf("normal follow-up = %v", names)
	}
	a.Stats.Rounds = 0
	for _, mode := range []Mode{ModeAsk, ModePlan} {
		a.Mode = mode
		if names := menu(); slices.Contains(names, "run_command") || !slices.Contains(names, "read_file") {
			t.Fatalf("%s first menu = %v", mode, names)
		}
	}
}

func TestRepeatedMemoryWritePreservesNoteAndDecisionHistory(t *testing.T) {
	a := &Agent{MemoryFile: filepath.Join(t.TempDir(), "memory.json"), structuredTurn: true}
	write := func(key, value string) {
		t.Helper()
		if msg, failed := a.toolUpdateMemory(key, value); failed {
			t.Fatal(msg)
		}
	}
	snapshot := func() []byte {
		t.Helper()
		data, err := os.ReadFile(a.MemoryFile)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	write("decision", "tests: focused")
	write("preference", "concise")
	write("decision", "language: Go")
	original := snapshot()
	for _, note := range [][2]string{{"decision", "tests: focused"}, {"preference", "concise"}} {
		a.skipRedundantMemory = false
		write(note[0], note[1])
		if !a.skipRedundantMemory || !bytes.Equal(original, snapshot()) {
			t.Fatalf("duplicate changed memory or failed to signal a no-op: %v", note)
		}
	}
	write("decision", "tests: all")
	write("decision", "tests: focused")
	mem := a.LoadMemory()
	if len(mem.Decisions) != 4 || mem.Decisions[2].Choice != "all" || mem.Decisions[3].Choice != "focused" || !slices.Equal(mem.Preferences, []string{"concise"}) {
		t.Fatalf("unexpected history: %+v", mem)
	}
	date, err := time.ParseInLocation("2006-01-02", mem.Decisions[0].Date, time.Local)
	if err != nil || time.Since(date) > 48*time.Hour || date.After(time.Now()) {
		t.Fatalf("invalid first decision date %q", mem.Decisions[0].Date)
	}
}
