package workbench

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkReviewAndUndo(b *testing.B) {
	repo, data := b.TempDir(), b.TempDir()
	git := func(args ...string) {
		b.Helper()
		if _, err := gitText(repo, args...); err != nil {
			b.Fatal(err)
		}
	}
	write := func(dir string, number int) {
		b.Helper()
		file := filepath.Join(dir, fmt.Sprintf("file-%03d.txt", number))
		if err := os.WriteFile(file, []byte(fmt.Sprintf("fixture %d at %s\n", number, dir)), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	git("init", "-b", "main")
	for i := range 240 {
		write(repo, i)
	}
	git("add", "-A")
	git("-c", "user.name=BoltCode", "-c", "user.email=boltcode@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "fixture")
	s, err := New(data, func() (string, error) { return repo, nil }, nil)
	if err != nil {
		b.Fatal(err)
	}
	if opened, err := s.ChooseRepository(); err != nil || !opened {
		b.Fatalf("open repo: %v", err)
	}
	chat, err := s.NewChat()
	if err != nil {
		b.Fatal(err)
	}
	thread, err := s.chat(chat.ID)
	if err != nil {
		b.Fatal(err)
	}
	workdir, err := s.ensureWorktree(thread)
	if err != nil {
		b.Fatal(err)
	}
	checkpoint, err := s.startCheckpoint(chat.ID, workdir)
	if err != nil {
		b.Fatal(err)
	}
	for _, i := range []int{0, 1, 2, 3, 240} {
		write(workdir, i)
	}
	if err := s.finishCheckpoint(thread, &checkpoint); err != nil {
		b.Fatal(err)
	}
	thread.Checkpoints = []roundCheckpoint{checkpoint}
	b.Run("FinishedReviewListAndDiff", func(b *testing.B) {
		for b.Loop() {
			if view, err := s.ReviewSeed(chat.ID); err != nil || len(view.Files) != 5 || view.Patch == "" {
				b.Fatalf("preview review: %d files, %v", len(view.Files), err)
			}
		}
	})
	b.Run("ReviewList", func(b *testing.B) {
		for b.Loop() {
			s.review = nil
			if view, err := s.Review(chat.ID); err != nil || len(view.Files) != 5 {
				b.Fatalf("review %d files: %v", len(view.Files), err)
			}
		}
	})
	b.Run("ReviewWithDiff", func(b *testing.B) {
		for b.Loop() {
			s.review = nil
			if view, err := s.OpenReview(chat.ID, ""); err != nil || len(view.Files) != 5 || view.Patch == "" {
				b.Fatalf("review with patch: %d files, %v", len(view.Files), err)
			}
		}
	})
	b.Run("UndoLivePreview", func(b *testing.B) {
		for b.Loop() {
			if view, err := s.PreviewUndo(chat.ID, checkpoint.ID); err != nil || !view.Allowed || len(view.Files) != 5 {
				b.Fatalf("preview undo: %d files, %v", len(view.Files), err)
			}
		}
	})
	b.Run("UndoFileList", func(b *testing.B) {
		for b.Loop() {
			if view, err := s.UndoFileList(chat.ID, checkpoint.ID); err != nil || view.Allowed || len(view.Files) != 5 {
				b.Fatalf("undo file list: %d files, %v", len(view.Files), err)
			}
		}
	})
}
