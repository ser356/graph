# internal/engine/store.go

- Store · struct · L21-L23 — Store
- OpenStore · function · L27-L41 — func OpenStore(path string) (*Store, error)
- Close · method · L44-L44 — func (s *Store) Close() error
- initSchema · function · L46-L70 — func initSchema(db *sql.DB) error
- SaveSession · method · L73-L81 — func (s *Store) SaveSession(ctx context.Context, id, request string) error
- UpdateSession · method · L84-L98 — func (s *Store) UpdateSession(ctx context.Context, id, status, interruptID string, trace []TraceEntry) error
- AppendEvent · method · L102-L114 — func (s *Store) AppendEvent(ctx context.Context, sessionID string, seq int, ev *session.Event) error
- LoadEvents · method · L117-L138 — func (s *Store) LoadEvents(ctx context.Context, sessionID string) ([]*session.Event, error)
- SessionEnvelope · struct · L141-L149 — SessionEnvelope
- GetSession · method · L152-L170 — func (s *Store) GetSession(ctx context.Context, id string) (*SessionEnvelope, error)
