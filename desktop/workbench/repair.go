package workbench

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Stringadmin/BoltCode/internal/idgen"
)

type RepairSide struct {
	Tree        string       `json:"tree"`
	Preparation *CheckResult `json:"preparation,omitempty"`
	Test        *CheckResult `json:"test,omitempty"`
	Error       string       `json:"error,omitempty"`
}

type RepairComparison struct {
	TurnID          string     `json:"turnId"`
	Command         string     `json:"command"`
	Build           string     `json:"build,omitempty"`
	ExpectedFailure string     `json:"expectedFailure,omitempty"`
	Before          RepairSide `json:"before"`
	After           RepairSide `json:"after"`
	Status          string     `json:"status"`
	Summary         string     `json:"summary"`
}

type RepairTurn struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type RepairTurnStatus struct {
	Status  string `json:"status,omitempty"`
	Summary string `json:"summary,omitempty"`
}

func (thread *storedChat) repairTurnStatuses() map[string]RepairTurnStatus {
	if thread.FolderWorkspace || thread.Start == "" {
		return nil
	}
	turns := make(map[string]RepairTurnStatus)
	for _, checkpoint := range thread.Checkpoints {
		if checkpoint.Before != "" && checkpoint.After != "" {
			turns[checkpoint.ID] = RepairTurnStatus{}
		}
	}
	for _, saved := range thread.RepairComparisons {
		if _, ok := turns[saved.TurnID]; ok {
			turns[saved.TurnID] = RepairTurnStatus{Status: saved.Status, Summary: saved.Summary}
		}
	}
	return turns
}

type RepairView struct {
	Turns    []RepairTurn      `json:"turns"`
	Selected string            `json:"selected"`
	Command  string            `json:"command"`
	Build    string            `json:"build,omitempty"`
	Running  string            `json:"running"`
	Evidence *RepairComparison `json:"evidence,omitempty"`
}

func (s *Service) ReadRepairComparison(id, turnID string) (RepairView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(id)
	if err != nil {
		return RepairView{}, err
	}
	checks := s.projectChecks()
	view := RepairView{Turns: []RepairTurn{}, Selected: turnID, Command: checks.Test, Build: checks.Build}
	if run := s.checking; run != nil && run.chatID == id {
		view.Running = run.repairTurn
		if view.Selected == "" {
			view.Selected = view.Running
		}
	}
	for _, checkpoint := range slices.Backward(thread.Checkpoints) {
		if checkpoint.Before == "" || checkpoint.After == "" {
			continue
		}
		title := "构建回合"
		if index := slices.IndexFunc(thread.Messages, func(message Message) bool { return message.TurnID == checkpoint.ID }); index >= 0 {
			if message := thread.Messages[index]; message.Continuation {
				title = "续跑回合"
			} else if text := strings.Join(strings.Fields(message.Text), " "); text != "" {
				runes := []rune(text)
				if len(runes) > 64 {
					runes = append(runes[:64], '…')
				}
				title = string(runes)
			}
		}
		view.Turns = append(view.Turns, RepairTurn{ID: checkpoint.ID, Title: title})
	}
	if view.Selected == "" && len(view.Turns) > 0 {
		view.Selected = view.Turns[0].ID
	}
	if turnID != "" && !slices.ContainsFunc(view.Turns, func(turn RepairTurn) bool { return turn.ID == turnID }) {
		return RepairView{}, errors.New("此轮缺少改前或改后快照")
	}
	for _, saved := range thread.RepairComparisons {
		if saved.TurnID == view.Selected {
			view.Evidence = &saved
			break
		}
	}
	return view, nil
}

