# internal/initcmd/init.go

- Options · struct · L26-L33 — Options
- Action · struct · L36-L42 — Action
- Run · function · L45-L103 — func Run(opts Options) ([]Action, error)
- ensureBinaryOnPath · function · L108-L116 — func ensureBinaryOnPath() error
- ensureVerifyToolInstalled · function · L122-L151 — func ensureVerifyToolInstalled(dir string, facts *detect.Facts, stderr io.Writer) error
- isTTY · function · L153-L159 — func isTTY() bool
- planFile · function · L163-L188 — func planFile(path string, want []byte, force, replaceEntirely bool) Action
- planMCP · function · L192-L238 — func planMCP(path string) Action
- mergeMCP · function · L242-L255 — func mergeMCP(existing map[string]any, our map[string]any) map[string]any
- planGitignore · function · L258-L285 — func planGitignore(path string) Action
- hasGitignoreLine · function · L287-L294 — func hasGitignoreLine(data []byte, line string) bool
- fillWorkflowTemplate · function · L298-L308 — func fillWorkflowTemplate(tmpl []byte, facts *detect.Facts) []byte
- apply · method · L311-L319 — func (a *Action) apply() error
- bytesEqual · function · L321-L331 — func bytesEqual(a, b []byte) bool
- renderPlan · function · L333-L342 — func renderPlan(w io.Writer, actions []Action)
