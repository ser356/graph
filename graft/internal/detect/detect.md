# internal/detect/detect.go

- Facts · struct · L14-L24 — Facts
- CIRun · struct · L28-L33 — CIRun
- Repo · function · L36-L45 — func Repo(dir string) (*Facts, error)
- detectTestCommand · function · L62-L103 — func detectTestCommand(dir string) string
- RequiredBinary · function · L109-L118 — func RequiredBinary(cmd string) string
- hasDotnetProject · function · L120-L137 — func hasDotnetProject(dir string) bool
- nodeRunner · function · L142-L153 — func nodeRunner(dir string) string
- detectMaven · function · L158-L166 — func detectMaven(dir string) string
- detectGradle · function · L170-L181 — func detectGradle(dir string) string
- exists · function · L183-L186 — func exists(p string) bool
- isDir · function · L187-L190 — func isDir(p string) bool
- hasNpmTest · function · L192-L203 — func hasNpmTest(pkg string) bool
- hasMakeTarget · function · L205-L217 — func hasMakeTarget(makefile, target string) bool
- detectCIRuns · function · L220-L246 — func detectCIRuns(dir string) ([]CIRun, error)
- parseWorkflowRuns · function · L249-L283 — func parseWorkflowRuns(filename string, data []byte) []CIRun
- needsSecrets · function · L288-L290 — func needsSecrets(cmd string) bool