func (s *Service) StartRepairComparison(id, turnID, expectedFailure string, replay bool) error {
	expectedFailure = strings.TrimSpace(expectedFailure)
	if strings.ContainsAny(expectedFailure, "\x00\r\n") || utf8.RuneCountInString(expectedFailure) > 240 {
		return errors.New("预期失败标记必须是 240 字符以内的单行文本")
	}
	s.mu.Lock()
	if s.closed || s.active != nil || s.checking != nil {
		s.mu.Unlock()
		return errors.New("请等待当前任务或验证结束")
	}
	thread, err := s.chat(id)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if thread.Archived || thread.FolderWorkspace || thread.Start == "" {
		s.mu.Unlock()
		return errors.New("请选择有构建检查点的 Git 对话")
	}
	index := slices.IndexFunc(thread.Checkpoints, func(checkpoint roundCheckpoint) bool {
		return checkpoint.ID == turnID && checkpoint.Before != "" && checkpoint.After != ""
	})
	if index < 0 {
		s.mu.Unlock()
		return errors.New("此轮缺少改前或改后快照")
	}
	checkpoint := thread.Checkpoints[index]
	checks := s.projectChecks()
	comparison := RepairComparison{
		TurnID: turnID, Command: checks.Test, Build: checks.Build, ExpectedFailure: expectedFailure,
		Before: RepairSide{Tree: checkpoint.Before}, After: RepairSide{Tree: checkpoint.After},
	}
	if replay {
		index := slices.IndexFunc(thread.RepairComparisons, func(result RepairComparison) bool { return result.TurnID == turnID })
		if index < 0 {
			s.mu.Unlock()
			return errors.New("此轮没有已保存的对照")
		}
		saved := thread.RepairComparisons[index]
		comparison.Command, comparison.Build, comparison.ExpectedFailure = saved.Command, saved.Build, saved.ExpectedFailure
	}
	if comparison.Command == "" {
		s.mu.Unlock()
		return errors.New("请先在项目设置中填写可在两个快照上运行的测试命令")
	}
	repo, head := thread.Repository, thread.Start
	key := ""
	if config, _ := s.agentConfig(); config != nil {
		key = config.APIKey
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &verificationRun{id: idgen.New("v"), chatID: id, background: true, repairTurn: turnID, cancel: cancel, done: make(chan struct{})}
	s.checking = run
	s.mu.Unlock()
	s.publish(Event{ChatID: id, Kind: "checks_started", Background: true, CheckRunID: run.id, RepairTurn: turnID})
	go s.runRepairComparison(ctx, run, repo, head, key, comparison)
	return nil
}

func (s *Service) runRepairComparison(ctx context.Context, run *verificationRun, repo, head, key string, comparison RepairComparison) {
	defer close(run.done)
	defer run.cancel()
	comparison.Before = s.runRepairSide(ctx, repo, head, key, comparison.Before.Tree, comparison)
	if ctx.Err() == nil {
		comparison.After = s.runRepairSide(ctx, repo, head, key, comparison.After.Tree, comparison)
	}
	comparison.summarize()
	label := "修复对照完成 · " + comparison.Summary
	failed := comparison.Status == "after_failed" || comparison.Status == "incomplete"
	s.mu.Lock()
	if ctx.Err() != nil {
		label, failed = "已停止修复对照", false
	} else if err := s.saveRepairComparison(run.chatID, comparison); err != nil {
		label, failed = "修复对照保存失败 · "+redact(err.Error(), key), true
	}
	s.checking = nil
	s.mu.Unlock()
	s.publish(Event{ChatID: run.chatID, Kind: "checks_finished", Background: true, CheckRunID: run.id, Text: label, Failed: failed})
}

func (s *Service) saveRepairComparison(id string, result RepairComparison) error {
	thread, err := s.chat(id)
	if err != nil {
		return err
	}
	previous := thread.RepairComparisons
	next := slices.DeleteFunc(slices.Clone(previous), func(saved RepairComparison) bool { return saved.TurnID == result.TurnID })
	thread.RepairComparisons = append(next, result)
	if err := s.save(); err != nil {
		thread.RepairComparisons = previous
		return err
	}
	return nil
}

func (s *Service) runRepairSide(ctx context.Context, repo, head, key, tree string, comparison RepairComparison) (side RepairSide) {
	side.Tree = tree
	version := &snapshot{head: head, tree: tree}
	root, workdir, err := s.prepareCheckSnapshot(repo, version)
	defer func() {
		if err := removeCheckSnapshot(root, workdir); err != nil && side.Error == "" {
			side.Error = redact(err.Error(), key)
		}
	}()
	if err != nil {
		side.Error = redact(err.Error(), key)
		return side
	}
	if comparison.Build != "" {
		result := runProjectCheck(ctx, workdir, comparison.Build, key, backgroundCheckTimeout)
		side.Preparation = &result
		if result.Status != "passed" {
			return side
		}
		if changed, err := s.checkSnapshotChanged(workdir, version); err != nil || changed {
			side.Error = "准备步骤改变了源码，无法使用该快照验证"
			return side
		}
	}
	result := runProjectCheck(ctx, workdir, comparison.Command, key, backgroundCheckTimeout)
	side.Test = &result
	if ctx.Err() == nil {
		if changed, err := s.checkSnapshotChanged(workdir, version); err != nil || changed {
			side.Error = "测试改变了源码，无法确认该快照的结果"
		}
	}
	return side
}

func (comparison *RepairComparison) summarize() {
	before, after := comparison.Before.Test, comparison.After.Test
	switch {
	case comparison.Before.Error != "" || comparison.After.Error != "" || before == nil || after == nil:
		comparison.Status, comparison.Summary = "incomplete", "未能完成两侧测试"
	case after.Status == "failed":
		comparison.Status, comparison.Summary = "after_failed", "改后测试未通过"
	case after.Status != "passed" || (before.Status != "failed" && before.Status != "passed"):
		comparison.Status, comparison.Summary = "incomplete", "未取得可对照的测试结果"
	case before.Status == "passed":
		comparison.Status, comparison.Summary = "baseline_passed", "改前已通过 · 未复现"
	case comparison.ExpectedFailure == "":
		comparison.Status, comparison.Summary = "improved", "改前失败 · 改后通过"
	case strings.Contains(before.Output, comparison.ExpectedFailure):
		comparison.Status, comparison.Summary = "confirmed", "改前复现 · 改后通过"
	default:
		comparison.Status, comparison.Summary = "unconfirmed", "改后通过 · 改前未匹配预期失败"
	}
}
