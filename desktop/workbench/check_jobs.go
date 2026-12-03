package workbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const backgroundCheckTimeout = 15 * time.Minute

type verificationMode int

const (
	configuredChecks verificationMode = iota
	affectedGoChecks
	fullGoChecks
)

// StartChecks starts one background run for the reviewed snapshot. Repeated
// requests while it is running join that run.
func (s *Service) StartChecks(id, token string) (Verification, error) {
	return s.startBackgroundChecks(id, token, configuredChecks)
}

func (s *Service) StartGoChecks(id, token string, full bool) (Verification, error) {
	mode := affectedGoChecks
	if full {
		mode = fullGoChecks
	}
	return s.startBackgroundChecks(id, token, mode)
}

func (s *Service) startBackgroundChecks(id, token string, mode verificationMode) (Verification, error) {
	s.mu.Lock()
	if current := s.checking; current != nil && current.background && current.review != nil && current.mode == mode && current.chatID == id && current.review.Token == token {
		thread, err := s.chat(id)
		if err != nil {
			s.mu.Unlock()
			return Verification{}, err
		}
		status := s.verification(thread, current.review, current.review)
		s.mu.Unlock()
		return status, nil
	}
	run, review, checks, key, err := s.beginVerification(id, token, mode)
	if err != nil {
		s.mu.Unlock()
		return Verification{}, err
	}
	thread, _ := s.chat(id)
	repo := thread.Repository
	ctx, cancel := context.WithCancel(context.Background())
	run.cancel, run.background, run.review = cancel, true, review
	run.checkID = ""
	s.checking = run
	status := s.verification(thread, review, review)
	s.mu.Unlock()
	s.publish(Event{ChatID: id, Kind: "checks_started", Background: true, CheckRunID: run.id})
	go s.runBackgroundChecks(ctx, run, review, repo, checks, key)
	return status, nil
}

func (s *Service) runBackgroundChecks(ctx context.Context, run *verificationRun, review *snapshot, repo string, checks []CheckState, key string) {
	defer close(run.done)
	defer run.cancel()

	passed, failed := 0, 0
	var runErr error
	root, workdir, err := s.prepareCheckSnapshot(repo, review)
	if err == nil {
		if run.mode == configuredChecks {
			passed, failed, runErr = s.verifySnapshot(ctx, run, review, workdir, checks, key)
		} else {
			passed, failed, runErr = s.verifyGoSnapshot(ctx, run, review, workdir, checks, key)
		}
	} else {
		runErr = err
	}
	runErr = errors.Join(runErr, removeCheckSnapshot(root, workdir))
	label := fmt.Sprintf("快照验证完成 · %d 项通过", passed)
	switch {
	case runErr != nil:
		label = "后台验证出错 · " + redact(runErr.Error(), key)
	case ctx.Err() != nil:
		label = "已停止后台验证"
	case failed > 0:
		label = fmt.Sprintf("快照验证完成 · %d 项通过 · %d 项未通过", passed, failed)
	}
	s.mu.Lock()
	s.checking = nil
	s.mu.Unlock()
	s.publish(Event{ChatID: run.chatID, Kind: "checks_finished", CheckRunID: run.id, Background: true, Text: label, Failed: failed > 0 || runErr != nil})
}

func removeCheckSnapshot(root *os.Root, workdir string) error {
	if root == nil {
		return nil
	}
	err := root.RemoveAll(filepath.Base(workdir))
	_ = root.Close()
	if err != nil {
		return fmt.Errorf("无法清理验证副本: %w", err)
	}
	return nil
}

func (s *Service) verifySnapshot(ctx context.Context, run *verificationRun, review *snapshot, workdir string, checks []CheckState, key string) (passed int, failed int, err error) {
	buildFailed := false
	for _, check := range checks {
		if ctx.Err() != nil {
			break
		}
		s.mu.Lock()
		run.checkID = check.ID
		s.mu.Unlock()
		result := CheckResult{Command: check.Command, Status: "blocked", FinishedAt: time.Now(), Output: "构建未通过，检查未执行。"}
		var changed bool
		if !buildFailed {
			result = runProjectCheck(ctx, workdir, check.Command, key, check.timeout(backgroundCheckTimeout))
			if ctx.Err() == nil {
				changed, err = s.checkSnapshotChanged(workdir, review)
			}
		}
		s.mu.Lock()
		thread, lookupErr := s.chat(run.chatID)
		if lookupErr == nil {
			lookupErr = s.saveCheckResult(thread, savedCheck{ID: check.ID, RunID: run.id, Snapshot: review.checkSnapshot(), Changed: changed || err != nil, Result: result})
		}
		run.checkID = ""
		s.mu.Unlock()
		if err != nil || lookupErr != nil {
			return passed, failed, errors.Join(err, lookupErr)
		}
		s.publish(Event{ChatID: run.chatID, Kind: "checks_progress", CheckRunID: run.id, Background: true})
		if changed {
			return passed, failed, errors.New("检查修改了快照中的源文件 · 后续检查已停止")
		}
		if result.Status == "passed" {
			passed++
		} else if result.Status != "cancelled" && result.Status != "blocked" {
			failed++
			buildFailed = check.ID == "build"
		}
	}
	return passed, failed, nil
}

// prepareCheckSnapshot materializes the reviewed tree in a private repository
// with a separate index. Its baseline is the original task HEAD.
func (s *Service) prepareCheckSnapshot(repo string, review *snapshot) (*os.Root, string, error) {
	objects, err := gitText(repo, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return nil, "", err
	}
	format, err := gitText(repo, "rev-parse", "--show-object-format")
	if err != nil {
		return nil, "", err
	}
	base := filepath.Join(s.root, "verification")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, "", err
	}
	workdir, err := os.MkdirTemp(base, "snapshot-")
	if err != nil {
		_ = root.Close()
		return nil, "", err
	}
	if _, err := gitText(workdir, "init", "--quiet", "--template=", "--object-format="+format); err != nil {
		return root, workdir, err
	}
	alternates := filepath.Join(workdir, ".git", "objects", "info", "alternates")
	if err := os.WriteFile(alternates, []byte(filepath.ToSlash(objects)+"\n"), 0o600); err != nil {
		return root, workdir, err
	}
	if _, err := gitText(workdir, "update-ref", "--no-deref", "HEAD", review.head); err != nil {
		return root, workdir, err
	}
	if _, err := gitText(workdir, "read-tree", review.head); err != nil {
		return root, workdir, err
	}
	index := filepath.Join(workdir, ".git", "snapshot-index")
	if _, err := runGit(workdir, index, "read-tree", review.tree); err != nil {
		return root, workdir, err
	}
	if _, err := runGit(workdir, index, "checkout-index", "--all"); err != nil {
		return root, workdir, err
	}
	changed, err := s.checkSnapshotChanged(workdir, review)
	if err == nil && changed {
		err = errors.New("无法准确还原 Git 检查快照")
	}
	return root, workdir, err
}

func (s *Service) checkSnapshotChanged(workdir string, review *snapshot) (bool, error) {
	head, err := gitText(workdir, "rev-parse", "HEAD")
	if err != nil || head != review.head {
		return head != review.head, err
	}
	tree, err := s.worktreeTree(workdir, head)
	return tree != review.tree, err
}
