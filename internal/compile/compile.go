package compile

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/adk/v2/workflow"
	"gopkg.in/yaml.v3"

	"github.com/ser356/graph/internal/nodes"
)

// Compiled is the result of compiling a Plan into an ADK workflow.
type Compiled struct {
	Plan     *Plan
	Workflow *workflow.Workflow
	// Edges is kept alongside Workflow because the ADK runner needs a
	// workflowagent, which is constructed from edges (not from an
	// existing *Workflow). validate uses Workflow; mcp/engine uses Edges.
	Edges []workflow.Edge
	// Name is the workflow's persistence-namespacing name (mirrors
	// Workflow.Name()) so callers don't need to re-derive it.
	Name string
}

// LoadFile reads a YAML file and compiles it. workflowName is used as the
// persistence namespace for RunState in session storage.
func LoadFile(path, workflowName string) (*Compiled, error) {
	// intentional: callers already validated path; read via helper wraps IO
	return loadFile(path, workflowName)
}

// LoadBytes compiles YAML bytes.
func LoadBytes(data []byte, workflowName string) (*Compiled, error) {
	var p Plan
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("compile: parse yaml: %w", err)
	}
	return Compile(&p, workflowName)
}

// Compile builds a workflow.Workflow from a parsed Plan.
func Compile(p *Plan, workflowName string) (*Compiled, error) {
	if p == nil {
		return nil, errors.New("compile: nil plan")
	}
	if p.Version != 1 {
		return nil, fmt.Errorf("compile: unsupported version %d (want 1)", p.Version)
	}
	if len(p.Nodes) == 0 {
		return nil, errors.New("compile: no nodes declared")
	}
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = 3
	}

	built, err := buildNodes(p)
	if err != nil {
		return nil, err
	}
	edges, err := buildEdges(p, built)
	if err != nil {
		return nil, err
	}
	wf, err := workflow.New(workflowName, edges)
	if err != nil {
		return nil, fmt.Errorf("compile: workflow.New: %w", err)
	}
	return &Compiled{Plan: p, Workflow: wf, Edges: edges, Name: workflowName}, nil
}

func buildNodes(p *Plan) (map[string]workflow.Node, error) {
	out := make(map[string]workflow.Node, len(p.Nodes))
	for name, spec := range p.Nodes {
		if name == "" {
			return nil, errors.New("compile: node with empty name")
		}
		n, err := buildNode(name, spec, p.MaxAttempts)
		if err != nil {
			return nil, fmt.Errorf("compile: node %q: %w", name, err)
		}
		out[name] = n
	}
	return out, nil
}

func buildNode(name string, spec NodeSpec, maxAttempts int) (workflow.Node, error) {
	switch spec.Type {
	case "delegate":
		var schema *jsonschema.Schema
		if len(spec.Schema) > 0 {
			raw, err := json.Marshal(spec.Schema)
			if err != nil {
				return nil, fmt.Errorf("marshal schema: %w", err)
			}
			schema = &jsonschema.Schema{}
			if err := json.Unmarshal(raw, schema); err != nil {
				return nil, fmt.Errorf("decode schema: %w", err)
			}
		}
		return nodes.Delegate(name, spec.Message, schema, name), nil

	case "shell":
		// Empty command is intentionally allowed at compile time: init
		// writes verify with an empty command + TODO when detect can't
		// infer one, and we want `graph validate` to still accept that
		// file. The runtime shell function fails cleanly if it fires.
		timeout := time.Duration(0)
		if spec.Timeout != "" {
			d, err := time.ParseDuration(spec.Timeout)
			if err != nil {
				return nil, fmt.Errorf("parse timeout %q: %w", spec.Timeout, err)
			}
			timeout = d
		}
		return nodes.Shell(name, spec.Command, timeout, maxAttempts), nil

	case "gate":
		if len(spec.Rules) == 0 {
			return nil, errors.New("gate: at least one rule required")
		}
		rules, err := buildGateRules(spec.Rules)
		if err != nil {
			return nil, err
		}
		return nodes.Gate(name, rules), nil

	case "exec":
		if spec.Binary == "" {
			return nil, errors.New("exec: binary is required")
		}
		timeout := time.Duration(0)
		if spec.Timeout != "" {
			d, err := time.ParseDuration(spec.Timeout)
			if err != nil {
				return nil, fmt.Errorf("parse timeout %q: %w", spec.Timeout, err)
			}
			timeout = d
		}
		return nodes.Exec(name, spec.Binary, spec.Args, timeout), nil

	case "finish":
		return nodes.Finish(name), nil

	default:
		return nil, fmt.Errorf("unknown node type %q", spec.Type)
	}
}

