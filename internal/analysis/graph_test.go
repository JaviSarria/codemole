package analysis

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JaviSarria/codemole/internal/finder"
)

func TestBuildGraphTraversesCallsInLanguageFixtures(t *testing.T) {
	cases := []struct{ lang, file, source, class, entry, callee string }{
		{"java", "App.java", "class App {\n void handle() {\n  service.load();\n }\n}\nclass Service {\n void load() {\n  repo.read();\n }\n}\nclass Repo {\n void read() {}\n}", "App", "handle", "Service.load"},
		{"python", "app.py", "def handle():\n    load()\ndef load():\n    read()\ndef read():\n    pass\n", "app", "handle", "app.load"},
		{"go", filepath.Join("app", "app.go"), "package app\nfunc Handle() { Load() }\nfunc Load() { Read() }\nfunc Read() {}", "app", "Handle", "app.Load"},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			graph, err := Build(root, tc.lang, finder.EntryPoint{File: tc.file, Class: tc.class, Method: tc.entry, Line: 1})
			if err != nil {
				t.Fatal(err)
			}
			if len(graph.Nodes) < 2 {
				t.Fatalf("expected traversed graph, got %+v", graph)
			}
			found := false
			for _, edge := range graph.Edges {
				if edge.To == tc.callee {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected edge to %q, got %+v", tc.callee, graph.Edges)
			}
		})
	}
}

func TestBuildWithSkipSymbolsDoesNotTraverseSkippedCalls(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "main.go")
	source := "package main\nfunc Handle() { Helper() }\nfunc Helper() {}\n"
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	graph, err := BuildWithSkipSymbols(root, "go", finder.EntryPoint{File: "main.go", Class: "main", Method: "Handle", Line: 2}, map[string]struct{}{"Helper": {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 1 || len(graph.Edges) != 0 {
		t.Fatalf("skipped symbol remained in traversal: %+v", graph)
	}
}
