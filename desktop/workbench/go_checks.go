package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/subprocess"
	"golang.org/x/mod/modfile"
)

const goCheckID = "go"

type GoTestScope struct {
	Mode       string   `json:"mode"`
	Reason     string   `json:"reason,omitempty"`
	Packages   []string `json:"packages,omitempty"`
	AnalysisMS int64    `json:"analysisMs,omitempty"`
}

func rootGoModule(workdir string) bool {
	info, err := os.Lstat(filepath.Join(workdir, "go.mod"))
	return err == nil && info.Mode().IsRegular()
}

type goPackage struct {
	ImportPath, Dir                             string
	Deps, Imports, TestImports, XTestImports    []string
	EmbedFiles, TestEmbedFiles, XTestEmbedFiles []string
	Incomplete                                  bool
}

func goCheckCommand(ctx context.Context, workdir, key string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = workdir
	cmd.Env = append(agent.CommandEnvironment(key), "GOWORK=off", "GOFLAGS=", "GOENV=off", "GOTOOLCHAIN=local")
	cmd.WaitDelay = 2 * time.Second
	subprocess.HideConsole(cmd)
	return cmd
}

// planGoChecks uses only the frozen review tree and the active Go build graph.
// Unknown inputs trigger a wider test instead of a partial pass.
func planGoChecks(ctx context.Context, workdir string, files []ReviewFile, key string, full bool) *GoTestScope {
	if !rootGoModule(workdir) {
		return &GoTestScope{Mode: "project", Reason: "当前快照没有根 Go 模块"}
	}
	if _, err := os.Lstat(filepath.Join(workdir, "go.work")); !errors.Is(err, os.ErrNotExist) {
		return &GoTestScope{Mode: "project", Reason: "Go 工作区需要项目全量检查"}
	}
	if usesExternalGoModule(workdir) {
		return &GoTestScope{Mode: "project", Reason: "Go 模块引用了快照外的本地依赖"}
	}
	checked := make(map[string]bool)
	for _, file := range files {
		parent := path.Dir(file.Path)
		if parent != "." && path.Base(file.Path) == "go.mod" {
			return &GoTestScope{Mode: "project", Reason: "改动涉及 Go 子模块"}
		}
		for dir := parent; dir != "." && dir != "/" && !checked[dir]; dir = path.Dir(dir) {
			checked[dir] = true
			if rootGoModule(filepath.Join(workdir, filepath.FromSlash(dir))) {
				return &GoTestScope{Mode: "project", Reason: "改动涉及 Go 子模块"}
			}
		}
	}
	if full || len(files) == 0 {
		return &GoTestScope{Mode: "full"}
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Path, ".go") {
			return &GoTestScope{Mode: "full", Reason: "依赖、配置或资源文件有变更"}
		}
	}

	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := goCheckCommand(listCtx, workdir, key, "list",
		"-json=ImportPath,Dir,Deps,Imports,TestImports,XTestImports,EmbedFiles,TestEmbedFiles,XTestEmbedFiles,Incomplete", "./...")
	subprocess.CancelCommandTree(cmd)
	data, err := cmd.Output()
	if err != nil {
		return &GoTestScope{Mode: "full", Reason: "无法取得完整的 Go 包依赖关系"}
	}
	return selectGoPackages(workdir, files, bytes.NewReader(data))
}