func buildGateRules(specs []GateRule) ([]nodes.GateRuleFn, error) {
	out := make([]nodes.GateRuleFn, 0, len(specs))
	for i, r := range specs {
		if r.Route == "" {
			return nil, fmt.Errorf("gate: rule %d has empty route", i)
		}
		if r.Default {
			r := r
			out = append(out, nodes.GateRuleFn{
				Src:   "default",
				Route: r.Route,
				Match: func(_ map[string]any) (bool, error) { return true, nil },
			})
			continue
		}
		if r.When == "" {
			return nil, fmt.Errorf("gate: rule %d has no when/default", i)
		}
		expr := r.When
		out = append(out, nodes.GateRuleFn{
			Src:   expr,
			Route: r.Route,
			Match: func(data map[string]any) (bool, error) {
				return evalGate(expr, data)
			},
		})
	}
	return out, nil
}

func buildEdges(p *Plan, built map[string]workflow.Node) ([]workflow.Edge, error) {
	b := workflow.NewEdgeBuilder()
	for i, e := range p.Edges {
		if err := addEdge(b, e, built, i); err != nil {
			return nil, err
		}
	}
	return b.Build(), nil
}

// addEdge translates one EdgeSpec row into edges via the EdgeBuilder.
//
// Accepted YAML shapes (each row):
//
//	[FROM, TO]                     unconditional edge from FROM to TO
//	[FROM, TO1, TO2, TO3]          chain: FROM→TO1→TO2→TO3
//	[FROM, {r1: T1, r2: T2}]       routed: FROM emits route rX → TX
//
// The sentinel "START" is translated to workflow.Start.
func addEdge(b *workflow.EdgeBuilder, e EdgeSpec, built map[string]workflow.Node, idx int) error {
	if len(e) < 2 {
		return fmt.Errorf("edges[%d]: need at least 2 elements", idx)
	}
	fromName, ok := e[0].(string)
	if !ok {
		return fmt.Errorf("edges[%d]: from must be a string", idx)
	}
	from, err := resolveNode(fromName, built)
	if err != nil {
		return fmt.Errorf("edges[%d]: %w", idx, err)
	}
	if len(e) == 2 {
		if m, ok := e[1].(map[string]any); ok {
			routes := map[string]workflow.Node{}
			for k, v := range m {
				name, ok := v.(string)
				if !ok {
					return fmt.Errorf("edges[%d]: routes value for %q must be a string", idx, k)
				}
				to, err := resolveNode(name, built)
				if err != nil {
					return fmt.Errorf("edges[%d]: %w", idx, err)
				}
				routes[k] = to
			}
			b.AddRoutes(from, routes)
			return nil
		}
		toName, ok := e[1].(string)
		if !ok {
			return fmt.Errorf("edges[%d]: to must be string or map", idx)
		}
		to, err := resolveNode(toName, built)
		if err != nil {
			return fmt.Errorf("edges[%d]: %w", idx, err)
		}
		b.Add(from, to)
		return nil
	}
	// chain shorthand
	cur := from
	for i := 1; i < len(e); i++ {
		name, ok := e[i].(string)
		if !ok {
			return fmt.Errorf("edges[%d]: chain entry %d must be string", idx, i)
		}
		to, err := resolveNode(name, built)
		if err != nil {
			return fmt.Errorf("edges[%d]: %w", idx, err)
		}
		b.Add(cur, to)
		cur = to
	}
	return nil
}

func resolveNode(name string, built map[string]workflow.Node) (workflow.Node, error) {
	if name == "START" {
		return workflow.Start, nil
	}
	n, ok := built[name]
	if !ok {
		return nil, fmt.Errorf("undefined node %q", name)
	}
	return n, nil
}
