// Package engine wraps an ADK workflow behind a Start/Submit API.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
	"google.golang.org/genai"
)

// Status values returned to MCP clients. Stable public strings.
const (
	StatusPaused   = "paused"
	StatusDone     = "done"
	StatusRejected = "rejected"
	StatusError    = "error"
)

// AppName is the runner AppName; also namespaces session storage.
const AppName = "graph"

// UserID is the fixed userID under which all graph sessions run. There
// is no per-user isolation at the MCP layer.
const UserID = "graph-user"

// Result is the value returned by Start and Submit. It is serialised as
// the MCP tool output.
type Result struct {
	Status         string         `json:"status"`
	SessionID      string         `json:"session_id"`
	Node           string         `json:"node,omitempty"`
	InterruptID    string         `json:"interrupt_id,omitempty"`
	Message        string         `json:"message,omitempty"`
	ResponseSchema map[string]any `json:"response_schema,omitempty"`
	Output         any            `json:"output,omitempty"`
	Error          string         `json:"error,omitempty"`
	Trace          []TraceEntry   `json:"trace,omitempty"`
}

// TraceEntry is one visible step in the run, used by clients that want
// to render the graph's progress.
type TraceEntry struct {
	Node      string    `json:"node"`
	Author    string    `json:"author,omitempty"`
	Routes    []string  `json:"routes,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Output    any       `json:"output,omitempty"`
	Message   string    `json:"message,omitempty"`
}

// Engine holds the compiled workflow, the runner, and the session store.
type Engine struct {
	wf    *workflow.Workflow
	rn    *runner.Runner
	store *Store

	mu       sync.Mutex
	sessions map[string]*sessionState // per graph-session bookkeeping
}

// sessionState carries the paused-node context we need for Submit.
// mu serialises consume() for this session so concurrent graph_submit
// calls against the same session_id do not launch parallel Run()s on
// the same (userID, sessionID) — which the ADK runner does not
// support and which would leave iterators dangling. Also guards
// trace/interruptID against the data race the old code carried.
type sessionState struct {
	mu          sync.Mutex
	sessionID   string
	interruptID string
	trace       []TraceEntry
	request     string
}

// New constructs an Engine backed by an in-memory ADK session service and
// a SQLite envelope store at dbPath. Passing empty dbPath disables the
// store (useful for tests).
//
// The workflow is driven through ADK's dedicated workflowagent so the
// runner's FunctionResponse-by-ID resume dispatch fires. A plain
// agent.New wrapper would NOT be recognised as a workflow agent and the
// resume payload would restart the graph from scratch.
func New(wf *workflow.Workflow, edges []workflow.Edge, dbPath string) (*Engine, error) {
	if wf == nil {
		return nil, errors.New("engine: nil workflow")
	}
	if len(edges) == 0 {
		return nil, errors.New("engine: no edges")
	}
	ag, err := workflowagent.New(workflowagent.Config{
		Name:        wf.Name(),
		Description: "graph workflow",
		Edges:       edges,
	})
	if err != nil {
		return nil, fmt.Errorf("engine: workflowagent: %w", err)
	}
	r, err := runner.NewInMemory(AppName, ag)
	if err != nil {
		return nil, fmt.Errorf("engine: runner: %w", err)
	}

	var st *Store
	if dbPath != "" {
		st, err = OpenStore(dbPath)
		if err != nil {
			return nil, fmt.Errorf("engine: store: %w", err)
		}
	}

	return &Engine{
		wf:       wf,
		rn:       r,
		store:    st,
		sessions: map[string]*sessionState{},
	}, nil
}

// Close closes the underlying store, if any.
func (e *Engine) Close() error {
	if e.store != nil {
		return e.store.Close()
	}
	return nil
}

// Start begins a fresh graph invocation. request is opaque text that will
// be handed to the first node as its input.
func (e *Engine) Start(ctx context.Context, request string) (*Result, error) {
	sid := "gs-" + uuid.NewString()
	msg := genai.NewContentFromText(request, genai.RoleUser)

	st := &sessionState{sessionID: sid, request: request}
	e.mu.Lock()
	e.sessions[sid] = st
	e.mu.Unlock()

	if e.store != nil {
		if err := e.store.SaveSession(ctx, sid, request); err != nil {
			return nil, fmt.Errorf("engine: persist session: %w", err)
		}
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	return e.consume(ctx, st, msg)
}

// Submit routes reply to the paused node identified by interruptID, then
// drives the workflow to the next pause or completion.
func (e *Engine) Submit(ctx context.Context, sessionID, interruptID string, reply any) (*Result, error) {
	e.mu.Lock()
	st, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("engine: unknown session %q", sessionID)
	}

	st.mu.Lock()
	defer st.mu.Unlock()

	if st.interruptID != "" && st.interruptID != interruptID {
		// stale reply — the plan says to expose this as ErrNothingToResume.
		return &Result{
			Status:      StatusError,
			SessionID:   sessionID,
			InterruptID: interruptID,
			Error:       "no waiting node matches this interrupt_id (stale reply)",
		}, nil
	}

	// The runner routes FunctionResponse parts by name+id: name must
	// match WorkflowInputFunctionCallName ("adk_request_input"), id must
	// match the InterruptID emitted by the delegate node, and the reply
	// MUST live under the "payload" key (not "result") — that is the
	// wire shape the workflow agent decodes on resume.
	msg := &genai.Content{
		Role: string(genai.RoleUser),
		Parts: []*genai.Part{{
			FunctionResponse: &genai.FunctionResponse{
				Name:     workflow.WorkflowInputFunctionCallName,
				ID:       interruptID,
				Response: map[string]any{"payload": reply},
			},
		}},
	}
	return e.consume(ctx, st, msg)
}

// Status returns whatever we still know about a session in-process.
func (e *Engine) Status(sessionID string) (*Result, error) {
	e.mu.Lock()
	st, ok := e.sessions[sessionID]
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("engine: unknown session %q", sessionID)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	status := StatusDone
	if st.interruptID != "" {
		status = StatusPaused
	}
	return &Result{
		Status:      status,
		SessionID:   sessionID,
		InterruptID: st.interruptID,
		Trace:       append([]TraceEntry(nil), st.trace...),
	}, nil
}

// consume drives the runner iterator for one turn and classifies the
// outcome. It is the single place where ADK events are inspected.
//
// Callers MUST hold st.mu before invoking consume; that lock serialises
// Run() for this session and guards the trace/interruptID mutations
// below.
func (e *Engine) consume(ctx context.Context, st *sessionState, msg *genai.Content) (*Result, error) {
	seq := e.rn.Run(ctx, UserID, st.sessionID, msg, agent.RunConfig{})

	res := &Result{SessionID: st.sessionID}
	var terminalOutput any
	var pausedFound bool
	var firstError error

	for ev, err := range seq {
		if err != nil {
			if errors.Is(err, workflow.ErrInvalidResumeResponse) {
				// The plan says: rejected → reply didn't match schema. The
				// waiting node is intact; caller can retry with the same
				// interrupt_id.
				res.Status = StatusRejected
				res.Error = "response failed schema validation"
				res.InterruptID = st.interruptID
				return res, nil
			}
			if errors.Is(err, workflow.ErrNothingToResume) {
				res.Status = StatusError
				res.Error = "no waiting node matched this reply (stale)"
				return res, nil
			}
			if firstError == nil {
				firstError = err
			}
			continue
		}
		if ev == nil {
			continue
		}

		// Record a trace entry per node-scoped event.
		if ev.NodeInfo != nil || ev.RequestedInput != nil || len(ev.Routes) > 0 || ev.Output != nil {
			entry := TraceEntry{
				Author:    ev.Author,
				Routes:    append([]string(nil), ev.Routes...),
				Timestamp: ev.Timestamp,
				Output:    ev.Output,
			}
			if ev.NodeInfo != nil {
				entry.Node = ev.NodeInfo.Path
			}
			if ev.RequestedInput != nil {
				entry.Message = ev.RequestedInput.Message
			}
			st.trace = append(st.trace, entry)
		}

		if ev.Output != nil {
			terminalOutput = ev.Output
		}

		if ev.RequestedInput != nil {
			pausedFound = true
			res.Status = StatusPaused
			res.InterruptID = ev.RequestedInput.InterruptID
			res.Message = ev.RequestedInput.Message
			if ev.RequestedInput.ResponseSchema != nil {
				res.ResponseSchema = schemaAsMap(ev.RequestedInput.ResponseSchema)
			}
			if ev.NodeInfo != nil {
				res.Node = ev.NodeInfo.Path
			}
			st.interruptID = ev.RequestedInput.InterruptID
			// Do not break — exhaust the iterator so ADK's OpenTelemetry
			// spans and per-node goroutines shut down cleanly.
		}
	}

	if firstError != nil && !pausedFound {
		res.Status = StatusError
		res.Error = firstError.Error()
		return res, nil
	}

	if !pausedFound {
		res.Status = StatusDone
		res.Output = terminalOutput
		st.interruptID = ""
	}

	res.Trace = append([]TraceEntry(nil), st.trace...)

	if e.store != nil {
		if err := e.store.UpdateSession(ctx, st.sessionID, res.Status, res.InterruptID, st.trace); err != nil {
			return res, fmt.Errorf("engine: persist state: %w", err)
		}
	}
	return res, nil
}

// schemaAsMap re-encodes a jsonschema.Schema back to plain JSON so it
// travels across the MCP wire without a Go-side dependency.
func schemaAsMap(s any) map[string]any {
	if s == nil {
		return nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

// SessionEvents returns the event log for a session, if the store is
// available; used by ReconstructRunState-style rehydration in tests.
func (e *Engine) SessionEvents(ctx context.Context, sessionID string) ([]*session.Event, error) {
	if e.store == nil {
		return nil, nil
	}
	return e.store.LoadEvents(ctx, sessionID)
}
