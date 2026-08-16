package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectGoTestCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "go test ./..." {
		t.Errorf("want go test, got %q", f.TestCommand)
	}
}

func TestDetectMakeTest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("test:\n\techo hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "make test" {
		t.Errorf("want make test, got %q", f.TestCommand)
	}
}

func TestDetectNoInference(t *testing.T) {
	dir := t.TempDir()
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "" {
		t.Errorf("expected no inference, got %q", f.TestCommand)
	}
}

func TestDetectCIRuns(t *testing.T) {
	dir := t.TempDir()
	wf := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wf, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := `name: ci
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: gomod
        run: go mod download
      - name: secrets
        run: echo "${{ secrets.SECRET }}"
      - name: lint
        run: go vet ./...
`
	if err := os.WriteFile(filepath.Join(wf, "ci.yml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	cmds := map[string]bool{}
	for _, r := range f.CIRuns {
		cmds[r.Cmd] = true
	}
	if !cmds["go mod download"] {
		t.Error("go mod download not detected")
	}
	if !cmds["go vet ./..."] {
		t.Error("go vet not detected")
	}
	if cmds[`echo "${{ secrets.SECRET }}"`] {
		t.Error("secrets step should have been filtered")
	}
}
