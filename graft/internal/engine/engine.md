# internal/engine/engine.go

- Result · struct · L38-L48 — Result
- TraceEntry · struct · L52-L59 — TraceEntry
- Engine · struct · L62-L69 — Engine
- sessionState · struct · L72-L77 — sessionState
- New · function · L87-L121 — func New(wf *workflow.Workflow, edges []workflow.Edge, dbPath string) (*Engine, error)
- Close · method · L124-L129 — func (e *Engine) Close() error
- Start · method · L133-L148 — func (e *Engine) Start(ctx context.Context, request string) (*Result, error)
- Submit · method · L152-L185 — func (e *Engine) Submit(ctx context.Context, sessionID, interruptID string, reply any) (*Result, error)
- Status · method · L188-L205 — func (e *Engine) Status(sessionID string) (*Result, error)
- consume · method · L209-L304 — func (e *Engine) consume(ctx context.Context, sessionID string, msg *genai.Content) (*Result, error)
- schemaAsMap · function · L308-L321 — func schemaAsMap(s any) map[string]any
- SessionEvents · method · L325-L330 — func (e *Engine) SessionEvents(ctx context.Context, sessionID string) ([]*session.Event, error)
