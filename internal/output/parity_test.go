package output

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/JaviSarria/codemole/internal/analysis"
	"github.com/JaviSarria/codemole/internal/parser"
)

func TestDependencyArtifactsReportCyclesCouplingDepthAndCycleEdges(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	graph := analysis.Graph{Entry: "A.one", Nodes: []analysis.Node{
		{ID: "A.one", Class: "Controller", Method: "one", File: "controller/a.go"},
		{ID: "B.two", Class: "Service", Method: "two", File: "service/b.go"},
		{ID: "C.three", Class: "Repository", Method: "three", File: "repository/c.go"},
		{ID: "D.four", Class: "Service", Method: "four", File: "service/d.go"},
	}, Edges: []analysis.Edge{
		{From: "A.one", To: "B.two", Label: "two"},
		{From: "B.two", To: "C.three", Label: "three"},
		{From: "C.three", To: "B.two", Label: "two"},
		{From: "A.one", To: "D.four", Label: "four"},
	}}
	_, err := WriteDiagrams(Options{Language: "go", Title: "cycle", SourceRoot: root, OutputDir: out, Graphviz: filepath.Join(out, "missing-dot")}, graph)
	if err != nil {
		t.Fatal(err)
	}
	metrics, err := os.ReadFile(filepath.Join(out, "diagrams", "dependency_metrics.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Cycles           : 1", "Packages in cycle: 2", "service", "repository", "Most Coupled Packages", "Dependency Depth", "longest path: 1"} {
		if !strings.Contains(string(metrics), want) {
			t.Errorf("metrics missing %q:\n%s", want, metrics)
		}
	}
	model := buildDependencyDiagram("go", root, graph)
	if model.metrics.fanIn["service"] != 2 || model.metrics.fanOut["service"] != 1 || model.metrics.depth["service"] != 1 || model.metrics.depth["controller"] != 0 {
		t.Fatalf("fan-in/out or depth metrics incorrect: %#v", model.metrics)
	}
	dependencySVG := renderDependencySVG("cycles", model)
	if !strings.Contains(dependencySVG, "cycle-edge") || !strings.Contains(dependencySVG, ">cycle</text>") {
		t.Fatalf("native dependency fallback lost cycle edge styling/label:\n%s", dependencySVG)
	}
	dot, err := os.ReadFile(filepath.Join(out, "diagrams", "dependency.dot"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dot), "#e65100") || !strings.Contains(string(dot), `label="↺"`) {
		t.Errorf("cycle edges not highlighted in DOT:\n%s", dot)
	}
	for _, token := range []string{`label="service ↺\nfi:2 fo:1  d:1"`, "penwidth=3.5", "fan-in:2 fan-out:1 depth:1", "fillcolor=\"#ffe0b2\""} {
		if !strings.Contains(string(dot), token) {
			t.Errorf("dependency DOT missing metric/layout attribute %q:\n%s", token, dot)
		}
	}
}

func TestDependencyMetricsKeepDistinctSCCsAndExcludeSelfCycles(t *testing.T) {
	pkgs := []dependencyPackage{{id: "a"}, {id: "b"}, {id: "c"}, {id: "d"}, {id: "e"}}
	edges := []dependencyEdge{{from: "a", to: "b"}, {from: "b", to: "a"}, {from: "b", to: "c"}, {from: "c", to: "d"}, {from: "d", to: "c"}, {from: "e", to: "e"}}
	m := computeDependencyMetrics(pkgs, edges)
	if len(m.cycles) != 2 || len(m.inCycle) != 4 {
		t.Fatalf("unexpected SCC membership: cycles=%v members=%v", m.cycles, m.inCycle)
	}
	if m.cycleGroup["a"] == m.cycleGroup["c"] {
		t.Fatalf("separate SCCs merged: %v", m.cycleGroup)
	}
	d := dependencyDiagram{packages: pkgs, edges: edges, metrics: m}
	markDependencyCycleEdges(&d)
	if !d.edges[0].cycle || !d.edges[1].cycle || d.edges[2].cycle || d.edges[5].cycle {
		t.Fatalf("cycle-edge classification incorrect: %#v", d.edges)
	}
}

func TestJavaStructuredSequenceWalksOrderedNestedCFG(t *testing.T) {
	owner := "t1"
	ptr := func(s string) *string { return &s }
	p := &parser.JavaProgram{
		Functions: []parser.JavaFunction{{ID: "f1", Name: "entry", OwnerTypeID: &owner}, {ID: "f2", Name: "first"}, {ID: "f3", Name: "thenCall"}, {ID: "f4", Name: "elseCall"}, {ID: "f5", Name: "insideLoop"}, {ID: "f6", Name: "innerCall"}},
		Types:     []parser.JavaType{{ID: "t1", Name: "Controller"}},
		Calls:     []parser.JavaCall{{ID: "c1", CallerID: "f1", CalleeID: "f2"}, {ID: "c2", CallerID: "f1", CalleeID: "f3"}, {ID: "c3", CallerID: "f1", CalleeID: "f4"}, {ID: "c4", CallerID: "f1", CalleeID: "f5"}, {ID: "c5", CallerID: "f2", CalleeID: "f6"}},
		CFGs: []parser.JavaCFG{{FunctionID: "f1", EntryBlock: "b0", ExitBlock: "exit", Blocks: []parser.JavaBlock{
			{ID: "b0", Statements: []parser.JavaStatement{{Kind: "call", CallID: ptr("c1")}, {Kind: "condition", Expression: ptr("ready")}}, Edges: []parser.JavaEdge{{To: "b1", Type: "true"}, {To: "b3", Type: "false"}}},
			{ID: "b1", Statements: []parser.JavaStatement{{Kind: "call", CallID: ptr("c2")}, {Kind: "loop"}, {Kind: "condition", Expression: ptr("hasNext")}}, Edges: []parser.JavaEdge{{To: "b2", Type: "true"}, {To: "b6", Type: "false"}}},
			{ID: "b2", Statements: []parser.JavaStatement{{Kind: "call", CallID: ptr("c4")}}, Edges: []parser.JavaEdge{{To: "b1", Type: "loop"}}},
			{ID: "b3", Statements: []parser.JavaStatement{{Kind: "call", CallID: ptr("c3")}}, Edges: []parser.JavaEdge{{To: "b6", Type: "normal"}}},
			{ID: "b6", Edges: []parser.JavaEdge{{To: "exit", Type: "normal"}}},
		}}, {FunctionID: "f2", EntryBlock: "nested", Blocks: []parser.JavaBlock{{ID: "nested", Statements: []parser.JavaStatement{{Kind: "call", CallID: ptr("c5")}}}}}},
	}
	p.Version, p.Language = "1.0", "java"
	encoded, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := parser.DecodeJavaProgram(encoded)
	if err != nil {
		t.Fatal(err)
	}
	g := analysis.Graph{Entry: "Controller.entry", Nodes: []analysis.Node{{ID: "Controller.entry", Class: "Controller", Method: "entry"}}, Parser: parser.Result{Language: "java", Java: &decoded}}
	got := javaStructured(g)
	positions := []int{strings.Index(got, "first()"), strings.Index(got, "innerCall()"), strings.Index(got, "alt ready"), strings.Index(got, "thenCall()"), strings.Index(got, "loop loop"), strings.Index(got, "insideLoop()"), strings.Index(got, "\n    else\n"), strings.Index(got, "elseCall()")}
	for i, pos := range positions {
		if pos < 0 {
			t.Fatalf("missing expected ordered CFG construct %d in:\n%s", i, got)
		}
		if i > 0 && pos <= positions[i-1] {
			t.Fatalf("CFG events out of order: %v\n%s", positions, got)
		}
	}
}

func TestNativeSVGsAreDiagramSpecificAndViewersEmbedInteractiveAssets(t *testing.T) {
	out := t.TempDir()
	g := analysis.Graph{Entry: "A.one", Nodes: []analysis.Node{{ID: "A.one", Class: "A", Method: "one", File: "controller/a.go"}, {ID: "B.two", Class: "B", Method: "two", File: "service/b.go"}}, Edges: []analysis.Edge{{From: "A.one", To: "B.two", Label: "calls <two>"}}}
	_, err := WriteDiagrams(Options{Language: "go", Title: "safe & clear", OutputDir: out, Graphviz: filepath.Join(out, "missing-dot")}, g)
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string][]string{
		"sequence.svg":   {"part-box", "life-line", "arrow", "calls &lt;two&gt;"},
		"classflow.svg":  {"node-box", "edge-line", "marker-end", "A/one", "B/two"},
		"component.svg":  {"layer-band", "component-box", "edge-line"},
		"dependency.svg": {"layer-band", "package-box", "dependency-edge", "fi:0 fo:1 depth:0", "coupled-node"},
	}
	for name, tokens := range checks {
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range tokens {
			if !strings.Contains(string(b), token) {
				t.Errorf("%s missing %q", name, token)
			}
		}
		decoder := xml.NewDecoder(strings.NewReader(string(b)))
		for {
			if _, err := decoder.Token(); err != nil {
				if err != io.EOF {
					t.Errorf("%s is not well-formed SVG: %v", name, err)
				}
				break
			}
		}
	}
	for _, name := range []string{"sequenceViewer.html", "classflowViewer.html", "componentViewer.html", "dependencyViewer.html"} {
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{"btn-fit", "btn-reset", "btn-in", "btn-out", "svgPanZoom(", "<svg"} {
			if !strings.Contains(string(b), token) {
				t.Errorf("%s missing interactive/embed token %q", name, token)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(out, "svg-pan-zoom.min.js")); err != nil {
		t.Fatal(err)
	}
	for name, embedded := range map[string]string{"viewer.html": viewerTemplate, "svg-pan-zoom.min.js": svgPanZoomJS} {
		source, err := os.ReadFile(filepath.Join("..", "..", "viewer", name))
		if err != nil {
			t.Fatal(err)
		}
		if normalizeAssetWhitespace(string(source)) != normalizeAssetWhitespace(embedded) {
			t.Errorf("embedded viewer asset %s differs from source asset", name)
		}
	}
}

func normalizeAssetWhitespace(asset string) string {
	lines := strings.Split(asset, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	return strings.Join(lines, "\n")
}

func TestJavaClassflowGroupsMethodsByClass(t *testing.T) {
	g := analysis.Graph{Entry: "A.one", Nodes: []analysis.Node{{ID: "A.one", Class: "A", Method: "one"}, {ID: "A.two", Class: "A", Method: "two"}, {ID: "B.call", Class: "B", Method: "call"}}, Edges: []analysis.Edge{{From: "A.one", To: "B.call", Label: "call"}}, Parser: parser.Result{Language: "java", Java: &parser.JavaProgram{}}}
	svg := renderClassflowSVG("classes", g)
	for _, token := range []string{"class-box", "class-hdr", "A", "+ one()", "+ two()", "B", "call()", "marker-end"} {
		if !strings.Contains(svg, token) {
			t.Errorf("Java classflow missing %q", token)
		}
	}
}

func TestClassflowDOTUsesLanguageOwnedClassAndFlowRepresentations(t *testing.T) {
	java := analysis.Graph{Nodes: []analysis.Node{{ID: "A.one", Class: "A<&", Method: "one"}, {ID: "A.two", Class: "A<&", Method: "two"}, {ID: "B.call", Class: "B", Method: "call"}}, Edges: []analysis.Edge{{From: "A.one", To: "B.call", Label: "call"}}}
	classDot := classflowSource("java", java)
	for _, token := range []string{"digraph classflow", "<TABLE", "A&lt;&amp;", "+ one()", "+ two()", "->"} {
		if !strings.Contains(classDot, token) {
			t.Errorf("Java classflow DOT missing %q:\n%s", token, classDot)
		}
	}
	goDot := classflowSource("go", java)
	for _, token := range []string{"digraph callflow", "n0 [label=\"A<&/one()\"]", "label=\"call\""} {
		if !strings.Contains(goDot, token) {
			t.Errorf("Go flow DOT missing %q:\n%s", token, goDot)
		}
	}
}

func TestFlatSequenceSourcesPreserveDepthFirstNestedReturns(t *testing.T) {
	g := analysis.Graph{Entry: "A.one", Nodes: []analysis.Node{{ID: "A.one", Class: "A", Method: "one"}, {ID: "B.two", Class: "B", Method: "two"}, {ID: "D.four", Class: "D", Method: "four"}, {ID: "C.three", Class: "C", Method: "three"}}, Edges: []analysis.Edge{{From: "A.one", To: "B.two", Label: "two"}, {From: "B.two", To: "C.three", Label: "three"}, {From: "A.one", To: "D.four", Label: "four"}}}
	source := sequenceSource("ignored", g)
	positions := []int{strings.Index(source, "p0->>p1: two()"), strings.Index(source, "p1->>p3: three()"), strings.Index(source, "p3-->>p1: three"), strings.Index(source, "p1-->>p0: two"), strings.Index(source, "p0->>p2: four()"), strings.Index(source, "p2-->>p0: four")}
	for i, p := range positions {
		if p < 0 {
			t.Fatalf("missing DFS event %d in:\n%s", i, source)
		}
		if i > 0 && p <= positions[i-1] {
			t.Fatalf("sequence events not properly nested: %v\n%s", positions, source)
		}
	}
	svg := renderSequenceSVG("nested", g)
	svgPositions := []int{strings.Index(svg, "two()"), strings.Index(svg, "three()"), strings.Index(svg, ">three</text>"), strings.Index(svg, ">two</text>"), strings.Index(svg, "four()"), strings.Index(svg, ">four</text>")}
	for i, pos := range svgPositions {
		if pos < 0 {
			t.Fatalf("missing SVG DFS event %d in:\n%s", i, svg)
		}
		if i > 0 && pos <= svgPositions[i-1] {
			t.Fatalf("SVG event order lost nested returns: %v", svgPositions)
		}
	}
}

func TestFlatJavaSequenceUsesDecodedReturnTypeLabels(t *testing.T) {
	ownerA, ownerB := "ta", "tb"
	g := analysis.Graph{Entry: "A.entry", Nodes: []analysis.Node{{ID: "A.entry", Class: "A", Method: "entry"}, {ID: "B.load", Class: "B", Method: "load"}}, Edges: []analysis.Edge{{From: "A.entry", To: "B.load", Label: "load"}}, Parser: parser.Result{Language: "java", Java: &parser.JavaProgram{Types: []parser.JavaType{{ID: ownerA, Name: "A"}, {ID: ownerB, Name: "B"}}, Functions: []parser.JavaFunction{{ID: "f1", Name: "entry", OwnerTypeID: &ownerA}, {ID: "f2", Name: "load", OwnerTypeID: &ownerB, ReturnType: stringPointer("int")}}}}}
	source := sequenceSource("returns", g)
	if !strings.Contains(source, "p1-->>p0: int") {
		t.Fatalf("decoded Java return type was lost:\n%s", source)
	}
}

func TestGraphvizSuccessAndWarningOutputAreAcceptedButFailuresFallback(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		wantDot    bool
	}{{"successful", "success", true}, {"warning with svg", "warning-svg", true}, {"nonzero without svg", "failure", false}, {"zero without svg", "empty-success", false}} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			g := analysis.Graph{Nodes: []analysis.Node{{ID: "A.a", Class: "A", Method: "a", File: "a.go"}}}
			command, prefix := fakeDotCommand(t, tc.mode)
			result, err := WriteDiagrams(Options{Language: "go", Title: "dot", OutputDir: out, Graphviz: command, DotArgsPrefix: prefix}, g)
			if err != nil {
				t.Fatal(err)
			}
			if result.GraphvizUsed != tc.wantDot {
				t.Errorf("GraphvizUsed=%v, want %v", result.GraphvizUsed, tc.wantDot)
			}
			for _, name := range []string{"classflow", "component", "dependency"} {
				got, err := os.ReadFile(filepath.Join(out, name+".svg"))
				if err != nil {
					t.Fatal(err)
				}
				if tc.wantDot && !strings.Contains(string(got), "fake-dot-success") {
					t.Errorf("successful dot output not used for %s: %s", name, got)
				}
				token := map[string]string{"classflow": "node-box", "component": "component-box", "dependency": "package-box"}[name]
				if !tc.wantDot && !strings.Contains(string(got), token) {
					t.Errorf("fallback renderer not used for %s: %s", name, got)
				}
			}
		})
	}
}

