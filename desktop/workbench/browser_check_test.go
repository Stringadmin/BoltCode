package workbench

import (
	"context"
	"encoding/json"
	"testing"
)

type checkDesktopHost struct {
	request DesktopRequest
	result  json.RawMessage
}

func (h *checkDesktopHost) Call(_ context.Context, request DesktopRequest) (json.RawMessage, error) {
	h.request = request
	return h.result, nil
}

func (*checkDesktopHost) Close() {}

func TestBrowserCheckValidationAndReplay(t *testing.T) {
	steps := `[{"action":"assert_value","selector":"#setting","value":"demo"}]`
	for _, address := range []string{"https://example.invalid/", "file:///C:/settings.html", "http://demo:pass@localhost:3000/"} {
		if _, err := browserCheckRecipe(address, steps); err == nil {
			t.Fatalf("accepted unsafe verification address %s", address)
		}
	}
	address := "http://127.0.0.1:3000/settings"
	if _, err := browserCheckRecipe(address, `[{"action":"click","selector":"#save"}]`); err == nil {
		t.Fatal("accepted verification with no assertion")
	}
	host := &checkDesktopHost{result: json.RawMessage(`{"status":"failed","steps":[{"status":"passed"},{"status":"failed"}]}`)}
	root, folder := t.TempDir(), t.TempDir()
	s, err := New(root, func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	ConfigureDesktop(s, host)
	if _, err := s.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	chat, err := s.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	run := &execution{id: chat.ID}
	tool := s.browserCheckTool(run, func(kind, _ string) bool { return kind == "browser_verify" }, func() bool { return true })
	output, err := tool.Run(context.Background(), map[string]string{"url": address, "steps": steps})
	if err != nil {
		t.Fatal(err)
	}
	var check BrowserCheck
	if err := json.Unmarshal([]byte(output), &check); err != nil || check.First.Status != "failed" || check.Latest != nil {
		t.Fatalf("expected a saved failure: %v %s", err, output)
	}
	request := host.request
	host.result = json.RawMessage(`{"status":"passed","steps":[{"status":"passed"},{"status":"passed"}]}`)
	reopened, err := New(root, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ConfigureDesktop(reopened, host)
	if err := reopened.RerunBrowserCheck(chat.ID, check.ID); err != nil {
		t.Fatal(err)
	}
	updated, err := reopened.loadBrowserCheck(chat.ID, check.ID)
	if err != nil || updated.First.Status != "failed" || updated.Latest == nil || updated.Latest.Status != "passed" || host.request != request {
		t.Fatalf("replay did not preserve the recipe and original result: %v %+v", err, updated)
	}
	if err := reopened.SetDesktopAccess(chat.ID, browserOff, ""); err != nil {
		t.Fatal(err)
	}
	if err := reopened.RerunBrowserCheck(chat.ID, check.ID); err == nil {
		t.Fatal("replay bypassed the chat's browser block")
	}
}
