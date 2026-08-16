package check

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckNoDrift(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module x\ngo 1.24\n")
	writeFile(t, dir, ".graph/workflow.yaml", `
version: 1
nodes:
  verify:
    type: shell
    command: "go test ./..."
  finish:
    type: finish
edges:
  - [START, verify, finish]
`)
	var buf bytes.Buffer
	code, err := Run(dir, &buf)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if code != 0 {
		t.Errorf("expected exit 0, got %d: %s", code, buf.String())
	}
}

func TestCheckDetectsDrift(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module x\ngo 1.24\n")
	// Committed workflow points at pytest; detector will suggest go test.
	writeFile(t, dir, ".graph/workflow.yaml", `
version: 1
nodes:
  verify:
    type: shell
    command: "pytest -q"
  finish:
    type: finish
edges:
  - [START, verify, finish]
`)
	var buf bytes.Buffer
	code, err := Run(dir, &buf)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if code != 1 {
		t.Errorf("expected exit 1, got %d\noutput: %s", code, buf.String())
	}
}

func writeFile(t *testing.T, dir, rel, body string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
