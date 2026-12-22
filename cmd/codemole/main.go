package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/JaviSarria/codemole/internal/analysis"
	"github.com/JaviSarria/codemole/internal/cli"
	"github.com/JaviSarria/codemole/internal/db"
	"github.com/JaviSarria/codemole/internal/finder"
	"github.com/JaviSarria/codemole/internal/output"
	"github.com/JaviSarria/codemole/internal/parser"
)

var graphvizExecutable = "dot"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	return runWithParserConfig(args, stdout, stderr, parser.RuntimeConfig{})
}

func runWithParserConfig(args []string, stdout, stderr io.Writer, runtime parser.RuntimeConfig) int {
	if len(args) == 0 {
		if err := launchDesktop(); err != nil {
			fmt.Fprintf(stderr, "error: cannot launch desktop frontend: %v\n", err)
			return 1
		}
		return 0
	}
	exe, _ := os.Executable()
	cwd, cwdErr := os.Getwd()
	if cwdErr != nil {
		fmt.Fprintf(stderr, "error: %v\n", cwdErr)
		return 1
	}
	cfg, err := cli.Parse(args, cwd, exe)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, cli.Usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	result, err := executeConfig(cfg, exe, cwd, runtime)
	if len(result.ParserOutput.Stderr) != 0 {
		_, _ = stderr.Write(result.ParserOutput.Stderr)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: analysis failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Found '%s' → %s.%s (%s:%d)\n", cfg.Label, result.Entry.Class, result.Entry.Method, result.Entry.File, result.Entry.Line)
	fmt.Fprintf(stdout, "Call graph: %d nodes, %d edges\n", len(result.Graph.Nodes), len(result.Graph.Edges))
	fmt.Fprintf(stdout, "Output directory: %s\n", cfg.OutputDir())
	fmt.Fprintf(stdout, "Diagrams written to: %s\n", cfg.OutputDir())
	return 0
}

type ApplicationResult struct {
	Entry        finder.EntryPoint
	Graph        analysis.Graph
	ParserOutput parser.Output
	Artifacts    output.Result
}

func runApplication(args []string, runtime parser.RuntimeConfig) (ApplicationResult, error) {
	exe, err := os.Executable()
	if err != nil {
		return ApplicationResult{}, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ApplicationResult{}, err
	}
	cfg, err := cli.Parse(args, cwd, exe)
	if err != nil {
		return ApplicationResult{}, err
	}
	return executeConfig(cfg, exe, cwd, runtime)
}

func executeConfig(cfg cli.Config, exe, cwd string, runtime parser.RuntimeConfig) (ApplicationResult, error) {
	symbolDB, err := db.Init(cfg.DB)
	if err != nil {
		return ApplicationResult{}, fmt.Errorf("cannot open database %q: %w", cfg.DB, err)
	}
	defer symbolDB.Close()
	skipSymbols, err := db.LoadSkipSymbols(symbolDB, cfg.Lang)
	if err != nil {
		return ApplicationResult{}, err
	}
	entry, err := cfg.ResolveEntry()
	if err != nil {
		return ApplicationResult{}, err
	}
	defaults := parser.DefaultRuntimeConfig(exe, cwd, cfg.JavaParser)
	runtime = mergeRuntimeConfig(runtime, defaults)
	parsed, processOutput, err := parser.Dispatch(context.Background(), cfg.Lang, cfg.Path, runtime)
	result := ApplicationResult{Entry: entry, ParserOutput: processOutput}
	if err != nil {
		return result, err
	}
	graph, err := analysis.BuildWithParserAndSkipSymbols(cfg.Path, cfg.Lang, entry, parsed, skipSymbols)
	if err != nil {
		return result, err
	}
	result.Graph = graph
	artifacts, err := output.WriteDiagrams(output.Options{Language: cfg.Lang, Title: cfg.Label, SourceRoot: cfg.Path, OutputDir: cfg.OutputDir(), Graphviz: graphvizExecutable}, graph)
	if err != nil {
		return result, fmt.Errorf("write diagrams: %w", err)
	}
	result.Artifacts = artifacts
	return result, nil
}

func mergeRuntimeConfig(config, defaults parser.RuntimeConfig) parser.RuntimeConfig {
	if config.JavaExecutable == "" {
		config.JavaExecutable = defaults.JavaExecutable
	}
	if config.JavaJar == "" {
		config.JavaJar = defaults.JavaJar
	}
	if config.PythonExecutable == "" {
		config.PythonExecutable = defaults.PythonExecutable
	}
	if config.PythonScript == "" {
		config.PythonScript = defaults.PythonScript
	}
	if config.GoNormalizer == "" {
		config.GoNormalizer = defaults.GoNormalizer
	}
	if config.GoExecutable == "" {
		config.GoExecutable = defaults.GoExecutable
	}
	if config.GoSource == "" {
		config.GoSource = defaults.GoSource
	}
	return config
}

func launchDesktop() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	desktop, err := desktopPath(exe)
	if err != nil {
		return err
	}
	return exec.Command(desktop).Start()
}

func desktopPath(exe string) (string, error) {
	name := "codemole-desktop"
	if filepath.Ext(exe) == ".exe" {
		name += ".exe"
	}
	desktop := filepath.Join(filepath.Dir(exe), name)
	if _, err := os.Stat(desktop); err != nil {
		return desktop, fmt.Errorf("desktop executable not found at %q", desktop)
	}
	return desktop, nil
}
