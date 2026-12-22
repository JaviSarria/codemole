package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunResolvesEndpointAndReportsGraphAndOutputLocation(t *testing.T) {
	useMissingGraphviz(t)
	root, out := t.TempDir(), filepath.Join(t.TempDir(), "results")
	source := "package api\nfunc routes() { r.GET(\"/health\", h.GetHealth) }\nfunc (h *Handler) GetHealth() { load() }\nfunc load() {}\n"
	if err := os.WriteFile(filepath.Join(root, "routes.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runWithParserConfig([]string{"--lang", "go", "--endpoint", "/health", "--path", root, "--output", out}, &stdout, &stderr, fakeParserRuntime("go", `{"functions":[{"file":"routes.go","name":"GetHealth","line":3,"body_ast":{"kind":"block","body":[]}}]}`, ""))
	if code != 0 {
		t.Fatalf("run() = %d, stderr %q", code, stderr.String())
	}
	outputDir := filepath.Join(out, "health")
	for _, want := range []string{"Found '/health'", "Call graph: 2 nodes, 1 edges", outputDir, "Diagrams written to: " + outputDir} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout %q does not contain %q", stdout.String(), want)
		}
	}
	for _, name := range []string{"sequence.puml", "sequence.svg", "sequenceViewer.html", "classflow.svg", "classflowViewer.html", "component.svg", "componentViewer.html", "dependency.svg", "dependencyViewer.html", "diagrams/classflow.dot", "diagrams/component.dot", "diagrams/dependency.dot", "diagrams/dependency_metrics.txt"} {
		if _, err := os.Stat(filepath.Join(outputDir, name)); err != nil {
			t.Errorf("expected CLI output %s: %v", name, err)
		}
	}
}

func TestRunReturnsCLIStatusAndHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if got := run([]string{"--lang", "ruby", "--endpoint", "/x"}, &stdout, &stderr); got != 2 {
		t.Fatalf("invalid args status = %d", got)
	}
	if !strings.Contains(stderr.String(), "invalid --lang") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if got := run([]string{"--help"}, &stdout, &stderr); got != 0 || !strings.Contains(stdout.String(), "Usage: codemole") {
		t.Fatalf("help status/output = %d, %q", got, stdout.String())
	}
}

func TestDesktopLauncherUsesSiblingWindowsExecutable(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "codemole.exe")
	desktop := filepath.Join(dir, "codemole-desktop.exe")
	if got, err := desktopPath(cli); err == nil || got != desktop {
		t.Fatalf("desktopPath without sibling = (%q, %v), want missing %q", got, err, desktop)
	}
	if err := os.WriteFile(desktop, []byte("stub"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := desktopPath(cli)
	if err != nil || got != desktop {
		t.Fatalf("desktopPath = (%q, %v), want %q", got, err, desktop)
	}
}

func TestRunFunctionModeResolvesJavaAndPythonEntries(t *testing.T) {
	useMissingGraphviz(t)
	cases := []struct {
		lang, file, source string
		args               []string
		want               string
	}{
		{"java", "UserService.java", "package users;\nclass UserService {\n public void load() { persist(); }\n public void persist() {}\n}", []string{"--lang", "java", "--funcion", "load", "--clase", "UserService", "--paquete", "users"}, "users.UserService#load"},
		{"python", "services.py", "class UserService:\n    def load(self):\n        persist()\n    def persist(self):\n        pass\n", []string{"--lang", "python", "--funcion", "load", "--clase", "UserService", "--modulo", "services"}, "services.UserService#load"},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, tc.file), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			args := append(tc.args, "--path", root, "--output", t.TempDir())
			var stdout, stderr bytes.Buffer
			if code := runWithParserConfig(args, &stdout, &stderr, fakeParserForEntry(tc.lang, "load")); code != 0 {
				t.Fatalf("run() = %d, stderr %q", code, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.want) || !strings.Contains(stdout.String(), "Call graph: 2 nodes, 1 edges") {
				t.Fatalf("stdout = %q", stdout.String())
			}
		})
	}
}

func useMissingGraphviz(t *testing.T) {
	t.Helper()
	previous := graphvizExecutable
	graphvizExecutable = filepath.Join(t.TempDir(), "missing-dot")
	t.Cleanup(func() { graphvizExecutable = previous })
}
