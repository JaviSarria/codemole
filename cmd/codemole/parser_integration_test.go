package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	database "github.com/JaviSarria/codemole/internal/db"
	"github.com/JaviSarria/codemole/internal/parser"
)

func TestApplicationDispatchesParsersAndRetainsTheirResults(t *testing.T) {
	useMissingGraphviz(t)
	cases := []struct {
		name, lang, file, source string
		args                     []string
		payload                  string
	}{
		{
			name: "java", lang: "java", file: "Worker.java",
			source:  "package sample; class Worker { void work() {} }",
			args:    []string{"--lang", "java", "--funcion", "work", "--clase", "Worker", "--paquete", "sample"},
			payload: `{"version":"1.0","language":"java","types":[{"id":"t1","name":"Worker","module_id":"m1","kind":"class","implements":[],"annotations":["Service"]}],"functions":[{"id":"f1","name":"work","module_id":"m1","owner_type_id":"t1","params":["String"],"return_type":"void","visibility":"public","is_entrypoint":true,"route":"/work","annotations":["GetMapping"],"location":{"file":"Worker.java","line":4},"body_ast":{"kind":"block","body":[]}}],"calls":[{"id":"c1","caller_id":"f1","callee_id":"f2","call_type":"Direct","line":8,"possible_targets":["f2"]}],"cfgs":[{"function_id":"f1","entry_block":"b1","exit_block":"b2","blocks":[{"id":"b1","statements":[{"kind":"call","call_id":"c1"}],"edges":[{"to":"b2","type":"normal"}]}]}]}`,
		},
		{
			name: "python", lang: "python", file: "services.py",
			source:  "class Worker:\n    def work(self):\n        save()\n",
			args:    []string{"--lang", "python", "--funcion", "work", "--clase", "Worker", "--modulo", "services"},
			payload: `{"functions":[{"file":"services.py","name":"work","line":2,"body_ast":{"kind":"block","body":[{"kind":"call","target":"save"}]}}]}`,
		},
		{
			name: "go", lang: "go", file: filepath.Join("sample", "worker.go"),
			source:  "package sample\nfunc work() { save() }\nfunc save() {}\n",
			args:    []string{"--lang", "go", "--funcion", "work", "--modulo", "sample"},
			payload: `{"functions":[{"file":"worker.go","name":"work","line":2,"body_ast":{"kind":"block","body":[{"kind":"call","target":"save"}]}}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			args := append(append([]string{}, tc.args...), "--path", root)
			result, err := runApplication(args, fakeParserRuntime(tc.lang, tc.payload, "parser warning"))
			if err != nil {
				t.Fatal(err)
			}
			if result.Graph.Parser.Language != tc.lang {
				t.Fatalf("parser result language = %q", result.Graph.Parser.Language)
			}
			if !strings.Contains(string(result.ParserOutput.Stderr), "parser warning") {
				t.Fatalf("stderr was not retained: %q", result.ParserOutput.Stderr)
			}
			if tc.lang == "java" {
				p := result.Graph.Parser.Java
				if p == nil || len(p.Functions) != 1 || p.Functions[0].Name != "work" || p.Functions[0].Params[0] != "String" || p.Functions[0].Location.Line != 4 || len(p.Calls) != 1 || p.Calls[0].PossibleTargets[0] != "f2" || len(p.CFGs) != 1 || len(p.CFGs[0].Blocks[0].Statements) != 1 {
					t.Fatalf("Java structured result was not retained: %+v", p)
				}
			} else {
				p := result.Graph.Parser.Functions
				if p == nil || len(p.Functions) != 1 || p.Functions[0].Name != "work" || len(p.Functions[0].BodyAST) == 0 {
					t.Fatalf("normalized result was not retained: %+v", p)
				}
			}
		})
	}
}

func TestApplicationReportsParserProcessAndJSONFailures(t *testing.T) {
	useMissingGraphviz(t)
	for _, tc := range []struct {
		name, response string
		exit           int
		want           string
	}{
		{name: "process failure", response: "parser failed", exit: 9, want: "parser failed"},
		{name: "malformed JSON", response: "{broken", want: "decode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "services.py"), []byte("class Service:\n    def work(self):\n        pass\n"), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"--lang", "python", "--funcion", "work", "--clase", "Service", "--modulo", "services", "--path", root}
			_, err := runApplication(args, fakeParserRuntimeWithExit("python", tc.response, tc.exit, tc.response))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("runApplication error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestCommandPathForwardsDiagnosticsWithoutPrintingParserJSON(t *testing.T) {
	useMissingGraphviz(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "services.py"), []byte("class Service:\n    def work(self):\n        pass\n"), 0600); err != nil {
		t.Fatal(err)
	}
	response := `{"functions":[{"file":"services.py","name":"work","line":2,"body_ast":{"kind":"block","body":[]}}]}`
	var stdout, stderr strings.Builder
	args := []string{"--lang", "python", "--funcion", "work", "--clase", "Service", "--modulo", "services", "--path", root}
	if code := runWithParserConfig(args, &stdout, &stderr, fakeParserRuntime("python", response, "normalizer warning\n")); code != 0 {
		t.Fatalf("run status=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "normalizer warning") {
		t.Fatalf("parser diagnostics were not forwarded: %q", stderr.String())
	}
	if strings.Contains(stdout.String(), `"functions"`) {
		t.Fatalf("parser JSON leaked to user output: %q", stdout.String())
	}
}

func TestApplicationLoadsConfiguredDatabaseSymbolsIntoTraversal(t *testing.T) {
	useMissingGraphviz(t)
	root, dbPath := t.TempDir(), filepath.Join(t.TempDir(), "nested", "symbols.db")
	source := "package sample\nfunc Handle() { CustomSkip() }\nfunc CustomSkip() {}\n"
	file := filepath.Join(root, "sample.go")
	if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	symbolDB, err := database.Init(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := symbolDB.Exec(`INSERT INTO skip_symbols(language_id,category_id,symbol) SELECT l.id,c.id,'CustomSkip' FROM languages l,skip_categories c WHERE l.name='go' AND c.name='keywords'`); err != nil {
		t.Fatal(err)
	}
	if err := symbolDB.Close(); err != nil {
		t.Fatal(err)
	}
	args := []string{"--lang", "go", "--funcion", "Handle", "--modulo", "sample", "--path", root, "--db", dbPath}
	result, err := runApplication(args, fakeParserRuntime("go", `{"functions":[{"file":"sample.go","name":"Handle","line":2,"body_ast":{"kind":"block","body":[]}}]}`, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Graph.Nodes) != 1 || len(result.Graph.Edges) != 0 {
		t.Fatalf("configured skip symbol did not affect traversal: %+v", result.Graph)
	}
}

func TestApplicationWithAvailableRealParsers(t *testing.T) {
	useMissingGraphviz(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Clean(filepath.Join(cwd, "..", ".."))
	pythonScript := filepath.Join(repo, "parsers", "python", "normalize.py")
	goSource := filepath.Join(repo, "parsers", "go", "normalize.go")
	javaJar := filepath.Join(repo, "parsers", "java", "target", "java-parser.jar")
	cases := []struct {
		lang, file, source string
		args               []string
		runtime            parser.RuntimeConfig
		required           []string
	}{
		{"java", "Worker.java", "package sample; class Worker { void work() { save(); } void save() {} }", []string{"--lang", "java", "--funcion", "work", "--clase", "Worker", "--paquete", "sample"}, parser.RuntimeConfig{JavaJar: javaJar}, []string{"java", javaJar}},
		{"python", "services.py", "class Service:\n    def work(self):\n        save()\n    def save(self):\n        pass\n", []string{"--lang", "python", "--funcion", "work", "--clase", "Service", "--modulo", "services"}, parser.RuntimeConfig{PythonScript: pythonScript}, []string{"python3"}},
		{"go", filepath.Join("sample", "worker.go"), "package sample\nfunc work() { save() }\nfunc save() {}\n", []string{"--lang", "go", "--funcion", "work", "--modulo", "sample"}, parser.RuntimeConfig{GoSource: goSource}, []string{"go"}},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			if tc.lang == "python" {
				if _, err := exec.LookPath("python3"); err != nil {
					if _, fallbackErr := exec.LookPath("python"); fallbackErr != nil {
						t.Skip("Python is not installed")
					}
				}
			}
			for _, executable := range tc.required {
				if _, err := exec.LookPath(executable); err != nil {
					t.Skipf("%s is not installed", executable)
				}
			}
			if tc.lang == "java" {
				if _, err := os.Stat(javaJar); err != nil {
					t.Skip("Java parser JAR is unavailable")
				}
			}
			root := t.TempDir()
			file := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			args := append(append([]string{}, tc.args...), "--path", root)
			result, err := runApplication(args, tc.runtime)
			if err != nil {
				t.Fatal(err)
			}
			if result.Graph.Parser.Language != tc.lang {
				t.Fatalf("real parser result language = %q", result.Graph.Parser.Language)
			}
		})
	}
}

func TestParserProcessHelper(t *testing.T) {
	if response := os.Getenv("CODEMOLE_FAKE_PARSER_JSON"); response != "" {
		fmt.Print(response)
		if stderr := os.Getenv("CODEMOLE_FAKE_PARSER_STDERR"); stderr != "" {
			fmt.Fprint(os.Stderr, stderr)
		}
		if exit := os.Getenv("CODEMOLE_FAKE_PARSER_EXIT"); exit != "" {
			code := 0
			_, _ = fmt.Sscanf(exit, "%d", &code)
			os.Exit(code)
		}
		os.Exit(0)
	}
}

func fakeParserRuntime(lang, response, stderr string) parser.RuntimeConfig {
	return fakeParserRuntimeWithExit(lang, response, 0, stderr)
}

func fakeParserForEntry(lang, name string) parser.RuntimeConfig {
	if lang == "java" {
		return fakeParserRuntime(lang, fmt.Sprintf(`{"version":"1.0","language":"java","functions":[{"id":"f1","name":%q,"owner_type_id":"t1","body_ast":{"kind":"block","body":[]}}],"calls":[],"cfgs":[]}`, name), "")
	}
	return fakeParserRuntime(lang, fmt.Sprintf(`{"functions":[{"file":"fixture","name":%q,"line":1,"body_ast":{"kind":"block","body":[]}}]}`, name), "")
}

func fakeParserRuntimeWithExit(lang, response string, exit int, stderr ...string) parser.RuntimeConfig {
	commandEnv := []string{"CODEMOLE_FAKE_PARSER_JSON=" + response, fmt.Sprintf("CODEMOLE_FAKE_PARSER_EXIT=%d", exit)}
	if len(stderr) != 0 {
		commandEnv = append(commandEnv, "CODEMOLE_FAKE_PARSER_STDERR="+stderr[0])
	}
	return parser.RuntimeConfig{Overrides: map[string]parser.Command{
		lang: {Path: os.Args[0], Args: []string{"-test.run=TestParserProcessHelper"}, Env: commandEnv},
	}}
}
