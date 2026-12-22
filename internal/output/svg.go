package output

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"

	"github.com/JaviSarria/codemole/internal/analysis"
)

const svgFontWidth = 8.0

func esc(s string) string { return html.EscapeString(s) }
func svgStart(title string, w, h float64) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><title>%s</title><defs><marker id="arrow" markerWidth="10" markerHeight="8" refX="9" refY="4" orient="auto"><path d="M0,0 L10,4 L0,8 z" fill="#444"/></marker><marker id="return-arrow" markerWidth="10" markerHeight="8" refX="9" refY="4" orient="auto"><path d="M0,0 L10,4 L0,8" fill="none" stroke="#666"/></marker><style>text{font-family:monospace;font-size:13px;fill:#222}.title{font-size:16px;font-weight:bold}.edge-line{stroke:#444;stroke-width:1.6;fill:none}.arrow{stroke:#333;stroke-width:1.5;fill:none}.ret-arrow{stroke:#666;stroke-width:1.5;fill:none;stroke-dasharray:6,3}.activation{fill:#c5e3ff;stroke:#4a90d9;stroke-width:1}.cycle-edge{stroke:#e65100;stroke-width:2.5}.violation-edge{stroke:#cc2222;stroke-width:2.5}.spring-edge{stroke:#2266aa;stroke-dasharray:5,3}.node-box{fill:#e8f4fd;stroke:#4a90d9;stroke-width:1.5}.part-box{fill:#4a90d9;stroke:#2c5f8a;stroke-width:1.5}.part-lab{fill:white;font-weight:bold}.life-line{stroke:#999;stroke-dasharray:5,4}.component-box,.package-box{stroke-width:1.5}.layer-band{stroke:#bbb;stroke-width:1}.edge-label{font-size:11px;fill:#444}.return-label{font-size:11px;fill:#666;font-style:italic}.arrow-group{cursor:crosshair}</style></defs><rect width="100%%" height="100%%" fill="#fff"/><text class="title" x="18" y="25">%s</text>`, w, h, w, h, esc(title), esc(title))
}
func renderSequenceSVG(title string, g analysis.Graph) string {
	participants := participantNames(g)
	if len(participants) == 0 {
		participants = []string{"Entry"}
	}
	events := buildSequenceEvents(g)
	widths := make([]float64, len(participants))
	for i, p := range participants {
		widths[i] = math.Max(150, float64(len(p))*svgFontWidth+24)
	}
	margin, top, partH, eventH := 24.0, 52.0, 34.0, 42.0
	xs := make([]float64, len(participants))
	x := margin
	for i, w := range widths {
		xs[i] = x + w/2
		x += w + 42
	}
	w := math.Max(360, x-margin)
	h := top + partH + float64(len(events))*eventH + 48
	var b strings.Builder
	b.WriteString(svgStart("Sequence Diagram — "+title, w, h))
	for i, p := range participants {
		xx := xs[i] - widths[i]/2
		fmt.Fprintf(&b, `<rect class="part-box" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4"/><text class="part-lab" x="%.1f" y="%.1f" text-anchor="middle">%s</text><line class="life-line" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" data-participant="%s"/><rect class="life-hit" x="%.1f" y="%.1f" width="20" height="%.1f" fill="rgba(0,0,0,0)" stroke="none" pointer-events="all" data-participant="%s"/>`, xx, top, widths[i], partH, xs[i], top+22, esc(p), xs[i], top+partH, xs[i], h-20, esc(p), xs[i]-10, top+partH, h-top-partH-20, esc(p))
	}
	classX := map[string]float64{}
	for i, p := range participants {
		classX[p] = xs[i]
	}
	entryClass := classFor(g, g.Entry)
	type activation struct {
		class string
		start float64
		depth int
	}
	type activationBar struct {
		class      string
		start, end float64
		depth      int
	}
	active := map[string][]activation{}
	bars := []activationBar{}
	active[entryClass] = []activation{{entryClass, top + partH, 0}}
	for i, event := range events {
		yy := top + partH + float64(i)*eventH + 15
		if !event.isReturn {
			stack := active[event.to]
			active[event.to] = append(stack, activation{event.to, yy, len(stack)})
		} else if stack := active[event.from]; len(stack) > 0 {
			last := stack[len(stack)-1]
			active[event.from] = stack[:len(stack)-1]
			bars = append(bars, activationBar{event.from, last.start, yy, last.depth})
		}
	}
	for class, stack := range active {
		for _, a := range stack {
			bars = append(bars, activationBar{class, a.start, h - 20, a.depth})
		}
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].depth < bars[j].depth })
	for _, bar := range bars {
		cx := classX[bar.class] + float64(bar.depth)*4
		bh := math.Max(4, bar.end-bar.start)
		fmt.Fprintf(&b, `<rect class="activation" x="%.1f" y="%.1f" width="14" height="%.1f"/>`, cx-7, bar.start, bh)
	}
	for i, e := range events {
		fx, tx := classX[e.from], classX[e.to]
		yy := top + partH + float64(i)*eventH + 15
		if e.isReturn {
			if fx == tx {
				fmt.Fprintf(&b, `<path class="ret-arrow arrow-group" d="M %.1f %.1f c 60 -25 60 25 0 0" marker-end="url(#return-arrow)" data-label="%s" data-kind="return"/>`, fx, yy, esc(e.label))
			} else {
				fmt.Fprintf(&b, `<line class="ret-arrow arrow-group" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" marker-end="url(#return-arrow)" data-label="%s" data-kind="return"/>`, fx, yy, tx, yy, esc(e.label))
			}
			fmt.Fprintf(&b, `<text class="return-label ret-text" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, (fx+tx)/2, yy-5, esc(e.label))
		} else {
			if fx == tx {
				fmt.Fprintf(&b, `<path class="arrow arrow-group" d="M %.1f %.1f c 60 -25 60 25 0 0" marker-end="url(#arrow)" data-label="%s" data-kind="call"/>`, fx, yy, esc(e.label))
			} else {
				fmt.Fprintf(&b, `<line class="arrow arrow-group" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" marker-end="url(#arrow)" data-label="%s" data-kind="call"/>`, fx, yy, tx, yy, esc(e.label))
			}
			fmt.Fprintf(&b, `<text class="edge-label msg-text" x="%.1f" y="%.1f" text-anchor="middle">%s()</text>`, (fx+tx)/2, yy-5, esc(e.label))
		}
	}
	b.WriteString("</svg>")
	return b.String()
}

