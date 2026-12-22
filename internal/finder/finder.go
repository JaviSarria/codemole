package finder

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type EntryPoint struct {
	File           string
	Line           int
	Class          string
	Method         string
	InterfaceClass string
}

func FindEndpoint(lang, endpoint, root string) (EntryPoint, error) {
	files, err := sourceFiles(root, lang)
	if err != nil {
		return EntryPoint{}, err
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		groups := map[string]groupPrefix{}
		if lang == "go" {
			groupRE := regexp.MustCompile(`(\w+)\s*:?=\s*(\w+)\.Group\s*\(\s*["']([^"']*)["']`)
			for _, line := range lines {
				for _, m := range groupRE.FindAllStringSubmatch(line, -1) {
					groups[m[1]] = groupPrefix{parent: m[2], prefix: m[3]}
				}
			}
		}
		class, prefix := "", ""
		for i, line := range lines {
			trim := strings.TrimSpace(line)
			switch lang {
			case "java":
				if m := regexp.MustCompile(`\b(?:class|interface|enum)\s+(\w+)`).FindStringSubmatch(line); m != nil {
					class = m[1]
				}
				if m := regexp.MustCompile(`@RequestMapping\s*\(\s*"([^"]*)"`).FindStringSubmatch(line); m != nil {
					prefix = m[1]
				}
				if m := regexp.MustCompile(`@(Get|Post|Put|Delete|Patch|Request)Mapping\s*(?:\(\s*"([^"]*)")?`).FindStringSubmatch(line); m != nil {
					want := joinRoute(prefix, m[2])
					method, lineNo := nextJavaMethod(lines, i+1)
					if routeMatches(lang, endpoint, want) {
						return entry(root, file, lineNo, class, method), nil
					}
				}
			case "python":
				if m := regexp.MustCompile(`@\w+\.(?:get|post|put|delete|patch)\s*\(\s*["']([^"']*)["']`).FindStringSubmatch(line); m != nil && routeMatches(lang, endpoint, m[1]) {
					if fn, n := nextPythonFunction(lines, i+1); fn != "" {
						return entry(root, file, n, strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)), fn), nil
					}
				}
			case "go":
				m := regexp.MustCompile(`(?i)(\w+)\.(?:GET|POST|PUT|DELETE|PATCH)\s*\(\s*["']([^"']*)["']\s*,\s*(\w+)\.(\w+)`).FindStringSubmatch(line)
				if m != nil && routeMatches(lang, endpoint, ginFullPath(m[1], m[2], groups)) {
					class, handlerFile, n := findGoMethod(files, m[4])
					if class != "" {
						return entry(root, handlerFile, n, class, m[4]), nil
					}
				}
			}
			_ = trim
		}
	}
	return EntryPoint{}, fmt.Errorf("endpoint %q not found in %q for lang %q", endpoint, root, lang)
}

type groupPrefix struct{ parent, prefix string }

func ginFullPath(receiver, route string, groups map[string]groupPrefix) string {
	var prefixes []string
	seen := map[string]bool{}
	for seen[receiver] == false {
		seen[receiver] = true
		g, ok := groups[receiver]
		if !ok {
			break
		}
		prefixes = append(prefixes, strings.Trim(g.prefix, "/"))
		receiver = g.parent
	}
	for i, j := 0, len(prefixes)-1; i < j; i, j = i+1, j-1 {
		prefixes[i], prefixes[j] = prefixes[j], prefixes[i]
	}
	prefixes = append(prefixes, strings.Trim(route, "/"))
	return "/" + strings.Trim(strings.Join(prefixes, "/"), "/")
}

func FindFunction(lang, name, class, scope, root string) (EntryPoint, error) {
	ext := map[string]string{"java": ".java", "python": ".py", "go": ".go"}[lang]
	files, err := sourceFiles(root, lang)
	if err != nil {
		return EntryPoint{}, err
	}
	for _, file := range files {
		rel, _ := filepath.Rel(root, file)
		module := strings.TrimSuffix(filepath.ToSlash(rel), ext)
		module = filepath.Base(module)
		if lang == "go" {
			module = goPackageName(file, root)
		}
		if lang != "java" && scope != "" && module != scope && !strings.HasSuffix(filepath.ToSlash(rel), scope+ext) {
			continue
		}
		data, e := os.ReadFile(file)
		if e != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		currentClass, currentPackage := "", ""
		for i, line := range lines {
			if lang == "java" {
				if m := regexp.MustCompile(`^\s*package\s+([\w.]+)\s*;`).FindStringSubmatch(line); m != nil {
					currentPackage = m[1]
				}
				if m := regexp.MustCompile(`\b(?:class|interface|enum)\s+(\w+)`).FindStringSubmatch(line); m != nil {
					currentClass = m[1]
				}
			}
			if lang == "python" {
				if m := regexp.MustCompile(`^\s*class\s+(\w+)\s*[:(]`).FindStringSubmatch(line); m != nil {
					currentClass = m[1]
				}
			}
			if lang == "go" {
				if regexp.MustCompile(`^\s*func\s+(?:\([^)]*\)\s*)?` + regexp.QuoteMeta(name) + `\s*\(`).MatchString(line) {
					typ := goReceiverType(line)
					if typ == "" || scope == "" || scope == module {
						return entry(root, file, i+1, typOr(typ, module), name), nil
					}
				}
			} else if functionDeclaration(lang, name, line) {
				if lang == "python" && class != "" && currentClass != class {
					continue
				}
				if lang == "java" && (currentClass != class || (scope != "" && currentPackage != scope)) {
					continue
				}
				owner := class
				if lang == "java" {
					owner = currentClass
				}
				return entry(root, file, i+1, typOr(owner, module), name), nil
			}
		}
	}
	return EntryPoint{}, fmt.Errorf("function %q not found in %q", name, root)
}

