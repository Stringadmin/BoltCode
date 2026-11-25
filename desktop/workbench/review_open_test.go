package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReviewWarmCancelsAndWaitsOnClose(t *testing.T) {
	s := &Service{}
	s.mu.Lock()
	old, finishOld := s.startReviewWarm()
	current, finishCurrent := s.startReviewWarm()
	s.mu.Unlock()
	finishEarlier := sync.OnceFunc(finishOld)
	defer finishEarlier()
	finish := sync.OnceFunc(finishCurrent)
	defer finish()
	if old.Err() == nil || current.Err() != nil {
		t.Fatal("a new warm job must replace the earlier one")
	}
	closed := make(chan struct{})
	go func() {
		Close(s)
		close(closed)
	}()
	select {
	case <-current.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("closing the service did not cancel prewarming")
	}
	select {
	case <-closed:
		t.Fatal("close returned before the warm job finished")
	default:
	}
	finish()
	select {
	case <-closed:
		t.Fatal("close returned before the replaced job finished")
	default:
	}
	finishEarlier()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("service did not finish closing")
	}
	if _, err := s.ReviewSeed("c_0a012bbb"); err == nil || !strings.Contains(err.Error(), "预载") {
		t.Fatalf("closed service accepted a new warm request: %v", err)
	}
}

func TestOpenReviewReusesOnlyAnUnchangedSnapshot(t *testing.T) {
	repo := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := gitText(dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	write := func(dir, name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(repo, "init", "-b", "main")
	write(repo, "selected.txt", "before\n")
	git(repo, "add", "-A")
	git(repo, "-c", "user.name=BoltCode", "-c", "user.email=boltcode@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "fixture")

	service, err := New(t.TempDir(), func() (string, error) { return repo, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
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
	checkpoint, err := service.startCheckpoint(chat.ID, workdir)
	if err != nil {
		t.Fatal(err)
	}
	write(workdir, "first.txt", "added file\n")
	write(workdir, "selected.txt", "after1\n")
	if err := service.finishCheckpoint(thread, &checkpoint); err != nil {
		t.Fatal(err)
	}
	thread.Checkpoints = append(thread.Checkpoints, checkpoint)
	seed, err := service.ReviewSeed(chat.ID)
	if err != nil || seed.Token != "" || len(seed.Files) != 2 || !strings.Contains(seed.Patch, "+added file") {
		t.Fatalf("finished snapshot seed: %+v, %v", seed, err)
	}
	beforeIndex := git(workdir, "write-tree")

	first, err := service.OpenReview(chat.ID, "selected.txt")
	if err != nil || len(first.Files) != 2 || first.Selected != "selected.txt" ||
		first.PatchError != "" || !strings.Contains(first.Patch, "+after1") {
		t.Fatalf("initial list and patch: %+v, %v", first, err)
	}
	reopened, err := service.OpenReview(chat.ID, "selected.txt")
	if err != nil || reopened.Token != first.Token || reopened.Patch != first.Patch {
		t.Fatalf("unchanged review did not reuse snapshot: %+v, %v", reopened, err)
	}
	if git(workdir, "write-tree") != beforeIndex {
		t.Fatal("review changed the real Git index")
	}

	// Keep the same size and modification time to catch content changes that
	// a timestamp-only refresh would miss.
	path := filepath.Join(workdir, "selected.txt")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	write(workdir, "selected.txt", "after2\n")
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := service.Merge(chat.ID, first.Token); err == nil {
		t.Fatal("merge accepted a stale review")
	}
	updated, err := service.OpenReview(chat.ID, "selected.txt")
	if err != nil || updated.Token == first.Token || !strings.Contains(updated.Patch, "+after2") {
		t.Fatalf("edit with preserved timestamp did not invalidate cache: %+v, %v", updated, err)
	}
	if _, err := service.Diff(chat.ID, first.Token, "selected.txt"); err == nil {
		t.Fatal("stale token still read a patch")
	}
	if err := os.Remove(filepath.Join(workdir, "first.txt")); err != nil {
		t.Fatal(err)
	}
	seed, err = service.ReviewSeed(chat.ID)
	if err != nil || seed.Token != "" || len(seed.Files) != 2 {
		t.Fatalf("pending snapshot should remain explicitly read-only: %+v, %v", seed, err)
	}
	fallback, err := service.OpenReview(chat.ID, "first.txt")
	if err != nil || fallback.Selected != "selected.txt" || fallback.PatchError != "" {
		t.Fatalf("missing selection did not fall back to current files: %+v, %v", fallback, err)
	}
}
