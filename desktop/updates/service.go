// Package updates checks trusted GitHub metadata and hands verified desktop
// binaries to the Wails restart helper.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Stringadmin/BoltCode/internal/fio"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"golang.org/x/mod/semver"
)

type Preferences struct {
	Automatic bool   `json:"automatic"`
	Source    string `json:"source"`
}

type State struct {
	Revision    uint64      `json:"revision"`
	Current     string      `json:"current"`
	Stage       string      `json:"stage"`
	Latest      string      `json:"latest,omitempty"`
	ReleaseURL  string      `json:"releaseUrl"`
	LastChecked string      `json:"lastChecked,omitempty"`
	Error       string      `json:"error,omitempty"`
	Written     int64       `json:"written,omitempty"`
	Total       int64       `json:"total,omitempty"`
	Route       string      `json:"route,omitempty"`
	Supported   bool        `json:"supported"`
	Preview     bool        `json:"preview"`
	Preferences Preferences `json:"preferences"`
}

type Service struct {
	mu        sync.Mutex
	job       sync.Mutex
	root      string
	state     State
	source    source
	next      *candidate
	cached    string
	engine    *updater.Updater
	payload   stagedProvider
	reserve   func() (func(), error)
	onChanged func(State)
	ctx       context.Context
	cancel    context.CancelFunc
}

func New(root, current string, engine *updater.Updater, reserve func() (func(), error), onChanged func(State)) *Service {
	prefs := Preferences{Automatic: true, Source: "github"}
	if raw, err := os.ReadFile(filepath.Join(root, "settings.json")); err == nil {
		_ = json.Unmarshal(raw, &prefs)
	}
	if prefs.Source != "china" {
		prefs.Source = "github"
	}
	ctx, cancel := context.WithCancel(context.Background())
	current = strings.TrimPrefix(strings.TrimSpace(current), "v")
	s := &Service{root: root, engine: engine, reserve: reserve, source: githubSource(), onChanged: onChanged, ctx: ctx, cancel: cancel}
	s.state = State{
		Current: current, Supported: runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && semver.IsValid(version(current)),
		Preview: semver.Prerelease(version(current)) != "", Preferences: prefs, ReleaseURL: releasePage, Stage: "idle",
	}
	if s.state.Supported {
		syncInstalledVersion(current)
		err := engine.Init(updater.Config{CurrentVersion: current, Providers: []updater.Provider{&s.payload}, Window: updater.WindowNone})
		if err != nil {
			s.state.Supported = false
			s.state.Error = err.Error()
		}
	}
	return s
}

// Start and Close are tied to the application's lifecycle. Periodic checks do
// not take over the UI or close the running workbench.
func Start(s *Service) {
	if !s.state.Supported {
		return
	}
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-timer.C:
				if state := s.State(); state.Preferences.Automatic && state.Stage != "ready" {
					_ = s.Check()
				}
				timer.Reset(6 * time.Hour)
			}
		}
	}()
}

func Close(s *Service) { s.cancel() }

func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Service) change(edit func(*State)) {
	s.mu.Lock()
	edit(&s.state)
	s.state.Revision++
	state := s.state
	s.mu.Unlock()
	if s.onChanged != nil {
		s.onChanged(state)
	}
}

func (s *Service) SetPreferences(prefs Preferences) error {
	if prefs.Source != "github" && prefs.Source != "china" {
		return errors.New("无效的更新下载线路")
	}
	raw, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	if err := fio.WriteFileAtomic(filepath.Join(s.root, "settings.json"), raw, 0600); err != nil {
		return err
	}
	s.change(func(state *State) { state.Preferences = prefs })
	return nil
}

