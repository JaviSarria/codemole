package output

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/JaviSarria/codemole/internal/analysis"
)

type dependencyPackage struct {
	id, label, layer string
	details          []string
	cycle, coupled   bool
}
type dependencyEdge struct {
	from, to                 string
	label                    string
	spring, violation, cycle bool
}
type dependencyMetricsData struct {
	fanIn, fanOut, depth map[string]int
	cycles               [][]string
	inCycle              map[string]bool
	cycleGroup           map[string]int
}
type dependencyDiagram struct {
	packages []dependencyPackage
	edges    []dependencyEdge
	metrics  dependencyMetricsData
}

func buildDependencyDiagram(language, root string, graph analysis.Graph) dependencyDiagram {
	if language == "java" {
		if d := buildJavaDependencies(root); len(d.packages) > 0 {
			return d
		}
	}
	seen := map[string]bool{}
	byNode := map[string]string{}
	d := dependencyDiagram{}
	for _, n := range graph.Nodes {
		mod := moduleName(n.File)
		byNode[n.ID] = mod
		if !seen[mod] {
			seen[mod] = true
			d.packages = append(d.packages, dependencyPackage{id: mod, label: mod, layer: inferLayer(mod, n.Class)})
		}
	}
	set := map[string]bool{}
	for _, e := range graph.Edges {
		a, b := byNode[e.From], byNode[e.To]
		if a != "" && b != "" && a != b {
			set[a+"\x00"+b] = true
		}
	}
	for key := range set {
		p := strings.SplitN(key, "\x00", 2)
		a, b := findPackage(d.packages, p[0]), findPackage(d.packages, p[1])
		d.edges = append(d.edges, dependencyEdge{from: p[0], to: p[1], violation: layerViolation(a.layer, b.layer)})
	}
	sort.Slice(d.edges, func(i, j int) bool {
		if d.edges[i].from != d.edges[j].from {
			return d.edges[i].from < d.edges[j].from
		}
		return d.edges[i].to < d.edges[j].to
	})
	d.metrics = computeDependencyMetrics(d.packages, d.edges)
	markDependencyCycleEdges(&d)
	return d
}

func buildJavaDependencies(root string) dependencyDiagram {
	files := []string{}
	_ = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !e.IsDir() && filepath.Ext(path) == ".java" {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	pkgRE := regexp.MustCompile(`^\s*package\s+([\w.]+)\s*;`)
	impRE := regexp.MustCompile(`^\s*import\s+(?:static\s+)?([\w.]+(?:\.\*)?)\s*;`)
	clsRE := regexp.MustCompile(`(?:^|\s)(?:class|interface|enum)\s+(\w+)`)
	injectRE := regexp.MustCompile(`@(?:Autowired|Inject|Resource)\b`)
	type fileData struct {
		pkg, class   string
		imports      []string
		spring       map[string]bool
		typePackages map[string]string
		lines        []string
	}
	data := []fileData{}
	all := map[string]bool{}
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(string(b), "\n")
		f := fileData{lines: lines, typePackages: map[string]string{}, spring: map[string]bool{}}
		for _, line := range lines {
			if m := pkgRE.FindStringSubmatch(line); m != nil {
				f.pkg = m[1]
				break
			}
		}
		if f.pkg == "" {
			continue
		}
		all[f.pkg] = true
		for _, line := range lines {
			if m := clsRE.FindStringSubmatch(line); m != nil {
				f.class = m[1]
				break
			}
			if m := impRE.FindStringSubmatch(line); m != nil {
				p, t := splitJavaImport(m[1])
				if p != "" {
					f.typePackages[t] = p
					f.imports = appendUnique(f.imports, p)
				}
			}
		}
		data = append(data, f)
	}
	if len(all) == 0 {
		return dependencyDiagram{metrics: emptyMetrics()}
	}
	rootPrefix := commonPackagePrefix(all)
	pkgOrder := []string{}
	pkgClass := map[string]string{}
	imports := map[string][]string{}
	spring := map[string]map[string]bool{}
	for _, f := range data {
		if rootPrefix != "" && !strings.HasPrefix(f.pkg, rootPrefix) {
			continue
		}
		if _, ok := pkgClass[f.pkg]; !ok {
			pkgOrder = append(pkgOrder, f.pkg)
			pkgClass[f.pkg] = f.class
			spring[f.pkg] = map[string]bool{}
		}
		injectNext := false
		for _, line := range f.lines {
			if m := impRE.FindStringSubmatch(line); m != nil {
				p, _ := splitJavaImport(m[1])
				if p != "" && all[p] && p != f.pkg && (rootPrefix == "" || strings.HasPrefix(p, rootPrefix)) {
					imports[f.pkg] = appendUnique(imports[f.pkg], p)
				}
			}
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "*") {
				continue
			}
			if injectRE.MatchString(trim) {
				injectNext = true
				continue
			}
			if injectNext {
				if strings.HasPrefix(trim, "@") {
					continue
				}
				injectNext = false
				if typ := javaFieldType(trim); typ != "" {
					if p := f.typePackages[typ]; p != "" {
						spring[f.pkg][p] = true
					}
				}
			}
		}
	}
	d := dependencyDiagram{}
	layers := map[string]string{}
	for _, id := range pkgOrder {
		layer := inferLayer(id, pkgClass[id])
		layers[id] = layer
		d.packages = append(d.packages, dependencyPackage{id: id, label: packageLabel(id), layer: layer})
	}
	edgeMap := map[string]dependencyEdge{}
	for from, tos := range imports {
		for _, to := range tos {
			if _, ok := pkgClass[to]; !ok {
				continue
			}
			a, b := layers[from], layers[to]
			edgeMap[from+"\x00"+to] = dependencyEdge{from: from, to: to, spring: spring[from][to], violation: layerViolation(a, b)}
		}
	}
	for _, e := range edgeMap {
		d.edges = append(d.edges, e)
	}
	sort.Slice(d.edges, func(i, j int) bool {
		if d.edges[i].from != d.edges[j].from {
			return d.edges[i].from < d.edges[j].from
		}
		return d.edges[i].to < d.edges[j].to
	})
	d.metrics = computeDependencyMetrics(d.packages, d.edges)
	markDependencyCycleEdges(&d)
	return d
}