func fakeDotCommand(t *testing.T, mode string) (string, []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		path := filepath.Join(t.TempDir(), "fake-dot.cmd")
		body := "@echo off\r\nif not \"%~1\"==\"-Tsvg\" exit /b 9\r\nif not \"%~2\"==\"-o\" exit /b 9\r\nif not exist \"%~4\" exit /b 9\r\n"
		if mode == "success" || mode == "warning-svg" {
			body += "echo ^<svg xmlns=\"http://www.w3.org/2000/svg\"^>fake-dot-success^</svg^> > \"%~3\"\r\n"
		}
		if mode == "success" || mode == "empty-success" {
			body += "exit /b 0\r\n"
		} else {
			body += "echo fake dot warning 1>&2\r\nexit /b 7\r\n"
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		return "cmd.exe", []string{"/c", path}
	}
	path := filepath.Join(t.TempDir(), "fake-dot.sh")
	body := "#!/bin/sh\n[ \"$1\" = \"-Tsvg\" ] || exit 9\n[ \"$2\" = \"-o\" ] || exit 9\n[ -f \"$4\" ] || exit 9\nout=\"$3\"\n"
	if mode == "success" || mode == "warning-svg" {
		body += "printf '%s' '<svg xmlns=\"http://www.w3.org/2000/svg\">fake-dot-success</svg>' > \"$out\"\n"
	}
	if mode == "success" || mode == "empty-success" {
		body += "exit 0\n"
	} else {
		body += "echo 'fake dot warning' >&2\nexit 7\n"
	}
	if err := os.WriteFile(path, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	return path, nil
}

func TestJavaDependencyModelUsesImportsLayersAndInjection(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"controller/ApiController.java":  "package com.acme.controller;\nimport com.acme.service.UserService;\nimport org.springframework.beans.factory.annotation.Autowired;\nclass ApiController {\n@Autowired\n@Qualifier(\"users\")\n@Lazy\n@Primary\n@CustomOne\n@CustomTwo\nprivate UserService service;\n}\n",
		"service/UserService.java":       "package com.acme.service;\nimport com.acme.controller.ApiController;\nclass UserService {}\n",
		"repository/UserRepository.java": "package com.acme.repository;\nclass UserRepository {}\n",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	d := buildDependencyDiagram("java", root, analysis.Graph{})
	if len(d.packages) != 3 || len(d.edges) != 2 {
		t.Fatalf("unexpected Java dependency graph: %#v", d)
	}
	var injected, violation bool
	for _, e := range d.edges {
		injected = injected || (e.from == "com.acme.controller" && e.to == "com.acme.service" && e.spring)
		violation = violation || (e.from == "com.acme.service" && e.to == "com.acme.controller" && e.violation)
	}
	if !injected || !violation {
		t.Fatalf("Java import enrichment missing: %#v", d.edges)
	}
	for _, token := range []string{"Presentation", "Business", "Data"} {
		if !strings.Contains(dependencyDot(d), token) {
			t.Errorf("Java dependency DOT missing layer %q", token)
		}
	}
	for _, tc := range []struct {
		edge  dependencyEdge
		token string
	}{{d.edges[0], "«inject»"}, {d.edges[1], "⚠ violation"}} {
		single := dependencyDiagram{packages: d.packages, edges: []dependencyEdge{tc.edge}}
		single.metrics = computeDependencyMetrics(single.packages, single.edges)
		markDependencyCycleEdges(&single)
		if got := dependencyDot(single); !strings.Contains(got, tc.token) {
			t.Errorf("Java dependency DOT missing %q:\n%s", tc.token, got)
		}
	}
}

func TestComponentModelUsesLanguageModulesClassesAndLayerViolations(t *testing.T) {
	g := analysis.Graph{Nodes: []analysis.Node{{ID: "Api.call", Class: "ApiController", Method: "call", File: "src/main/java/com/acme/web/Api.java"}, {ID: "Admin.list", Class: "AdminController", Method: "list", File: "src/main/java/com/acme/web/Admin.java"}, {ID: "Service.run", Class: "UserService", Method: "run", File: "src/main/java/com/acme/service/UserService.java"}}, Edges: []analysis.Edge{{From: "Service.run", To: "Api.call", Label: "call"}}}
	d := buildComponentData("java", g)
	if len(d.modules) != 2 || d.modules[0].id != "com.acme.web" || d.modules[1].id != "com.acme.service" {
		t.Fatalf("Java package modules did not preserve graph visit order: %#v", d.modules)
	}
	if got := strings.Join(d.modules[0].classes, ","); got != "AdminController,ApiController" {
		t.Fatalf("module classes missing/deduped incorrectly: %s", got)
	}
	if len(d.edges) != 1 || !d.edges[0].violation {
		t.Fatalf("layer violation not preserved: %#v", d.edges)
	}
	dot := componentSource("java", g)
	if !strings.Contains(dot, `label="web\nAdminController\nApiController"`) {
		t.Errorf("component module class list lacks DOT linebreaks:\n%s", dot)
	}
	for _, token := range []string{"cluster_presentation", "cluster_business", "shape=component", "AdminController", "ApiController", "⚠ violation"} {
		if !strings.Contains(dot, token) {
			t.Errorf("component DOT missing %q", token)
		}
	}
	componentSVG := renderComponentSVG("layers", "java", g)
	for _, token := range []string{"ApiController", "AdminController", "violation-edge", "marker-end"} {
		if !strings.Contains(componentSVG, token) {
			t.Errorf("component SVG missing %q", token)
		}
	}
}
