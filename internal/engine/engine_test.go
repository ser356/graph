package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/ser356/graph/internal/compile"
	"github.com/ser356/graph/internal/engine"
)

const miniYAML = `
version: 1
nodes:
  ask:
    type: delegate
    message: "hola"
    schema:
      type: object
      required: [ok]
      properties:
        ok: {type: boolean}
  done:
    type: finish
edges:
  - [START, ask, done]
`

func TestStartPausesThenSubmitCompletes(t *testing.T) {
	c, err := compile.LoadBytes([]byte(miniYAML), "test-graph")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	eng, err := engine.New(c.Workflow, c.Edges, "")
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	defer eng.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	res, err := eng.Start(ctx, "hello world")
	if err != nil {
		t.Fatalf("Start error: %v", err)
	}
	if res.Status != engine.StatusPaused {
		t.Fatalf("expected paused, got %s (%s)", res.Status, res.Error)
	}
	if res.InterruptID == "" {
		t.Fatal("expected non-empty interrupt_id")
	}

	res2, err := eng.Submit(ctx, res.SessionID, res.InterruptID, map[string]any{"ok": true})
	if err != nil {
		t.Fatalf("Submit error: %v", err)
	}
	if res2.Status != engine.StatusDone {
		t.Fatalf("expected done, got %s (%s)", res2.Status, res2.Error)
	}
}

func TestSubmitInvalidSchemaReturnsRejected(t *testing.T) {
	c, err := compile.LoadBytes([]byte(miniYAML), "test-graph-2")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	eng, err := engine.New(c.Workflow, c.Edges, "")
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	defer eng.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	res, err := eng.Start(ctx, "req")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	// Missing required `ok` field → schema mismatch → rejected.
	bad, err := eng.Submit(ctx, res.SessionID, res.InterruptID, map[string]any{"nope": 42})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if bad.Status != engine.StatusRejected {
		t.Fatalf("expected rejected, got %s (%s)", bad.Status, bad.Error)
	}
	// Retry with a good reply on the same interrupt — should now succeed.
	good, err := eng.Submit(ctx, res.SessionID, res.InterruptID, map[string]any{"ok": true})
	if err != nil {
		t.Fatalf("Submit retry: %v", err)
	}
	if good.Status != engine.StatusDone {
		t.Fatalf("expected done after retry, got %s (%s)", good.Status, good.Error)
	}
}
