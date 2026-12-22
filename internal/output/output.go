// Package output writes diagrams and self-contained interactive viewers.
package output

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JaviSarria/codemole/internal/analysis"
)

type Options struct {
	Language, Title, SourceRoot, OutputDir, Graphviz string
	DotArgsPrefix, DotEnv                            []string
}
type Result struct{ GraphvizUsed bool }

func WriteDiagrams(o Options, g analysis.Graph) (Result, error) {
	if o.OutputDir == "" {
		return Result{}, fmt.Errorf("output directory is required")
	}
	if err := os.MkdirAll(filepath.Join(o.OutputDir, "diagrams"), 0755); err != nil {
		return Result{}, err
	}
	if o.Graphviz == "" {
		o.Graphviz = "dot"
	}
	seq := sequenceSource(o.Title, g)
	dep := buildDependencyDiagram(o.Language, o.SourceRoot, g)
	files := []struct{ name, content string }{{"sequence.puml", plantUMLSource(o.Title, seq)}, {"diagrams/sequence.md", seq}, {"diagrams/classflow.dot", classflowSource(o.Language, g)}, {"diagrams/component.dot", componentSource(o.Language, g)}, {"diagrams/dependency.dot", dependencyDot(dep)}, {"diagrams/dependency_metrics.txt", dependencyMetrics(dep)}}
	for _, f := range files {
		if err := writeFile(filepath.Join(o.OutputDir, f.name), f.content); err != nil {
			return Result{}, err
		}
	}
	svgs := map[string]string{"sequence": renderSequenceSVG(o.Title, g), "classflow": renderClassflowSVG(o.Title, g), "component": renderComponentSVG(o.Title, o.Language, g), "dependency": renderDependencySVG(o.Title, dep)}
	if err := writeFile(filepath.Join(o.OutputDir, "sequence.svg"), svgs["sequence"]); err != nil {
		return Result{}, err
	}
	used := false
	for _, diagram := range []struct{ name, dot string }{{"classflow", "classflow.dot"}, {"component", "component.dot"}, {"dependency", "dependency.dot"}} {
		dst := filepath.Join(o.OutputDir, diagram.name+".svg")
		_ = os.Remove(dst)
		args := append(append([]string(nil), o.DotArgsPrefix...), "-Tsvg", "-o", dst, filepath.Join(o.OutputDir, "diagrams", diagram.dot))
		cmd := exec.Command(o.Graphviz, args...)
		if o.DotEnv != nil {
			cmd.Env = append(os.Environ(), o.DotEnv...)
		}
		_ = cmd.Run()
		b, err := os.ReadFile(dst)
		if err == nil && len(strings.TrimSpace(string(b))) > 0 && strings.Contains(string(b), "<svg") {
			used = true
			continue
		}
		if err := writeFile(dst, svgs[diagram.name]); err != nil {
			return Result{}, err
		}
	}
	if err := writeFile(filepath.Join(o.OutputDir, "svg-pan-zoom.min.js"), svgPanZoomJS); err != nil {
		return Result{}, err
	}
	for _, name := range []string{"sequence", "classflow", "component", "dependency"} {
		svg, err := os.ReadFile(filepath.Join(o.OutputDir, name+".svg"))
		if err != nil {
			return Result{}, err
		}
		viewer := strings.ReplaceAll(viewerTemplate, "<!-- SVG_PLACEHOLDER -->", string(svg))
		viewer = strings.ReplaceAll(viewer, "<!-- SVGPANZOOM_PLACEHOLDER -->", svgPanZoomJS)
		if err := writeFile(filepath.Join(o.OutputDir, name+"Viewer.html"), viewer); err != nil {
			return Result{}, err
		}
	}
	return Result{GraphvizUsed: used}, nil
}
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0644)
}

func classflowSource(language string, g analysis.Graph) string {
	if language == "java" {
		return javaClassflowDOT(g)
	}
	return flowDOT(g)
}

