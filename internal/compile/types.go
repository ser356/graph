package compile

// Plan is the parsed YAML shape. Nodes and edges are validated by Compile.
type Plan struct {
	Version     int                 `yaml:"version"`
	MaxAttempts int                 `yaml:"max_attempts"`
	Nodes       map[string]NodeSpec `yaml:"nodes"`
	Edges       []EdgeSpec          `yaml:"edges"`
}

// NodeSpec is the union of every supported node type. Only the fields
// relevant to Type are honored; the rest MUST be empty in the YAML.
type NodeSpec struct {
	Type string `yaml:"type"`

	// delegate
	Message string         `yaml:"message,omitempty"`
	Schema  map[string]any `yaml:"schema,omitempty"`

	// shell
	Command string `yaml:"command,omitempty"`
	Timeout string `yaml:"timeout,omitempty"` // parsed as time.Duration

	// gate
	Rules []GateRule `yaml:"rules,omitempty"`

	// shell + gate share "routes"
	Routes map[string]string `yaml:"routes,omitempty"`

	// exec
	Binary string   `yaml:"binary,omitempty"`
	Args   []string `yaml:"args,omitempty"`

	// finish has no extra fields
}

// GateRule is one line of the `gate` decision table. Exactly one of When or
// Default MUST be set. Route is the route name emitted when the rule fires.
type GateRule struct {
	When    string `yaml:"when,omitempty"`
	Default bool   `yaml:"default,omitempty"`
	Route   string `yaml:"route"`
}

// EdgeSpec is one row of the `edges:` list. Two shapes are accepted:
//
//   - [FROM, TO]                                → unconditional edge
//   - [FROM, {route1: to1, route2: to2, ...}]   → routed edges
//   - [FROM, TO1, TO2, ...]                     → chain shorthand
type EdgeSpec []any
