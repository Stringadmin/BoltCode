// Package workbench connects the desktop UI to the BoltCode agent and Git.
package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/fio"
	"github.com/Stringadmin/BoltCode/internal/gitx"
	"github.com/Stringadmin/BoltCode/internal/idgen"
	"github.com/charmbracelet/x/ansi"
)

type Message struct {
	Recovery        *recoveryStep    `json:"recovery,omitempty"`
	Recovered       bool             `json:"recovered,omitempty"`
	PendingTools    int              `json:"pendingTools,omitempty"`
	Plan            []agent.TodoItem `json:"plan,omitempty"`
	BrowserCheck    *BrowserCheck    `json:"browserCheck,omitempty"`
	Role            string           `json:"role"`
	Text            string           `json:"text"`
	QueueID         string           `json:"queueId,omitempty"`
	Continuation    bool             `json:"continuation,omitempty"`
	Detail          string           `json:"detail,omitempty"`
	Failed          bool             `json:"failed,omitempty"`
	ErrorKind       string           `json:"errorKind,omitempty"`
	Output          string           `json:"output,omitempty"`
	Progress        bool             `json:"progress,omitempty"`
	DurationMS      *int64           `json:"durationMs,omitempty"`
	Timing          *TurnTiming      `json:"timing,omitempty"`
	References      []string         `json:"references,omitempty"`
	Attachments     []Attachment     `json:"attachments,omitempty"`
	ProjectRules    []string         `json:"projectRules,omitempty"`
	WorkspaceMemory *WorkspaceMemory `json:"workspaceMemory,omitempty"`
	TurnID          string           `json:"turnId,omitempty"`
	Undoable        bool             `json:"undoable,omitempty"`
	Undone          bool             `json:"undone,omitempty"`
	TurnResult      *TurnResult      `json:"turnResult,omitempty"`
}

type TurnResult struct {
	WebRequestErrors int        `json:"webRequestErrors,omitempty"`
	WebPassed        int        `json:"webPassed,omitempty"`
	WebFailed        int        `json:"webFailed,omitempty"`
	WebErrors        int        `json:"webErrors,omitempty"`
	Files            int        `json:"files"`
	Folder           bool       `json:"folder,omitempty"`
	Skipped          int        `json:"skipped,omitempty"`
	Status           string     `json:"status"`
	Passed           int        `json:"passed"`
	Failed           int        `json:"failed"`
	Pending          int        `json:"pending"`
	FolderFiles      []UndoFile `json:"folderFiles,omitempty"`
}

type Chat struct {
	FolderWorkspace   bool                        `json:"folderWorkspace,omitempty"`
	ID                string                      `json:"id"`
	Title             string                      `json:"title"`
	Base              string                      `json:"base"`
	Branch            string                      `json:"branch"`
	Merged            bool                        `json:"merged"`
	Archived          bool                        `json:"archived,omitempty"`
	RunState          string                      `json:"runState,omitempty"`
	RunMode           string                      `json:"runMode,omitempty"`
	ResumeAttachments int                         `json:"resumeAttachments,omitempty"`
	Messages          []Message                   `json:"messages"`
	RepairTurns       map[string]RepairTurnStatus `json:"repairTurns,omitempty"`
}

type storedChat struct {
	Chat
	BrowserPermission    BrowserPermission  `json:"browserPermission,omitempty"`
	Repository           string             `json:"repository"`
	Start                string             `json:"start"`
	History              []agent.Message    `json:"history"`
	Checkpoints          []roundCheckpoint  `json:"checkpoints,omitempty"`
	CheckResults         []savedCheck       `json:"checkResults,omitempty"`
	RepairComparisons    []RepairComparison `json:"repairComparisons,omitempty"`
	MemoryVersions       []WorkspaceFact    `json:"memoryVersions,omitempty"`
	PendingAttachmentIDs []string           `json:"pendingAttachmentIds,omitempty"`
}

type storage struct {
	FolderWorkspace  bool                 `json:"folderWorkspace,omitempty"`
	Repository       string               `json:"repository"`
	Chats            []storedChat         `json:"chats"`
	Recent           []string             `json:"recent,omitempty"`
	ArchivedProjects []string             `json:"archivedProjects,omitempty"`
	Projects         []projectPreferences `json:"projects,omitempty"`
}

