package workbench

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestToolMemoryRecallReplay(t *testing.T) {
	const hint = "read_file: pass limit as JSON type string."
	const marker = "\n\n## Verified tool recovery lessons\n"
	const wrong = `{"path":"README.md","limit":1}`
	const right = `{"path":"README.md","limit":"1"}`
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	folder, learnRoot := t.TempDir(), t.TempDir()
	for _, name := range []string{"README.md", "other.md"} {
		writeReplayFile(t, folder, name, []byte("fixture line one\nfixture line two\n"))
	}
	type replayTurn struct {
		training, needsHint bool
		calls               atomic.Int32
		first               chan string
	}
	var active atomic.Pointer[replayTurn]
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) == 0 {
			t.Errorf("invalid request: %v", err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		turn := active.Load()
		call := turn.calls.Add(1)
		system := request.Messages[0].Content
		if call == 1 {
			turn.first <- system
		}
		w.Header().Set("Content-Type", "text/event-stream")
		steps := []string{wrong, `{"path":"other.md","limit":"1"}`, right}
		if turn.training && int(call) <= len(steps) {
			toolResponse(w, fmt.Sprintf("train-%d", call), "read_file", steps[call-1])
			return
		}
		// This scripted model deliberately retries without a hint. It tests the
		// wiring between injection and a tool result, independently of model quality.
		if turn.needsHint && call <= 2 && (call == 1 || !strings.Contains(system, hint)) {
			arguments := right
			if call == 1 && !strings.Contains(system, hint) {
				arguments = wrong
			}
			toolResponse(w, fmt.Sprintf("replay-%d", call), "read_file", arguments)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Done\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer provider.Close()
	learn, err := New(learnRoot, func() (string, error) { return folder, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := learn.ChooseRepository(); err != nil || !opened {
		t.Fatalf("open fixture folder: %v", err)
	}
	if err := learn.SaveModel("openai", "fixture", provider.URL, ""); err != nil {
		t.Fatal(err)
	}
	first := &replayTurn{training: true, first: make(chan string, 1)}
	active.Store(first)
	chat, err := learn.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	if err := learn.Send(chat.ID, "读取 README.md", "ask"); err != nil {
		t.Fatal(err)
	}
	stored := learn.projectSettings().ToolRecovery
	if len(stored) != 1 || stored[0].ChatID != chat.ID || stored[0].MessageIndex != 0 || stored[0].RecordedAt.IsZero() ||
		len(stored[0].Environment) != 64 || stored[0].Lesson.Kind != "argument_type" {
		t.Fatalf("training did not persist one traceable correction: %+v", stored)
	}
	if strings.Contains(<-first.first, marker) || first.calls.Load() != 4 {
		t.Fatal("training must run once from an empty lesson store")
	}
	state, err := os.ReadFile(filepath.Join(learnRoot, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	model, err := os.ReadFile(filepath.Join(learnRoot, "model.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(state), provider.URL) {
		t.Fatal("the experimental lesson store copied the provider endpoint")
	}
	conditions := []struct {
		name, prompt                   string
		refs                           []string
		needsHint, newModel, oldSchema bool
		newProject, scopedHit          bool
	}{
		{name: "explicit", prompt: "Read a file and report the first line", needsHint: true, scopedHit: true},
		{name: "reference", prompt: "First line, please", refs: []string{"README.md"}, needsHint: true, scopedHit: true},
		{name: "implicit", prompt: "What does our onboarding intro say?", needsHint: true},
		{name: "unrelated", prompt: "Explain the difference between a slice and an array"},
		{name: "model_changed", prompt: "读取 README.md", newModel: true},
		{name: "schema_changed", prompt: "Read a file", oldSchema: true},
		{name: "other_project", prompt: "Read a file", newProject: true},
	}
	for _, policy := range []struct {
		name  string
		value toolMemoryPolicy
	}{{"off", toolMemoryOff}, {"baseline", toolMemoryBaseline}, {"environment", toolMemoryEnvironment}, {"scoped", toolMemoryScoped}} {
		t.Run(policy.name, func(t *testing.T) {
			var hits, irrelevant, retries, bytes int
			for _, condition := range conditions {
				root := t.TempDir()
				writeReplayFile(t, root, "state.json", state)
				writeReplayFile(t, root, "model.json", model)
				service, err := New(root, func() (string, error) { return t.TempDir(), nil }, nil)
				if err != nil {
					t.Fatal(err)
				}
				if condition.newProject {
					if opened, err := service.ChooseRepository(); !opened || err != nil {
						t.Fatalf("switch project: %v", err)
					}
				}
				if condition.newModel {
					if err := service.SaveModel("openai", "different-model", provider.URL, ""); err != nil {
						t.Fatal(err)
					}
				}
				if condition.oldSchema {
					settings := service.projectSettings()
					settings.ToolRecovery[0].Environment = strings.Repeat("0", 64)
					service.setProjectSettings(settings)
				}
				service.toolMemory = policy.value
				trial := &replayTurn{needsHint: condition.needsHint, first: make(chan string, 1)}
				active.Store(trial)
				next, err := service.NewChat()
				if err != nil {
					t.Fatal(err)
				}
				if err := service.SendWithReferences(next.ID, condition.prompt, "ask", condition.refs); err != nil {
					t.Fatalf("%s: %v", condition.name, err)
				}
				system := <-trial.first
				got := strings.Contains(system, hint)
				want := policy.value == toolMemoryBaseline && !condition.newProject ||
					policy.value == toolMemoryEnvironment && !condition.newProject && !condition.newModel && !condition.oldSchema ||
					policy.value == toolMemoryScoped && condition.scopedHit
				if got != want {
					t.Fatalf("%s: injected %v, want %v", condition.name, got, want)
				}
				extra := 0
				if _, section, ok := strings.Cut(system, marker); ok {
					block, _, _ := strings.Cut(section, "\n\n")
					extra = len(marker) + len(block)
				}
				if got && condition.needsHint {
					hits++
				} else if got {
					irrelevant++
				}
				if condition.needsHint {
					wantCalls := 2
					if !got {
						wantCalls++
					}
					if trial.calls.Load() != int32(wantCalls) {
						t.Fatalf("%s: got %d API requests, want %d", condition.name, trial.calls.Load(), wantCalls)
					}
					retries += wantCalls - 2
				}
				bytes += extra
				t.Logf("%s hint=%v prompt_bytes=%d provider_calls=%d", condition.name, got, extra, trial.calls.Load())
			}
			t.Logf("summary relevant=%d/3 irrelevant=%d/4 scripted_retries=%d prompt_bytes=%d", hits, irrelevant, retries, bytes)
		})
	}
}

func writeReplayFile(t *testing.T, directory, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(directory, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