func computeDependencyMetrics(packages []dependencyPackage, edges []dependencyEdge) dependencyMetricsData {
	m := emptyMetrics()
	ids := make([]string, 0, len(packages))
	index := map[string]int{}
	for i, p := range packages {
		ids = append(ids, p.id)
		index[p.id] = i
		m.fanIn[p.id] = 0
		m.fanOut[p.id] = 0
		m.depth[p.id] = 0
	}
	adj := make([][]int, len(ids))
	for _, e := range edges {
		m.fanOut[e.from]++
		m.fanIn[e.to]++
		a, aok := index[e.from]
		b, bok := index[e.to]
		if aok && bok && a != b {
			adj[a] = append(adj[a], b)
		}
	}
	for i := range adj {
		sort.Ints(adj[i])
	}
	// Tarjan SCC. Index membership prevents infinite recursion on cycles.
	idx := make([]int, len(ids))
	low := make([]int, len(ids))
	on := make([]bool, len(ids))
	for i := range idx {
		idx[i] = -1
	}
	stack := []int{}
	next := 0
	var visit func(int)
	visit = func(v int) {
		idx[v] = next
		low[v] = next
		next++
		stack = append(stack, v)
		on[v] = true
		for _, w := range adj[v] {
			if idx[w] < 0 {
				visit(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if on[w] && idx[w] < low[v] {
				low[v] = idx[w]
			}
		}
		if low[v] == idx[v] {
			scc := []string{}
			for {
				last := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				on[last] = false
				scc = append(scc, ids[last])
				if last == v {
					break
				}
			}
			if len(scc) > 1 {
				sort.Strings(scc)
				m.cycles = append(m.cycles, scc)
				for _, id := range scc {
					m.inCycle[id] = true
				}
			}
		}
	}
	for i := range ids {
		if idx[i] < 0 {
			visit(i)
		}
	}
	sort.Slice(m.cycles, func(i, j int) bool {
		if len(m.cycles[i]) != len(m.cycles[j]) {
			return len(m.cycles[i]) > len(m.cycles[j])
		}
		return strings.Join(m.cycles[i], "\x00") < strings.Join(m.cycles[j], "\x00")
	})
	for i, cycle := range m.cycles {
		for _, id := range cycle {
			m.cycleGroup[id] = i
		}
	}
	// Kahn longest-path relaxation preserves the established cyclic-node behavior.
	degree := make([]int, len(ids))
	for i := range adj {
		for _, j := range adj[i] {
			degree[j]++
		}
	}
	queue := []int{}
	for i, d := range degree {
		if d == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, v := range adj[u] {
			if m.depth[ids[v]] < m.depth[ids[u]]+1 {
				m.depth[ids[v]] = m.depth[ids[u]] + 1
			}
			degree[v]--
			if degree[v] == 0 {
				queue = append(queue, v)
			}
		}
	}
	return m
}
func emptyMetrics() dependencyMetricsData {
	return dependencyMetricsData{fanIn: map[string]int{}, fanOut: map[string]int{}, depth: map[string]int{}, cycles: [][]string{}, inCycle: map[string]bool{}, cycleGroup: map[string]int{}}
}
func markDependencyCycleEdges(d *dependencyDiagram) {
	for i := range d.packages {
		d.packages[i].cycle = d.metrics.inCycle[d.packages[i].id]
	}
	for i := range d.edges {
		a, aok := d.metrics.cycleGroup[d.edges[i].from]
		b, bok := d.metrics.cycleGroup[d.edges[i].to]
		d.edges[i].cycle = aok && bok && a == b
	}
}
func findPackage(pkgs []dependencyPackage, id string) dependencyPackage {
	for _, p := range pkgs {
		if p.id == id {
			return p
		}
	}
	return dependencyPackage{layer: "Other"}
}
func moduleName(file string) string {
	p := filepath.Base(filepath.ToSlash(filepath.Dir(file)))
	if p == "." || p == "" || p == string(filepath.Separator) {
		return "root"
	}
	return p
}
func inferLayer(module, class string) string {
	s := strings.ToLower(module + " " + class)
	switch {
	case strings.Contains(s, "controller"), strings.Contains(s, "handler"), strings.Contains(s, "resource"), strings.Contains(s, "rest"), strings.Contains(s, "route"):
		return "Controller"
	case strings.Contains(s, "service"), strings.Contains(s, "usecase"), strings.Contains(s, "use_case"), strings.Contains(s, "business"):
		return "Service"
	case strings.Contains(s, "repository"), strings.Contains(s, "repo"), strings.Contains(s, "dao"), strings.Contains(s, "store"), strings.Contains(s, "mapper"), strings.Contains(s, "persistence"):
		return "Repository"
	case strings.Contains(s, "config"), strings.Contains(s, "util"), strings.Contains(s, "helper"), strings.Contains(s, "common"), strings.Contains(s, "infra"), strings.Contains(s, "middleware"):
		return "Infrastructure"
	default:
		return "Other"
	}
}
func layerRank(s string) int {
	switch s {
	case "Controller":
		return 0
	case "Service":
		return 1
	case "Repository":
		return 2
	case "Infrastructure":
		return 3
	default:
		return 4
	}
}
func layerViolation(from, to string) bool {
	if from == "Infrastructure" || from == "Other" || to == "Infrastructure" || to == "Other" {
		return false
	}
	a, b := layerRank(from), layerRank(to)
	return b < a || b-a > 1
}
func layerLabel(s string) string {
	switch s {
	case "Controller":
		return "Presentation"
	case "Service":
		return "Business"
	case "Repository":
		return "Data"
	case "Infrastructure":
		return "Infrastructure"
	default:
		return "Other"
	}
}
func packageLabel(s string) string {
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return strings.Join(parts[len(parts)-2:], ".")
	}
	return s
}
func splitJavaImport(s string) (string, string) {
	if strings.HasSuffix(s, ".*") {
		return strings.TrimSuffix(s, ".*"), "*"
	}
	parts := strings.Split(s, ".")
	for i, p := range parts {
		if len(p) > 0 && p[0] >= 'A' && p[0] <= 'Z' {
			if i == 0 {
				return "", s
			}
			return strings.Join(parts[:i], "."), p
		}
	}
	return s, ""
}
func commonPackagePrefix(pkgs map[string]bool) string {
	a := make([]string, 0, len(pkgs))
	for p := range pkgs {
		a = append(a, p)
	}
	sort.Strings(a)
	if len(a) < 2 {
		return ""
	}
	x, y := a[0], a[len(a)-1]
	i := 0
	for i < len(x) && i < len(y) && x[i] == y[i] {
		i++
	}
	if j := strings.LastIndex(x[:i], "."); j >= 0 {
		return x[:j]
	}
	return ""
}
func appendUnique(items []string, item string) []string {
	for _, x := range items {
		if x == item {
			return items
		}
	}
	return append(items, item)
}
func javaFieldType(line string) string {
	fields := strings.Fields(line)
	mods := map[string]bool{"private": true, "public": true, "protected": true, "static": true, "final": true, "transient": true, "volatile": true}
	for _, f := range fields {
		f = strings.Trim(f, "@;{}(),")
		if f != "" && !mods[f] {
			return strings.Split(f, "<")[0]
		}
	}
	return ""
}

func dependencyDot(d dependencyDiagram) string {
	var b strings.Builder
	b.WriteString("digraph dependencies {\n  graph [layout=fdp, bgcolor=\"white\", fontname=\"Helvetica\", nodesep=0.7, splines=curved, overlap=false];\n  node [shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=10];\n  edge [fontname=\"Helvetica\", fontsize=9];\n\n")
	coupled := append([]dependencyPackage(nil), d.packages...)
	sort.Slice(coupled, func(i, j int) bool {
		a := d.metrics.fanIn[coupled[i].id] + d.metrics.fanOut[coupled[i].id]
		z := d.metrics.fanIn[coupled[j].id] + d.metrics.fanOut[coupled[j].id]
		if a != z {
			return a > z
		}
		return coupled[i].id < coupled[j].id
	})
	top := map[string]bool{}
	for i, p := range coupled {
		if i == 5 {
			break
		}
		if d.metrics.fanIn[p.id]+d.metrics.fanOut[p.id] > 0 {
			top[p.id] = true
		}
	}
	order := []string{"Controller", "Service", "Repository", "Infrastructure", "Other"}
	for _, layer := range order {
		var items []dependencyPackage
		for _, p := range d.packages {
			if p.layer == layer {
				items = append(items, p)
			}
		}
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "  subgraph cluster_%s {\n    label=<<B>%s</B>>;\n    style=filled; fillcolor=\"%s\"; color=\"%s\"; penwidth=2;\n", layerID(layer), layerLabel(layer), layerBand(layer), layerBorder(layer))
		for _, p := range items {
			fill := layerBox(layer)
			border := layerBorder(layer)
			cycle := d.metrics.inCycle[p.id]
			if cycle {
				border = "#e65100"
				fill = "#ffe0b2"
			}
			fi, fo, depth := d.metrics.fanIn[p.id], d.metrics.fanOut[p.id], d.metrics.depth[p.id]
			cycleMark := ""
			if cycle {
				cycleMark = " ↺"
			}
			label := dotEscape(p.label+cycleMark) + fmt.Sprintf(`\nfi:%d fo:%d  d:%d`, fi, fo, depth)
			tip := fmt.Sprintf("fan-in:%d fan-out:%d depth:%d", fi, fo, depth)
			if cycle {
				tip += " CYCLE"
			}
			penwidth := ""
			if top[p.id] {
				penwidth = "penwidth=3.5, "
			}
			attrs := fmt.Sprintf("%slabel=\"%s\", fillcolor=\"%s\", color=\"%s\", tooltip=\"%s\"", penwidth, label, fill, border, dotEscape(tip))
			fmt.Fprintf(&b, "    %s [%s];\n", dotID(p.id), attrs)
		}
		b.WriteString("  }\n")
	}
	for _, e := range d.edges {
		switch {
		case e.cycle:
			fmt.Fprintf(&b, "  %s -> %s [label=\"↺\", color=\"#e65100\", fontcolor=\"#e65100\", penwidth=2.5, style=solid];\n", dotID(e.from), dotID(e.to))
		case e.violation:
			fmt.Fprintf(&b, "  %s -> %s [label=\"⚠ violation\", color=\"#cc2222\", fontcolor=\"#cc2222\", penwidth=2.5, style=solid];\n", dotID(e.from), dotID(e.to))
		case e.spring:
			fmt.Fprintf(&b, "  %s -> %s [label=\"«inject»\", color=\"#2266aa\", fontcolor=\"#2266aa\", style=dashed];\n", dotID(e.from), dotID(e.to))
		default:
			fmt.Fprintf(&b, "  %s -> %s [style=dashed, color=\"#555555\"];\n", dotID(e.from), dotID(e.to))
		}
	}
	b.WriteString("}\n")
	return b.String()
}
func dotID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return "d_" + b.String()
}
func layerID(s string) string {
	switch s {
	case "Controller":
		return "presentation"
	case "Service":
		return "business"
	case "Repository":
		return "data"
	case "Infrastructure":
		return "infra"
	default:
		return "other"
	}
}
func dotEscape(s string) string {
	return strings.NewReplacer("\\", "\\\\", `"`, `\"`, "\n", `\n`).Replace(s)
}
func layerBorder(s string) string {
	switch s {
	case "Controller":
		return "#4a90d9"
	case "Service":
		return "#3a9a50"
	case "Repository":
		return "#d07820"
	case "Infrastructure":
		return "#888888"
	default:
		return "#aaaaaa"
	}
}
func layerBox(s string) string {
	switch s {
	case "Controller":
		return "#deeeff"
	case "Service":
		return "#d8f8e4"
	case "Repository":
		return "#ffeedd"
	case "Infrastructure":
		return "#eeeeee"
	default:
		return "#f5f5f5"
	}
}
func layerBand(s string) string {
	switch s {
	case "Controller":
		return "#f0f5ff"
	case "Service":
		return "#f0fff5"
	case "Repository":
		return "#fff8f0"
	case "Infrastructure":
		return "#f8f8f8"
	default:
		return "#fdfdfd"
	}
}
func dependencyMetrics(d dependencyDiagram) string {
	var b strings.Builder
	m := d.metrics
	fmt.Fprintf(&b, "=== Dependency Metrics ===\n\nPackages         : %d\nDirect deps      : %d\nCycles           : %d\nPackages in cycle: %d\n", len(d.packages), len(d.edges), len(m.cycles), len(m.inCycle))
	if len(m.cycles) > 0 {
		b.WriteString("\n--- Cycles ---\n")
		for i, c := range m.cycles {
			fmt.Fprintf(&b, "  Cycle %d (%d packages):\n", i+1, len(c))
			for _, id := range c {
				fmt.Fprintf(&b, "    %s\n", id)
			}
		}
	}
	cs := make([]dependencyPackage, len(d.packages))
	copy(cs, d.packages)
	sort.Slice(cs, func(i, j int) bool {
		a, b := m.fanIn[cs[i].id]+m.fanOut[cs[i].id], m.fanIn[cs[j].id]+m.fanOut[cs[j].id]
		if a != b {
			return a > b
		}
		return cs[i].id < cs[j].id
	})
	b.WriteString("\n--- Most Coupled Packages (fan-in + fan-out, top 10) ---\n")
	fmt.Fprintf(&b, "  %-60s  fi   fo  total\n  %s  ---  ---  -----\n", "package", strings.Repeat("-", 60))
	for i, p := range cs {
		if i == 10 {
			break
		}
		fi, fo := m.fanIn[p.id], m.fanOut[p.id]
		fmt.Fprintf(&b, "  %-60s  %3d  %3d  %5d\n", p.id, fi, fo, fi+fo)
	}
	max := 0
	for _, v := range m.depth {
		if v > max {
			max = v
		}
	}
	fmt.Fprintf(&b, "\n--- Dependency Depth (longest path: %d) ---\n  %5s  %s\n  %s  %s\n", max, "depth", "package", strings.Repeat("-", 5), strings.Repeat("-", 60))
	ids := make([]string, 0, len(m.depth))
	for id := range m.depth {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if m.depth[ids[i]] != m.depth[ids[j]] {
			return m.depth[ids[i]] > m.depth[ids[j]]
		}
		return ids[i] < ids[j]
	})
	for i, id := range ids {
		if i == 15 {
			break
		}
		fmt.Fprintf(&b, "  %5d  %s\n", m.depth[id], id)
	}
	return b.String()
}
