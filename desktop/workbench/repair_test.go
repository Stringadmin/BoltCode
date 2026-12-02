package workbench

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRepairComparisonReplaysTheSameCheckOnEachSnapshot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo, root := t.TempDir(), t.TempDir()
	for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "BoltCode"}, {"config", "user.email", "boltcode@example.invalid"}, {"config", "commit.gpgsign", "false"}} {
		if _, err := gitText(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "behavior.txt"), []byte("broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "behavior.txt"}, {"commit", "-m", "fixture"}} {
		if _, err := gitText(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	var modelCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		switch modelCalls.Add(1) {
		case 1:
			toolResponse(w, "fix_behavior", "write_file", `{"path":"behavior.txt","content":"fixed\n"}`)
			return
		case 3:
			toolResponse(w, "write_note", "write_file", `{"path":"note.txt","content":"separate build\n"}`)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Fixed\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer provider.Close()

	events := make(chan Event, 4)
	started := make(chan Event, 2)
	record := func(event Event) {
		if event.Kind == "checks_finished" {
			events <- event
		}
		if event.Kind == "checks_started" {
			started <- event
		}
	}
	await := func(substring string) {
		t.Helper()
		select {
		case event := <-events:
			if event.Failed || !strings.Contains(event.Text, substring) {
				t.Fatalf("unexpected completion: %+v", event)
			}
		case <-time.After(12 * time.Second):
			t.Fatal("comparison did not finish")
		}
	}
	checkCommand := "grep -q '^fixed$' behavior.txt || { echo EXPECTED_FAILURE; exit 7; }"
	if runtime.GOOS == "windows" {
		checkCommand = "findstr /x fixed behavior.txt || (echo EXPECTED_FAILURE & exit /b 7)"
	}
	service, err := New(root, func() (string, error) { return repo, nil }, record)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(service)
	if opened, err := service.ChooseRepository(); !opened || err != nil {
		t.Fatalf("open repo: %v", err)
	}
	if err := service.SaveModel("openai", "fixture", provider.URL, ""); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveProjectChecks(repo, ProjectChecks{Build: "echo fixture prepared", Test: checkCommand}); err != nil {
		t.Fatal(err)
	}
	chat, err := service.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Send(chat.ID, "Fix the fixture problem", "build"); err != nil {
		t.Fatal(err)
	}
	view, err := service.ReadRepairComparison(chat.ID, "")
	if err != nil || len(view.Turns) != 1 || view.Selected == "" {
		t.Fatalf("missing turn for comparison: %+v, %v", view, err)
	}
	turn := view.Selected
	if card, ok := service.State().Chats[0].RepairTurns[turn]; !ok || card.Summary != "" {
		t.Fatalf("new turn missing in transcript state: %+v", service.State().Chats[0].RepairTurns)
	}
	if err := service.Send(chat.ID, "Write a separate note", "build"); err != nil {
		t.Fatal(err)
	}
	latest, err := service.ReadRepairComparison(chat.ID, "")
	if err != nil || len(latest.Turns) != 2 || latest.Selected == turn {
		t.Fatalf("latest comparison should select the second turn: %+v, %v", latest, err)
	}
	explicit, err := service.ReadRepairComparison(chat.ID, turn)
	if err != nil || explicit.Selected != turn {
		t.Fatalf("the transcript entry should select its own turn: %+v, %v", explicit, err)
	}
	if err := service.StartRepairComparison(chat.ID, turn, "EXPECTED_FAILURE", false); err != nil {
		t.Fatal(err)
	}
	if event := <-started; event.RepairTurn != turn {
		t.Fatalf("wrong running turn in event: %+v", event)
	}
	await("改前复现 · 改后通过")
	view, err = service.ReadRepairComparison(chat.ID, turn)
	if err != nil || view.Evidence == nil {
		t.Fatalf("missing evidence: %+v, %v", view, err)
	}
	proof := view.Evidence
	if proof.Status != "confirmed" || proof.Before.Tree == proof.After.Tree ||
		proof.Before.Test == nil || proof.Before.Test.ExitCode == nil || *proof.Before.Test.ExitCode != 7 ||
		proof.After.Test == nil || proof.After.Test.ExitCode == nil || *proof.After.Test.ExitCode != 0 ||
		proof.Before.Preparation == nil || proof.After.Preparation == nil {
		t.Fatalf("incorrect comparison results: %+v", proof)
	}
	cards := service.State().Chats[0].RepairTurns
	if cards[turn].Status != proof.Status || cards[turn].Summary != proof.Summary || cards[latest.Selected].Summary != "" {
		t.Fatalf("comparison summary belongs to the wrong turn: %+v", cards)
	}
	workdir := service.worktree(chat.ID)
	if data, err := os.ReadFile(filepath.Join(workdir, "behavior.txt")); err != nil || strings.TrimSpace(string(data)) != "fixed" {
		t.Fatalf("comparison changed the live worktree: %q, %v", data, err)
	}

	reopened, err := New(root, nil, record)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(reopened)
	if saved := reopened.State().Chats[0].RepairTurns[turn]; saved.Summary != proof.Summary {
		t.Fatalf("transcript lost the saved summary after restart: %+v", saved)
	}
	if err := reopened.SaveProjectChecks(repo, ProjectChecks{Test: "echo different"}); err != nil {
		t.Fatal(err)
	}
	if err := reopened.StartRepairComparison(chat.ID, turn, "", true); err != nil {
		t.Fatal(err)
	}
	await("改前复现 · 改后通过")
	replayed, err := reopened.ReadRepairComparison(chat.ID, turn)
	if err != nil || replayed.Evidence == nil || replayed.Evidence.Command != checkCommand ||
		replayed.Evidence.Build != proof.Build || replayed.Evidence.ExpectedFailure != proof.ExpectedFailure ||
		!replayed.Evidence.After.Test.FinishedAt.After(proof.After.Test.FinishedAt) {
		t.Fatalf("replay did not execute the saved evidence: %+v, %v", replayed, err)
	}
	if modelCalls.Load() != 4 {
		t.Fatal("comparison made unexpected model calls")
	}
}

func TestRepairComparisonRequiresTheExpectedFailure(t *testing.T) {
	result := RepairComparison{
		ExpectedFailure: "specific assertion",
		Before:          RepairSide{Test: &CheckResult{Status: "failed", Output: "dependency missing"}},
		After:           RepairSide{Test: &CheckResult{Status: "passed"}},
	}
	result.summarize()
	if result.Status != "unconfirmed" {
		t.Fatalf("unrelated failure confirmed the repair: %s", result.Status)
	}
	result.Before.Test.Status = "timeout"
	result.summarize()
	if result.Status != "incomplete" {
		t.Fatalf("timeout treated as a regression failure: %s", result.Status)
	}
}