type Repository struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type State struct {
	FolderWorkspace    bool           `json:"folderWorkspace"`
	Repository         string         `json:"repository"`
	Name               string         `json:"name"`
	Chats              []Chat         `json:"chats"`
	Running            string         `json:"running"`
	BrowserRun         string         `json:"browserRun,omitempty"`
	AgentBrowser       bool           `json:"agentBrowser,omitempty"`
	Checking           string         `json:"checking"`
	BackgroundChecking bool           `json:"backgroundChecking"`
	CheckRunID         string         `json:"checkRunId"`
	RepairTurn         string         `json:"repairTurn,omitempty"`
	ProjectChecks      ProjectChecks  `json:"projectChecks"`
	Approval           *Confirmation  `json:"approval,omitempty"`
	Model              Model          `json:"model"`
	Models             []Model        `json:"models"`
	ModelChannels      []ModelChannel `json:"modelChannels"`
	FullAccess         bool           `json:"fullAccess"`
	Recent             []Repository   `json:"recent"`
	ArchivedProjects   []Repository   `json:"archivedProjects"`
	Providers          []Provider     `json:"providers"`
}

type Confirmation struct {
	Original string `json:"original,omitempty"`
	ID       string `json:"id"`
	Command  string `json:"command"`
	Kind     string `json:"kind,omitempty"`
}

type Event struct {
	Recovery        *recoveryStep    `json:"recovery,omitempty"`
	Plan            []agent.TodoItem `json:"plan,omitempty"`
	BrowserCheck    *BrowserCheck    `json:"browserCheck,omitempty"`
	ChatID          string           `json:"chatId"`
	Kind            string           `json:"kind"`
	ToolID          string           `json:"toolId,omitempty"`
	QueueID         string           `json:"queueId,omitempty"`
	Text            string           `json:"text,omitempty"`
	Detail          string           `json:"detail,omitempty"`
	Failed          bool             `json:"failed,omitempty"`
	Output          string           `json:"output,omitempty"`
	Progress        bool             `json:"progress,omitempty"`
	Background      bool             `json:"background,omitempty"`
	CheckRunID      string           `json:"checkRunId,omitempty"`
	RepairTurn      string           `json:"repairTurn,omitempty"`
	DurationMS      *int64           `json:"durationMs,omitempty"`
	Timing          *TurnTiming      `json:"timing,omitempty"`
	Prompt          *Confirmation    `json:"prompt,omitempty"`
	ProjectRules    []string         `json:"projectRules,omitempty"`
	WorkspaceMemory *WorkspaceMemory `json:"workspaceMemory,omitempty"`
}

type execution struct {
	timing                timingRecorder
	workdir               string
	commandEnv            []string
	browserOutcomes       map[string]string
	browserErrors         int
	browserResultRecorded bool
	id                    string
	cancel                context.CancelFunc
	done                  chan struct{}
	prompt                *Confirmation
	decision              chan bool
	browserMu             sync.Mutex
	browserStarted        bool
	browserEnded          bool
	browserResume         chan struct{}
}

type Service struct {
	previews          map[string]*projectPreview
	mu                sync.Mutex
	root              string
	data              storage
	active            *execution
	checking          *verificationRun
	closed            bool
	chooseFolder      func() (string, error)
	chooseAttachments func() ([]string, error)
	emit              func(Event)
	review            *snapshot
	reviewWarmCancel  context.CancelFunc
	reviewWarmJobs    sync.WaitGroup
	toolMemory        toolMemoryPolicy
	desktopHost       DesktopHost
	desktopTargets    map[string]DesktopWindow
	browserRun        string
	browserOwner      string
}

