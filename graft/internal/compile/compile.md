# internal/compile/compile.go

- Compiled · struct · L17-L27 — Compiled
- LoadFile · function · L31-L34 — func LoadFile(path, workflowName string) (*Compiled, error)
- LoadBytes · function · L37-L43 — func LoadBytes(data []byte, workflowName string) (*Compiled, error)
- Compile · function · L46-L73 — func Compile(p *Plan, workflowName string) (*Compiled, error)
- buildNodes · function · L75-L88 — func buildNodes(p *Plan) (map[string]workflow.Node, error)
- buildNode · function · L90-L151 — func buildNode(name string, spec NodeSpec, maxAttempts int) (workflow.Node, error)
- buildGateRules · function · L153-L181 — func buildGateRules(specs []GateRule) ([]nodes.GateRuleFn, error)
- buildEdges · function · L183-L191 — func buildEdges(p *Plan, built map[string]workflow.Node) ([]workflow.Edge, error)
- addEdge · function · L202-L257 — func addEdge(b *workflow.EdgeBuilder, e EdgeSpec, built map[string]workflow.Node, idx int) error
- resolveNode · function · L259-L268 — func resolveNode(name string, built map[string]workflow.Node) (workflow.Node, error)
