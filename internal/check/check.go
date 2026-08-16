// Package check compares the committed .graph/workflow.yaml against what
// the detector would produce today. It never rewrites the file — it just
// reports drift so the human can decide.
package check

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ser356/graph/internal/detect"
)

// Report is the check outcome.
type Report struct {
	Diffs []string // human-readable drift messages
}

// Run compares the committed workflow with facts detected in dir.
func Run(dir string, w io.Writer) (int, error) {
	rep, err := Compute(dir)
	if err != nil {
		return 2, err
	}
	if len(rep.Diffs) == 0 {
		fmt.Fprintln(w, "graph check: no drift")
		return 0, nil
	}
	fmt.Fprintln(w, "graph check: drift detected")
	for _, d := range rep.Diffs {
		fmt.Fprintln(w, "  - "+d)
	}
	return 1, nil
}

// Compute assembles the drift report. Intentionally a small analyser:
// this is meant to run in CI, and false positives cost human attention.
func Compute(dir string) (*Report, error) {
	rep := &Report{}
	wfPath := filepath.Join(dir, ".graph", "workflow.yaml")
	committed, err := os.ReadFile(wfPath)
	if err != nil {
		return nil, fmt.Errorf("check: read committed workflow: %w", err)
	}
	facts, err := detect.Repo(dir)
	if err != nil {
		return nil, err
	}
	// Rule 1: the committed workflow references a test command that no
	// longer matches the detector's suggestion.
	committedCmd := extractShellCommand(string(committed), "verify")
	if facts.TestCommand != "" && committedCmd != "" && committedCmd != facts.TestCommand {
		rep.Diffs = append(rep.Diffs,
			fmt.Sprintf("verify.command committed as %q but detector would suggest %q",
				committedCmd, facts.TestCommand))
	}
	// Rule 2: CI added a new candidate step that isn't reflected as a
	// shell node in the workflow.
	for _, r := range facts.CIRuns {
		if !strings.Contains(string(committed), r.Cmd) {
			rep.Diffs = append(rep.Diffs,
				fmt.Sprintf("CI step %q (%s.%s) not represented in workflow.yaml", r.Name, r.Workflow, r.Job))
		}
	}
	return rep, nil
}

// extractShellCommand pulls the `command:` value out of a named shell
// node without a full YAML parse (which would drop comments and
// re-order keys, defeating the point of a diff-oriented tool).
func extractShellCommand(yamlText, nodeName string) string {
	lines := strings.Split(yamlText, "\n")
	inNode := false
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == nodeName+":" {
			inNode = true
			continue
		}
		if inNode {
			if strings.HasPrefix(trimmed, "command:") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "command:"))
				val = strings.Trim(val, "\"'")
				return val
			}
			// naive termination: dedent to a top-level key
			if len(l) > 0 && l[0] != ' ' && l[0] != '\t' {
				return ""
			}
		}
	}
	return ""
}