func javaClassflowDOT(g analysis.Graph) string {
	classes := []struct {
		name    string
		methods []string
	}{}
	classIndex := map[string]int{}
	for _, n := range g.Nodes {
		if i, ok := classIndex[n.Class]; ok {
			if !containsString(classes[i].methods, n.Method) {
				classes[i].methods = append(classes[i].methods, n.Method)
			}
		} else {
			classIndex[n.Class] = len(classes)
			classes = append(classes, struct {
				name    string
				methods []string
			}{n.Class, []string{n.Method}})
		}
	}
	var b strings.Builder
	b.WriteString("digraph classflow {\n  graph [rankdir=TB, bgcolor=\"white\", splines=ortho, nodesep=0.8, ranksep=1.4, fontname=\"Helvetica\"];\n  node [shape=none, margin=0, fontname=\"Helvetica\", fontsize=11];\n  edge [arrowhead=open, color=\"#555555\", penwidth=1.2];\n\n")
	for _, c := range classes {
		id := quotedDOTID(c.name)
		fmt.Fprintf(&b, "  %s [id=%s, label=<\n    <TABLE BORDER=\"1\" CELLBORDER=\"0\" CELLSPACING=\"0\" CELLPADDING=\"5\" BGCOLOR=\"#f0f7ff\" STYLE=\"ROUNDED\">\n      <TR><TD BGCOLOR=\"#4a90d9\"><FONT COLOR=\"white\"><B>%s</B></FONT></TD></TR>\n", id, id, htmlDOTEscape(c.name))
		for _, m := range c.methods {
			fmt.Fprintf(&b, "      <TR><TD ALIGN=\"LEFT\">+ %s()</TD></TR>\n", htmlDOTEscape(m))
		}
		b.WriteString("    </TABLE>>];\n")
	}
	b.WriteByte('\n')
	nodeClasses := map[string]string{}
	for _, n := range g.Nodes {
		nodeClasses[n.ID] = n.Class
	}
	edgeSet := map[string]bool{}
	edges := [][2]string{}
	for _, e := range g.Edges {
		from, to := nodeClasses[e.From], nodeClasses[e.To]
		if from == "" {
			from = "?"
		}
		if to == "" {
			to = "?"
		}
		key := from + "\x00" + to
		if from != to && !edgeSet[key] {
			edgeSet[key] = true
			edges = append(edges, [2]string{from, to})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i][0] != edges[j][0] {
			return edges[i][0] < edges[j][0]
		}
		return edges[i][1] < edges[j][1]
	})
	for _, edge := range edges {
		fmt.Fprintf(&b, "  %s -> %s;\n", quotedDOTID(edge[0]), quotedDOTID(edge[1]))
	}
	b.WriteString("}\n")
	return b.String()
}
func flowDOT(g analysis.Graph) string {
	var b strings.Builder
	b.WriteString("digraph callflow {\n  graph [rankdir=TB, bgcolor=\"white\", splines=ortho, nodesep=0.6, ranksep=1.0, fontname=\"Helvetica\"];\n  node [shape=box, style=\"rounded,filled\", fillcolor=\"#e8f4fd\", color=\"#4a90d9\", fontname=\"Helvetica\", fontsize=10];\n  edge [arrowhead=open, color=\"#555555\", fontsize=9, fontname=\"Helvetica\"];\n\n")
	idMap := map[string]string{}
	for i, n := range g.Nodes {
		id := fmt.Sprintf("n%d", i)
		idMap[n.ID] = id
		fmt.Fprintf(&b, "  %s [label=\"%s\"];\n", id, dotEscape(n.Class+"/"+n.Method+"()"))
	}
	b.WriteByte('\n')
	seen := map[string]bool{}
	for _, e := range g.Edges {
		key := e.From + "\x00" + e.To
		if seen[key] {
			continue
		}
		from, fok := idMap[e.From]
		to, tok := idMap[e.To]
		if fok && tok {
			seen[key] = true
			fmt.Fprintf(&b, "  %s -> %s [label=\"%s\"];\n", from, to, dotEscape(e.Label))
		}
	}
	b.WriteString("}\n")
	return b.String()
}
func quotedDOTID(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}
func htmlDOTEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
func componentSource(language string, g analysis.Graph) string {
	d := buildComponentData(language, g)
	var b strings.Builder
	b.WriteString("digraph components {\n  graph [rankdir=TB, bgcolor=\"white\", concentrate=true];\n  node [fontname=\"Helvetica\", fontsize=10, margin=0.18];\n  edge [style=dashed, arrowhead=open, color=\"#555555\"];\n")
	for _, layer := range []string{"Controller", "Service", "Repository", "Infrastructure", "Other"} {
		has := false
		for _, m := range d.modules {
			has = has || m.layer == layer
		}
		if !has {
			continue
		}
		fmt.Fprintf(&b, "  subgraph cluster_%s { label=\"%s\"; style=filled; fillcolor=\"%s\"; color=\"%s\"; penwidth=2;\n", layerID(layer), layerLabel(layer), layerBand(layer), layerBorder(layer))
		for _, m := range d.modules {
			if m.layer != layer {
				continue
			}
			parts := append([]string{m.label}, m.classes...)
			escapedParts := make([]string, 0, len(parts))
			for _, part := range parts {
				escapedParts = append(escapedParts, dotEscape(part))
			}
			label := strings.Join(escapedParts, `\n`)
			fmt.Fprintf(&b, "    %s [label=\"%s\", shape=component, style=filled, fillcolor=\"%s\", color=\"%s\"];\n", moduleDotID(m.id), label, layerBox(layer), layerBorder(layer))
		}
		b.WriteString("  }\n")
	}
	for _, e := range d.edges {
		if e.violation {
			fmt.Fprintf(&b, "  %s -> %s [style=solid, color=\"#cc2222\", penwidth=2.5, label=\"⚠ violation\", fontcolor=\"#cc2222\"];\n", moduleDotID(e.from), moduleDotID(e.to))
		} else {
			fmt.Fprintf(&b, "  %s -> %s;\n", moduleDotID(e.from), moduleDotID(e.to))
		}
	}
	b.WriteString("}\n")
	return b.String()
}

