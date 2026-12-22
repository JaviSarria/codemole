package output

import (
	"fmt"
	"strings"

	"github.com/JaviSarria/codemole/internal/analysis"
	"github.com/JaviSarria/codemole/internal/parser"
)

type sequenceNode interface{ isSequenceNode() }
type sequenceMessage struct {
	from, to, label, returnLabel string
	body                         []sequenceNode
}
type sequenceAlt struct {
	condition              string
	thenBranch, elseBranch []sequenceNode
}
type sequenceLoop struct {
	label string
	body  []sequenceNode
}

func (sequenceMessage) isSequenceNode() {}
func (sequenceAlt) isSequenceNode()     {}
func (sequenceLoop) isSequenceNode()    {}

const maxSequenceDepth = 20

func appendParticipant(participants *[]string, name string) {
	for _, p := range *participants {
		if p == name {
			return
		}
	}
	*participants = append(*participants, name)
}

func buildJavaStructuredSequence(g analysis.Graph) string {
	p := g.Parser.Java
	if p == nil {
		return ""
	}
	funcs := map[string]parser.JavaFunction{}
	types := map[string]string{}
	calls := map[string]parser.JavaCall{}
	callsByCaller := map[string][]parser.JavaCall{}
	cfgs := map[string]parser.JavaCFG{}
	for _, f := range p.Functions {
		funcs[f.ID] = f
	}
	for _, t := range p.Types {
		types[t.ID] = t.Name
	}
	for _, c := range p.Calls {
		calls[c.ID] = c
		callsByCaller[c.CallerID] = append(callsByCaller[c.CallerID], c)
	}
	for _, cfg := range p.CFGs {
		cfgs[cfg.FunctionID] = cfg
	}
	entryClass := ""
	for _, n := range g.Nodes {
		if n.ID == g.Entry {
			entryClass = n.Class
			break
		}
	}
	var entry *parser.JavaFunction
	for _, f := range p.Functions {
		if f.Name != lastPart(g.Entry) {
			continue
		}
		if entry == nil {
			copy := f
			entry = &copy
		}
		if f.OwnerTypeID != nil && types[*f.OwnerTypeID] == entryClass {
			copy := f
			entry = &copy
			break
		}
	}
	if entry == nil {
		return ""
	}
	participants := []string{}
	rootName := javaOwner(*entry, types)
	appendParticipant(&participants, rootName)
	activeFns := map[string]bool{}
	nodes := walkJavaFunction(*entry, cfgs, funcs, types, calls, callsByCaller, &participants, activeFns, 0)
	if len(nodes) == 0 {
		return ""
	}
	aliases := participantAliases(participants)
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	for i, n := range participants {
		fmt.Fprintf(&b, "    participant %q as p%d\n", n, i)
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "    activate %s\n", aliases[rootName])
	renderSequenceNodes(&b, nodes, aliases, 0)
	fmt.Fprintf(&b, "    deactivate %s\n", aliases[rootName])
	return b.String()
}

func javaOwner(f parser.JavaFunction, types map[string]string) string {
	if f.OwnerTypeID != nil && types[*f.OwnerTypeID] != "" {
		return types[*f.OwnerTypeID]
	}
	return f.Name
}
func walkJavaFunction(f parser.JavaFunction, cfgs map[string]parser.JavaCFG, funcs map[string]parser.JavaFunction, types map[string]string, calls map[string]parser.JavaCall, callsByCaller map[string][]parser.JavaCall, participants *[]string, active map[string]bool, depth int) []sequenceNode {
	if depth > maxSequenceDepth || active[f.ID] {
		return nil
	}
	cfg, ok := cfgs[f.ID]
	if !ok {
		return nil
	}
	active[f.ID] = true
	defer delete(active, f.ID)
	blockMap := map[string]parser.JavaBlock{}
	for _, b := range cfg.Blocks {
		blockMap[b.ID] = b
	}
	cursor := 0
	seen := map[string]bool{}
	return walkJavaBlock(cfg.EntryBlock, cfg.ExitBlock, cfg, cfgs, blockMap, funcs, types, calls, callsByCaller, participants, active, depth, &cursor, seen, "")
}

