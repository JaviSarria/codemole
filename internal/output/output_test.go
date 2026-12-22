package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JaviSarria/codemole/internal/analysis"
	"github.com/JaviSarria/codemole/internal/parser"
)

func TestWriteDiagramsCreatesExpectedArtifactsAndUsesNativeFallback(t *testing.T) {
	dir := t.TempDir()
	graph := analysis.Graph{Entry: "Controller.get", Nodes: []analysis.Node{{ID: "Controller.get", Class: "Controller", Method: "get", File: "src/controller.go", Line: 4}, {ID: "Service.load", Class: "Service", Method: "load", File: "src/service.go", Line: 8}}, Edges: []analysis.Edge{{From: "Controller.get", To: "Service.load", Label: "load"}}}
	result, err := WriteDiagrams(Options{Language: "go", Title: "GET /items", SourceRoot: t.TempDir(), OutputDir: dir, Graphviz: filepath.Join(dir, "missing-dot")}, graph)
	if err != nil {
		t.Fatal(err)
	}
	if result.GraphvizUsed {
		t.Fatal("missing Graphviz unexpectedly reported success")
	}
	for _, name := range []string{"sequence.puml", "sequence.svg", "sequenceViewer.html", "classflow.svg", "classflowViewer.html", "component.svg", "componentViewer.html", "dependency.svg", "diagrams/dependency.dot", "dependencyViewer.html", "diagrams/sequence.md", "diagrams/classflow.dot", "diagrams/component.dot", "diagrams/dependency_metrics.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("artifact %s: %v", name, err)
		}
	}
	content, err := os.ReadFile(filepath.Join(dir, "sequence.puml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(content), "@startuml\n") || !strings.HasSuffix(strings.TrimSpace(string(content)), "@enduml") {
		t.Fatalf("sequence.puml is not PlantUML source: %s", content)
	}
	if !strings.Contains(string(content), "Controller") || !strings.Contains(string(content), "Service") || !strings.Contains(string(content), "load()") {
		t.Fatalf("sequence omits graph call: %s", content)
	}
}

func TestJavaSequenceUsesDecodedStructuredData(t *testing.T) {
	graph := analysis.Graph{Entry: "Controller.get", Nodes: []analysis.Node{{ID: "Controller.get", Class: "Controller", Method: "get"}}, Parser: parser.Result{Language: "java", Java: &parser.JavaProgram{
		Functions: []parser.JavaFunction{{ID: "f1", Name: "get", OwnerTypeID: stringPointer("t1")}},
		Types:     []parser.JavaType{{ID: "t1", Name: "Controller"}},
		Calls:     []parser.JavaCall{{ID: "c1", CallerID: "f1", CalleeID: "f2", CallType: "method", PossibleTargets: []string{"f2"}}},
		CFGs:      []parser.JavaCFG{{FunctionID: "f1", EntryBlock: "b1", Blocks: []parser.JavaBlock{{ID: "b1", Statements: []parser.JavaStatement{{Kind: "condition", Expression: stringPointer("authorized")}}, Edges: []parser.JavaEdge{{To: "b2", Type: "true"}, {To: "b3", Type: "false"}}}}}},
	}}}
	dir := t.TempDir()
	_, err := WriteDiagrams(Options{Language: "java", Title: "GET /items", SourceRoot: dir, OutputDir: dir, Graphviz: filepath.Join(dir, "missing-dot")}, graph)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "sequence.puml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "alt authorized") {
		t.Fatalf("structured Java branch missing: %s", b)
	}
}

func stringPointer(s string) *string { return &s }
