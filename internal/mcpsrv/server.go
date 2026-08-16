// Package mcpsrv exposes an Engine as an MCP stdio server.
//
// Critical stdio invariant: this package MUST NOT write anything to
// stdout other than JSON-RPC frames. All logging goes to stderr.
package mcpsrv

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ser356/graph/internal/engine"
	"github.com/ser356/graph/internal/version"
)

// StartArgs is the input for the graph_start tool.
type StartArgs struct {
	Request string `json:"request" jsonschema:"la petición del usuario que dispara el grafo"`
}

// SubmitArgs is the input for graph_submit.
type SubmitArgs struct {
	SessionID   string `json:"session_id" jsonschema:"el id devuelto por graph_start"`
	InterruptID string `json:"interrupt_id" jsonschema:"el id de la pausa a la que respondes"`
	Reply       any    `json:"reply" jsonschema:"la respuesta que valida contra response_schema"`
}

// StatusArgs is the input for graph_status.
type StatusArgs struct {
	SessionID string `json:"session_id"`
}

// Build wires eng into a new *mcp.Server with the three graph_* tools.
// Kept separate from Serve so tests can pin their own transport.
func Build(eng *engine.Engine) *mcp.Server {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "graph",
		Version: version.Version,
	}, &mcp.ServerOptions{Logger: logger})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "graph_start",
		Description: "Arranca un grafo con la petición dada; devuelve la primera pausa o el resultado final.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in StartArgs) (*mcp.CallToolResult, *engine.Result, error) {
		if in.Request == "" {
			return nil, nil, fmt.Errorf("request is required")
		}
		res, err := eng.Start(ctx, in.Request)
		if err != nil {
			return nil, nil, err
		}
		return nil, res, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "graph_submit",
		Description: "Responde a una pausa. Devuelve la siguiente pausa, done, o rejected (respuesta que no valida contra el schema).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SubmitArgs) (*mcp.CallToolResult, *engine.Result, error) {
		if in.SessionID == "" {
			return nil, nil, fmt.Errorf("session_id is required")
		}
		if in.InterruptID == "" {
			return nil, nil, fmt.Errorf("interrupt_id is required")
		}
		res, err := eng.Submit(ctx, in.SessionID, in.InterruptID, in.Reply)
		if err != nil {
			return nil, nil, err
		}
		return nil, res, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "graph_status",
		Description: "Snapshot en memoria de una sesión: pausa actual, traza y estado.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in StatusArgs) (*mcp.CallToolResult, *engine.Result, error) {
		if in.SessionID == "" {
			return nil, nil, fmt.Errorf("session_id is required")
		}
		res, err := eng.Status(in.SessionID)
		if err != nil {
			return nil, nil, err
		}
		return nil, res, nil
	})

	return srv
}

// Serve creates an MCP server for eng and blocks serving over stdio until
// ctx is cancelled or the client disconnects.
func Serve(ctx context.Context, eng *engine.Engine) error {
	return Build(eng).Run(ctx, &mcp.StdioTransport{})
}
