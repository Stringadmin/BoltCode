package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Recheck the experiment controls and trace correspondence without inference.
func TestRecordedShellPreflightEvidence(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "research", "shell-preflight-2026-12-01.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []memoryTrial
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	cases, policies := memoryExperimentDesign(true)
	validateMemoryGroups(t, rows, cases, policies, len(policies))
	for i, row := range rows {
		exits := 0
		for _, failure := range row.Failures {
			if strings.HasPrefix(failure, "run_command: ") && strings.Contains(failure, "\nexit: exit status ") {
				exits++
			}
		}
		if exits != row.FailedCommands {
			t.Errorf("row %d: process exit count differs from tool errors", i+1)
		}
		for _, approval := range row.Approvals {
			if approval.Kind != "shell_correction" {
				continue
			}
			if row.Policy != "preflight" || !allowFixtureCommand(&approval) {
				t.Fatalf("row %d: unexpected command correction", i+1)
			}
			proposed := slices.ContainsFunc(row.Trace, func(use memoryToolUse) bool {
				if use.Name != "run_command" {
					return false
				}
				var args struct{ Command string }
				return json.Unmarshal(use.Input, &args) == nil && args.Command == approval.Original
			})
			recorded := slices.ContainsFunc(row.Commands, func(cmd memoryCommand) bool { return cmd.Command == approval.Command })
			if !proposed || !recorded {
				t.Errorf("row %d: model proposal, approval and command history disagree", i+1)
			}
		}
	}
}
