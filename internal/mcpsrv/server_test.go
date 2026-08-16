package mcpsrv_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ser356/graph/internal/compile"
	"github.com/ser356/graph/internal/engine"
	"github.com/ser356/graph/internal/mcpsrv"
)

const yaml = `
version: 1
nodes:
  ask:
    type: delegate
    message: "give me a boolean"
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

// TestMCPStartSubmitRoundTrip wires an in-memory MCP client to the
// server built by mcpsrv.Build and exercises graph_start + graph_submit
// through the tool-call surface.
func TestMCPStartSubmitRoundTrip(t *testing.T) {
	c, err := compile.LoadBytes([]byte(yaml), "mcp-test")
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

	sT, cT := mcp.NewInMemoryTransports()
	srv := mcpsrv.Build(eng)
	if _, err := srv.Connect(ctx, sT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}

	cli := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	sess, err := cli.Connect(ctx, cT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer sess.Close()

	first := call(t, ctx, sess, "graph_start", map[string]any{"request": "hi"})
	if first.Status != engine.StatusPaused {
		t.Fatalf("expected paused, got %s (%s)", first.Status, first.Error)
	}
	if first.InterruptID == "" || first.SessionID == "" {
		t.Fatalf("missing session_id or interrupt_id: %+v", first)
	}

	second := call(t, ctx, sess, "graph_submit", map[string]any{
		"session_id":   first.SessionID,
		"interrupt_id": first.InterruptID,
		"reply":        map[string]any{"ok": true},
	})
	if second.Status != engine.StatusDone {
		t.Fatalf("expected done, got %s (%s)", second.Status, second.Error)
	}
}

// call is a tiny helper that decodes the StructuredContent of a tool
// result back into the engine.Result shape the server sends.
func call(t *testing.T, ctx context.Context, sess *mcp.ClientSession, name string, args map[string]any) *engine.Result {
	t.Helper()
	res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("tool %s: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("tool %s reported error: %+v", name, res.Content)
	}
	if res.StructuredContent == nil {
		t.Fatalf("tool %s: no structured content: %+v", name, res)
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var out engine.Result
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	return &out
}