func New(root string, chooseFolder func() (string, error), emit func(Event)) (*Service, error) {
	service := &Service{root: root, chooseFolder: chooseFolder, emit: emit}
	raw, err := os.ReadFile(filepath.Join(root, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return service, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &service.data); err != nil {
		return nil, fmt.Errorf("读取桌面对话历史: %w", err)
	}
	if service.data.Repository != "" && len(service.data.Recent) == 0 {
		service.data.Recent = []string{service.data.Repository}
		for _, entry := range service.data.Chats {
			if entry.Repository != "" && !slices.ContainsFunc(service.data.ArchivedProjects, func(path string) bool {
				return sameProject(path, entry.Repository)
			}) && !slices.ContainsFunc(service.data.Recent, func(path string) bool {
				return samePath(path, entry.Repository)
			}) {
				service.data.Recent = append(service.data.Recent, entry.Repository)
			}
		}
	}
	for i := range service.data.Chats {
		chat := &service.data.Chats[i]
		if chat.RunState == "running" {
			service.recoverTurn(chat)
		}
	}
	return service, nil
}

func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()

	model, profiles, channels := s.modelState()
	settings := s.projectSettings()
	state := State{
		Repository: s.data.Repository, Chats: []Chat{}, Model: model, Models: profiles, ModelChannels: channels, FullAccess: settings.FullAccess,
		FolderWorkspace: s.data.FolderWorkspace,
		Recent:          []Repository{}, ArchivedProjects: []Repository{}, Providers: modelProviders(),
		ProjectChecks: settings.Checks,
	}
	for _, path := range s.data.Recent {
		state.Recent = append(state.Recent, Repository{Path: path, Name: filepath.Base(path)})
	}
	for _, path := range s.data.ArchivedProjects {
		state.ArchivedProjects = append(state.ArchivedProjects, Repository{Path: path, Name: filepath.Base(path)})
	}
	if state.Repository != "" {
		state.Name = filepath.Base(state.Repository)
	}
	for _, entry := range s.data.Chats {
		if sameProject(entry.Repository, state.Repository) {
			chat := entry.Chat
			if chat.RunState == "interrupted" || chat.RunState == "failed" {
				chat.ResumeAttachments = len(entry.PendingAttachmentIDs)
			}
			chat.RepairTurns = entry.repairTurnStatuses()
			chat.Messages = slices.Clone(chat.Messages)
			for i := range chat.Messages {
				message := &chat.Messages[i]
				if message.TurnResult != nil {
					result := *message.TurnResult
					result.projectChecks(&entry, settings.Checks, message.TurnID)
					message.TurnResult = &result
				}
			}
			state.Chats = append(state.Chats, chat)
		}
	}
	if s.active != nil {
		state.Running = s.active.id
		state.Approval = s.active.prompt
	}
	state.BrowserRun, state.AgentBrowser = s.browserRun, s.browserOwner != ""
	if s.checking != nil {
		state.Checking = s.checking.chatID
		state.BackgroundChecking = s.checking.background
		state.CheckRunID = s.checking.id
		state.RepairTurn = s.checking.repairTurn
	}
	return state
}

func (s *Service) ChooseRepository() (bool, error) {
	path, err := s.chooseFolder()
	if err != nil || path == "" {
		return false, err
	}
	if err := s.openRepository(path, false); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) OpenRecent(path string) error {
	return s.openRepository(path, true)
}

