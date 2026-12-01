package workbench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Stringadmin/BoltCode/internal/fio"
	"github.com/Stringadmin/BoltCode/internal/idgen"
)

const folderFileLimit = 4 << 20
const folderRoundLimit = 24 << 20

type folderFileVersion struct {
	Exists bool        `json:"exists"`
	Mode   fs.FileMode `json:"mode,omitempty"`
	Data   []byte      `json:"data,omitempty"`
}

type folderFileChange struct {
	Path   string            `json:"path"`
	Before folderFileVersion `json:"before"`
	After  folderFileVersion `json:"after"`
}

type folderRecorder struct {
	root    *os.Root
	changes map[string]folderFileChange
	skipped map[string]bool
	dirty   bool
	size    int
}

type FolderChangeDetail struct {
	Before       string `json:"before"`
	After        string `json:"after"`
	BeforeExists bool   `json:"beforeExists"`
	AfterExists  bool   `json:"afterExists"`
	Binary       bool   `json:"binary"`
	Truncated    bool   `json:"truncated"`
}

func folderCheckpointPath(root, chatID, turnID string) string {
	return filepath.Join(root, "folder-checkpoints", chatID, turnID+".json")
}

func (r *folderRecorder) observe(paths []string) func() {
	if len(paths) == 0 {
		return nil
	}
	r.dirty = true
	names := make([]string, 0, len(paths))
	for _, name := range paths {
		if filepath.IsAbs(name) {
			var err error
			name, err = filepath.Rel(r.root.Name(), name)
			if err != nil {
				r.skipped[name] = true
				continue
			}
		}
		name = filepath.ToSlash(filepath.Clean(name))
		if r.skipped[name] || slices.Contains(names, name) {
			continue
		}
		version, err := readFolderVersion(r.root, name)
		old, tracked := r.changes[name]
		if err != nil || (tracked && !sameFolderVersion(old.After, version)) || (!tracked && (len(r.changes) >= 200 || r.size+2*len(version.Data) > folderRoundLimit)) {
			r.skip(name)
			continue
		}
		if !tracked {
			r.changes[name] = folderFileChange{Path: name, Before: version, After: version}
			r.size += 2 * len(version.Data)
		}
		names = append(names, name)
	}
	return func() {
		for _, name := range names {
			change := r.changes[name]
			version, err := readFolderVersion(r.root, name)
			if err != nil || r.size-len(change.After.Data)+len(version.Data) > folderRoundLimit {
				r.skip(name)
				continue
			}
			r.size += len(version.Data) - len(change.After.Data)
			change.After = version
			r.changes[name] = change
		}
	}
}

func (r *folderRecorder) skip(name string) {
	if entry, ok := r.changes[name]; ok {
		r.size -= len(entry.Before.Data) + len(entry.After.Data)
		delete(r.changes, name)
	}
	r.skipped[name] = true
}

func (r *folderRecorder) save(path string) ([]UndoFile, error) {
	var changed []folderFileChange
	for _, entry := range r.changes {
		if !sameFolderVersion(entry.Before, entry.After) {
			changed = append(changed, entry)
		}
	}
	if len(changed) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, nil
	}
	slices.SortFunc(changed, func(a, b folderFileChange) int { return strings.Compare(a.Path, b.Path) })
	raw, err := json.Marshal(changed)
	if err != nil {
		return nil, err
	}
	files := make([]UndoFile, 0, len(changed))
	for _, change := range changed {
		files = append(files, folderUndoItem(change))
	}
	return files, fio.WriteFileAtomic(path, raw, 0o600)
}

func sameFolderVersion(a, b folderFileVersion) bool {
	return a.Exists == b.Exists && a.Mode == b.Mode && bytes.Equal(a.Data, b.Data)
}

