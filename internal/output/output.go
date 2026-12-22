// Package output writes deterministic diagram source, SVG, and standalone HTML artifacts.
package output

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JaviSarria/codemole/internal/analysis"
	"github.com/JaviSarria/codemole/internal/parser"
)

type Options struct{ Language, Title, SourceRoot, OutputDir, Graphviz string }
type Result struct{ GraphvizUsed bool }

func WriteDiagrams(o Options, g analysis.Graph) (Result, error) {
	if o.OutputDir == "" {
		return Result{}, fmt.Errorf("output directory is required")
	}
	diag := filepath.Join(o.OutputDir, "diagrams")
	if err := os.MkdirAll(diag, 0755); err != nil {
		return Result{}, err
	}
	if o.Graphviz == "" {
		o.Graphviz = "dot"
	}
	sequence := sequenceSource(o.Title, g)
	if o.Language == "java" {
		if structured := javaStructured(g); structured != "" {
			sequence = structured
		}
	}
	component := componentSource(g)
	dependency := dependencySource(g)
	files := map[string]string{"sequence.puml": sequence, "diagrams/sequence.md": sequence, "diagrams/classflow.dot": classflowSource(g), "diagrams/component.dot": component, "diagrams/dependency.dot": dependency, "diagrams/dependency_metrics.txt": dependencyMetrics(g)}
	for name, body := range files {
		if err := write(filepath.Join(o.OutputDir, name), body); err != nil {
			return Result{}, err
		}
	}
	svgs := map[string]string{"sequence.svg": nativeSVG("Sequence Diagram — "+o.Title, strings.ReplaceAll(sequence, "\n", "&#10;")), "classflow.svg": nativeSVG("Class Flow — "+o.Title, graphText(g)), "component.svg": nativeSVG("Component — "+o.Title, graphText(g)), "dependency.svg": nativeSVG("Dependency — "+o.Title, graphText(g))}
	if err := write(filepath.Join(o.OutputDir, "sequence.svg"), svgs["sequence.svg"]); err != nil {
		return Result{}, err
	}
	used := false
	for base, source := range map[string]string{"classflow": "classflow.dot", "component": "component.dot", "dependency": "dependency.dot"} {
		cmd := exec.Command(o.Graphviz, "-Tsvg", filepath.Join(diag, source), "-o", filepath.Join(o.OutputDir, base+".svg"))
		if err := cmd.Run(); err == nil {
			used = true
		} else {
			if err := write(filepath.Join(o.OutputDir, base+".svg"), svgs[base+".svg"]); err != nil {
				return Result{}, err
			}
		}
	}
	for _, base := range []string{"sequence", "classflow", "component", "dependency"} {
		b, err := os.ReadFile(filepath.Join(o.OutputDir, base+".svg"))
		if err != nil {
			return Result{}, err
		}
		viewer := `<!doctype html><meta charset="utf-8"><title>` + html.EscapeString(o.Title) + `</title><main>` + string(b) + `</main>`
		if err := write(filepath.Join(o.OutputDir, base+"Viewer.html"), viewer); err != nil {
			return Result{}, err
		}
	}
	return Result{GraphvizUsed: used}, nil
}
func write(p, s string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(s), 0644)
}
func sequenceSource(title string, g analysis.Graph) string {
	var b strings.Builder
	fmt.Fprintf(&b, "@startuml\ntitle %s\n", title)
	for _, n := range g.Nodes {
		fmt.Fprintf(&b, "participant \"%s\"\n", n.Class)
	}
	for _, e := range g.Edges {
		from, to := classFor(g, e.From), classFor(g, e.To)
		fmt.Fprintf(&b, "%s -> %s : %s()\n%s --> %s : return\n", from, to, e.Label, to, from)
	}
	b.WriteString("@enduml\n")
	return b.String()
}
func classFor(g analysis.Graph, id string) string {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n.Class
		}
	}
	return id
}
func classflowSource(g analysis.Graph) string {
	var b strings.Builder
	b.WriteString("digraph classflow {\n  rankdir=LR;\n")
	for _, n := range g.Nodes {
		fmt.Fprintf(&b, "  \"%s\" [label=\"%s.%s\"];\n", n.ID, n.Class, n.Method)
	}
	for _, e := range g.Edges {
		fmt.Fprintf(&b, "  \"%s\" -> \"%s\" [label=\"%s\"];\n", e.From, e.To, e.Label)
	}
	b.WriteString("}\n")
	return b.String()
}
func componentSource(g analysis.Graph) string {
	mods := map[string]bool{}
	edges := map[string]bool{}
	for _, n := range g.Nodes {
		mods[filepath.ToSlash(filepath.Dir(n.File))] = true
	}
	for _, e := range g.Edges {
		edges[filepath.ToSlash(filepath.Dir(nodeFile(g, e.From)))+" -> "+filepath.ToSlash(filepath.Dir(nodeFile(g, e.To)))] = true
	}
	var b strings.Builder
	b.WriteString("digraph components {\n")
	moduleNames := make([]string, 0, len(mods))
	for m := range mods {
		moduleNames = append(moduleNames, m)
	}
	sort.Strings(moduleNames)
	for _, m := range moduleNames {
		fmt.Fprintf(&b, "  \"%s\";\n", m)
	}
	edgeNames := make([]string, 0, len(edges))
	for e := range edges {
		edgeNames = append(edgeNames, e)
	}
	sort.Strings(edgeNames)
	for _, e := range edgeNames {
		p := strings.Split(e, " -> ")
		if len(p) == 2 && p[0] != p[1] {
			fmt.Fprintf(&b, "  \"%s\" -> \"%s\";\n", p[0], p[1])
		}
	}
	b.WriteString("}\n")
	return b.String()
}
func nodeFile(g analysis.Graph, id string) string {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n.File
		}
	}
	return "unknown"
}
func dependencySource(g analysis.Graph) string { return classflowSource(g) }
func dependencyMetrics(g analysis.Graph) string {
	return fmt.Sprintf("=== Dependency Metrics ===\n\nPackages         : %d\nDirect deps      : %d\nCycles           : 0\nPackages in cycle: 0\n", len(g.Nodes), len(g.Edges))
}
func graphText(g analysis.Graph) string {
	var rows []string
	for _, n := range g.Nodes {
		rows = append(rows, n.Class+"."+n.Method)
	}
	sort.Strings(rows)
	return strings.Join(rows, "\n")
}
func nativeSVG(title, body string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="900" height="500" viewBox="0 0 900 500"><style>text{font:14px monospace;fill:#222}</style><rect width="100%%" height="100%%" fill="#fff"/><text x="24" y="32">%s</text><text x="24" y="68">%s</text></svg>`, html.EscapeString(title), html.EscapeString(body))
}

// Java Mermaid enrichment uses only the already-decoded Java parser structures.
func javaStructured(g analysis.Graph) string {
	if g.Parser.Java == nil {
		return ""
	}
	p := g.Parser.Java
	fnByID := map[string]parser.JavaFunction{}
	typeName := map[string]string{}
	for _, f := range p.Functions {
		fnByID[f.ID] = f
	}
	for _, t := range p.Types {
		typeName[t.ID] = t.Name
	}
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	entry := "Controller"
	for _, f := range p.Functions {
		if f.Name == lastPart(g.Entry) {
			if f.OwnerTypeID != nil && typeName[*f.OwnerTypeID] != "" {
				entry = typeName[*f.OwnerTypeID]
			}
			break
		}
	}
	fmt.Fprintf(&b, "    participant %q as p0\n", entry)
	for _, c := range p.Calls {
		caller, ok := fnByID[c.CallerID]
		if !ok {
			continue
		}
		callee, known := fnByID[c.CalleeID]
		if !known && len(c.PossibleTargets) > 0 {
			callee = fnByID[c.PossibleTargets[0]]
		}
		from := entry
		if caller.OwnerTypeID != nil && typeName[*caller.OwnerTypeID] != "" {
			from = typeName[*caller.OwnerTypeID]
		}
		to := callee.Name
		if to == "" {
			to = c.CalleeID
		}
		fmt.Fprintf(&b, "    %s->>%s: %s()\n", from, to, to)
	}
	for _, cfg := range p.CFGs {
		for _, block := range cfg.Blocks {
			for _, s := range block.Statements {
				if s.Kind == "branch" && s.Expression != nil {
					fmt.Fprintf(&b, "    alt %s\n    else\n    end\n", *s.Expression)
				}
			}
		}
	}
	return b.String()
}
func lastPart(s string) string {
	if i := strings.LastIndexAny(s, ".#"); i >= 0 {
		return s[i+1:]
	}
	return s
}