func (s *Service) openRepository(path string, recentOnly bool) error {
	root, err := projectFolder(path)
	if err != nil {
		return err
	}
	folderWorkspace := true
	// Only a Git marker in the selected folder can opt it into worktree mode.
	// A regular subfolder inside a repository can be opened on its own.
	if _, err := os.Lstat(filepath.Join(root, ".git")); err == nil {
		repo, err := gitx.OpenQuiet(root)
		if err != nil {
			return fmt.Errorf("无法打开 Git 仓库: %w", err)
		}
		if !sameProject(root, repo.Root) {
			return errors.New("所选目录的 Git 元数据指向其他项目")
		}
		if repo.HasCommits() {
			root, folderWorkspace = repo.Root, false
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("无法读取项目的 Git 元数据: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if recentOnly && !slices.ContainsFunc(s.data.Recent, func(entry string) bool {
		return sameProject(entry, root)
	}) {
		return errors.New("此项目不在最近打开记录中")
	}
	if s.closed || s.active != nil || s.checking != nil {
		return errors.New("请先结束当前任务或验证")
	}
	previous := s.data
	s.data.Repository = s.knownProjectPath(root)
	s.data.FolderWorkspace = folderWorkspace
	s.data.Recent = recentWithProject(previous.Recent, s.data.Repository)
	s.data.ArchivedProjects = slices.DeleteFunc(slices.Clone(previous.ArchivedProjects), func(entry string) bool {
		return sameProject(entry, root)
	})
	if err := s.save(); err != nil {
		s.data = previous
		return err
	}
	if !sameProject(previous.Repository, root) {
		s.stopAllPreviewsLocked()
	}
	s.review = nil
	return nil
}

func projectFolder(path string) (string, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("无法打开项目文件夹: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("请选择文件夹")
	}
	return root, nil
}

func (s *Service) RenameChat(id, title string) error {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || utf8.RuneCountInString(title) > 100 {
		return errors.New("对话名称应为 1 至 100 个字符")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(id)
	if err != nil {
		return err
	}
	previous := thread.Title
	thread.Title = title
	if err := s.save(); err != nil {
		thread.Title = previous
		return err
	}
	return nil
}

func (s *Service) WorktreePath(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(id)
	if err != nil {
		return "", err
	}
	return s.conversationPath(thread)
}

func (s *Service) conversationPath(thread *storedChat) (string, error) {
	if thread.FolderWorkspace {
		return projectFolder(thread.Repository)
	}
	if thread.Start == "" {
		return "", errors.New("此对话尚未创建工作区")
	}
	path := s.worktree(thread.ID)
	if err := validateWorktree(thread, path); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Service) NewChat() (Chat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Repository == "" {
		return Chat{}, errors.New("请先打开项目文件夹")
	}

	chat := Chat{ID: idgen.New("c"), Title: "新对话", Messages: []Message{}, FolderWorkspace: s.data.FolderWorkspace}
	previous := s.data.Chats
	s.data.Chats = append([]storedChat{{Chat: chat, Repository: s.data.Repository}}, previous...)
	if err := s.save(); err != nil {
		s.data.Chats = previous
		return Chat{}, err
	}
	return chat, nil
}

func (s *Service) Send(id, prompt, modeName string) error {
	return s.SendWithReferences(id, prompt, modeName, nil)
}

func (s *Service) SendWithReferences(id, prompt, modeName string, references []string) error {
	return s.sendWithReferences(id, prompt, modeName, references, "", nil, false)
}

// SendQueuedMessage records the client queue ID with the accepted message so
// that a retry after a window reload cannot submit the same item twice.
func (s *Service) SendQueuedMessage(id, prompt, modeName string, references []string, queueID string) error {
	return s.SendQueuedAttachments(id, prompt, modeName, references, queueID, nil)
}

func (s *Service) SendQueuedAttachments(id, prompt, modeName string, references []string, queueID string, attachments []string) error {
	if queueID == "" || len(queueID) > 100 {
		return errors.New("排队消息标识无效")
	}
	return s.sendWithReferences(id, prompt, modeName, references, queueID, attachments, false)
}

const continuationPrompt = "请检查当前工作区的进度并继续上次未完成的任务。保留已有改动，避免重复执行已完成的操作。"

func (s *Service) ResumeTask(id, modeName string) error {
	return s.sendWithReferences(id, continuationPrompt, modeName, nil, "", nil, true)
}

func (s *Service) sendWithReferences(id, prompt, modeName string, references []string, queueID string, attachmentIDs []string, continuation bool) error {
	started := time.Now()
	mode, err := agent.ParseMode(modeName)
	if err != nil {
		return err
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return errors.New("请输入开发需求")
	}

	s.mu.Lock()
	if s.closed || s.active != nil || s.foregroundChecking() {
		s.mu.Unlock()
		return errors.New("已有任务或验证在运行")
	}
	thread, err := s.chat(id)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if queueID != "" && slices.ContainsFunc(thread.Messages, func(message Message) bool {
		return message.Role == "user" && message.QueueID == queueID
	}) {
		s.mu.Unlock()
		return nil
	}
	if thread.Merged {
		s.mu.Unlock()
		return errors.New("此对话的改动已合并，请开启新对话")
	}
	if thread.Archived {
		s.mu.Unlock()
		return errors.New("请先移出归档，再继续此对话")
	}
	if continuation && thread.RunState != "interrupted" && thread.RunState != "failed" {
		s.mu.Unlock()
		return errors.New("当前没有可继续的任务")
	}
	previousAttachments := thread.PendingAttachmentIDs
	if continuation {
		attachmentIDs = previousAttachments
	} else {
		for _, attachmentID := range attachmentIDs {
			if s.attachmentInUse(attachmentID) {
				s.mu.Unlock()
				return errors.New("该附件已随另一轮任务接收，请重新添加")
			}
		}
	}
	config, err := s.agentConfig()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	attachments, media, attachmentContext, err := s.prepareAttachments(attachmentIDs, *config)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	var workdir string
	if thread.FolderWorkspace {
		workdir, err = s.conversationPath(thread)
	} else {
		workdir, err = s.ensureWorktree(thread)
	}
	if err != nil {
		s.mu.Unlock()
		return err
	}
	references = slices.Clone(references)
	modelPrompt, err := referencePrompt(workdir, prompt, references, thread.FolderWorkspace)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	modelPrompt += attachmentContext
	var resumePlan []agent.TodoItem
	if continuation {
		for _, item := range slices.Backward(thread.Messages) {
			if item.Role != "user" {
				continue
			}
			resumePlan = slices.Clone(item.Plan)
			if item.Recovered {
				modelPrompt += "\n软件上次意外退出。历史保留了最近一次已保存的工具结果。请先核对当前文件和结果未确认的操作，再继续。"
			}
			if item.Recovered || len(attachments) > 0 {
				for _, original := range slices.Backward(thread.Messages) {
					if original.Role == "user" && !original.Continuation {
						modelPrompt += "\n原任务：" + original.Text
						break
					}
				}
			}
			break
		}
	}
	rulePath, guidance, err := readProjectGuidance(workdir)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	var ruleSources []string
	if rulePath != "" {
		ruleSources = []string{rulePath}
	}
	var checkpoint roundCheckpoint
	var recorder *folderRecorder
	turnID := ""
	if mode == agent.ModeBuild && !thread.FolderWorkspace {
		checkpoint, err = s.startCheckpoint(id, workdir)
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("无法为本轮建立工作区检查点：%w", err)
		}
		thread.Checkpoints = append(thread.Checkpoints, checkpoint)
		turnID = checkpoint.ID
	} else if mode == agent.ModeBuild {
		root, openErr := os.OpenRoot(workdir)
		if openErr != nil {
			s.mu.Unlock()
			return openErr
		}
		defer root.Close()
		recorder = &folderRecorder{root: root, changes: map[string]folderFileChange{}, skipped: map[string]bool{}}
		turnID = idgen.New("r")
	}
	previous := thread.Chat
	previousVersions := thread.MemoryVersions
	var memory *WorkspaceMemory
	memoryContext, conversationContext := "", ""
	resolved := s.workspaceMemory(thread, workdir, true, mode)
	var shellPreflight bool
	resolved.ToolLessons, shellPreflight = s.toolLessonsForTurn(resolved.ToolLessons, *config, prompt, references)
	if mode == agent.ModeBuild && s.desktopHost != nil && thread.BrowserPermission != browserOff {
		resolved.BrowserRecipes = recipesForTurn(s.projectBrowserRecipes(), prompt)
	}
	resolved.Notes = notesForTurn(s.conversationNotes(id), prompt, references, config.APIKey)
	if len(resolved.Notes) > 0 {
		data, _ := json.Marshal(resolved.Notes)
		conversationContext = string(data)
	}
	if len(thread.MemoryVersions) > 0 || len(resolved.Checks)+len(resolved.BrowserRecipes) > 0 {
		memoryContext = resolved.prompt()
	}
	if len(resolved.Facts)+len(resolved.Checks)+len(resolved.ToolLessons)+len(resolved.Notes)+len(resolved.BrowserRecipes) > 0 {
		memory = &resolved
	}
	if len(thread.Messages) == 0 && thread.Title == "新对话" {
		title := []rune(strings.Join(strings.Fields(prompt), " "))
		if len(title) > 30 {
			title = append(title[:30], '…')
		}
		thread.Title = string(title)
	}
	message := Message{Role: "user", Text: prompt, QueueID: queueID, Continuation: continuation, References: references, Plan: resumePlan,
		Attachments: attachments, TurnID: turnID, ProjectRules: ruleSources, WorkspaceMemory: memory}
	if continuation {
		message.Text = ""
	}
	thread.Messages = append(thread.Messages, message)
	messageIndex := len(thread.Messages) - 1
	thread.RunState, thread.RunMode = "running", string(mode)
	thread.PendingAttachmentIDs = slices.Clone(attachmentIDs)
	if err := s.save(); err != nil {
		thread.Chat = previous
		thread.PendingAttachmentIDs = previousAttachments
		thread.MemoryVersions = previousVersions
		if checkpoint.ID != "" {
			thread.Checkpoints = thread.Checkpoints[:len(thread.Checkpoints)-1]
			_, _ = gitText(workdir, "update-ref", "-d", checkpointRef(id, checkpoint.ID, true), checkpoint.Before)
		}
		s.mu.Unlock()
		return err
	}
	if !continuation {
		s.discardAttachments(previousAttachments)
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &execution{id: id, cancel: cancel, done: make(chan struct{}), workdir: workdir, commandEnv: agent.CommandEnvironment(config.APIKey)}
	if s.reviewWarmCancel != nil {
		s.reviewWarmCancel()
	}
	s.active = run
	s.review = nil
	engine := &agent.Agent{
		Mode: mode, Config: *config, TodoList: slices.Clone(resumePlan), RepoRoot: workdir, Intent: thread.Title,
		MemoryFile:         s.conversationMemoryPath(id),
		ExecEnv:            agent.ExecEnv{Workdir: workdir, AutoAllow: s.projectSettings().FullAccess, HideConsole: true, StreamCommandOutput: true},
		Messages:           slices.Clone(thread.History),
		ProjectGuidance:    guidance,
		TerminalFirst:      !continuation && len(attachments)+len(references) == 0 && explicitTerminalRequest(prompt),
		FolderWorkspace:    thread.FolderWorkspace,
		WorkspaceMemory:    memoryContext,
		ConversationMemory: conversationContext,
		ToolLessons:        resolved.ToolLessons,
		TurnMedia:          media,
	}
	if engine.TerminalFirst {
		engine.RequestedCmdlet = requestedCmdlet(prompt)
	}
	engine.Checkpoint = func(history []agent.Message, pendingTools int) error {
		return s.checkpointTurn(id, messageIndex, history, recorder, turnID, pendingTools)
	}
	engine.ConfirmFn = func(command string) bool { return s.confirm(ctx, run, command) }
	if shellPreflight && mode == agent.ModeBuild {
		engine.ConfirmShellCorrection = func(original, command string) bool {
			return s.requestConfirmation(ctx, run, &Confirmation{Kind: "shell_correction", Command: command, Original: original})
		}
	}
	engine.DesktopTools = s.desktopTools(run, func(kind, description string) bool {
		return s.confirmAction(ctx, run, kind, description)
	})
	engine.EventFn = func(event agent.Event) { s.onAgentEvent(run, event, config.APIKey) }
	if recorder != nil {
		engine.ObserveFileEdit = recorder.observe
	}
	s.mu.Unlock()
	defer cancel()
	defer close(run.done)

	run.timing.preparation = time.Since(started)
	s.publish(Event{ChatID: id, Kind: "started", QueueID: queueID, ProjectRules: ruleSources, WorkspaceMemory: memory})
	runErr := engine.RunTurn(ctx, modelPrompt)
	s.finishBrowser(run)
	s.mu.Lock()
	// New conversations may have reallocated the backing slice during streaming.
	thread, _ = s.chat(id)
	for i := range engine.Messages {
		engine.Messages[i].Media = nil
	}
	thread.History = engine.Messages
	var checkpointErr error
	result := TurnResult{Folder: recorder != nil}
	if checkpoint.ID != "" {
		pending := &thread.Checkpoints[len(thread.Checkpoints)-1]
		checkpointErr = s.finishCheckpoint(thread, pending)
		if checkpointErr != nil {
			checkpointErr = fmt.Errorf("本轮文件检查点无法完成：%w", checkpointErr)
		} else if pending.After != "" {
			thread.Messages[messageIndex].Undoable = true
			result.Files = len(pending.Files)
			thread.workspaceFacts(workdir, true)
		} else {
			thread.Checkpoints = thread.Checkpoints[:len(thread.Checkpoints)-1]
		}
	}
	if recorder != nil {
		result.FolderFiles, checkpointErr = recorder.save(folderCheckpointPath(s.root, id, turnID))
		result.Files = len(result.FolderFiles)
		result.Skipped = len(recorder.skipped)
		if checkpointErr != nil {
			result.Skipped += result.Files
			result.Files = 0
			result.FolderFiles = nil
		}
		thread.Messages[messageIndex].Undoable = result.Files > 0 && checkpointErr == nil
		thread.workspaceFacts(workdir, true)
	}
	switch {
	case errors.Is(runErr, context.Canceled):
		thread.RunState = "interrupted"
	case runErr != nil:
		thread.RunState = "failed"
		kind := modelFailureKind(runErr)
		runErr = errors.New(modelError(runErr, config.APIKey))
		thread.Messages = append(thread.Messages, Message{Role: "error", Text: runErr.Error(), ErrorKind: kind})
	default:
		thread.RunState = "done"
	}
	total := time.Since(started)
	duration := total.Milliseconds()
	timing := run.timing.result(total)
	thread.Messages[messageIndex].DurationMS = &duration
	thread.Messages[messageIndex].Timing = timing
	if mode == agent.ModeBuild {
		result.Status = thread.RunState
		result.WebRequestErrors = run.browserErrors
		for _, outcome := range run.browserOutcomes {
			switch outcome {
			case "passed":
				result.WebPassed++
			case "failed":
				result.WebFailed++
			case "error":
				result.WebErrors++
			}
		}
		thread.Messages[messageIndex].TurnResult = &result
	}
	s.active = nil
	previousProjects := s.data.Projects
	s.rememberToolLessons(engine.LearnedToolLessons, *config, id, messageIndex)
	s.recordLessonUsage(thread, messageIndex, resolved.ToolLessons, *config)
	retainedAttachments := thread.PendingAttachmentIDs
	if thread.RunState == "done" {
		thread.PendingAttachmentIDs = nil
	}
	saveErr := s.save()
	if saveErr != nil {
		s.data.Projects = previousProjects
		thread.PendingAttachmentIDs = retainedAttachments
	} else {
		if thread.RunState == "done" {
			s.discardAttachments(retainedAttachments)
		}
		_ = os.Remove(s.turnJournalPath(id))
	}
	s.mu.Unlock()
	s.publish(Event{ChatID: id, Kind: "finished", DurationMS: &duration, Timing: timing})
	if errors.Is(runErr, context.Canceled) {
		return errors.Join(checkpointErr, saveErr)
	}
	return errors.Join(runErr, checkpointErr, saveErr)
}

func (s *Service) Stop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil && s.active.id == id {
		s.active.cancel()
	}
}

// ReserveUpdate prevents a task or workspace validation from starting between
// the idle check and the updater's normal application shutdown.
func ReserveUpdate(s *Service) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.active != nil || s.checking != nil {
		return nil, errors.New("请在任务和验证结束后重启更新")
	}
	s.closed = true
	return func() {
		s.mu.Lock()
		s.closed = false
		s.mu.Unlock()
	}, nil
}