func usesExternalGoModule(workdir string) bool {
	raw, err := os.ReadFile(filepath.Join(workdir, "go.mod"))
	if err != nil {
		return false
	}
	module, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		// Let go test report the invalid module file.
		return false
	}
	if len(module.Replace) == 0 {
		return false
	}
	root, err := filepath.EvalSymlinks(workdir)
	if err != nil {
		return true
	}
	for _, replacement := range module.Replace {
		if replacement.New.Version != "" {
			continue
		}
		local := filepath.FromSlash(replacement.New.Path)
		if !filepath.IsAbs(local) {
			local = filepath.Join(root, local)
		}
		target, err := filepath.EvalSymlinks(local)
		if err != nil {
			return true
		}
		rel, err := filepath.Rel(root, target)
		if err != nil || !filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// Follow reverse imports transitively, including imports and embedded files
// used only by tests. The selected patterns are independent argv entries.
func selectGoPackages(workdir string, files []ReviewFile, data io.Reader) *GoTestScope {
	dirs, owners := make(map[string]string), make(map[string][]string)
	dependents := make(map[string][]string)
	decoder := json.NewDecoder(data)
	for {
		var pkg goPackage
		err := decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || pkg.ImportPath == "" || strings.HasPrefix(pkg.ImportPath, "-") || strings.Contains(pkg.ImportPath, "...") || pkg.Dir == "" || pkg.Incomplete {
			return &GoTestScope{Mode: "full", Reason: "无法取得完整的 Go 包依赖关系"}
		}
		rel, err := filepath.Rel(workdir, pkg.Dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return &GoTestScope{Mode: "full", Reason: "无法取得完整的 Go 包依赖关系"}
		}
		dir := filepath.ToSlash(rel)
		dirs[dir] = pkg.ImportPath
		for _, group := range [][]string{pkg.Deps, pkg.Imports, pkg.TestImports, pkg.XTestImports} {
			for _, imported := range group {
				dependents[imported] = append(dependents[imported], pkg.ImportPath)
			}
		}
		for _, group := range [][]string{pkg.EmbedFiles, pkg.TestEmbedFiles, pkg.XTestEmbedFiles} {
			for _, file := range group {
				name := path.Join(dir, filepath.ToSlash(file))
				owners[name] = append(owners[name], pkg.ImportPath)
			}
		}
	}

	selected := make(map[string]bool)
	var queue []string
	add := func(pkg string) {
		if !selected[pkg] {
			selected[pkg] = true
			queue = append(queue, pkg)
		}
	}
	for _, file := range files {
		pkg := dirs[path.Dir(file.Path)]
		if pkg == "" {
			return &GoTestScope{Mode: "full", Reason: "部分改动无法定位到当前 Go 包"}
		}
		add(pkg)
		for _, importer := range owners[file.Path] {
			add(importer)
		}
	}
	for i := 0; i < len(queue); i++ {
		for _, dependent := range dependents[queue[i]] {
			add(dependent)
		}
	}
	if len(queue) == 0 || len(queue) == len(dirs) {
		return &GoTestScope{Mode: "full", Reason: "改动覆盖整个 Go 模块"}
	}
	var argsSize int
	for _, pkg := range queue {
		argsSize += len(pkg) + 4
	}
	if argsSize >= 16<<10 {
		return &GoTestScope{Mode: "full", Reason: "受影响的 Go 包范围过大"}
	}
	slices.Sort(queue)
	return &GoTestScope{Mode: "affected", Packages: queue}
}

func (s *Service) verifyGoSnapshot(ctx context.Context, run *verificationRun, review *snapshot, workdir string, checks []CheckState, key string) (passed int, failed int, err error) {
	started := time.Now()
	scope := planGoChecks(ctx, workdir, review.Files, key, run.mode == fullGoChecks)
	scope.AnalysisMS = time.Since(started).Milliseconds()
	if ctx.Err() != nil {
		return 0, 0, nil
	}
	s.mu.Lock()
	run.goScope = scope
	s.mu.Unlock()
	s.publish(Event{ChatID: run.chatID, Kind: "checks_progress", CheckRunID: run.id, Background: true})
	var result CheckResult
	var changed bool
	if scope.Mode == "project" {
		started := time.Now()
		result.Status, result.Output = "passed", "已运行项目检查，日志见各检查项。"
		if slices.ContainsFunc(checks, func(check CheckState) bool { return check.ID == "test" }) {
			passed, failed, err = s.verifySnapshot(ctx, run, review, workdir, checks, key)
			if err != nil || failed != 0 {
				result.Status = "failed"
			}
		} else {
			result.Status, result.Output = "error", "请在设置中配置涵盖 Go 工作区或子模块的测试命令。"
			failed = 1
		}
		result.FinishedAt, result.DurationMS = time.Now(), time.Since(started).Milliseconds()
	} else {
		patterns := scope.Packages
		if scope.Mode == "full" {
			patterns = []string{"./..."}
		}
		args := append([]string{"test", "-count=1"}, patterns...)
		checkCtx, cancel := context.WithTimeout(ctx, backgroundCheckTimeout)
		defer cancel()
		result = captureCheck(checkCtx, "go "+strings.Join(args, " "), key, func() (string, error) {
			return agent.RunValidationProcess(goCheckCommand(checkCtx, workdir, key, args...))
		})
		if result.Status == "passed" {
			passed = 1
		} else if result.Status != "cancelled" {
			failed = 1
		}
	}
	if ctx.Err() != nil {
		result.Status = "cancelled"
	} else if err == nil {
		changed, err = s.checkSnapshotChanged(workdir, review)
	}
	s.mu.Lock()
	thread, saveErr := s.chat(run.chatID)
	if saveErr == nil {
		saveErr = s.saveCheckResult(thread, savedCheck{
			ID: goCheckID, RunID: run.id, Snapshot: review.checkSnapshot(), Changed: changed || err != nil, Result: result, GoScope: scope,
		})
	}
	s.mu.Unlock()
	if changed {
		err = errors.Join(err, errors.New("检查修改了快照中的源文件"))
	}
	return passed, failed, errors.Join(err, saveErr)
}