func functionDeclaration(lang, name, line string) bool {
	quoted := regexp.QuoteMeta(name)
	pattern := `\b(?:def|func)\s+` + quoted + `\s*\(`
	if lang == "java" {
		pattern = `(?:public|private|protected|static|\s)+\s*[\w<>.?\[\]]+\s+` + quoted + `\s*\(`
	}
	return regexp.MustCompile(pattern).MatchString(line)
}

func sourceFiles(root, lang string) ([]string, error) {
	ext := map[string]string{"java": ".java", "python": ".py", "go": ".go"}[lang]
	if ext == "" {
		return nil, fmt.Errorf("unsupported language %q", lang)
	}
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() && filepath.Ext(p) == ext {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}
func entry(root, file string, line int, class, method string) EntryPoint {
	rel, _ := filepath.Rel(root, file)
	return EntryPoint{File: filepath.ToSlash(rel), Line: line, Class: class, Method: method}
}
func joinRoute(a, b string) string {
	if a == "" {
		return "/" + strings.TrimLeft(b, "/")
	}
	return "/" + strings.Trim(strings.Trim(a, "/")+"/"+strings.Trim(b, "/"), "/")
}
func routeMatches(lang, want, have string) bool {
	a, b := routeParts(want), routeParts(have)
	if len(a) == len(b) {
		return routePartsEqual(a, b, true)
	}
	if lang == "go" {
		if len(b) > len(a) {
			return routePartsEqual(a, b[len(b)-len(a):], true)
		}
		return routePartsEqual(a[len(a)-len(b):], b, true)
	}
	if len(a) > len(b) {
		return false
	}
	if len(b) == len(a) {
		return routePartsEqual(a, b, true)
	}
	wantSuffix, haveSuffix := a, b[len(b)-len(a):]
	for i := range wantSuffix {
		if wantSuffix[i] != haveSuffix[i] && !strings.HasPrefix(wantSuffix[i], "{") {
			return false
		}
	}
	return true
}

func routeParts(path string) []string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}
func routePartsEqual(a, b []string, wildcards bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] == b[i] {
			continue
		}
		if wildcards && (strings.HasPrefix(a[i], "{") || strings.HasPrefix(a[i], ":") || strings.HasPrefix(b[i], "{") || strings.HasPrefix(b[i], ":")) {
			continue
		}
		return false
	}
	return true
}
func nextJavaMethod(lines []string, from int) (string, int) {
	r := regexp.MustCompile(`(?:public|private|protected)\s+\S+\s+(\w+)\s*\(`)
	for i := from; i < len(lines); i++ {
		if m := r.FindStringSubmatch(lines[i]); m != nil {
			return m[1], i + 1
		}
	}
	return "", 0
}
func nextPythonFunction(lines []string, from int) (string, int) {
	r := regexp.MustCompile(`^\s*(?:async\s+)?def\s+(\w+)\s*\(`)
	for i := from; i < len(lines); i++ {
		if m := r.FindStringSubmatch(lines[i]); m != nil {
			return m[1], i + 1
		}
		if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(strings.TrimSpace(lines[i]), "@") {
			break
		}
	}
	return "", 0
}
func findGoMethod(files []string, name string) (string, string, int) {
	r := regexp.MustCompile(`^\s*func\s*\(\s*\w+\s+\*?(\w+)\s*\)\s+` + regexp.QuoteMeta(name) + `\s*\(`)
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for i, l := range strings.Split(string(b), "\n") {
			if m := r.FindStringSubmatch(l); m != nil {
				return m[1], f, i + 1
			}
		}
	}
	return "", "", 0
}
func goReceiverType(line string) string {
	m := regexp.MustCompile(`\(\s*\w+\s+\*?(\w+)\s*\)`).FindStringSubmatch(line)
	if m != nil {
		return m[1]
	}
	return ""
}
func typOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func goPackageName(file, root string) string {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return "main"
	}
	parent := filepath.Base(filepath.Dir(rel))
	if parent == "." || parent == string(filepath.Separator) {
		return "main"
	}
	return parent
}
