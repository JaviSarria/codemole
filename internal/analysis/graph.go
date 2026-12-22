package analysis

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/JaviSarria/codemole/internal/finder"
	"github.com/JaviSarria/codemole/internal/parser"
)

type Node struct {
	ID, Class, Method, File string
	Line                    int
}
type Edge struct{ From, To, Label string }
type Graph struct {
	Entry  string
	Nodes  []Node
	Edges  []Edge
	Parser parser.Result
}

// BuildWithSkipSymbols constructs the call graph while excluding language
// specific symbols loaded from the application database.
func BuildWithSkipSymbols(root, lang string, entry finder.EntryPoint, skipSymbols map[string]struct{}) (Graph, error) {
	return build(root, lang, entry, skipSymbols)
}

type function struct {
	node Node
	body []string
}

// Build indexes definitions, then performs breadth-first call traversal. The
// scanner is deliberately an orchestration boundary; language parsers remain
// owned by their respective parser projects.
func Build(root, lang string, entry finder.EntryPoint) (Graph, error) {
	return build(root, lang, entry, nil)
}

func build(root, lang string, entry finder.EntryPoint, skipSymbols map[string]struct{}) (Graph, error) {
	ext := map[string]string{"java": ".java", "python": ".py", "go": ".go"}[lang]
	if ext == "" {
		return Graph{}, fmt.Errorf("unsupported language %q", lang)
	}
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() && filepath.Ext(p) == ext {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return Graph{}, err
	}
	defs := make([]function, 0)
	byName := map[string]int{}
	for _, file := range files {
		b, e := os.ReadFile(file)
		if e != nil {
			continue
		}
		rel, _ := filepath.Rel(root, file)
		pkg := strings.TrimSuffix(filepath.Base(file), ext)
		if lang == "go" {
			pkg = filepath.Base(filepath.Dir(rel))
			if pkg == "." || pkg == string(filepath.Separator) {
				pkg = "main"
			}
		}
		defs = append(defs, scanFunctions(strings.Split(string(b), "\n"), lang, filepath.ToSlash(rel), pkg)...)
	}
	for i, d := range defs {
		if _, ok := byName[d.node.Method]; !ok {
			byName[d.node.Method] = i
		}
		byName[d.node.ID] = i
	}
	startID := entry.Class + "." + entry.Method
	start := function{node: Node{ID: startID, Class: entry.Class, Method: entry.Method, File: entry.File, Line: entry.Line}}
	if i, ok := byName[startID]; ok {
		start = defs[i]
	} else if i, ok := byName[entry.Method]; ok {
		start = defs[i]
	}
	graph := Graph{Entry: start.node.ID}
	queue := []function{start}
	visited := map[string]bool{start.node.ID: true}
	callRE := regexp.MustCompile(`(?:\b([A-Za-z_]\w*)\s*\.\s*)?([A-Za-z_]\w*)\s*\(`)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		graph.Nodes = append(graph.Nodes, cur.node)
		for _, line := range cur.body {
			for _, m := range callRE.FindAllStringSubmatch(line, -1) {
				name, receiver := m[2], m[1]
				_, skipped := skipSymbols[name]
				if isKeyword(name) || skipped || name == cur.node.Method {
					continue
				}
				idx, ok := byName[name]
				if !ok {
					continue
				}
				target := defs[idx]
				if receiver != "" && lang == "java" {
					candidate := strings.ToUpper(receiver[:1]) + receiver[1:] + "." + name
					if j, found := byName[candidate]; found {
						target = defs[j]
					}
				}
				if target.node.ID == cur.node.ID {
					continue
				}
				graph.Edges = append(graph.Edges, Edge{From: cur.node.ID, To: target.node.ID, Label: name})
				if !visited[target.node.ID] {
					visited[target.node.ID] = true
					queue = append(queue, target)
				}
			}
		}
	}
	return graph, nil
}

// BuildWithParser retains and validates the language-owned parse result on the
// graph consumed by later Go application stages, while preserving the existing
// graph traversal behavior for this migration point.
func BuildWithParser(root, lang string, entry finder.EntryPoint, parsed parser.Result) (Graph, error) {
	return BuildWithParserAndSkipSymbols(root, lang, entry, parsed, nil)
}

