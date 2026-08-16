// Package detect inspects a repo deterministically and produces facts
// used by init to fill in the default workflow.
package detect

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Facts is what the detector reports.
type Facts struct {
	// TestCommand is the best-guess test invocation for this repo.
	// Empty when the detector cannot infer one; init leaves the shell
	// node's command blank with a TODO comment instead of guessing.
	TestCommand string

	// CIRuns is the ordered list of `run:` steps extracted from
	// .github/workflows/*.yml, filtered to drop env-only steps and
	// anything that needs secrets.
	CIRuns []CIRun
}

// CIRun is one filtered CI step, kept only for informative purposes so
// init can render candidate nodes.
type CIRun struct {
	Workflow string
	Job      string
	Name     string
	Cmd      string
}

// Repo scans dir and returns Facts. It never modifies the filesystem.
func Repo(dir string) (*Facts, error) {
	f := &Facts{}
	f.TestCommand = detectTestCommand(dir)
	runs, err := detectCIRuns(dir)
	if err != nil {
		return nil, err
	}
	f.CIRuns = runs
	return f, nil
}

// detectTestCommand applies the precedence rules from the plan:
//
//	go.mod                → go test ./...
//	Cargo.toml            → cargo test
//	package.json + scripts.test → npm test
//	pyproject.toml or tests/    → pytest -q
//	Makefile with test:   → make test
func detectTestCommand(dir string) string {
	if exists(filepath.Join(dir, "go.mod")) {
		return "go test ./..."
	}
	if exists(filepath.Join(dir, "Cargo.toml")) {
		return "cargo test"
	}
	if hasNpmTest(filepath.Join(dir, "package.json")) {
		return "npm test"
	}
	if exists(filepath.Join(dir, "pyproject.toml")) || isDir(filepath.Join(dir, "tests")) {
		return "pytest -q"
	}
	if hasMakeTarget(filepath.Join(dir, "Makefile"), "test") {
		return "make test"
	}
	return ""
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func hasNpmTest(pkg string) bool {
	data, err := os.ReadFile(pkg)
	if err != nil {
		return false
	}
	// Cheap JSON substring match: parsing the whole package.json just to
	// check one key is overkill and JSON parse of a malformed file would
	// mislead. If a repo has a broken package.json the user has bigger
	// problems than our test detection.
	return strings.Contains(string(data), "\"scripts\"") &&
		strings.Contains(string(data), "\"test\"")
}

func hasMakeTarget(makefile, target string) bool {
	data, err := os.ReadFile(makefile)
	if err != nil {
		return false
	}
	prefix := target + ":"
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			return true
		}
	}
	return false
}

// detectCIRuns walks .github/workflows/*.yml and collects `run:` steps.
func detectCIRuns(dir string) ([]CIRun, error) {
	wfDir := filepath.Join(dir, ".github", "workflows")
	entries, err := os.ReadDir(wfDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []CIRun
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !(strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(wfDir, name))
		if err != nil {
			return nil, err
		}
		runs := parseWorkflowRuns(name, data)
		out = append(out, runs...)
	}
	return out, nil
}

// parseWorkflowRuns extracts filtered `run:` steps from one workflow yaml.
func parseWorkflowRuns(filename string, data []byte) []CIRun {
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Name string `yaml:"name"`
				Uses string `yaml:"uses"`
				Run  string `yaml:"run"`
				Env  map[string]string `yaml:"env"`
				With map[string]string `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &wf); err != nil {
		return nil
	}
	var out []CIRun
	for jobName, job := range wf.Jobs {
		for _, step := range job.Steps {
			if step.Uses != "" {
				continue // action step, not a shell command
			}
			cmd := strings.TrimSpace(step.Run)
			if cmd == "" || needsSecrets(cmd) {
				continue
			}
			out = append(out, CIRun{
				Workflow: filename,
				Job:      jobName,
				Name:     step.Name,
				Cmd:      cmd,
			})
		}
	}
	return out
}

// needsSecrets flags shell steps that reference GitHub Actions secrets.
// We don't want to encourage the agent to reproduce steps that require
// credentials it will not have.
func needsSecrets(cmd string) bool {
	return strings.Contains(cmd, "secrets.") || strings.Contains(cmd, "${{ secrets.")
}