func walkJavaBlock(id, stop string, cfg parser.JavaCFG, cfgs map[string]parser.JavaCFG, blocks map[string]parser.JavaBlock, funcs map[string]parser.JavaFunction, types map[string]string, calls map[string]parser.JavaCall, callsByCaller map[string][]parser.JavaCall, participants *[]string, active map[string]bool, depth int, cursor *int, visited map[string]bool, forcedStop string) []sequenceNode {
	if depth > maxSequenceDepth || id == "" || id == stop || id == forcedStop || visited[id] {
		return nil
	}
	block, ok := blocks[id]
	if !ok {
		return nil
	}
	visited[id] = true
	nodes := []sequenceNode{}
	condition := ""
	isLoop := false
	for _, stmt := range block.Statements {
		switch stmt.Kind {
		case "condition":
			if stmt.Expression != nil {
				condition = *stmt.Expression
			} else {
				condition = "cond"
			}
		case "loop":
			isLoop = true
		case "call":
			callID := ""
			if stmt.CallID != nil {
				callID = *stmt.CallID
			}
			var c parser.JavaCall
			found := false
			if callID != "" {
				c, found = calls[callID]
			} else {
				list := callsByCaller[cfg.FunctionID]
				if *cursor < len(list) {
					c = list[*cursor]
					found = true
				}
			}
			(*cursor)++
			if !found {
				continue
			}
			target, found := funcs[c.CalleeID]
			if !found && len(c.PossibleTargets) > 0 {
				target, found = funcs[c.PossibleTargets[0]]
			}
			to := c.CalleeID
			if found {
				to = javaOwner(target, types)
			}
			caller := funcs[c.CallerID]
			from := javaOwner(caller, types)
			if from == "" {
				from = "Unknown"
			}
			appendParticipant(participants, from)
			appendParticipant(participants, to)
			label := target.Name
			if label == "" {
				label = lastPart(c.CalleeID)
			}
			ret := label
			if target.ReturnType != nil && *target.ReturnType != "" {
				ret = *target.ReturnType
			}
			var body []sequenceNode
			if found && !active[target.ID] {
				body = walkJavaFunction(target, cfgs, funcs, types, calls, callsByCaller, participants, active, depth+1)
			}
			nodes = append(nodes, sequenceMessage{from: from, to: to, label: label, returnLabel: ret, body: body})
		}
	}
	trueEdge, falseEdge := findJavaEdge(block.Edges, "true"), findJavaEdge(block.Edges, "false")
	if trueEdge != nil && falseEdge != nil && (isLoop || condition != "") {
		if isLoop {
			bodyVisited := cloneVisited(visited)
			body := walkJavaBlock(trueEdge.To, id, cfg, cfgs, blocks, funcs, types, calls, callsByCaller, participants, active, depth, cursor, bodyVisited, id)
			label := "loop"
			nodes = append(nodes, sequenceLoop{label, body})
			after := walkJavaBlock(falseEdge.To, stop, cfg, cfgs, blocks, funcs, types, calls, callsByCaller, participants, active, depth, cursor, visited, "")
			return append(nodes, after...)
		}
		merge := findJavaMerge(cfg, blocks, trueEdge.To, falseEdge.To)
		thenStop := merge
		if thenStop == "" {
			thenStop = stop
		}
		thenBranch := walkJavaBlock(trueEdge.To, thenStop, cfg, cfgs, blocks, funcs, types, calls, callsByCaller, participants, active, depth, cursor, cloneVisited(visited), "")
		elseBranch := walkJavaBlock(falseEdge.To, thenStop, cfg, cfgs, blocks, funcs, types, calls, callsByCaller, participants, active, depth, cursor, cloneVisited(visited), "")
		nodes = append(nodes, sequenceAlt{condition, thenBranch, elseBranch})
		if merge != "" && merge != stop {
			rest := walkJavaBlock(merge, stop, cfg, cfgs, blocks, funcs, types, calls, callsByCaller, participants, active, depth, cursor, visited, "")
			nodes = append(nodes, rest...)
		}
		return nodes
	}
	for _, edge := range block.Edges {
		if edge.Type == "normal" && edge.To != cfg.ExitBlock && edge.Type != "loop" {
			rest := walkJavaBlock(edge.To, stop, cfg, cfgs, blocks, funcs, types, calls, callsByCaller, participants, active, depth, cursor, visited, "")
			nodes = append(nodes, rest...)
		}
	}
	return nodes
}
func findJavaEdge(edges []parser.JavaEdge, kind string) *parser.JavaEdge {
	for i := range edges {
		if edges[i].Type == kind {
			return &edges[i]
		}
	}
	return nil
}
func cloneVisited(v map[string]bool) map[string]bool {
	n := make(map[string]bool, len(v))
	for k, x := range v {
		n[k] = x
	}
	return n
}
func findJavaMerge(cfg parser.JavaCFG, blocks map[string]parser.JavaBlock, left, right string) string {
	l := javaReachable(left, blocks)
	r := javaReachable(right, blocks)
	for _, b := range cfg.Blocks {
		if l[b.ID] && r[b.ID] {
			return b.ID
		}
	}
	return ""
}
func javaReachable(start string, blocks map[string]parser.JavaBlock) map[string]bool {
	seen := map[string]bool{}
	queue := []string{start}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, e := range blocks[id].Edges {
			if e.Type != "loop" && e.Type != "return" && e.Type != "exception" {
				queue = append(queue, e.To)
			}
		}
	}
	return seen
}
func renderSequenceNodes(b *strings.Builder, nodes []sequenceNode, aliases map[string]string, depth int) {
	pad := strings.Repeat("  ", depth)
	for _, n := range nodes {
		switch v := n.(type) {
		case sequenceMessage:
			from, to := aliases[v.from], aliases[v.to]
			fmt.Fprintf(b, "%s    %s->>%s: %s()\n%s    activate %s\n", pad, from, to, v.label, pad, to)
			renderSequenceNodes(b, v.body, aliases, depth+1)
			fmt.Fprintf(b, "%s    %s-->>%s: %s\n%s    deactivate %s\n", pad, to, from, v.returnLabel, pad, to)
		case sequenceAlt:
			fmt.Fprintf(b, "%s    alt %s\n", pad, v.condition)
			renderSequenceNodes(b, v.thenBranch, aliases, depth+1)
			if len(v.elseBranch) > 0 {
				fmt.Fprintf(b, "%s    else\n", pad)
				renderSequenceNodes(b, v.elseBranch, aliases, depth+1)
			}
			fmt.Fprintf(b, "%s    end\n", pad)
		case sequenceLoop:
			fmt.Fprintf(b, "%s    loop %s\n", pad, v.label)
			renderSequenceNodes(b, v.body, aliases, depth+1)
			fmt.Fprintf(b, "%s    end\n", pad)
		}
	}
}
