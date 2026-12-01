package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellCorrectionRecognizesOnlyLiteralCmdlets(t *testing.T) {
	dir := t.TempDir()
	for _, raw := range []string{`Get-Content -LiteralPath "notes file.txt"`, `get-childitem -Name`, `Select-String 'hello world' notes.txt`, `Test-Path .\README.md`} {
		if got := correctedPowerShellCommand(dir, raw); !strings.HasSuffix(got, `-NonInteractive -Command "`+strings.ReplaceAll(raw, `"`, "'")+`"`) {
			t.Errorf("unexpected translation for %q: %s", raw, got)
		}
	}
	for _, raw := range []string{`type readme.txt`, `cmd /c dir`, `pwsh -Command "Get-Content a"`, `Get-Content a | findstr name`, `Get-Content a && echo done`, `Get-Content a > output`, `Get-Content "%TEMP%\file"`, `Get-Content $name`, `Get-Content -Wait a`, `Get-Content 'unclosed`, "Get-Content a\necho b", `Get-Content.exe a`, `Get-Content a;Get-Content b`, `Get-Content "a&b"`} {
		if got := correctedPowerShellCommand(dir, raw); got != "" {
			t.Errorf("unexpected rewrite of %q", raw)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "Get-Content.cmd"), []byte("@echo workspace-command"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := correctedPowerShellCommand(dir, "Get-Content marker.txt"); got != "" {
		t.Fatal("project command was replaced")
	}
	a := &Agent{structuredTurn: true, ExecEnv: ExecEnv{Workdir: dir, HideConsole: true,
		ConfirmFn:              func(command string) bool { return command == "Get-Content marker.txt" },
		ConfirmShellCorrection: func(string, string) bool { t.Fatal("shadowed command asked for correction"); return false },
	}}
	r := a.execRunCommand("workspace-cmd", "Get-Content marker.txt")
	if r.IsError || r.effectiveCommand != "" || strings.TrimSpace(r.Content) != "workspace-command" {
		t.Fatalf("local cmd script did not run normally: %+v", r)
	}

}

func TestShellCorrectionApprovalMatchesRunner(t *testing.T) {
	const original = `Get-Content -LiteralPath "项目 notes.txt"`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "项目 notes.txt"), []byte("fixture-ok"), 0600); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{output: []byte("fixture-ok")}
	a := &Agent{structuredTurn: true, ExecEnv: ExecEnv{Workdir: dir, Runner: runner, HideConsole: true}}
	confirmCalls := 0
	allow := false
	var shown string
	a.ConfirmFn = func(string) bool { t.Fatal("double prompt or missing correction"); return false }
	a.ConfirmShellCorrection = func(raw, cmd string) bool {
		confirmCalls++
		if raw != original {
			t.Fatalf("wrong source: %s", raw)
		}
		shown = cmd
		return allow
	}
	args, _ := json.Marshal(map[string]string{"command": original})
	call := ToolCall{Name: "run_command", ID: "cmd", Input: args}
	res := a.ExecTool(call)
	if res.correctionOutcome != "denied" || confirmCalls != 1 || !res.IsError || runner.command != "" || !strings.Contains(res.Content, "denied") {
		t.Fatalf("denied run: %+v", res)
	}
	allow = true
	res = a.ExecTool(call)
	if res.correctionOutcome != "succeeded" || confirmCalls != 2 || res.IsError || shown != runner.command || res.effectiveCommand != shown || !strings.Contains(res.Content, shown) {
		t.Fatalf("execution differs from approval: %q %+v", shown, res)
	}
	a.AutoAllow = true
	res = a.ExecTool(call)
	if res.correctionOutcome != "succeeded" || confirmCalls != 2 || res.IsError || res.effectiveCommand != shown {
		t.Fatal("full access changed authorization semantics")
	}
	out, err := osCommandRunner{hideConsole: true}.CombinedOutput(context.Background(), shown, dir, CommandEnvironment(""))
	if err != nil || strings.TrimSpace(string(out)) != "fixture-ok" {
		t.Fatalf("real Windows command failed: %v %s", err, out)
	}
	a.Mode = ModeAsk
	runner.command = ""
	if res := a.ExecTool(call); !res.IsError || runner.command != "" {
		t.Fatal("Ask mode executed a command")
	}
}

func TestShellCorrectionReportsRealFileError(t *testing.T) {
	a := &Agent{structuredTurn: true, ExecEnv: ExecEnv{Workdir: t.TempDir(), HideConsole: true, ConfirmShellCorrection: func(string, string) bool { return true }}}
	res := a.execRunCommand("missing", "Get-Content missing.txt")
	if res.correctionOutcome != "failed" || !res.IsError || res.lesson.Kind != "" || res.effectiveCommand == "" || !strings.Contains(res.Content, "exit: exit status") {
		t.Fatalf("underlying error incorrectly learned as shell mismatch: %+v", res)
	}
}

func TestStoppingCorrectionApprovalIsInterrupted(t *testing.T) {
	a := &Agent{structuredTurn: true, ExecEnv: ExecEnv{Workdir: t.TempDir()}}
	a.beginSession()
	defer a.endSession()
	a.ConfirmShellCorrection = func(string, string) bool { a.Cancel(); return false }
	res := a.execRunCommand("stopping", "Get-Content marker.txt")
	if !res.IsError || res.correctionOutcome != "interrupted" {
		t.Fatalf("stopped during approval: %+v", res)
	}
}

func TestRequestedPowerShellReadUsesNormalApprovalAndNoLessonCredit(t *testing.T) {
	runner := &fakeRunner{output: []byte("ok")}
	var shown string
	allow := false
	a := &Agent{structuredTurn: true, RequestedCmdlet: "Get-Content", ExecEnv: ExecEnv{Workdir: t.TempDir(), Runner: runner, ConfirmFn: func(command string) bool { shown = command; return allow }}}
	const raw = "get-content example.txt"
	r := a.execRunCommand("denied", raw)
	if !r.IsError || runner.command != "" || !strings.Contains(shown, "powershell.exe") || r.effectiveCommand != shown || r.correctionOutcome != "" {
		t.Fatalf("denied: %+v, shown %q", r, shown)
	}
	allow = true
	r = a.execRunCommand("allowed", raw)
	if r.IsError || r.effectiveCommand != shown || runner.command != shown || r.correctionOutcome != "" {
		t.Fatalf("allowed: %+v", r)
	}
	r = a.execRunCommand("different", "Test-Path example.txt")
	if r.effectiveCommand != "" || runner.command != "Test-Path example.txt" {
		t.Fatalf("changed another cmdlet: %+v", r)
	}
}
