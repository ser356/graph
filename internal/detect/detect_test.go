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

func TestDetectDotnetTest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "App.csproj"), []byte("<Project/>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "dotnet test" {
		t.Errorf("want dotnet test, got %q", f.TestCommand)
	}
}

func TestDetectMavenWrapper(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mvnw"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "./mvnw test" {
		t.Errorf("want ./mvnw test, got %q", f.TestCommand)
	}
}

func TestDetectMavenNoWrapper(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pom.xml"), []byte("<project/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "mvn test" {
		t.Errorf("want mvn test, got %q", f.TestCommand)
	}
}

func TestDetectGradleWrapper(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "build.gradle.kts"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gradlew"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "./gradlew test" {
		t.Errorf("want ./gradlew test, got %q", f.TestCommand)
	}
}

func TestDetectPnpm(t *testing.T) {
	dir := t.TempDir()
	pkg := `{"scripts":{"test":"vitest"}}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "pnpm test" {
		t.Errorf("want pnpm test, got %q", f.TestCommand)
	}
}

func TestDetectRubyGemfile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Gemfile"), []byte("source 'https://rubygems.org'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "bundle exec rake test" {
		t.Errorf("want bundle exec rake test, got %q", f.TestCommand)
	}
}

func TestDetectElixir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mix.exs"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Repo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if f.TestCommand != "mix test" {
		t.Errorf("want mix test, got %q", f.TestCommand)
	}
}

func TestRequiredBinary(t *testing.T) {
	cases := map[string]string{
		"":               "",
		"   ":            "",
		"go test ./...":  "go",
		"dotnet test":    "dotnet",
		"pytest":         "pytest",
		"  cargo  test ": "cargo",
	}
	for in, want := range cases {
		if got := RequiredBinary(in); got != want {
			t.Errorf("RequiredBinary(%q) = %q, want %q", in, got, want)
		}
	}
}