func (s *Service) Check() error {
	if !s.job.TryLock() {
		return nil
	}
	defer s.job.Unlock()
	state := s.State()
	if !state.Supported {
		return errors.New("当前构建不支持自动更新")
	}
	if state.Stage == "installing" {
		return nil
	}
	s.change(func(state *State) {
		state.Stage, state.Error = "checking", ""
	})
	next, err := s.source.check(s.ctx, state.Current, state.Preview)
	if err != nil {
		if state.Stage == "ready" {
			s.fail("ready", err)
		} else {
			s.next, s.cached = nil, ""
			s.fail("error", err)
		}
		return nil
	}
	stillReady := next != nil && s.next != nil && s.cached != "" &&
		next.version == s.next.version && next.digest == s.next.digest
	s.next = next
	if !stillReady {
		s.cached = ""
	}
	s.change(func(state *State) {
		state.LastChecked = time.Now().Format(time.RFC3339)
		if stillReady {
			state.Stage = "ready"
		} else {
			state.Stage, state.Latest, state.ReleaseURL, state.Written, state.Total, state.Route = "current", "", releasePage, 0, 0, ""
			if next != nil {
				state.Stage, state.Latest, state.ReleaseURL, state.Total = "available", next.version, next.url, next.asset.Size
			}
		}
	})
	if next != nil && !stillReady && s.State().Preferences.Automatic {
		s.download()
	}
	return nil
}

func (s *Service) Download() error {
	if !s.job.TryLock() {
		return nil
	}
	defer s.job.Unlock()
	if s.next == nil || s.State().Stage == "installing" {
		return errors.New("请先检查更新")
	}
	s.download()
	return nil
}

func (s *Service) download() {
	next := *s.next
	china := s.State().Preferences.Source == "china"
	s.change(func(state *State) {
		state.Stage, state.Error, state.Written, state.Route = "downloading", "", 0, ""
	})
	path, err := s.source.download(s.ctx, filepath.Join(s.root, "packages"), next, china, func(route string, written, total int64) {
		s.change(func(state *State) { state.Route, state.Written, state.Total = route, written, total })
	})
	if err != nil {
		s.fail("available", err)
		return
	}
	s.cached = path
	s.change(func(state *State) { state.Stage = "ready" })
}

func (s *Service) Install() error {
	if !s.job.TryLock() {
		return errors.New("正在处理更新，请稍候")
	}
	defer s.job.Unlock()
	if s.next == nil || s.cached == "" || s.State().Stage != "ready" {
		return errors.New("请先下载更新")
	}
	release, err := s.reserve()
	if err != nil {
		return err
	}
	s.change(func(state *State) { state.Stage, state.Error = "installing", "" })
	if err := s.install(); err != nil {
		release()
		stage := "ready"
		if s.cached == "" {
			stage = "available"
		}
		s.fail(stage, err)
	}
	return nil
}

func (s *Service) fail(stage string, err error) {
	s.change(func(state *State) {
		state.Error, state.Stage = err.Error(), stage
		if stage == "error" {
			state.Latest, state.ReleaseURL, state.Total, state.Written, state.Route = "", releasePage, 0, 0, ""
		}
	})
}

func (s *Service) install() error {
	// Recheck the cached release before extracting its executable. Wails
	// stages and checks the extracted executable again before its atomic swap.
	if err := verify(s.cached, s.next.asset.Size, s.next.digest); err != nil {
		s.cached = ""
		return err
	}
	dir, err := os.MkdirTemp(s.root, "restart-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "BoltCode.exe")
	digest, size, err := extractBinary(s.cached, binary)
	if err != nil {
		return err
	}
	s.payload.path = binary
	s.payload.release = updater.Release{
		Version:      s.next.version,
		Artifact:     updater.Artifact{Filename: "BoltCode.exe", Filetype: "exe", Size: size},
		Verification: &updater.Verification{DigestAlgo: "sha256", Digest: digest},
	}
	defer func() { s.payload.path = ""; s.payload.release = updater.Release{} }()
	if _, err := s.engine.Check(s.ctx); err != nil {
		return err
	}
	if err := s.engine.DownloadAndInstall(s.ctx); err != nil {
		return err
	}
	return s.engine.Restart(s.ctx)
}