// Close stops running turns, verification and review prewarming before the runtime exits.
func Close(s *Service) {
	s.mu.Lock()
	s.closed = true
	run := s.active
	checking := s.checking
	if run != nil {
		run.cancel()
	}
	if checking != nil {
		checking.cancel()
	}
	if s.reviewWarmCancel != nil {
		s.reviewWarmCancel()
	}
	host := s.desktopHost
	s.stopAllPreviewsLocked()
	s.mu.Unlock()
	if run != nil {
		<-run.done
	}
	if checking != nil {
		<-checking.done
	}
	s.reviewWarmJobs.Wait()
	if host != nil {
		host.Close()
	}
}

func (s *Service) AnswerApproval(id string, approved bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run := s.active; run != nil && run.prompt != nil && run.prompt.ID == id {
		run.decision <- approved
		run.prompt = nil
	}
}

func (s *Service) confirm(ctx context.Context, run *execution, command string) bool {
	return s.confirmAction(ctx, run, "", command)
}

func (s *Service) confirmAction(ctx context.Context, run *execution, kind, command string) bool {
	return s.requestConfirmation(ctx, run, &Confirmation{Command: command, Kind: kind})
}

func (s *Service) requestConfirmation(ctx context.Context, run *execution, prompt *Confirmation) bool {
	if ctx.Err() != nil {
		return false
	}
	prompt.ID = idgen.New("a")
	decision := make(chan bool, 1)
	s.mu.Lock()
	run.prompt, run.decision = prompt, decision
	s.mu.Unlock()
	started := time.Now()
	s.publish(Event{ChatID: run.id, Kind: "confirm", Prompt: prompt})
	defer func() {
		run.timing.approval += time.Since(started)
		s.mu.Lock()
		run.prompt, run.decision = nil, nil
		s.mu.Unlock()
		s.publish(Event{ChatID: run.id, Kind: "confirmed", Prompt: prompt})
	}()
	select {
	case approved := <-decision:
		return approved && ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (s *Service) onAgentEvent(run *execution, event agent.Event, key string) {
	run.timing.observe(event)
	update := Event{ChatID: run.id, Kind: string(event.Kind)}
	if event.Kind == agent.EventToolStarted && event.ToolName == "browser_verify" {
		run.browserResultRecorded = false
	}
	if event.Kind == agent.EventToolFinished && event.ToolName == "browser_verify" && event.IsError && !run.browserResultRecorded {
		run.browserErrors++
	}
	if event.Kind == agent.EventToolFinished && event.ToolName == "todo_write" && !event.IsError {
		s.onAgentEvent(run, agent.Event{Kind: agent.EventPlanUpdated, PlanItems: event.PlanItems}, key)
	}
	switch event.Kind {
	case agent.EventText, agent.EventTextDelta:
		update.Text = redact(event.Result, key)
		update.Progress = event.Progress
	case agent.EventPlanUpdated:
		update.Plan = slices.Clone(event.PlanItems)
		for i := range update.Plan {
			update.Plan[i].Content = redact(update.Plan[i].Content, key)
		}
		s.mu.Lock()
		if thread, err := s.chat(run.id); err == nil {
			for i := len(thread.Messages) - 1; i >= 0; i-- {
				if thread.Messages[i].Role == "user" {
					thread.Messages[i].Plan = update.Plan
					break
				}
			}
		}
		s.mu.Unlock()
	case agent.EventTextReset:
	case agent.EventPhase:
		update.Text = event.Activity
	case agent.EventCommandOutput:
		update.ToolID = event.ToolID
		update.Detail = redact(event.Detail, key)
		update.Output = liveCommandOutput(event.Result, key)
		elapsed := event.Duration.Milliseconds()
		update.DurationMS = &elapsed
	case agent.EventToolStarted, agent.EventToolFinished:
		update.Recovery = recoveryStepFromEvent(event, key)
		update.ToolID = event.ToolID
		update.Text = event.ToolName
		update.Detail = redact(event.Detail, key)
		update.Failed = event.IsError
		if event.Kind == agent.EventToolFinished {
			elapsed := run.timing.toolDuration(event)
			update.DurationMS = &elapsed
		}
		if event.Kind == agent.EventToolFinished && (event.IsError || event.ToolName == "run_command" || event.ToolName == "get_diagnostics") {
			update.Output = toolOutput(redact(event.Result, key))
		}
	default:
		return
	}
	if event.Kind == agent.EventText || event.Kind == agent.EventToolFinished {
		role := "assistant"
		if event.Kind == agent.EventToolFinished {
			role = "tool"
		}
		s.mu.Lock()
		thread, _ := s.chat(run.id)
		thread.Messages = append(thread.Messages, Message{
			Recovery: update.Recovery, Role: role, Text: update.Text, Detail: update.Detail, Failed: update.Failed, Output: update.Output,
			Progress: update.Progress, DurationMS: update.DurationMS,
		})
		s.mu.Unlock()
	}
	s.publish(update)
}

func toolOutput(raw string) string {
	output := strings.TrimSpace(ansi.Strip(raw))
	const limit = 12 << 10
	if len(output) <= limit {
		return output
	}
	head, tail := limit/2, len(output)-limit/2
	for head > 0 && !utf8.RuneStart(output[head]) {
		head--
	}
	for tail < len(output) && !utf8.RuneStart(output[tail]) {
		tail++
	}
	return output[:head] + "\n… 中间输出已省略 …\n" + output[tail:]
}

func liveCommandOutput(raw, key string) string {
	output := redact(ansi.Strip(raw), key)
	// The last write may end partway through a credential. Hold that suffix
	// until the next snapshot determines whether it can be displayed.
	for length := min(len(key)-1, len(output)); length > 0; length-- {
		if strings.HasSuffix(output, key[:length]) {
			output = output[:len(output)-length]
			break
		}
	}
	return toolOutput(output)
}

func (s *Service) publish(event Event) {
	if s.emit != nil {
		s.emit(event)
	}
}

func (s *Service) chat(id string) (*storedChat, error) {
	for i := range s.data.Chats {
		entry := &s.data.Chats[i]
		if entry.ID == id && sameProject(entry.Repository, s.data.Repository) {
			return entry, nil
		}
	}
	return nil, errors.New("找不到此对话")
}

func (s *Service) save() error {
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	return fio.WriteFileAtomic(filepath.Join(s.root, "state.json"), raw, 0o600)
}

func samePath(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func redact(text, key string) string {
	if key == "" {
		return text
	}
	return strings.ReplaceAll(text, key, "[已隐藏]")
}
