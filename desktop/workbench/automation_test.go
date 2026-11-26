package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type testDesktopHost struct{ calls []DesktopRequest }

func (host *testDesktopHost) Call(_ context.Context, request DesktopRequest) (json.RawMessage, error) {
	host.calls = append(host.calls, request)
	switch request.Operation {
	case "desktop_windows":
		return json.RawMessage(`[{"id":"fixture","title":"Fixture window"}]`), nil
	case "browser_read", "desktop_read":
		return json.RawMessage(`{"revision":"checked","url":"https://example.invalid/","elements":[{"id":"fixture-element","label":"Text field","action":"click type"}]}`), nil
	default:
		return json.RawMessage(`{"applied":true}`), nil
	}
}

func TestBrowserTurnApprovalAndTakeover(t *testing.T) {
	host := &testDesktopHost{}
	s := &Service{}
	ConfigureDesktop(s, host)
	run := &execution{id: "c_fixture"}
	s.active = run
	s.desktopAccess[run.id] = DesktopAccess{Browser: true}
	approvals := 0
	tools := s.desktopTools(run, func(_, _ string) bool { approvals++; return true })
	call := func(ctx context.Context, name string, input map[string]string) error {
		t.Helper()
		for _, tool := range tools {
			if tool.Definition["name"] == name {
				_, err := tool.Run(ctx, input)
				return err
			}
		}
		t.Fatalf("missing %s", name)
		return nil
	}
	for _, address := range []string{"https://example.invalid/one", "https://example.invalid/two", "https://other.invalid/"} {
		if err := call(context.Background(), "browser_navigate", map[string]string{"url": address}); err != nil {
			t.Fatal(err)
		}
	}
	if approvals != 2 || host.calls[0].Operation != "browser_begin" || host.calls[0].Scope != run.id {
		t.Fatalf("site approval or browser scope mismatch: %d, %+v", approvals, host.calls)
	}
	if err := s.SetBrowserTakeover(context.Background(), run.id, true); err != nil {
		t.Fatal(err)
	}
	before := len(host.calls)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	if err := call(ctx, "browser_read", nil); !errors.Is(err, context.DeadlineExceeded) || len(host.calls) != before {
		t.Fatalf("browser was accessible during manual takeover: %v", err)
	}
	if err := s.SetBrowserTakeover(context.Background(), run.id, false); err != nil {
		t.Fatal(err)
	}
	if err := call(context.Background(), "browser_read", nil); err != nil {
		t.Fatal(err)
	}
	s.finishBrowser(run)
	if host.calls[len(host.calls)-1].Operation != "browser_pause" {
		t.Fatal("browser control was not released on completion")
	}
}
func (*testDesktopHost) Close() {}

func TestDesktopActionsRequireScopeAndApproval(t *testing.T) {
	folder := t.TempDir()
	s, err := New(t.TempDir(), func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	host := &testDesktopHost{}
	ConfigureDesktop(s, host)
	if _, err := s.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := s.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	round := &execution{id: chat.ID}
	if len(s.desktopTools(round, nil)) != 0 {
		t.Fatal("tools were visible before consent")
	}
	if err := s.SetDesktopAccess(chat.ID, true, "unknown"); err == nil {
		t.Fatal("unknown scope accepted")
	}
	if err := s.SetDesktopAccess(chat.ID, true, "fixture"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFullAccess(folder, true); err != nil {
		t.Fatal(err)
	}
	var approvals []string
	tools := s.desktopTools(round, func(kind, description string) bool {
		approvals = append(approvals, kind+" "+description)
		return kind == "desktop"
	})
	run := func(name string, input map[string]string) error {
		t.Helper()
		for _, tool := range tools {
			if tool.Definition["name"] == name {
				_, err := tool.Run(context.Background(), input)
				return err
			}
		}
		t.Fatalf("missing tool: %s", name)
		return nil
	}
	if err := run("desktop_type", map[string]string{"element": "fixture-element", "value": "sample"}); err == nil {
		t.Fatal("uninspected target accepted")
	}
	if err := run("browser_read", nil); err != nil {
		t.Fatal(err)
	}
	if err := run("browser_click", map[string]string{"element": "fixture-element"}); err == nil {
		t.Fatal("full command access bypassed browser confirmation")
	}
	if err := run("desktop_read", nil); err != nil {
		t.Fatal(err)
	}
	if err := run("desktop_type", map[string]string{"element": "fixture-element", "value": "sample"}); err != nil {
		t.Fatal(err)
	}
	for _, request := range host.calls {
		if request.Operation == "browser_click" {
			t.Fatal("denied click reached the host")
		}
	}
	last := host.calls[len(host.calls)-1]
	if len(approvals) != 2 || last.Target != "fixture" || last.Revision != "checked" || last.Value != "sample" {
		t.Fatalf("wrong effect: %+v, %v", last, approvals)
	}
	if err := s.SetDesktopAccess(chat.ID, false, ""); err != nil || len(s.desktopTools(round, nil)) != 0 {
		t.Fatal("capability could not be revoked")
	}
}
