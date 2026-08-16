package compile

import (
	"strings"
	"testing"
)

const validYAML = `
version: 1
max_attempts: 3
nodes:
  plan:
    type: delegate
    message: "Devuelve un plan"
    schema:
      type: object
      required: [summary, files]
      properties:
        summary: {type: string}
        files:   {type: array, items: {type: string}}
        risk:    {type: string, enum: [low, medium, high]}
  gate_plan:
    type: gate
    rules:
      - when: "len(files) == 0"
        route: reject
      - when: "risk == 'high'"
        route: reject
      - default: true
        route: accept
  implement:
    type: shell
    command: "echo implement"
    timeout: 10s
  verify:
    type: shell
    command: "true"
    timeout: 30s
  escalate:
    type: finish
  review:
    type: finish
  finish:
    type: finish

edges:
  - [START, plan, gate_plan]
  - [gate_plan, {accept: implement, reject: escalate}]
  - [implement, verify]
  - [verify, {pass: review, fail: implement, exhausted: escalate}]
  - [review, finish]
`

func TestCompileValid(t *testing.T) {
	c, err := LoadBytes([]byte(validYAML), "graph")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if c.Workflow == nil {
		t.Fatal("no workflow produced")
	}
	if c.Plan.MaxAttempts != 3 {
		t.Errorf("max_attempts: got %d want 3", c.Plan.MaxAttempts)
	}
}

func TestCompileRejectsUnknownType(t *testing.T) {
	yaml := `
version: 1
nodes:
  bad: {type: mystery}
edges:
  - [START, bad]
`
	_, err := LoadBytes([]byte(yaml), "graph")
	if err == nil || !strings.Contains(err.Error(), "unknown node type") {
		t.Fatalf("expected unknown-type error, got: %v", err)
	}
}

func TestCompileRejectsBadVersion(t *testing.T) {
	yaml := `
version: 2
nodes:
  n: {type: finish}
edges:
  - [START, n]
`
	_, err := LoadBytes([]byte(yaml), "graph")
	if err == nil || !strings.Contains(err.Error(), "unsupported version") {
		t.Fatalf("expected version error, got: %v", err)
	}
}

func TestCompileEdgesRejectsUndefinedNode(t *testing.T) {
	yaml := `
version: 1
nodes:
  a: {type: finish}
edges:
  - [START, ghost]
`
	_, err := LoadBytes([]byte(yaml), "graph")
	if err == nil || !strings.Contains(err.Error(), "undefined node") {
		t.Fatalf("expected undefined-node error, got: %v", err)
	}
}

func TestGateEval(t *testing.T) {
	data := map[string]any{
		"files":   []any{"a.go", "b.go"},
		"risk":    "medium",
		"summary": "fix bug",
	}
	cases := []struct {
		expr string
		want bool
	}{
		{"len(files) == 0", false},
		{"len(files) == 2", true},
		{"len(files) > 1", true},
		{"risk == 'high'", false},
		{"risk == 'medium'", true},
		{"risk in ['low', 'medium']", true},
		{"risk in ['high']", false},
		{"len(files) > 10 || risk == 'high'", false},
		{"len(files) >= 1 && risk != 'high'", true},
		{"!(risk == 'high')", true},
	}
	for _, c := range cases {
		got, err := evalGate(c.expr, data)
		if err != nil {
			t.Errorf("evalGate(%q) error: %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("evalGate(%q) = %v want %v", c.expr, got, c.want)
		}
	}
}

func TestGateEvalRejectsUnknownIdent(t *testing.T) {
	data := map[string]any{"a": 1}
	_, err := evalGate("nested.field == 1", data)
	if err == nil {
		t.Fatal("expected error on nested access")
	}
}

func TestGateEvalRejectsArithmetic(t *testing.T) {
	data := map[string]any{"a": 1}
	_, err := evalGate("a + 1 == 2", data)
	if err == nil {
		t.Fatal("expected error on arithmetic (unsupported)")
	}
}