type componentModule struct {
	id, label, layer string
	classes          []string
}
type componentEdge struct {
	from, to, label string
	violation       bool
}
type componentData struct {
	modules []componentModule
	edges   []componentEdge
}

func buildComponentData(language string, g analysis.Graph) componentData {
	d := componentData{}
	moduleIndex := map[string]int{}
	nodeModule := map[string]string{}
	for _, n := range g.Nodes {
		m := componentModuleName(language, n.File)
		nodeModule[n.ID] = m
		if i, ok := moduleIndex[m]; !ok {
			moduleIndex[m] = len(d.modules)
			d.modules = append(d.modules, componentModule{id: m, label: componentModuleLabel(language, m), layer: inferLayer(m, n.Class), classes: []string{n.Class}})
		} else {
			module := &d.modules[i]
			if layerRank(inferLayer(m, n.Class)) < layerRank(module.layer) {
				module.layer = inferLayer(m, n.Class)
			}
			if !containsString(module.classes, n.Class) {
				module.classes = append(module.classes, n.Class)
			}
		}
	}
	for i := range d.modules {
		sort.Strings(d.modules[i].classes)
	}
	moduleLayers := map[string]string{}
	for _, m := range d.modules {
		moduleLayers[m.id] = m.layer
	}
	edgeSet := map[string]componentEdge{}
	for _, e := range g.Edges {
		from, to := nodeModule[e.From], nodeModule[e.To]
		if from != "" && to != "" && from != to {
			key := from + "\x00" + to
			violation := layerViolation(moduleLayers[from], moduleLayers[to])
			edgeSet[key] = componentEdge{from: from, to: to, label: e.Label, violation: violation}
		}
	}
	for _, e := range edgeSet {
		d.edges = append(d.edges, e)
	}
	sortComponentEdges(d.edges)
	return d
}
func sortComponentEdges(v []componentEdge) {
	sort.Slice(v, func(i, j int) bool {
		if v[i].from != v[j].from {
			return v[i].from < v[j].from
		}
		return v[i].to < v[j].to
	})
}

func componentModuleName(language, file string) string {
	dir := filepath.ToSlash(filepath.Dir(file))
	if language == "java" {
		prefixes := []string{"src/main/java/", "src/test/java/", "main/java/", "test/java/", "src/main/", "src/test/", "src/"}
		for _, prefix := range prefixes {
			if i := strings.Index(dir, prefix); i >= 0 {
				pkg := strings.ReplaceAll(strings.Trim(dir[i+len(prefix):], "/"), "/", ".")
				if pkg != "" {
					return pkg
				}
			}
		}
		parts := strings.Split(strings.Trim(dir, "/"), "/")
		switch len(parts) {
		case 0:
			return "root"
		case 1:
			return parts[0]
		default:
			return parts[len(parts)-2] + "." + parts[len(parts)-1]
		}
	}
	base := filepath.Base(dir)
	if base == "." || base == "" {
		return "root"
	}
	return base
}
func componentModuleLabel(language, id string) string {
	if language == "java" {
		parts := strings.Split(id, ".")
		return parts[len(parts)-1]
	}
	return id
}
func moduleDotID(s string) string { return "m_" + strings.TrimPrefix(dotID(s), "d_") }

