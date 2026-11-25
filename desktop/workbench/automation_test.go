package workbench

import (
	"context"
	"encoding/json"
	"testing"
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
	if len(s.desktopTools(chat.ID, nil)) != 0 {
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
	tools := s.desktopTools(chat.ID, func(kind, description string) bool {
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
	if err := s.SetDesktopAccess(chat.ID, false, ""); err != nil || len(s.desktopTools(chat.ID, nil)) != 0 {
		t.Fatal("capability could not be revoked")
	}
}
