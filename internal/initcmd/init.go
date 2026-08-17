// Package initcmd implements `graph init`: idempotent writes of the
// grafo, the SKILL.md and the MCP server entry.
package initcmd

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ser356/graph/internal/detect"
)

//go:embed assets/workflow.default.yaml
var defaultWorkflow []byte

//go:embed assets/SKILL.md
var defaultSkill []byte

// Options controls Run behavior.
type Options struct {
	Dir     string
	DryRun  bool
	Force   bool
	Stdout  io.Writer
	Stderr  io.Writer
	AssumeYes bool // for testing: skip TTY check
}

// Action describes one file the init would touch.
type Action struct {
	Path   string
	Scope  string // "repo" | "machine"
	Status string // "create" | "update" | "unchanged" | "skipped-exists" | "skipped-unparseable"
	Detail string
	body   []byte // pending bytes for planned writes
}

// Run performs (or plans) the init.
func Run(opts Options) ([]Action, error) {
	if opts.Dir == "" {
		opts.Dir = "."
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if !opts.AssumeYes && !opts.DryRun && !isTTY() {
		fmt.Fprintln(opts.Stderr, "graph init: no TTY, refusing to write. Run these commands manually:")
		fmt.Fprintln(opts.Stderr, "  graph init "+opts.Dir+" --dry-run")
		return nil, errors.New("no tty")
	}

	if err := ensureBinaryOnPath(); err != nil {
		fmt.Fprintln(opts.Stderr, "warning:", err)
	}

	actions := []Action{}

	// 1. workflow.yaml
	wfPath := filepath.Join(opts.Dir, ".graph", "workflow.yaml")
	facts, err := detect.Repo(opts.Dir)
	if err != nil {
		return nil, err
	}
	if err := ensureVerifyToolInstalled(opts.Dir, facts, opts.Stderr); err != nil {
		return nil, err
	}
	wfBody := fillWorkflowTemplate(defaultWorkflow, facts)
	actions = append(actions, planFile(wfPath, wfBody, opts.Force, false))

	// 2. SKILL.md — always replaced (it's our file)
	skillPath := filepath.Join(opts.Dir, ".github", "skills", "graph-workflow", "SKILL.md")
	actions = append(actions, planFile(skillPath, defaultSkill, true, true))

	// 3. .vscode/mcp.json — JSON merge under servers.graph
	mcpPath := filepath.Join(opts.Dir, ".vscode", "mcp.json")
	actions = append(actions, planMCP(mcpPath))

	// 4. .gitignore — append line if not present
	giPath := filepath.Join(opts.Dir, ".gitignore")
	actions = append(actions, planGitignore(giPath))

	if opts.DryRun {
		renderPlan(opts.Stdout, actions)
		return actions, nil
	}

	for i := range actions {
		if err := actions[i].apply(); err != nil {
			return actions, fmt.Errorf("%s: %w", actions[i].Path, err)
		}
	}
	renderPlan(opts.Stdout, actions)
	return actions, nil
}

// ensureBinaryOnPath emits a warning if `graph` is not resolvable via
// PATH; the init writes a bare `graph` command to mcp.json and we don't
// want to leave the user with a broken config.
func ensureBinaryOnPath() error {
	_, err := exec.LookPath("graph")
	if err != nil {
		return fmt.Errorf("`graph --version` did not resolve on PATH; " +
			"either `go install github.com/ser356/graph/cmd/graph@latest` " +
			"or add the built binary to $PATH before invoking `graph mcp` from mcp.json")
	}
	return nil
}

// ensureVerifyToolInstalled aborts init when the tool the detected
// verify command will invoke (dotnet, go, cargo, ...) is not on PATH.
// We prefer failing loud over writing a workflow that would fail at
// runtime; the user installs the tool and re-runs `graph init`.
func ensureVerifyToolInstalled(dir string, facts *detect.Facts, stderr io.Writer) error {
	if facts == nil || facts.TestCommand == "" {
		return nil
	}
	bin := detect.RequiredBinary(facts.TestCommand)
	if bin == "" {
		return nil
	}
	// Wrappers like ./mvnw or ./gradlew live in the repo, not on PATH.
	if strings.HasPrefix(bin, "./") {
		wrapper := filepath.Join(dir, bin[2:])
		fi, err := os.Stat(wrapper)
		if err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return nil
		}
		fmt.Fprintf(stderr,
			"graph init: wrapper `%s` for verify command `%s` is missing or not executable.\n"+
				"Restore it (e.g. `chmod +x %s`) and re-run `graph init`.\n",
			bin, facts.TestCommand, bin)
		return fmt.Errorf("missing wrapper: %s", bin)
	}
	if _, err := exec.LookPath(bin); err == nil {
		return nil
	}
	fmt.Fprintf(stderr,
		"graph init: `%s` (needed by the detected verify command `%s`) is not on PATH.\n"+
			"Install it and re-run `graph init`.\n",
		bin, facts.TestCommand)
	return fmt.Errorf("missing tool: %s", bin)
}

func isTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// planFile builds an Action for a plain-text file. If exists, the file
// is left alone unless replaceEntirely is true, or force is set.
func planFile(path string, want []byte, force, replaceEntirely bool) Action {
	a := Action{Path: path, Scope: "repo"}
	cur, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			a.Status = "create"
			a.body = want
			return a
		}
		a.Status = "skipped-unparseable"
		a.Detail = err.Error()
		return a
	}
	if bytesEqual(cur, want) {
		a.Status = "unchanged"
		return a
	}
	if replaceEntirely || force {
		a.Status = "update"
		a.body = want
		return a
	}
	a.Status = "skipped-exists"
	a.Detail = "already present; re-run with --force to overwrite"
	return a
}

// planMCP builds an Action for .vscode/mcp.json: JSON merge, preserving
// any siblings the user has under `servers`.
func planMCP(path string) Action {
	a := Action{Path: path, Scope: "machine"}
	want := map[string]any{
		"servers": map[string]any{
			"graph": map[string]any{
				"type":    "stdio",
				"command": "graph",
				"args":    []any{"mcp"},
			},
		},
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			body, _ := json.MarshalIndent(want, "", "  ")
			a.Status = "create"
			a.body = append(body, '\n')
			return a
		}
		a.Status = "skipped-unparseable"
		a.Detail = err.Error()
		return a
	}
	var existing map[string]any
	if err := json.Unmarshal(raw, &existing); err != nil {
		a.Status = "skipped-unparseable"
		a.Detail = "add the following entry manually under `servers.graph`: " +
			`{"type":"stdio","command":"graph","args":["mcp"]}`
		return a
	}
	merged := mergeMCP(existing, want["servers"].(map[string]any))
	body, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		a.Status = "skipped-unparseable"
		a.Detail = err.Error()
		return a
	}
	body = append(body, '\n')
	if bytesEqual(raw, body) {
		a.Status = "unchanged"
		return a
	}
	a.Status = "update"
	a.body = body
	return a
}

// mergeMCP merges our servers.graph entry into existing, leaving every
// other server entry untouched.
func mergeMCP(existing map[string]any, our map[string]any) map[string]any {
	if existing == nil {
		existing = map[string]any{}
	}
	servers, _ := existing["servers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	for k, v := range our {
		servers[k] = v
	}
	existing["servers"] = servers
	return existing
}

// planGitignore appends `.graph/sessions.db` if it isn't already covered.
func planGitignore(path string) Action {
	a := Action{Path: path, Scope: "repo"}
	line := ".graph/sessions.db"
	cur, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			a.Status = "skipped-unparseable"
			a.Detail = err.Error()
			return a
		}
		cur = nil
	}
	if hasGitignoreLine(cur, line) {
		a.Status = "unchanged"
		return a
	}
	body := append([]byte{}, cur...)
	if len(body) > 0 && body[len(body)-1] != '\n' {
		body = append(body, '\n')
	}
	body = append(body, []byte(line+"\n")...)
	a.Status = "update"
	if cur == nil {
		a.Status = "create"
	}
	a.body = body
	return a
}

func hasGitignoreLine(data []byte, line string) bool {
	for _, l := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

// fillWorkflowTemplate substitutes the empty `command: ""` in the
// verify node with the detected test command when we have one.
func fillWorkflowTemplate(tmpl []byte, facts *detect.Facts) []byte {
	if facts == nil || facts.TestCommand == "" {
		return tmpl
	}
	s := string(tmpl)
	s = strings.Replace(s,
		"    # rellena aquí tu comando de tests (p.ej. go test ./...)\n    command: \"\"",
		"    command: \""+facts.TestCommand+"\"",
		1)
	return []byte(s)
}

// apply performs the filesystem side-effect for an Action.
func (a *Action) apply() error {
	if a.Status != "create" && a.Status != "update" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(a.Path, a.body, 0o644)
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func renderPlan(w io.Writer, actions []Action) {
	fmt.Fprintln(w, "graph init plan:")
	for _, a := range actions {
		detail := ""
		if a.Detail != "" {
			detail = "  (" + a.Detail + ")"
		}
		fmt.Fprintf(w, "  [%-20s] %s%s\n", a.Status, a.Path, detail)
	}
}