func sequenceSource(_ string, g analysis.Graph) string {
	if g.Parser.Java != nil {
		if s := javaStructured(g); s != "" {
			return s
		}
	}
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	participants := participantNames(g)
	for i, n := range participants {
		fmt.Fprintf(&b, "    participant %q as p%d\n", n, i)
	}
	aliases := participantAliases(participants)
	entryClass := classFor(g, g.Entry)
	if entryClass != "" {
		fmt.Fprintf(&b, "    activate %s\n", aliases[entryClass])
	}
	for _, event := range buildSequenceEvents(g) {
		from, to := aliases[event.from], aliases[event.to]
		if event.isReturn {
			fmt.Fprintf(&b, "    %s-->>%s: %s\n    deactivate %s\n", from, to, event.label, from)
		} else {
			fmt.Fprintf(&b, "    %s->>%s: %s()\n    activate %s\n", from, to, event.label, to)
		}
	}
	if entryClass != "" {
		fmt.Fprintf(&b, "    deactivate %s\n", aliases[entryClass])
	}
	return b.String()
}

func plantUMLSource(title, mermaid string) string {
	var b strings.Builder
	b.WriteString("@startuml\n")
	safeTitle := strings.ReplaceAll(strings.ReplaceAll(title, "\r", " "), "\n", " ")
	fmt.Fprintf(&b, "title %s\n", safeTitle)
	for _, line := range strings.Split(mermaid, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || trim == "sequenceDiagram" || strings.HasPrefix(trim, "title ") {
			continue
		}
		line = strings.ReplaceAll(line, "-->>", "-->")
		line = strings.ReplaceAll(line, "->>", "->")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString("@enduml\n")
	return b.String()
}

type sequenceEvent struct {
	from, to, label string
	isReturn        bool
}
type sequenceStackItem struct {
	toID, fromClass, label string
	isReturn               bool
}

func buildSequenceEvents(g analysis.Graph) []sequenceEvent {
	if len(g.Nodes) == 0 {
		return nil
	}
	nodes := map[string]analysis.Node{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	returnLabels := map[string]string{}
	if g.Parser.Java != nil {
		typeNames := map[string]string{}
		for _, typ := range g.Parser.Java.Types {
			typeNames[typ.ID] = typ.Name
		}
		for _, fn := range g.Parser.Java.Functions {
			owner := ""
			if fn.OwnerTypeID != nil {
				owner = typeNames[*fn.OwnerTypeID]
			}
			label := fn.Name
			if fn.ReturnType != nil && *fn.ReturnType != "" {
				label = *fn.ReturnType
			}
			returnLabels[owner+"."+fn.Name] = label
		}
	}
	classOf := func(id string) string {
		if n, ok := nodes[id]; ok {
			return n.Class
		}
		return "?"
	}
	adj := map[string][]analysis.Edge{}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e)
	}
	stack := []sequenceStackItem{}
	visited := map[string]bool{g.Entry: true}
	for i := len(adj[g.Entry]) - 1; i >= 0; i-- {
		e := adj[g.Entry][i]
		stack = append(stack, sequenceStackItem{e.To, classOf(g.Entry), e.Label, false})
	}
	events := []sequenceEvent{}
	for len(stack) > 0 {
		last := len(stack) - 1
		item := stack[last]
		stack = stack[:last]
		toClass := classOf(item.toID)
		if item.isReturn {
			events = append(events, sequenceEvent{toClass, item.fromClass, item.label, true})
			continue
		}
		events = append(events, sequenceEvent{item.fromClass, toClass, item.label, false})
		ret := item.label
		if n, ok := nodes[item.toID]; ok && n.Method != "" {
			ret = n.Method
			if parsed := returnLabels[n.Class+"."+n.Method]; parsed != "" {
				ret = parsed
			}
		}
		stack = append(stack, sequenceStackItem{item.toID, item.fromClass, ret, true})
		if !visited[item.toID] {
			visited[item.toID] = true
			children := adj[item.toID]
			for i := len(children) - 1; i >= 0; i-- {
				e := children[i]
				stack = append(stack, sequenceStackItem{e.To, toClass, e.Label, false})
			}
		}
	}
	return events
}
func participantNames(g analysis.Graph) []string {
	seen := map[string]bool{}
	var p []string
	for _, n := range g.Nodes {
		if !seen[n.Class] {
			seen[n.Class] = true
			p = append(p, n.Class)
		}
	}
	return p
}
func participantAliases(p []string) map[string]string {
	m := map[string]string{}
	for i, s := range p {
		m[s] = fmt.Sprintf("p%d", i)
	}
	return m
}
func classFor(g analysis.Graph, id string) string {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n.Class
		}
	}
	return id
}
func functionLabel(n analysis.Node) string   { return n.Class + "/" + n.Method }
func javaStructured(g analysis.Graph) string { return buildJavaStructuredSequence(g) }
func lastPart(s string) string {
	if i := strings.LastIndexAny(s, ".#"); i >= 0 {
		return s[i+1:]
	}
	return s
}
