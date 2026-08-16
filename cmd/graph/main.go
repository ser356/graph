// Command graph is the CLI entry point.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/ser356/graph/internal/check"
	"github.com/ser356/graph/internal/compile"
	"github.com/ser356/graph/internal/engine"
	"github.com/ser356/graph/internal/initcmd"
	"github.com/ser356/graph/internal/mcpsrv"
	"github.com/ser356/graph/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	// Global --version flag.
	if os.Args[1] == "--version" || os.Args[1] == "-v" || os.Args[1] == "version" {
		fmt.Println("graph", version.Version)
		return
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	switch cmd {
	case "init":
		os.Exit(cmdInit(args))
	case "check":
		os.Exit(cmdCheck(args))
	case "mcp":
		os.Exit(cmdMCP(args))
	case "validate":
		os.Exit(cmdValidate(args))
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `graph — motor de workflow por grafos sobre ADK Go

USAGE
  graph init [dir] [--dry-run] [--force]
  graph check [dir]
  graph mcp [dir]
  graph validate [dir]
  graph --version`)
}

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	dry := fs.Bool("dry-run", false, "list files without writing")
	force := fs.Bool("force", false, "overwrite existing workflow.yaml")
	_ = fs.Parse(args)
	dir := "."
	if fs.NArg() >= 1 {
		dir = fs.Arg(0)
	}
	_, err := initcmd.Run(initcmd.Options{Dir: dir, DryRun: *dry, Force: *force})
	if err != nil {
		fmt.Fprintln(os.Stderr, "graph init:", err)
		return 1
	}
	return 0
}

func cmdCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	_ = fs.Parse(args)
	dir := "."
	if fs.NArg() >= 1 {
		dir = fs.Arg(0)
	}
	code, err := check.Run(dir, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "graph check:", err)
		return 2
	}
	return code
}

func cmdValidate(args []string) int {
	fs := flag.NewFlagSet("validate", flag.ExitOnError)
	_ = fs.Parse(args)
	dir := "."
	if fs.NArg() >= 1 {
		dir = fs.Arg(0)
	}
	path := filepath.Join(dir, ".graph", "workflow.yaml")
	c, err := compile.LoadFile(path, "graph")
	if err != nil {
		fmt.Fprintln(os.Stderr, "graph validate:", err)
		return 1
	}
	fmt.Println("graph validate: OK")
	fmt.Printf("  nodes:  %d\n", len(c.Plan.Nodes))
	fmt.Printf("  edges:  %d\n", len(c.Plan.Edges))
	fmt.Printf("  attempts: %d\n", c.Plan.MaxAttempts)
	return 0
}

func cmdMCP(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	_ = fs.Parse(args)
	dir := "."
	if fs.NArg() >= 1 {
		dir = fs.Arg(0)
	}
	path := filepath.Join(dir, ".graph", "workflow.yaml")
	c, err := compile.LoadFile(path, "graph")
	if err != nil {
		fmt.Fprintln(os.Stderr, "graph mcp: compile workflow:", err)
		return 1
	}
	dbPath := filepath.Join(dir, ".graph", "sessions.db")
	eng, err := engine.New(c.Workflow, c.Edges, dbPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "graph mcp: engine:", err)
		return 1
	}
	defer eng.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := mcpsrv.Serve(ctx, eng); err != nil {
		fmt.Fprintln(os.Stderr, "graph mcp:", err)
		return 1
	}
	return 0
}