func BuildWithParserAndSkipSymbols(root, lang string, entry finder.EntryPoint, parsed parser.Result, skipSymbols map[string]struct{}) (Graph, error) {
	if parsed.Language != lang {
		return Graph{}, fmt.Errorf("parser result language %q does not match analysis language %q", parsed.Language, lang)
	}
	switch lang {
	case "java":
		if parsed.Java == nil || parsed.Functions != nil {
			return Graph{}, fmt.Errorf("Java analysis requires a Java parser result")
		}
		found := false
		for _, function := range parsed.Java.Functions {
			if function.Name == entry.Method {
				found = true
				break
			}
		}
		if !found {
			return Graph{}, fmt.Errorf("Java parser output does not contain entry function %q", entry.Method)
		}
	case "python", "go":
		if parsed.Functions == nil || parsed.Java != nil {
			return Graph{}, fmt.Errorf("%s analysis requires a normalized function result", lang)
		}
		found := false
		for _, function := range parsed.Functions.Functions {
			if function.Name == entry.Method {
				found = true
				break
			}
		}
		if !found {
			return Graph{}, fmt.Errorf("%s parser output does not contain entry function %q", lang, entry.Method)
		}
	default:
		return Graph{}, fmt.Errorf("unsupported language %q", lang)
	}
	graph, err := build(root, lang, entry, skipSymbols)
	if err != nil {
		return Graph{}, err
	}
	graph.Parser = parsed
	return graph, nil
}

func scanFunctions(lines []string, lang, file, pkg string) []function {
	var out []function
	var class string
	for i, line := range lines {
		if lang == "java" {
			if m := regexp.MustCompile(`\b(?:class|interface|enum)\s+(\w+)`).FindStringSubmatch(line); m != nil {
				class = m[1]
			}
		}
		var method string
		switch lang {
		case "java":
			if m := regexp.MustCompile(`(?:public|private|protected|static|\s)+\s*[\w<>.?\[\]]+\s+(\w+)\s*\([^;]*\)\s*\{?`).FindStringSubmatch(line); m != nil {
				method = m[1]
			}
		case "python":
			if m := regexp.MustCompile(`^\s*(?:async\s+)?def\s+(\w+)\s*\(`).FindStringSubmatch(line); m != nil {
				method = m[1]
			}
		case "go":
			if m := regexp.MustCompile(`^\s*func\s+(?:\([^)]*\)\s*)?(\w+)\s*\(`).FindStringSubmatch(line); m != nil {
				method = m[1]
			}
		}
		if method == "" {
			continue
		}
		owner := pkg
		if lang == "java" {
			owner = class
		} else if lang == "go" {
			if m := regexp.MustCompile(`^\s*func\s*\(\s*\w+\s+\*?(\w+)`).FindStringSubmatch(line); m != nil {
				owner = m[1]
			}
		}
		body, _ := functionBody(lines, i, lang)
		out = append(out, function{node: Node{ID: owner + "." + method, Class: owner, Method: method, File: file, Line: i + 1}, body: body})
	}
	return out
}

func functionBody(lines []string, start int, lang string) ([]string, int) {
	if lang == "python" {
		base := len(lines[start]) - len(strings.TrimLeft(lines[start], " \t"))
		end := start + 1
		for end < len(lines) {
			l := lines[end]
			if strings.TrimSpace(l) != "" && len(l)-len(strings.TrimLeft(l, " \t")) <= base {
				break
			}
			end++
		}
		return lines[start+1 : end], end - 1
	}
	joined := strings.Join(lines[start:], "\n")
	open := strings.Index(joined, "{")
	if open < 0 {
		return nil, start
	}
	depth, end := 0, start
	for i := open; i < len(joined); i++ {
		if joined[i] == '{' {
			depth++
		}
		if joined[i] == '}' {
			depth--
			if depth == 0 {
				end = start + strings.Count(joined[:i], "\n")
				break
			}
		}
	}
	if end == start {
		return lines[start+1:], len(lines) - 1
	}
	return lines[start : end+1], end
}
func isKeyword(s string) bool {
	switch s {
	case "if", "for", "switch", "return", "func", "def", "while", "catch", "try", "class", "sizeof", "new":
		return true
	}
	return false
}
