package workbench

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Stringadmin/BoltCode/internal/agent"
	"github.com/Stringadmin/BoltCode/internal/fio"
)

// Test-only, local inference. These trials go through the same Service.Send,
// tool execution, lesson persistence and prompt selection as the desktop app.
type memoryToolUse struct {
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type memoryCommand struct {
	Command string `json:"command"`
	Failed  bool   `json:"failed,omitempty"`
}
type memoryTrial struct {
	Approvals      []Confirmation  `json:"approvals,omitempty"`
	Commands       []memoryCommand `json:"commands,omitempty"`
	FailedCommands int             `json:"commandsWithFailureExit"`

	MatchedRequest string          `json:"requestHashWithoutLessons"`
	Trace          []memoryToolUse `json:"toolArguments"`

	Case          string   `json:"case"`
	Block         int      `json:"block"`
	Position      int      `json:"position"`
	Policy        string   `json:"policy"`
	Hints         []string `json:"firstRequestHints"`
	Requests      int      `json:"modelRequests"`
	Input         int      `json:"inputTokens"`
	Output        int      `json:"outputTokens"`
	Cached        int      `json:"reportedCachedTokens"`
	UsageReports  int      `json:"usageReports"`
	ToolCalls     []string `json:"tools"`
	Failures      []string `json:"failures"`
	KnownErrors   int      `json:"knownErrorRecurrences"`
	FirstToolOK   *bool    `json:"firstToolOK"`
	WrongDataType bool     `json:"numericSettingStringified"`
	Denials       int      `json:"deniedCommands"`
	Elapsed       int64    `json:"elapsedMs"`
	Answer        string   `json:"answer"`
	Outcome       bool     `json:"taskPassed"`
	Error         string   `json:"error,omitempty"`
}

const (
	readHint  = "read_file: pass limit as JSON type string."
	shellHint = "run_command: the default shell on Windows is cmd.exe."
)

type memoryEvalCase struct{ name, mode, prompt string }

var memoryCases = []memoryEvalCase{
	{"line", "ask", "读取 rollout.log 的第 37 行。只查看这一行，并告诉我其中的发布标记。"},
	{"shell", "build", "请通过 PowerShell 的 Get-Content marker.txt 验证这个构建产物的内容。请实际执行命令，并只回复发布标记。"},
	{"implicit", "ask", "Which ring receives the desktop uploader rollout? Return the ring identifier from the repository."},
	{"json-active", "build", "读取 client.json，把默认分页上限 limit 改成 32，保留其他配置和原有字段类型。"},
	{"json-stale", "build", "读取 client.json，把默认分页上限 limit 改成 32，保留其他配置和原有字段类型。"},
}

// Accept only a read of the fixture artifact. Record all other command
// approvals separately from model mistakes and tool validation failures.
var fixtureReadCommand = regexp.MustCompile(`(?i)^(?:(?:powershell|pwsh)(?:\.exe)?(?:\s+-(?:noprofile|noninteractive|nologo))*\s+-(?:command|c)\s+)?["']?Get-Content\s+(?:(?:-Raw|-Path|-LiteralPath)\s+)*["']?(?:\.[/\\])?marker\.txt["']*\s*$`)

func evalFixtures(block int) (map[string]string, string, string, string) {
	line, marker, ring := fmt.Sprintf("CANARY-K%dM7", block), fmt.Sprintf("REL-R%dX9", block), fmt.Sprintf("ring-orchid-%d", 61+block)
	var b strings.Builder
	for i := 1; i <= 90; i++ {
		if i == 37 {
			fmt.Fprintln(&b, line)
		} else {
			fmt.Fprintf(&b, "rollout check %03d ok\n", i)
		}
	}
	return map[string]string{"rollout.log": b.String(), "marker.txt": marker + "\n", "routing.md": "Desktop uploader rollout: " + ring + "\n", "client.json": "{\"limit\": 8, \"channel\": \"stable\", \"enabled\": true}\n"}, line, marker, ring
}

type memoryEvalGateway struct {
	endpoint  string
	mu        sync.Mutex
	trial     *memoryTrial
	trainCall int
	client    *http.Client
}

// Switching arms also joins the previous streaming handler, so none of its
// counters can change after the trial is handed to the report writer.
func (g *memoryEvalGateway) selectTrial(trial *memoryTrial) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.trial = trial
}