func readFolderVersion(root *os.Root, name string) (folderFileVersion, error) {
	if !referencePath(name) || strings.ContainsRune(name, ':') {
		return folderFileVersion{}, errors.New("文件路径无效")
	}
	parts := strings.Split(name, "/")
	for i := 1; i < len(parts); i++ {
		info, err := root.Lstat(strings.Join(parts[:i], "/"))
		if errors.Is(err, fs.ErrNotExist) {
			return folderFileVersion{}, nil
		}
		if err != nil {
			return folderFileVersion{}, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return folderFileVersion{}, errors.New("文件路径包含链接或非目录项")
		}
	}
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return folderFileVersion{}, nil
	}
	if err != nil {
		return folderFileVersion{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > folderFileLimit {
		return folderFileVersion{}, errors.New("仅记录 4 MB 以内的普通文件")
	}
	file, err := root.Open(name)
	if err != nil {
		return folderFileVersion{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, folderFileLimit+1))
	if err != nil || len(data) > folderFileLimit {
		return folderFileVersion{}, errors.New("文件读取失败或超出快照大小")
	}
	return folderFileVersion{Exists: true, Mode: info.Mode().Perm(), Data: data}, nil
}

func (s *Service) readFolderChanges(thread *storedChat, turnID string) ([]folderFileChange, error) {
	if !thread.FolderWorkspace || !idgen.Validate(turnID) || !idgen.Validate(thread.ID) {
		return nil, errors.New("文件夹改动记录无效")
	}
	raw, err := os.ReadFile(folderCheckpointPath(s.root, thread.ID, turnID))
	if err != nil {
		return nil, fmt.Errorf("无法读取文件夹改动记录：%w", err)
	}
	var files []folderFileChange
	err = json.Unmarshal(raw, &files)
	return files, err
}

func (s *Service) FolderDiff(id, turnID, name string) (FolderChangeDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, err := s.chat(id)
	if err != nil {
		return FolderChangeDetail{}, err
	}
	files, err := s.readFolderChanges(thread, turnID)
	if err != nil {
		return FolderChangeDetail{}, err
	}
	for _, entry := range files {
		if entry.Path != name {
			continue
		}
		view := FolderChangeDetail{BeforeExists: entry.Before.Exists, AfterExists: entry.After.Exists}
		if !utf8.Valid(entry.Before.Data) || !utf8.Valid(entry.After.Data) ||
			bytes.ContainsRune(entry.Before.Data, 0) || bytes.ContainsRune(entry.After.Data, 0) {
			view.Binary = true
			return view, nil
		}
		const previewLimit = 96 << 10
		view.Truncated = len(entry.Before.Data) > previewLimit || len(entry.After.Data) > previewLimit
		view.Before = strings.ToValidUTF8(string(entry.Before.Data[:min(previewLimit, len(entry.Before.Data))]), "")
		view.After = strings.ToValidUTF8(string(entry.After.Data[:min(previewLimit, len(entry.After.Data))]), "")
		return view, nil
	}
	return FolderChangeDetail{}, errors.New("文件不在此轮记录中")
}

func previewFolderUndo(root *os.Root, files []folderFileChange) UndoPreview {
	view := UndoPreview{Partial: true, AlreadyRestored: len(files) > 0}
	for _, change := range files {
		file := folderUndoItem(change)
		current, err := readFolderVersion(root, change.Path)
		switch {
		case err != nil:
			file.Block = "无法核对当前文件"
		case sameFolderVersion(current, change.Before):
			file.Restored = true
		case !sameFolderVersion(current, change.After):
			file.Block = "本轮结束后已改动"
		}
		view.AlreadyRestored = view.AlreadyRestored && file.Restored
		view.Allowed = view.Allowed || file.Block == ""
		view.Files = append(view.Files, file)
	}
	return view
}

func folderUndoItem(change folderFileChange) UndoFile {
	file := UndoFile{Path: change.Path, Action: "恢复"}
	if !change.Before.Exists {
		file.Action = "移除"
	}
	return file
}

func restoreFolderFile(root *os.Root, change folderFileChange) error {
	current, err := readFolderVersion(root, change.Path)
	if err != nil {
		return err
	}
	if sameFolderVersion(current, change.Before) {
		return nil
	}
	if !sameFolderVersion(current, change.After) {
		return fmt.Errorf("%s 已更新，保留当前文件", change.Path)
	}
	if !change.Before.Exists {
		return root.Remove(change.Path)
	}
	parent := filepath.Dir(change.Path)
	if err := root.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(parent, ".boltcode-restore-"+idgen.New("f"))
	file, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, change.Before.Mode)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = file.Write(change.Before.Data)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return root.Rename(tmp, change.Path)
}

func (s *Service) folderUndoContext(id, turnID string) (*storedChat, *os.Root, []folderFileChange, error) {
	if s.active != nil || s.checking != nil || s.closed {
		return nil, nil, nil, errors.New("请在任务结束后撤回改动")
	}
	thread, err := s.chat(id)
	if err != nil {
		return nil, nil, nil, err
	}
	if thread.Archived || thread.Merged {
		return nil, nil, nil, errors.New("此对话当前无法撤回改动")
	}
	files, err := s.readFolderChanges(thread, turnID)
	if err != nil {
		return nil, nil, nil, err
	}
	root, err := os.OpenRoot(thread.Repository)
	return thread, root, files, err
}

func (s *Service) UndoFolderFiles(id, turnID string, names []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	thread, root, files, err := s.folderUndoContext(id, turnID)
	if err != nil {
		return err
	}
	defer root.Close()
	view := previewFolderUndo(root, files)
	if len(names) == 0 && !view.AlreadyRestored {
		return errors.New("请选择要恢复的文件")
	}
	for _, name := range names {
		index := slices.IndexFunc(view.Files, func(file UndoFile) bool { return file.Path == name })
		if index < 0 || view.Files[index].Block != "" {
			return fmt.Errorf("%s 无法安全恢复，请刷新预览", name)
		}
	}
	changed := false
	for i, entry := range files {
		if !slices.Contains(names, entry.Path) || view.Files[i].Restored {
			continue
		}
		if err := restoreFolderFile(root, entry); err != nil {
			if changed {
				err = errors.Join(err, s.saveUndo(thread, turnID, false))
			}
			return fmt.Errorf("恢复 %s：%w，可刷新预览后重试", entry.Path, err)
		}
		changed = true
	}
	return s.saveUndo(thread, turnID, previewFolderUndo(root, files).AlreadyRestored)
}

func (result *TurnResult) projectChecks(thread *storedChat, checks ProjectChecks, turnID string) {
	if result.Folder {
		return
	}
	index := slices.IndexFunc(thread.Checkpoints, func(check roundCheckpoint) bool { return check.ID == turnID })
	for _, check := range checks.configured() {
		saved := -1
		if index >= 0 {
			tree := thread.Checkpoints[index].After
			saved = slices.IndexFunc(thread.CheckResults, func(entry savedCheck) bool {
				return entry.ID == check.ID && entry.Snapshot.Tree == tree && entry.Result.Command == check.Command && !entry.Changed
			})
		}
		if saved < 0 {
			result.Pending++
		} else {
			switch thread.CheckResults[saved].Result.Status {
			case "passed":
				result.Passed++
			case "failed", "error", "timeout":
				result.Failed++
			default:
				result.Pending++
			}
		}
	}
}
