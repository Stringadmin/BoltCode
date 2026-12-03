package workbench

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestGoScopeIncludesTestAndTransitiveDependents(t *testing.T) {
	root := t.TempDir()
	var graph bytes.Buffer
	packages := []goPackage{
		{ImportPath: "alpha", Dir: filepath.Join(root, "alpha")},
		{ImportPath: "beta", Dir: filepath.Join(root, "beta"), XTestImports: []string{"alpha"}},
		{ImportPath: "gamma", Dir: filepath.Join(root, "gamma"), Imports: []string{"beta"}},
		{ImportPath: "embed", Dir: root, TestEmbedFiles: []string{"alpha/change.go"}},
		{ImportPath: "unrelated", Dir: filepath.Join(root, "unrelated")},
	}
	for _, pkg := range packages {
		if err := json.NewEncoder(&graph).Encode(pkg); err != nil {
			t.Fatal(err)
		}
	}
	data := graph.Bytes()
	scope := selectGoPackages(root, []ReviewFile{{Path: "alpha/change.go"}}, bytes.NewReader(data))
	if scope.Mode != "affected" || !reflect.DeepEqual(scope.Packages, []string{"alpha", "beta", "embed", "gamma"}) {
		t.Fatalf("scope = %+v", scope)
	}
	if fallback := selectGoPackages(root, []ReviewFile{{Path: "deleted/change.go"}}, bytes.NewReader(data)); fallback.Mode != "full" {
		t.Fatalf("unmapped path should fall back: %+v", fallback)
	}
}

func TestGoCheckRunsAffectedAndFullFrozenSnapshots(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("Go CLI required for real verification")
	}
	repo, root := t.TempDir(), t.TempDir()
	files := map[string]string{
		"go.mod":                    "module example.invalid/verify\n\ngo 1.23.0\n",
		"feature/feature.go":        "package feature\n\nfunc Number() int { return 1 }\n",
		"feature/feature_test.go":   "package feature\nimport \"testing\"\nfunc TestNumber(t *testing.T) { if Number() < 1 { t.Fatal(Number()) } }\n",
		"consumer/consumer.go":      "package consumer\n\nimport \"example.invalid/verify/feature\"\n\nvar Number = feature.Number()\n",
		"consumer/consumer_test.go": "package consumer\nimport \"testing\"\nfunc TestNumber(t *testing.T) { if Number < 1 { t.Fatal(Number) } }\n",
		"other/other_test.go":       "package other\n\nimport (\"testing\"; \"time\")\n\nfunc TestUnrelated(t *testing.T) { time.Sleep(1200*time.Millisecond) }\n",
	}
	for name, contents := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		writeReplayFile(t, repo, name, []byte(contents))
	}
	for _, args := range [][]string{
		{"init", "-b", "main"}, {"add", "-A"},
		{"-c", "user.name=BoltCode", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "fixture"},
	} {
		if _, err := gitText(repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Warm compilation for both modes before comparing their real test runs.
	if output, err := goCheckCommand(t.Context(), repo, "", "test", "-run", "^$", "./...").CombinedOutput(); err != nil {
		t.Fatalf("could not warm fixture compilation: %v\n%s", err, output)
	}
	done := make(chan Event, 2)
	service, err := New(root, func() (string, error) { return repo, nil }, func(event Event) {
		if event.Kind == "checks_finished" {
			done <- event
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer Close(service)
	if opened, err := service.ChooseRepository(); err != nil || !opened {
		t.Fatalf("open repository: %v", err)
	}
	chat, err := service.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	thread, err := service.chat(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	workdir, err := service.ensureWorktree(thread)
	if err != nil {
		t.Fatal(err)
	}
	writeReplayFile(t, workdir, "feature/feature.go", []byte(strings.Replace(files["feature/feature.go"], "return 1", "return 2", 1)))
	review, err := service.Review(chat.ID)
	if err != nil || !review.Verification.GoAvailable {
		t.Fatalf("Go validation missing: %+v, %v", review.Verification, err)
	}
	verify := func(full bool) (*CheckState, time.Duration) {
		t.Helper()
		startedAt := time.Now()
		started, err := service.StartGoChecks(chat.ID, review.Token, full)
		if err != nil || !started.Running || !started.Background || started.GoCheck == nil {
			t.Fatalf("start Go verification: %+v, %v", started, err)
		}
		select {
		case event := <-done:
			if event.Failed {
				t.Fatal(event.Text)
			}
		case <-time.After(60 * time.Second):
			t.Fatal("Go verification did not complete")
		}
		elapsed := time.Since(startedAt)
		status, err := service.CheckStatus(chat.ID, review.Token)
		if err != nil || status.GoCheck == nil || status.GoCheck.Status != "passed" || status.GoCheck.Result == nil || len(status.Checks) != 0 {
			t.Fatalf("Go verdict was not kept separate from configured checks: %+v, %v", status, err)
		}
		return status.GoCheck, elapsed
	}
	selected, selectedElapsed := verify(false)
	if selected.GoScope.Mode != "affected" || !reflect.DeepEqual(selected.GoScope.Packages, []string{"example.invalid/verify/consumer", "example.invalid/verify/feature"}) || strings.Contains(selected.Result.Output, "verify/other") {
		t.Fatalf("wrong affected scope: %+v\n%s", selected.GoScope, selected.Result.Output)
	}
	full, fullElapsed := verify(true)
	if full.GoScope.Mode != "full" || !strings.Contains(full.Result.Output, "verify/other") {
		t.Fatalf("wrong full scope: %+v\n%s", full.GoScope, full.Result.Output)
	}
	t.Logf("same snapshot, affected analysis %d ms/test %d ms/total %d ms, full test %d ms/total %d ms",
		selected.GoScope.AnalysisMS, selected.Result.DurationMS, selectedElapsed.Milliseconds(), full.Result.DurationMS, fullElapsed.Milliseconds())
	if scope := planGoChecks(t.Context(), workdir, []ReviewFile{{Path: "go.sum"}}, "", false); scope.Mode != "full" || scope.Reason == "" {
		t.Fatalf("dependency changes did not fall back: %+v", scope)
	}
	if err := os.Mkdir(filepath.Join(workdir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeReplayFile(t, workdir, "nested/go.mod", []byte("module example.invalid/nested\n\ngo 1.23.0\n"))
	if scope := planGoChecks(t.Context(), workdir, []ReviewFile{{Path: "nested/feature.go"}}, "", false); scope.Mode != "project" {
		t.Fatalf("nested module must use configured project verification: %+v", scope)
	}
}
