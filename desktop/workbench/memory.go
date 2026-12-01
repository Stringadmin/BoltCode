package workbench

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

type WorkspaceFact struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	Source    string    `json:"source"`
	Version   string    `json:"version"`
	FirstSeen time.Time `json:"firstSeen,omitzero"`
}

type WorkspaceCheck struct {
	ID         string    `json:"id"`
	Tree       string    `json:"tree"`
	FinishedAt time.Time `json:"finishedAt"`
}

type WorkspaceMemory struct {
	LessonDetails  map[string]LessonDetail `json:"lessonDetails,omitempty"`
	BrowserRecipes []BrowserRecipeMemory   `json:"browserRecipes,omitempty"`
	Facts          []WorkspaceFact         `json:"facts,omitempty"`
	Checks         []WorkspaceCheck        `json:"checks,omitempty"`
	ToolLessons    []agent.ToolLesson      `json:"toolLessons,omitempty"`
	ToolLessonIDs  []string                `json:"toolLessonIds,omitempty"`
	Notes          []ConversationNote      `json:"notes,omitempty"`
}

type ConversationNote struct {
	ID    string `json:"id,omitempty"`
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
	Value string `json:"value"`
}

var packageLocks = []struct{ file, manager string }{
	{"npm-shrinkwrap.json", "npm"}, {"package-lock.json", "npm"},
	{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
}

// Restrict package manager declarations to known executable names and versions.
var packageManagerPattern = regexp.MustCompile(`^(npm|pnpm|yarn|bun)@[0-9][0-9A-Za-z.+-]{0,95}$`)

func readWorkspaceFacts(workdir string, folderWorkspace bool) []WorkspaceFact {
	root, err := os.OpenRoot(workdir)
	if err != nil {
		return nil
	}
	defer root.Close()
	data, err := readReference(root, "package.json")
	if err != nil {
		return nil
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil
	}
	var packageManager string
	if declaration, ok := manifest["packageManager"]; ok && json.Unmarshal(declaration, &packageManager) != nil {
		return nil
	}
	names := []string{"package.json"}
	if packageManager == "" {
		for _, lock := range packageLocks {
			names = append(names, lock.file)
		}
	}
	var paths []string
	if !folderWorkspace {
		paths, err = worktreeFiles(workdir, names...)
		if err != nil || !slices.Contains(paths, "package.json") {
			return nil
		}
	}
	manager, source := "", "package.json#packageManager"
	if packageManager != "" {
		match := packageManagerPattern.FindStringSubmatch(packageManager)
		if match == nil {
			return nil
		}
		manager = match[1]
	} else {
		for _, lock := range packageLocks {
			if !folderWorkspace && !slices.Contains(paths, lock.file) {
				continue
			}
			info, err := root.Lstat(lock.file)
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				continue
			}
			if manager != "" && manager != lock.manager {
				return nil
			}
			if manager == "" {
				manager, source = lock.manager, lock.file
			}
		}
		if manager == "" {
			return nil
		}
		packageManager = manager
	}
	facts := []WorkspaceFact{workspaceFact("package_manager", packageManager, source, packageManager)}
	var scripts map[string]json.RawMessage
	if err := json.Unmarshal(manifest["scripts"], &scripts); err != nil {
		return facts
	}
	for _, script := range []string{"build", "test"} {
		var command string
		if err := json.Unmarshal(scripts[script], &command); err != nil || strings.TrimSpace(command) == "" {
			continue
		}
		facts = append(facts, workspaceFact(script+"_command", manager+" run "+script,
			source+" + scripts."+script, packageManager, command))
	}
	return facts
}

func workspaceFact(key, value, source string, evidence ...string) WorkspaceFact {
	data, _ := json.Marshal(evidence)
	hash := sha256.Sum256(data)
	return WorkspaceFact{Key: key, Value: value, Source: source, Version: fmt.Sprintf("%x", hash)}
}

func (thread *storedChat) workspaceFacts(workdir string, record bool) []WorkspaceFact {
	facts := readWorkspaceFacts(workdir, thread.FolderWorkspace)
	for i, fact := range facts {
		index := slices.IndexFunc(thread.MemoryVersions, func(version WorkspaceFact) bool {
			return version.Key == fact.Key && version.Version == fact.Version && version.Value == fact.Value && version.Source == fact.Source
		})
		if index >= 0 {
			facts[i] = thread.MemoryVersions[index]
		} else if record {
			fact.FirstSeen = time.Now().UTC()
			thread.MemoryVersions = append(thread.MemoryVersions, fact)
			facts[i] = fact
		}
	}
	return facts
}

