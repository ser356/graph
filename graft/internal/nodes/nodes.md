# internal/nodes/nodes.go

- Delegate · function · L30-L56 — func Delegate(name, message string, schema *jsonschema.Schema, interruptPrefix string) workflow.Node
- ShellResult · struct · L59-L64 — ShellResult
- Shell · function · L74-L143 — func Shell(name, command string, timeout time.Duration, maxAttempts int) workflow.Node
- Gate · function · L149-L175 — func Gate(name string, rules []GateRuleFn) workflow.Node
- GateRuleFn · struct · L180-L184 — GateRuleFn
- Exec · function · L188-L218 — func Exec(name, binary string, args []string, timeout time.Duration) workflow.Node
- Finish · function · L223-L228 — func Finish(name string) workflow.Node
- coerceInt · function · L232-L242 — func coerceInt(v any) int
- coerceObject · function · L248-L261 — func coerceObject(v any) map[string]any