func graphLevels(g analysis.Graph) []int {
	levels := make([]int, len(g.Nodes))
	idx := map[string]int{}
	for i, n := range g.Nodes {
		idx[n.ID] = i
	}
	entry, ok := idx[g.Entry]
	if !ok && len(g.Nodes) > 0 {
		entry = 0
	}
	seen := make([]bool, len(g.Nodes))
	if len(g.Nodes) > 0 {
		queue := []int{entry}
		seen[entry] = true
		for len(queue) > 0 {
			u := queue[0]
			queue = queue[1:]
			for _, e := range g.Edges {
				if e.From != g.Nodes[u].ID {
					continue
				}
				v, ok := idx[e.To]
				if !ok {
					continue
				}
				if !seen[v] {
					seen[v] = true
					levels[v] = levels[u] + 1
					queue = append(queue, v)
				}
			}
		}
	}
	return levels
}
func renderClassflowSVG(title string, g analysis.Graph) string {
	if g.Parser.Java != nil {
		return renderJavaClassflowSVG(title, g)
	}
	if len(g.Nodes) == 0 {
		return emptySVG(title, "No functions")
	}
	levels := graphLevels(g)
	maxLevel := 0
	rows := map[int][]int{}
	for i, l := range levels {
		rows[l] = append(rows[l], i)
		if l > maxLevel {
			maxLevel = l
		}
	}
	nodeW, nodeH, hGap, vGap, margin := 200.0, 48.0, 34.0, 72.0, 34.0
	maxRow := 1
	for _, r := range rows {
		if len(r) > maxRow {
			maxRow = len(r)
		}
	}
	w := float64(maxRow)*(nodeW+hGap) + 2*margin
	h := float64(maxLevel+1)*(nodeH+vGap) + 2*margin + 28
	pos := make([][2]float64, len(g.Nodes))
	for l, r := range rows {
		rowW := float64(len(r))*(nodeW+hGap) - hGap
		start := (w - rowW) / 2
		for j, i := range r {
			pos[i] = [2]float64{start + float64(j)*(nodeW+hGap), margin + 28 + float64(l)*(nodeH+vGap)}
		}
	}
	var b strings.Builder
	b.WriteString(svgStart("Class Flow — "+title, w, h))
	idx := map[string]int{}
	for i, n := range g.Nodes {
		idx[n.ID] = i
	}
	for _, e := range g.Edges {
		fi, fok := idx[e.From]
		ti, tok := idx[e.To]
		if !fok || !tok {
			continue
		}
		x1, y1 := pos[fi][0]+nodeW/2, pos[fi][1]+nodeH
		x2, y2 := pos[ti][0]+nodeW/2, pos[ti][1]
		if levels[fi] >= levels[ti] {
			x1 = pos[fi][0] + nodeW
			x2 = pos[ti][0]
			y1 = pos[fi][1] + nodeH/2
			y2 = pos[ti][1] + nodeH/2
		}
		fmt.Fprintf(&b, `<line class="edge-line" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" marker-end="url(#arrow)"/><text class="edge-label" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, x1, y1, x2, y2, (x1+x2)/2, (y1+y2)/2-4, esc(e.Label))
	}
	for i, n := range g.Nodes {
		x, y := pos[i][0], pos[i][1]
		id := svgNodeID(n.ID)
		fmt.Fprintf(&b, `<a href="#%s" xlink:href="#%s"><rect id="%s" class="node-box" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="6"/><text x="%.1f" y="%.1f" text-anchor="middle">%s</text></a>`, id, id, id, x, y, nodeW, nodeH, x+nodeW/2, y+nodeH/2+5, esc(functionLabel(n)))
	}
	b.WriteString("</svg>")
	return b.String()
}

func renderJavaClassflowSVG(title string, g analysis.Graph) string {
	if len(g.Nodes) == 0 {
		return emptySVG(title, "No classes")
	}
	type classNode struct {
		name    string
		methods []string
		level   int
	}
	classes := []classNode{}
	idx := map[string]int{}
	levels := graphLevels(g)
	for i, n := range g.Nodes {
		ci, ok := idx[n.Class]
		if !ok {
			ci = len(classes)
			idx[n.Class] = ci
			classes = append(classes, classNode{name: n.Class, level: levels[i]})
		}
		c := &classes[ci]
		if levels[i] < c.level {
			c.level = levels[i]
		}
		if !containsString(c.methods, n.Method) {
			c.methods = append(c.methods, n.Method)
		}
	}
	maxLevel := 0
	rows := map[int][]int{}
	for i, c := range classes {
		rows[c.level] = append(rows[c.level], i)
		if c.level > maxLevel {
			maxLevel = c.level
		}
	}
	widths := make([]float64, len(classes))
	heights := make([]float64, len(classes))
	for i, c := range classes {
		widths[i] = 180
		for _, m := range c.methods {
			widths[i] = math.Max(widths[i], float64(len(m)+2)*svgFontWidth+32)
		}
		heights[i] = 34 + float64(len(c.methods))*23
	}
	margin, gapX, gapY := 36.0, 32.0, 68.0
	maxRow := 0
	for _, r := range rows {
		if len(r) > maxRow {
			maxRow = len(r)
		}
	}
	canvasW := float64(maxRow)*220 + 2*margin
	positions := make([][2]float64, len(classes))
	rowHeight := make([]float64, maxLevel+1)
	for l, row := range rows {
		for _, i := range row {
			rowHeight[l] = math.Max(rowHeight[l], heights[i])
		}
	}
	ys := make([]float64, maxLevel+1)
	y := margin + 28
	for l := 0; l <= maxLevel; l++ {
		ys[l] = y
		y += rowHeight[l] + gapY
	}
	canvasH := y + margin
	for l, row := range rows {
		total := 0.0
		for _, i := range row {
			total += widths[i]
		}
		total += float64(max(0, len(row)-1)) * gapX
		x := (canvasW - total) / 2
		for _, i := range row {
			positions[i] = [2]float64{x, ys[l]}
			x += widths[i] + gapX
		}
	}
	var b strings.Builder
	b.WriteString(svgStart("Class Flow — "+title, canvasW, canvasH))
	edgeSeen := map[string]bool{}
	for _, e := range g.Edges {
		fi, fok := idx[classFor(g, e.From)]
		ti, tok := idx[classFor(g, e.To)]
		if !fok || !tok || fi == ti {
			continue
		}
		key := fmt.Sprintf("%d:%d", fi, ti)
		if edgeSeen[key] {
			continue
		}
		edgeSeen[key] = true
		x1 := positions[fi][0] + widths[fi]/2
		y1 := positions[fi][1] + heights[fi]
		x2 := positions[ti][0] + widths[ti]/2
		y2 := positions[ti][1]
		fmt.Fprintf(&b, `<line class="edge-line" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" marker-end="url(#arrow)"/>`, x1, y1, x2, y2)
	}
	for i, c := range classes {
		x, y := positions[i][0], positions[i][1]
		id := svgNodeID(c.name)
		fmt.Fprintf(&b, `<a href="#%s" xlink:href="#%s"><rect class="class-box" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4"/><rect class="class-hdr" x="%.1f" y="%.1f" width="%.1f" height="32" rx="4"/><text class="class-htxt" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, id, id, x, y, widths[i], heights[i], x, y, widths[i], x+widths[i]/2, y+21, esc(c.name))
		for j, m := range c.methods {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f">+ %s()</text>`, x+12, y+54+float64(j)*23, esc(m))
		}
		b.WriteString("</a>")
	}
	b.WriteString("</svg>")
	return b.String()
}
func containsString(items []string, item string) bool {
	for _, s := range items {
		if s == item {
			return true
		}
	}
	return false
}

func renderComponentSVG(title, language string, g analysis.Graph) string {
	d := buildComponentData(language, g)
	if len(d.modules) == 0 {
		return emptySVG(title, "No components")
	}
	packages := make([]dependencyPackage, 0, len(d.modules))
	for _, m := range d.modules {
		packages = append(packages, dependencyPackage{id: m.id, label: m.label, layer: m.layer, details: m.classes})
	}
	return renderLayeredPackages("Component Diagram — "+title, packages, componentEdgesToDep(d.edges), "component")
}
func componentEdgesToDep(edges []componentEdge) []dependencyEdge {
	out := make([]dependencyEdge, 0, len(edges))
	for _, e := range edges {
		out = append(out, dependencyEdge{from: e.from, to: e.to, label: e.label, violation: e.violation})
	}
	return out
}
func renderDependencySVG(title string, d dependencyDiagram) string {
	packages := append([]dependencyPackage(nil), d.packages...)
	coupled := append([]dependencyPackage(nil), packages...)
	sort.Slice(coupled, func(i, j int) bool {
		a := d.metrics.fanIn[coupled[i].id] + d.metrics.fanOut[coupled[i].id]
		b := d.metrics.fanIn[coupled[j].id] + d.metrics.fanOut[coupled[j].id]
		if a != b {
			return a > b
		}
		return coupled[i].id < coupled[j].id
	})
	for i := range packages {
		p := &packages[i]
		p.details = []string{fmt.Sprintf("fi:%d fo:%d depth:%d", d.metrics.fanIn[p.id], d.metrics.fanOut[p.id], d.metrics.depth[p.id])}
	}
	for i := 0; i < len(coupled) && i < 5; i++ {
		if d.metrics.fanIn[coupled[i].id]+d.metrics.fanOut[coupled[i].id] == 0 {
			continue
		}
		for j := range packages {
			if packages[j].id == coupled[i].id {
				packages[j].coupled = true
			}
		}
	}
	return renderLayeredPackages("Dependency Diagram — "+title, packages, d.edges, "dependency")
}
func renderLayeredPackages(title string, packages []dependencyPackage, edges []dependencyEdge, kind string) string {
	if len(packages) == 0 {
		return emptySVG(title, "No packages")
	}
	layers := []string{"Controller", "Service", "Repository", "Infrastructure", "Other"}
	groups := map[string][]dependencyPackage{}
	widths := map[string]float64{}
	heights := map[string]float64{}
	for _, p := range packages {
		groups[p.layer] = append(groups[p.layer], p)
		longest := len(p.label)
		for _, detail := range p.details {
			if len(detail) > longest {
				longest = len(detail)
			}
		}
		widths[p.id] = math.Max(140, float64(longest)*svgFontWidth+32)
		heights[p.id] = 38 + float64(len(p.details))*18
	}
	margin, gapX, bandGap := 30.0, 20.0, 42.0
	maxW := 320.0
	for _, items := range groups {
		cw := math.Max(0, float64(len(items)-1)) * gapX
		for _, p := range items {
			cw += widths[p.id]
		}
		if cw > maxW {
			maxW = cw
		}
	}
	w := maxW + 2*margin
	type rect struct {
		x, y, w, h float64
		layer      int
	}
	positions := map[string]rect{}
	y := margin + 28
	bandY := map[string]float64{}
	for li, l := range layers {
		items := groups[l]
		if len(items) == 0 {
			continue
		}
		bandY[l] = y
		maxBoxH := 38.0
		for _, p := range items {
			maxBoxH = math.Max(maxBoxH, heights[p.id])
		}
		bandH := 58.0 + maxBoxH
		fmtY := y + 32
		cw := math.Max(0, float64(len(items)-1)) * gapX
		for _, p := range items {
			cw += widths[p.id]
		}
		start := (w - cw) / 2
		x := start
		for _, p := range items {
			positions[p.id] = rect{x, fmtY, widths[p.id], heights[p.id], li}
			x += widths[p.id] + gapX
		}
		y += bandH + bandGap
	}
	h := y + margin
	var b strings.Builder
	b.WriteString(svgStart(title, w, h))
	for _, l := range layers {
		items := groups[l]
		if len(items) == 0 {
			continue
		}
		by := bandY[l]
		maxBoxH := 38.0
		for _, p := range items {
			maxBoxH = math.Max(maxBoxH, heights[p.id])
		}
		bh := 58.0 + maxBoxH
		fmt.Fprintf(&b, `<rect class="layer-band" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="6" fill="%s"/><text x="%.1f" y="%.1f" font-weight="bold">%s</text>`, margin/2, by, w-margin, bh, layerBand(l), margin, by+21, esc(layerLabel(l)))
	}
	for _, e := range edges {
		a, aok := positions[e.from]
		z, zok := positions[e.to]
		if !aok || !zok {
			continue
		}
		x1, y1 := a.x+a.w/2, a.y+a.h
		x2, y2 := z.x+z.w/2, z.y
		if a.layer >= z.layer {
			y1 = a.y + a.h/2
			y2 = z.y + z.h/2
			x1 = a.x + a.w
			x2 = z.x
		}
		class := "edge-line dependency-edge"
		label := e.label
		switch {
		case kind == "dependency" && e.cycle:
			class += " cycle-edge"
			label = "cycle"
		case e.violation:
			class += " violation-edge"
			label = "⚠ violation"
		case e.spring:
			class += " spring-edge"
			label = "injected dependency"
		}
		fmt.Fprintf(&b, `<line class="%s" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" marker-end="url(#arrow)"><title>%s → %s</title></line>`, class, x1, y1, x2, y2, esc(e.from), esc(e.to))
		if label != "" {
			fmt.Fprintf(&b, `<text class="edge-label" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, (x1+x2)/2, (y1+y2)/2-4, esc(label))
		}
	}
	for _, p := range packages {
		r, ok := positions[p.id]
		if !ok {
			continue
		}
		class := "component-box"
		if kind == "dependency" {
			class = "package-box"
		}
		border, width := layerBorder(p.layer), 1.5
		fill := layerBox(p.layer)
		if p.coupled {
			class += " coupled-node"
			width = 2.5
		}
		if p.cycle {
			class += " cycle-node"
			border = "#e65100"
			fill = "#ffe0b2"
			width = 3
		}
		fmt.Fprintf(&b, `<a href="#%s" xlink:href="#%s"><rect id="%s" class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="5" fill="%s" stroke="%s" stroke-width="%.1f"/>`, svgNodeID(p.id), svgNodeID(p.id), svgNodeID(p.id), class, r.x, r.y, r.w, r.h, fill, border, width)
		if len(p.details) == 0 {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, r.x+r.w/2, r.y+r.h/2+5, esc(p.label))
		} else {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-weight="bold">%s</text>`, r.x+r.w/2, r.y+20, esc(p.label))
			for i, detail := range p.details {
				fmt.Fprintf(&b, `<text x="%.1f" y="%.1f">%s</text>`, r.x+12, r.y+40+float64(i)*18, esc(detail))
			}
		}
		b.WriteString("</a>")
	}
	b.WriteString("</svg>")
	return b.String()
}
func svgNodeID(s string) string { return "n-" + dotID(s) }
func emptySVG(title, msg string) string {
	return svgStart(title, 360, 90) + fmt.Sprintf(`<text x="20" y="65">%s</text></svg>`, esc(msg))
}