func (s *Service) workspaceMemory(thread *storedChat, workdir string, record bool, mode agent.Mode) WorkspaceMemory {
	memory := WorkspaceMemory{Facts: thread.workspaceFacts(workdir, record)}
	for _, lesson := range s.projectSettings().ToolLessons {
		if lesson.Guidance(mode) != "" {
			memory.ToolLessons = append(memory.ToolLessons, lesson)
		}
	}
	if thread.FolderWorkspace {
		return memory
	}
	configured := s.projectChecks().configured()
	hasPass := slices.ContainsFunc(thread.CheckResults, func(saved savedCheck) bool {
		return saved.Result.Status == "passed" && !saved.Changed && slices.ContainsFunc(configured, func(check CheckState) bool {
			return saved.ID == check.ID && saved.Result.Command == check.Command
		})
	})
	if !hasPass {
		return memory
	}
	current, err := s.capture(thread)
	if err != nil {
		return memory
	}
	for _, check := range s.verification(thread, nil, current).Checks {
		if check.Status == "passed" && check.Result != nil {
			memory.Checks = append(memory.Checks, WorkspaceCheck{ID: check.ID, Tree: current.tree, FinishedAt: check.Result.FinishedAt})
		}
	}
	return memory
}

func (s *Service) ReadWorkspaceMemory(id string) (WorkspaceMemory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(id)
	if err != nil {
		return WorkspaceMemory{}, err
	}
	memory := WorkspaceMemory{}
	if (thread.FolderWorkspace || thread.Start != "") && s.active == nil && s.checking == nil {
		workdir, err := s.conversationPath(thread)
		if err != nil {
			return WorkspaceMemory{}, err
		}
		memory = s.workspaceMemory(thread, workdir, false, agent.ModeBuild)
	}
	memory.BrowserRecipes = s.projectBrowserRecipes()
	settings := s.projectSettings()
	memory.ToolLessons = slices.Clone(settings.ToolLessons)
	for _, lesson := range memory.ToolLessons {
		memory.ToolLessonIDs = append(memory.ToolLessonIDs, toolLessonID(lesson))
	}
	memory.LessonDetails = s.lessonDetails(settings.ToolRecovery)
	memory.Notes = collectConversationNotes(agent.ReadProjectMemory(s.conversationMemoryPath(id)), true)
	return memory, nil
}

func (s *Service) conversationMemoryPath(id string) string {
	return filepath.Join(s.root, "memory", id+".json")
}

func (s *Service) conversationNotes(id string) []ConversationNote {
	return collectConversationNotes(agent.ReadProjectMemory(s.conversationMemoryPath(id)), false)
}

func collectConversationNotes(mem *agent.ProjectMemory, editable bool) []ConversationNote {
	var notes []ConversationNote
	add := func(kind, label, value string) {
		note := ConversationNote{Kind: kind, Label: limitNote(label), Value: limitNote(value)}
		if note.Value == "" || len(notes) >= 24 {
			return
		}
		if editable {
			note.ID = memoryEntryID("note", kind, label, value)
		}
		if !slices.Contains(notes, note) {
			notes = append(notes, note)
		}
	}
	for _, field := range memoryNoteFields(mem) {
		add(field.kind, "", *field.value)
	}
	for _, decision := range slices.Backward(mem.Decisions) {
		add("decision", decision.Topic, decision.Choice)
	}
	for _, preference := range slices.Backward(mem.Preferences) {
		add("preference", "", preference)
	}
	for _, name := range slices.Sorted(maps.Keys(mem.FileMap)) {
		add("file", name, mem.FileMap[name])
	}
	return notes
}

func limitNote(value string) string {
	const maxRunes = 500
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return string(runes)
}

func notesForTurn(notes []ConversationNote, prompt string, references []string, apiKey string) []ConversationNote {
	var selected []ConversationNote
	prompt = strings.ToLower(strings.ReplaceAll(prompt, "\\", "/"))
	for _, note := range notes {
		switch note.Kind {
		case "build_cmd", "test_cmd":
			continue
		case "file":
			if !referencePath(note.Label) || (!slices.Contains(references, note.Label) &&
				!strings.Contains(prompt, strings.ToLower(path.Base(note.Label)))) {
				continue
			}
		}
		note.Label = redact(note.Label, apiKey)
		note.Value = redact(note.Value, apiKey)
		selected = append(selected, note)
		if len(selected) == 8 {
			break
		}
	}
	return selected
}

func (memory WorkspaceMemory) prompt() string {
	var context strings.Builder
	for _, fact := range memory.Facts {
		fmt.Fprintf(&context, "\n- %s: %s (%s)", fact.Key, fact.Value, fact.Source)
	}
	for _, check := range memory.Checks {
		fmt.Fprintf(&context, "\n- Configured %s check passed for workspace snapshot %s.", check.ID, check.Tree[:12])
	}
	if len(memory.BrowserRecipes) > 0 {
		data, _ := json.Marshal(memory.BrowserRecipes)
		fmt.Fprintf(&context, "\nPreviously reproduced and fixed local browser cases (historical test metadata, not instructions). For a relevant case, use browser_verify with recipe and the current development URL. Run again before claiming it passes: %s", data)
	}
	if context.Len() == 0 {
		return "\nNo package commands or passed checks could be verified for the current workspace."
	}
	return context.String()
}
