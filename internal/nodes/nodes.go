// Package nodes builds ADK workflow nodes from a compiled Plan.
package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// StateKeyAttempts is the session-state key prefix for the shell attempts
// counter. Namespaced by node name so multiple shell nodes don't collide.
const StateKeyAttempts = "graph.attempts."

// falsePtr is the value passed to NodeConfig.RerunOnResume for delegate
// nodes so the resume reply is handed off to the successor, not re-run.
var falsePtr = func() *bool { b := false; return &b }()

// Delegate builds a delegate node: it emits a NewRequestInputEvent carrying
// message + schema + payload and parks. On resume the reply goes to
// the successor (handoff mode, RerunOnResume=false).
func Delegate(name, message string, schema *jsonschema.Schema, interruptPrefix string) workflow.Node {
	fn := func(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
		id := interruptPrefix
		if id == "" {
			id = name
		}
		id = id + "-" + uuid.NewString()
		req := session.RequestInput{
			InterruptID:    id,
			Message:        message,
			ResponseSchema: schema,
			Payload:        in,
		}
		if err := emit(workflow.NewRequestInputEvent(ctx, req)); err != nil {
			return nil, err
		}
		var zero any
		// ErrNodeInterrupted signals the scheduler that this node is
		// parking; without it, returning (nil, nil) would be treated
		// as a normal completion and the successor would fire before
		// the reply arrives.
		return zero, workflow.ErrNodeInterrupted
	}
	return workflow.NewEmittingFunctionNode[any, any](name, fn, workflow.NodeConfig{
		RerunOnResume: falsePtr,
	})
}

// ShellResult is the output payload of a shell node.
type ShellResult struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Attempts int    `json:"attempts"`
}

// Shell builds a shell node. It runs command under `sh -c`, captures
// stdout/stderr, and emits routes based on exit code:
//
//	exit_code == 0 → route "pass"
//	exit_code != 0 → route "fail", unless attempts >= maxAttempts → "exhausted"
//
// The attempts counter is persisted via ctx.Actions().StateDelta so it
// survives pause/resume cycles.
func Shell(name, command string, timeout time.Duration, maxAttempts int) workflow.Node {
	stateKey := StateKeyAttempts + name
	fn := func(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
		if command == "" {
			return nil, fmt.Errorf("shell %s: no command configured (fill it in .graph/workflow.yaml)", name)
		}
		attempts := 0
		if v, err := ctx.ReadonlyState().Get(stateKey); err == nil {
			attempts = coerceInt(v)
		}
		attempts++

		runCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			runCtx, cancel = ctx.WithAgentTimeout(timeout)
			defer cancel()
		}

		cmd := exec.CommandContext(runCtx, "sh", "-c", command)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		runErr := cmd.Run()
		exitCode := 0
		if runErr != nil {
			if ee, ok := runErr.(*exec.ExitError); ok {
				exitCode = ee.ExitCode()
			} else if runCtx.Err() != nil {
				exitCode = 124 // timeout, matches gnu coreutils convention
			} else {
				exitCode = -1
			}
		}

		route := "pass"
		if exitCode != 0 {
			if attempts >= maxAttempts && maxAttempts > 0 {
				route = "exhausted"
			} else {
				route = "fail"
			}
		} else {
			attempts = 0
		}

		result := ShellResult{
			ExitCode: exitCode,
			Stdout:   stdout.String(),
			Stderr:   stderr.String(),
			Attempts: attempts,
		}

		ev := session.NewEvent(ctx, ctx.InvocationID())
		ev.Author = "shell:" + name
		ev.Routes = []string{route}
		if ev.Actions.StateDelta == nil {
			ev.Actions.StateDelta = map[string]any{}
		}
		ev.Actions.StateDelta[stateKey] = attempts
		if err := emit(ev); err != nil {
			return nil, err
		}
		return result, nil
	}
	cfg := workflow.NodeConfig{}
	if timeout > 0 {
		cfg.Timeout = timeout
	}
	return workflow.NewEmittingFunctionNode[any, any](name, fn, cfg)
}

// Gate builds a decision node that evaluates a list of ordered rules
// against the incoming JSON-shaped input, and emits the route of the
// first matching rule. eval is injected so the compile package's
// restricted evaluator lives outside this package's dependency graph.
func Gate(name string, rules []GateRuleFn) workflow.Node {
	fn := func(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
		data := coerceObject(in)
		route := ""
		for _, r := range rules {
			ok, err := r.Match(data)
			if err != nil {
				return nil, fmt.Errorf("gate %s: rule %q: %w", name, r.Src, err)
			}
			if ok {
				route = r.Route
				break
			}
		}
		if route == "" {
			return nil, fmt.Errorf("gate %s: no rule matched and no default provided", name)
		}
		ev := session.NewEvent(ctx, ctx.InvocationID())
		ev.Author = "gate:" + name
		ev.Routes = []string{route}
		if err := emit(ev); err != nil {
			return nil, err
		}
		return in, nil
	}
	return workflow.NewEmittingFunctionNode[any, any](name, fn, workflow.NodeConfig{})
}

// GateRuleFn is one row of a gate node's decision table. The compile
// package builds these from YAML `rules:` entries so this package does
// not know how to parse expression syntax.
type GateRuleFn struct {
	Src   string // original expression, used in error messages
	Route string
	Match func(data map[string]any) (bool, error)
}

// Exec builds a node that runs an external binary with the input value
// JSON-encoded to stdin and reads a JSON value from stdout.
func Exec(name, binary string, args []string, timeout time.Duration) workflow.Node {
	fn := func(ctx agent.Context, in any) (any, error) {
		runCtx := ctx
		var cancel context.CancelFunc
		if timeout > 0 {
			runCtx, cancel = ctx.WithAgentTimeout(timeout)
			defer cancel()
		}
		cmd := exec.CommandContext(runCtx, binary, args...)
		payload, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("exec %s: encode input: %w", name, err)
		}
		cmd.Stdin = bytes.NewReader(payload)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("exec %s: %w (stderr: %s)", name, err, stderr.String())
		}
		var out any
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			return nil, fmt.Errorf("exec %s: decode stdout: %w", name, err)
		}
		return out, nil
	}
	cfg := workflow.NodeConfig{}
	if timeout > 0 {
		cfg.Timeout = timeout
	}
	return workflow.NewFunctionNode[any, any](name, fn, cfg)
}

// Finish is the terminal node: it forwards its input as its output and
// carries no routes, so the workflow scheduler treats it as the final
// output of the run.
func Finish(name string) workflow.Node {
	fn := func(ctx agent.Context, in any) (any, error) {
		return in, nil
	}
	return workflow.NewFunctionNode[any, any](name, fn, workflow.NodeConfig{})
}

// coerceInt reads an integer from a session-state value that may have been
// JSON-round-tripped through float64.
func coerceInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}

// coerceObject returns v as a map[string]any if it already is one, or
// re-decodes it via JSON otherwise. Used by the gate evaluator so it can
// see fields regardless of whether the upstream node emitted a struct or
// a bare map.
func coerceObject(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{}
	}
	return m
}
