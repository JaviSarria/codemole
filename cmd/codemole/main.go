package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/JaviSarria/codemole/internal/analysis"
	"github.com/JaviSarria/codemole/internal/cli"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		if err := launchDesktop(); err != nil {
			fmt.Fprintf(stderr, "error: cannot launch desktop frontend: %v\n", err)
			return 1
		}
		return 0
	}
	exe, _ := os.Executable()
	cfg, err := cli.Parse(args, ".", exe)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, cli.Usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	entry, err := cfg.ResolveEntry()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	graph, err := analysis.Build(cfg.Path, cfg.Lang, entry)
	if err != nil {
		fmt.Fprintf(stderr, "error: analysis failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Found '%s' → %s.%s (%s:%d)\n", cfg.Label, entry.Class, entry.Method, entry.File, entry.Line)
	fmt.Fprintf(stdout, "Call graph: %d nodes, %d edges\n", len(graph.Nodes), len(graph.Edges))
	fmt.Fprintf(stdout, "Output directory: %s\n", cfg.OutputDir())
	return 0
}

func launchDesktop() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	name := "codemole-desktop"
	if filepath.Ext(exe) == ".exe" {
		name += ".exe"
	}
	desktop := filepath.Join(filepath.Dir(exe), name)
	if _, err := os.Stat(desktop); err != nil {
		return fmt.Errorf("desktop executable not found at %q", desktop)
	}
	return exec.Command(desktop).Start()
}
