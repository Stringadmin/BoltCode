package workbench

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
)

// Re-exec the test binary as a real HTTP child of the preview shell; the
// checkout and user machine do not need an installed web development stack.
func TestPreviewHTTPFixture(t *testing.T) {
	if os.Getenv("BOLTCODE_PREVIEW_TEST_CHILD") != "1" {
		return
	}
	if os.Getenv("FIXTURE_SECRET") != "" {
		os.Exit(4)
	}
	dir, _ := os.Getwd()
	fmt.Println("fixture listening")
	err := http.ListenAndServe("127.0.0.1:"+os.Getenv("FIXTURE_PORT"), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, dir) }))
	if err != nil {
		os.Exit(3)
	}
}

func previewFixture(t *testing.T) (*Service, *execution, string, int) {
	t.Helper()
	folder := t.TempDir()
	s, err := New(t.TempDir(), func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	ConfigureDesktop(s, &checkDesktopHost{result: []byte(`{"status":"passed","steps":[{"status":"passed"},{"status":"passed"}]}`)})
	if _, err := s.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := s.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	bind, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := bind.Addr().(*net.TCPAddr).Port
	bind.Close()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const fakeKey = "local-fixture-key-for-preview-test"
	t.Setenv("FIXTURE_SECRET", fakeKey)
	run := &execution{id: chat.ID, workdir: folder, commandEnv: append(agent.CommandEnvironment(fakeKey), "BOLTCODE_PREVIEW_TEST_CHILD=1", "FIXTURE_PORT="+strconv.Itoa(port))}
	s.active = run
	t.Cleanup(func() { s.active = nil; Close(s) })
	return s, run, fmt.Sprintf(`echo "预览 ready" && "%s" -test.run=^TestPreviewHTTPFixture$`, binary), port
}

func TestManagedPreviewLifecycle(t *testing.T) {
	s, run, command, port := previewFixture(t)
	ctx := context.Background()
	allow := false
	prompts := 0
	approve := func(kind, detail string) bool {
		if kind != "preview_start" || !strings.Contains(detail, command) || !strings.Contains(detail, run.workdir) {
			t.Fatalf("incorrect prompt: %s %s", kind, detail)
		}
		prompts++
		return allow
	}
	start := func(r *execution) (PreviewStatus, error) { return s.startPreview(ctx, r, command, port, approve) }
	if _, err := start(run); err == nil || s.PreviewStatus(run.id).State != "stopped" {
		t.Fatal("denied start ran")
	}
	allow = true
	info, err := start(run)
	if err != nil || info.State != "ready" {
		t.Fatalf("start: %v %+v", err, info)
	}
	res, err := http.Get(info.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !sameDirectory(string(body), run.workdir) {
		t.Fatalf("wrong workspace: %q", body)
	}
	proc := s.previews[run.id]
	next := &execution{id: run.id, workdir: run.workdir, commandEnv: run.commandEnv}
	s.active = next
	if _, err := start(next); err != nil || s.previews[run.id] != proc || prompts != 2 {
		t.Fatalf("reuse: %v, prompts %d", err, prompts)
	}
	check, err := browserCheckRecipe(strings.Replace(info.URL, "127.0.0.1", "localhost", 1)+"/page", `[{"action":"assert_text","selector":"body","value":"abc"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.verifyPreviewOwner("other", &check); err == nil {
		t.Fatal("foreign chat used preview")
	}
	saved, err := s.runBrowserCheck(ctx, run.id, check, false)
	if err != nil || saved.PreviewKey == "" || saved.First.Status != "passed" {
		t.Fatalf("managed evidence: %+v %v", saved, err)
	}
	if err := s.StopPreview(run.id); err != nil {
		t.Fatal(err)
	}
	outsider, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("stopping left descendant listening: %v", err)
	}
	defer outsider.Close()
	if _, err := start(next); err == nil {
		t.Fatal("occupied port accepted")
	}
	host := s.desktopHost.(*checkDesktopHost)
	host.request = DesktopRequest{}
	s.active = nil
	if err := s.RerunBrowserCheck(run.id, saved.ID); err != nil {
		t.Fatal(err)
	}
	latest, _ := s.loadBrowserCheck(run.id, saved.ID)
	if host.request.Operation != "" || latest.Latest == nil || latest.Latest.Status != "error" {
		t.Fatal("replay accepted replacement server")
	}
	outsider.Close()
	s.active = next
	if _, err := start(next); err != nil {
		t.Fatal(err)
	}
	s.active = nil
	if err := s.RerunBrowserCheck(run.id, saved.ID); err != nil {
		t.Fatal(err)
	}
	latest, _ = s.loadBrowserCheck(run.id, saved.ID)
	if latest.Latest.Status != "passed" {
		t.Fatalf("restarting original preview did not restore replay: %+v", latest.Latest)
	}
	Close(s)
	requirePortReleased(t, port)
}

func requirePortReleased(t *testing.T, port int) {
	t.Helper()
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("port not released: %v", err)
	}
	ln.Close()
}

func TestManagedPreviewConflictingListenerAfterLaunch(t *testing.T) {
	s, run, _, port := previewFixture(t)
	started := make(chan struct{})
	s.emit = func(e Event) {
		if e.Kind == "preview_changed" {
			select {
			case <-started:
			default:
				close(started)
			}
		}
	}
	result := make(chan error, 1)
	go func() {
		_, err := s.startPreview(context.Background(), run, "ping -n 8 127.0.0.1 >nul", port, func(string, string) bool { return true })
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no start event")
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := <-result; err == nil || !strings.Contains(err.Error(), "其他进程") {
		t.Fatalf("foreign listener: %v", err)
	}
	if err := s.StopPreview(run.id); err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("stopping preview killed unrelated listener: %v", err)
	}
	conn.Close()
}

func TestManagedPreviewCleanup(t *testing.T) {
	for _, action := range []string{"archive", "delete", "browser-off", "switch-project"} {
		t.Run(action, func(t *testing.T) {
			s, run, command, port := previewFixture(t)
			if _, err := s.startPreview(context.Background(), run, command, port, func(string, string) bool { return true }); err != nil {
				t.Fatal(err)
			}
			s.active = nil
			var err error
			switch action {
			case "archive":
				err = s.SetChatArchived(run.id, true)
			case "delete":
				err = s.DeleteChat(run.id)
			case "browser-off":
				err = s.SetDesktopAccess(run.id, browserOff, "")
			case "switch-project":
				err = s.openRepository(t.TempDir(), false)
			}
			if err != nil {
				t.Fatal(err)
			}
			requirePortReleased(t, port)
			if info := s.PreviewStatus(run.id); info.State != "stopped" {
				t.Fatalf("stale status: %+v", info)
			}
		})
	}
}

func TestManagedPreviewCancelStartup(t *testing.T) {
	s, run, _, port := previewFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.emit = func(e Event) {
		if e.Kind == "preview_changed" {
			cancel()
		}
	}
	info, err := s.startPreview(ctx, run, "ping -n 8 127.0.0.1 >nul", port, func(string, string) bool { return true })
	if ctx.Err() == nil || err == nil || info.State != "exited" {
		t.Fatalf("canceled start: %+v %v", info, err)
	}
	requirePortReleased(t, port)
}

func TestManagedPreviewFailureOutput(t *testing.T) {
	s, run, _, port := previewFixture(t)
	info, err := s.startPreview(context.Background(), run, "echo fixture-failure & exit /b 7", port, func(string, string) bool { return true })
	if err == nil || info.State != "exited" || !strings.Contains(info.Output, "fixture-failure") {
		t.Fatalf("exit: %v %+v", err, info)
	}
	requirePortReleased(t, port)
}

func TestPreviewJobParentFixture(t *testing.T) {
	if os.Getenv("BOLTCODE_PREVIEW_PARENT") != "1" {
		return
	}
	binary, _ := os.Executable()
	p, err := launchPreview(os.TempDir(), fmt.Sprintf(`"%s" -test.run=^TestPreviewHTTPFixture$`, binary), os.Environ(), io.Discard)
	if err != nil {
		os.Exit(5)
	}
	defer p.stop()
	time.Sleep(30 * time.Second)
}

func TestManagedPreviewOwnerCrash(t *testing.T) {
	_, run, _, port := previewFixture(t)
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "-test.run=^TestPreviewJobParentFixture$")
	cmd.Env = append(run.commandEnv, "BOLTCODE_PREVIEW_PARENT=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	address := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(8 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", address, 50*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fixture failed to listen")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	for {
		ln, err := net.Listen("tcp4", address)
		if err == nil {
			ln.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("orphaned preview: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