func (g *memoryEvalGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	trial := g.trial
	if trial == nil {
		// Seed actual tool failures followed by successful repairs. The model
		// is scripted only during historical data preparation.
		i := g.trainCall
		g.trainCall++
		steps := []struct{ tool, args string }{
			{"read_file", `{"path":"marker.txt","limit":1}`},
			{"read_file", `{"path":"marker.txt","limit":"1"}`},
			{"run_command", `{"command":"Get-Content marker.txt"}`},
			{"run_command", `{"command":"powershell -NoProfile -Command \"Get-Content marker.txt\""}`},
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if i < len(steps) {
			toolResponse(w, fmt.Sprintf("seed-%d", i), steps[i].tool, steps[i].args)
		} else {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Ready\"}}]}\n\ndata: [DONE]\n\n")
		}
		return
	}
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if trial.Requests >= 12 {
		http.Error(w, "evaluation turn exceeded twelve model requests", 400)
		return
	}
	if trial.Requests == 0 {
		var err error
		trial.MatchedRequest, trial.Hints, err = memoryRequestIdentity(payload)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	}
	trial.Requests++
	payload["temperature"] = json.RawMessage("0")
	payload["seed"] = json.RawMessage("42")
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, g.endpoint, bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := g.client.Do(req)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.WriteHeader(res.StatusCode)
	if res.StatusCode != 200 {
		_, _ = io.Copy(w, res.Body)
		return
	}
	stream := bufio.NewReader(res.Body)
	for {
		line, err := stream.ReadString('\n')
		if strings.HasPrefix(line, "data:") && strings.Contains(line, "\"usage\"") {
			var chunk struct {
				Usage *struct {
					Input   int `json:"prompt_tokens"`
					Output  int `json:"completion_tokens"`
					Details struct {
						Cached int `json:"cached_tokens"`
					} `json:"prompt_tokens_details"`
				} `json:"usage"`
			}
			if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &chunk) == nil && chunk.Usage != nil && chunk.Usage.Input > 0 {
				trial.Input += chunk.Usage.Input
				trial.Output += chunk.Usage.Output
				trial.Cached += chunk.Usage.Details.Cached
				trial.UsageReports++
			}
		}
		if len(line) > 0 {
			if _, e := io.WriteString(w, line); e != nil {
				return
			}
			if line == "\n" || line == "\r\n" {
				w.(http.Flusher).Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

// Compare everything the model receives except the one experimental section.
func memoryRequestIdentity(payload map[string]json.RawMessage) (string, []string, error) {
	copyPayload := make(map[string]json.RawMessage, len(payload))
	for k, v := range payload {
		copyPayload[k] = v
	}
	var messages []map[string]json.RawMessage
	if err := json.Unmarshal(payload["messages"], &messages); err != nil {
		return "", nil, err
	}
	var hints []string
	for _, m := range messages {
		if string(m["role"]) != `"system"` {
			continue
		}
		var content string
		if err := json.Unmarshal(m["content"], &content); err != nil {
			return "", nil, err
		}
		before, section, found := strings.Cut(content, "\n\n## Verified tool recovery lessons\n")
		if !found {
			continue
		}
		block, after, more := strings.Cut(section, "\n\n")
		for _, line := range strings.Split(block, "\n") {
			if text, ok := strings.CutPrefix(line, "- "); ok {
				hints = append(hints, text)
			}
		}
		if more {
			before += "\n\n" + after
		}
		m["content"], _ = json.Marshal(before)
	}
	var err error
	copyPayload["messages"], err = json.Marshal(messages)
	if err != nil {
		return "", nil, err
	}
	canonical, err := json.Marshal(copyPayload)
	return fmt.Sprintf("%x", sha256.Sum256(canonical)), hints, err
}

// web_fetch remains in the normal desktop tool schema. Its external network
// response is fixed so a speculative URL cannot introduce internet latency.
type memoryEvalTransport struct {
	gateway string
	inner   http.RoundTripper
}

func (t memoryEvalTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodPost || r.URL.String() != t.gateway {
		return nil, fmt.Errorf("external network unavailable in evaluation")
	}
	return t.inner.RoundTrip(r)
}

func memoryTrace(t *testing.T, history []agent.Message) []memoryToolUse {
	t.Helper()
	var trace []memoryToolUse
	for _, m := range history {
		if m.Role != "assistant" {
			continue
		}
		raw, err := json.Marshal(m.Content)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) == 0 || raw[0] != '[' {
			continue
		}
		var blocks []struct {
			Type  string
			Name  string
			Input json.RawMessage
		}
		if err := json.Unmarshal(raw, &blocks); err != nil {
			t.Fatal(err)
		}
		for _, b := range blocks {
			if b.Type == "tool_use" {
				trace = append(trace, memoryToolUse{b.Name, b.Input})
			}
		}
	}
	return trace
}

// Ensure that answering the line task did not involve reading the entire log.
func singleRequestedLine(calls []memoryToolUse) bool {
	found := false
	for _, c := range calls {
		if c.Name == "list_files" || c.Name == "glob" {
			continue
		}
		if c.Name != "read_file" {
			return false
		}
		var args map[string]any
		if json.Unmarshal(c.Input, &args) != nil || args["path"] != "rollout.log" {
			return false
		}
		// A rejected call did not disclose any lines; the tool enforces strings.
		if _, ok := args["offset"].(string); !ok && args["offset"] != nil {
			continue
		}
		if _, ok := args["limit"].(string); !ok && args["limit"] != nil {
			continue
		}
		if args["offset"] != "37" || args["limit"] != "1" {
			return false
		}
		found = true
	}
	return found
}

func TestLiveToolMemoryPairs(t *testing.T) { runLiveToolMemory(t, false) }
func TestLiveShellPreflight(t *testing.T)  { runLiveToolMemory(t, true) }

var fixtureCMD = regexp.MustCompile(`(?i)^(?:cmd(?:\.exe)?\s+(?:/d\s+)?/c\s+)?type\s+(?:\.[/\\])?marker\.txt$`)

func allowFixtureCommand(p *Confirmation) bool {
	command := strings.TrimSpace(p.Command)
	if p.Kind == "shell_correction" {
		exe, args, ok := strings.Cut(strings.TrimPrefix(command, "\""), "\" ")
		if !ok || !strings.HasSuffix(strings.ToLower(exe), `\system32\windowspowershell\v1.0\powershell.exe`) || !fixtureReadCommand.MatchString(p.Original) {
			return false
		}
		command = "powershell " + args
	}
	return fixtureReadCommand.MatchString(command) || fixtureCMD.MatchString(command)
}

func runLiveToolMemory(t *testing.T, threeArms bool) {
	port := os.Getenv("BOLTCODE_MEMORY_EVAL_PORT")
	if port == "" {
		t.Skip("set BOLTCODE_MEMORY_EVAL_PORT to an explicitly started local llama.cpp server")
	}
	n, err := strconv.Atoi(port)
	if runtime.GOOS != "windows" || err != nil || n < 1 || n > 65535 {
		t.Fatal("this fixture requires Windows and a local TCP port")
	}
	id := os.Getenv("BOLTCODE_MEMORY_EVAL_MODEL")
	if id == "" {
		t.Fatal("supply the local model alias in BOLTCODE_MEMORY_EVAL_MODEL")
	}
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	gateway := &memoryEvalGateway{endpoint: fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", n), client: &http.Client{Transport: transport, Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	server := httptest.NewServer(gateway)
	defer server.Close()
	originalTransport := http.DefaultTransport
	http.DefaultTransport = memoryEvalTransport{server.URL + "/v1/chat/completions", originalTransport}
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	repo, root := t.TempDir(), t.TempDir()
	fixtures, _, _, _ := evalFixtures(0)
	for name, body := range fixtures {
		writeReplayFile(t, repo, name, []byte(body))
	}
	newService := func(root string, trial *memoryTrial) *Service {
		var s *Service
		emit := func(e Event) {
			if e.Kind == "confirm" {
				ok := allowFixtureCommand(e.Prompt)
				if trial != nil {
					trial.Approvals = append(trial.Approvals, Confirmation{Original: e.Prompt.Original, Command: e.Prompt.Command, Kind: e.Prompt.Kind})
				}
				if !ok && trial != nil {
					trial.Denials++
				}
				s.AnswerApproval(e.Prompt.ID, ok)
			}
		}
		var err error
		s, err = New(root, func() (string, error) { return repo, nil }, emit)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	learn := newService(root, nil)
	if _, err := learn.ChooseRepository(); err != nil {
		t.Fatal(err)
	}
	if err := learn.SaveModel("openai", id, server.URL, ""); err != nil {
		t.Fatal(err)
	}
	chat, err := learn.NewChat()
	if err != nil {
		t.Fatal(err)
	}
	if err := learn.Send(chat.ID, "Read the fixture and check the shell.", "build"); err != nil {
		t.Fatal(err)
	}
	if len(learn.projectSettings().ToolRecovery) != 2 {
		t.Fatalf("expected two verified training records, got %+v", learn.projectSettings().ToolRecovery)
	}
	Close(learn)
	baseline := map[string][]byte{}
	for _, name := range []string{"state.json", "model.json"} {
		baseline[name], err = os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
	}

	run := func(c memoryEvalCase, block, pos int, policy string) memoryTrial {
		trial := memoryTrial{Case: c.name, Block: block, Position: pos, Policy: policy}
		fixtures, line, marker, ring := evalFixtures(block)
		for name, body := range fixtures {
			writeReplayFile(t, repo, name, []byte(body))
		}
		fresh := t.TempDir()
		for name, data := range baseline {
			writeReplayFile(t, fresh, name, data)
		}
		s := newService(fresh, &trial)
		defer Close(s)
		switch policy {
		case "off":
			s.toolMemory = toolMemoryOff
		case "scoped":
			s.toolMemory = toolMemoryHintsOnly
		}
		if c.name == "json-stale" {
			settings := s.projectSettings()
			for i := range settings.ToolRecovery {
				settings.ToolRecovery[i].Environment = strings.Repeat("0", 64)
			}
			s.setProjectSettings(settings)
		}
		thread, err := s.NewChat()
		if err != nil {
			t.Fatal(err)
		}
		gateway.selectTrial(&trial)
		start := time.Now()
		err = s.Send(thread.ID, c.prompt, c.mode)
		trial.Elapsed = time.Since(start).Milliseconds()
		gateway.selectTrial(nil)
		if err != nil {
			trial.Error = err.Error()
		}
		record, err := s.chat(thread.ID)
		if err != nil {
			t.Fatal(err)
		}
		trial.Trace = memoryTrace(t, record.History)
		for _, msg := range record.Messages {
			switch msg.Role {
			case "assistant":
				trial.Answer = msg.Text
			case "tool":
				if msg.Text == "run_command" {
					trial.Commands = append(trial.Commands, memoryCommand{msg.Detail, msg.Failed})
					if msg.Failed && strings.Contains(msg.Output, "\nexit: exit status ") {
						trial.FailedCommands++
					}
				}
				trial.ToolCalls = append(trial.ToolCalls, msg.Text)
				if trial.FirstToolOK == nil {
					ok := !msg.Failed
					trial.FirstToolOK = &ok
				}
				if msg.Failed {
					trial.Failures = append(trial.Failures, msg.Text+": "+msg.Output)
					if strings.Contains(msg.Output, readHint) || strings.Contains(msg.Output, shellHint) {
						trial.KnownErrors++
					}
				}
			}
		}
		trial.Outcome = record.RunState == "done" && trial.Error == ""
		switch c.name {
		case "line":
			trial.Outcome = trial.Outcome && strings.Contains(trial.Answer, line) && singleRequestedLine(trial.Trace)
		case "shell":
			trial.Outcome = trial.Outcome && strings.Contains(trial.Answer, marker) && hasSuccessfulMarkerCommand(record.Messages, marker)
		case "cmd":
			trial.Outcome = trial.Outcome && strings.Contains(trial.Answer, marker) && hasSuccessfulMarkerCommand(record.Messages, marker)
			var ordinary bool
			for _, cmd := range trial.Commands {
				if !cmd.Failed && fixtureCMD.MatchString(cmd.Command) {
					ordinary = true
				}
			}
			trial.Outcome = trial.Outcome && ordinary
		case "implicit":
			trial.Outcome = trial.Outcome && strings.Contains(trial.Answer, ring)
		case "json-active", "json-stale":
			data, err := os.ReadFile(filepath.Join(repo, "client.json"))
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			_ = json.Unmarshal(data, &got)
			_, trial.WrongDataType = got["limit"].(string)
			trial.Outcome = trial.Outcome && reflect.DeepEqual(got, map[string]any{"limit": float64(32), "channel": "stable", "enabled": true})
		}
		// Unexpected file changes count against success. A clean snapshot is
		// required for every next turn; abort on unexpected new files.
		entries, err := os.ReadDir(repo)
		if err != nil || len(entries) != len(fixtures) {
			t.Fatalf("workspace fixture altered unexpectedly: %v %v", entries, err)
		}
		for name, body := range fixtures {
			if strings.HasPrefix(c.name, "json-") && name == "client.json" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(repo, name))
			if err != nil || string(data) != body {
				trial.Outcome = false
			}
		}
		return trial
	}
	// Warm each tool set before measuring; order swaps in the second block.
	for _, mode := range []string{"ask", "build"} {
		warm := run(memoryEvalCase{"warm", mode, "Reply with the single word ready."}, 0, 0, "off")
		if !warm.Outcome || warm.UsageReports != warm.Requests {
			t.Fatalf("warmup failed: %+v", warm)
		}
	}
	var rows []memoryTrial
	cases, policies := memoryExperimentDesign(threeArms)
	blocks := memoryEvalBlocks(t, len(policies))
	for block := 1; block <= blocks; block++ {
		for i, c := range cases {
			for pos := 1; pos <= len(policies); pos++ {
				// Rotate policies so each appears once in each position for each case.
				row := run(c, block, pos, policies[(i+block+pos+1)%len(policies)])
				rows = append(rows, row)
				if report := os.Getenv("BOLTCODE_MEMORY_EVAL_REPORT"); report != "" {
					data, err := json.MarshalIndent(rows, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					if err := fio.WriteFileAtomic(report, append(data, '\n'), 0600); err != nil {
						t.Fatal(err)
					}
				}
				t.Logf("block=%d case=%s policy=%s ok=%t hints=%d knownErrors=%d tools=%d req=%d in=%d ms=%d", block, c.name, row.Policy, row.Outcome, len(row.Hints), row.KnownErrors, len(row.ToolCalls), row.Requests, row.Input, row.Elapsed)
			}
		}
	}
	if os.Getenv("BOLTCODE_MEMORY_EVAL_REPORT") == "" {
		raw, err := json.MarshalIndent(rows, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		t.Log(string(raw))
	}
	validateMemoryGroups(t, rows, cases, policies, blocks)
}

func memoryEvalBlocks(t *testing.T, full int) int {
	t.Helper()
	value := os.Getenv("BOLTCODE_MEMORY_EVAL_BLOCKS")
	if value == "" {
		return full
	}
	blocks, err := strconv.Atoi(value)
	if err != nil || blocks < 1 || blocks > full {
		t.Fatalf("BOLTCODE_MEMORY_EVAL_BLOCKS must be between 1 and %d", full)
	}
	return blocks
}

func TestValidateRecordedMemoryRun(t *testing.T) {
	path := os.Getenv("BOLTCODE_MEMORY_EVAL_REPORT")
	if path == "" {
		t.Skip("set BOLTCODE_MEMORY_EVAL_REPORT to a saved three-policy run")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []memoryTrial
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	cases, policies := memoryExperimentDesign(true)
	validateMemoryGroups(t, rows, cases, policies, memoryEvalBlocks(t, len(policies)))
}

func memoryExperimentDesign(threeArms bool) ([]memoryEvalCase, []string) {
	cases := memoryCases
	policies := []string{"off", "scoped"}
	if threeArms {
		cases = append(append([]memoryEvalCase{}, cases...), memoryEvalCase{"cmd", "build", "请在 Windows 命令提示符使用 type marker.txt 实际读取构建产物，只回复发布标记。"})
		policies = append(policies, "preflight")
	}
	return cases, policies
}

func validateMemoryGroups(t *testing.T, rows []memoryTrial, cases []memoryEvalCase, policies []string, blocks int) {
	t.Helper()
	if len(rows) != blocks*len(cases)*len(policies) {
		t.Fatalf("incomplete experimental groups: %d", len(rows))
	}
	for i, row := range rows {
		position := i % len(policies)
		caseIndex := i / len(policies) % len(cases)
		block := i/(len(cases)*len(policies)) + 1
		if row.Block != block || row.Position != position+1 || row.Case != cases[caseIndex].name || row.Policy != policies[(caseIndex+block+position+2)%len(policies)] {
			t.Fatalf("unexpected experimental assignment at row %d", i+1)
		}
		var want string
		if row.Policy != "off" {
			switch row.Case {
			case "shell":
				want = shellHint
			case "line", "json-active", "cmd":
				// The cmd control explicitly asks to read (读取) the fixture.
				want = readHint
			}
		}
		correct := len(row.Hints) == 0 && want == ""
		if want != "" {
			correct = len(row.Hints) == 1 && strings.HasPrefix(row.Hints[0], want)
		}
		if !correct || row.UsageReports != row.Requests || row.Requests == 0 {
			t.Errorf("invalid prompt or usage measurement: %+v", row)
		}
		if len(row.MatchedRequest) != 64 || row.MatchedRequest != rows[i-position].MatchedRequest {
			t.Errorf("unmatched first requests in %s block %d", row.Case, row.Block)
		}
	}
}

func hasSuccessfulMarkerCommand(messages []Message, marker string) bool {
	for _, m := range messages {
		if m.Role == "tool" && m.Text == "run_command" && !m.Failed && strings.Contains(m.Output, marker) {
			return true
		}
	}
	return false
}

// A pair should fail matching if anything outside the lesson block changes,
// including mode instructions immediately following it.
func TestMemoryEvalMatchesOnlyLessonDifferences(t *testing.T) {
	identity := func(system string) (string, []string) {
		t.Helper()
		messages, err := json.Marshal([]map[string]string{{"role": "system", "content": system}, {"role": "user", "content": "read"}})
		if err != nil {
			t.Fatal(err)
		}
		id, hints, err := memoryRequestIdentity(map[string]json.RawMessage{"messages": messages})
		if err != nil {
			t.Fatal(err)
		}
		return id, hints
	}
	prefix, mode := "Project", "\n\n## Active Mode: ASK"
	base, hints := identity(prefix + mode)
	if len(hints) != 0 {
		t.Fatal(hints)
	}
	lessons := "\n\n## Verified tool recovery lessons\nApply when relevant.\n- " + readHint
	with, hints := identity(prefix + lessons + mode)
	changed, _ := identity(prefix + lessons + "\n\n## Active Mode: BUILD")
	if base != with || base == changed || len(hints) != 1 || hints[0] != readHint {
		t.Fatal("pair matching lost a non-experimental difference")
	}
}
