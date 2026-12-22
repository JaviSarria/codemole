package parser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeJavaProgramPreservesStructuredOutput(t *testing.T) {
	got, err := DecodeJavaProgram([]byte(`{"version":"1.0","language":"java","types":[{"id":"t1","name":"Worker","module_id":"m1","kind":"class","implements":[],"annotations":["Service"]}],"functions":[{"id":"f1","name":"run","module_id":"m1","owner_type_id":"t1","params":["String"],"return_type":"void","visibility":"public","is_entrypoint":true,"route":"/run","annotations":["GetMapping"],"location":{"file":"Worker.java","line":4},"body_ast":{"kind":"block","body":[]}}],"calls":[{"id":"c1","caller_id":"f1","callee_id":"f2","call_type":"Direct","line":8,"possible_targets":["f2"]}],"cfgs":[{"function_id":"f1","entry_block":"b1","exit_block":"b2","blocks":[{"id":"b1","statements":[{"kind":"call","call_id":"c1"}],"edges":[{"to":"b2","type":"normal"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "1.0" || got.Language != "java" || len(got.Functions) != 1 || got.Functions[0].Name != "run" || got.Functions[0].Params[0] != "String" || got.Functions[0].Location.Line != 4 || len(got.Calls) != 1 || got.Calls[0].PossibleTargets[0] != "f2" || len(got.CFGs) != 1 || len(got.CFGs[0].Blocks[0].Statements) != 1 {
		t.Fatalf("structured Java output was not preserved: %+v", got)
	}
}

func TestDecodeFunctionEnvelope(t *testing.T) {
	got, err := DecodeFunctionEnvelope([]byte(`{"functions":[{"file":"pkg/a.py","name":"work","line":12,"body_ast":{"kind":"block","body":[{"kind":"call","target":"save"}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Functions) != 1 || got.Functions[0].File != "pkg/a.py" || got.Functions[0].Name != "work" || got.Functions[0].Line != 12 || len(got.Functions[0].BodyAST) == 0 {
		t.Fatalf("function envelope was not preserved: %+v", got)
	}
}

func TestDecodeJavaProgramRejectsUnsupportedSchemaVersion(t *testing.T) {
	if _, err := DecodeJavaProgram([]byte(`{"version":"2.0","language":"java"}`)); err == nil {
		t.Fatal("expected unsupported Java parser schema version to be rejected")
	}
}

func TestRunCapturesStreamsAndRejectsExitAndInvalidJSON(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, script string
		wantErr      bool
	}{
		{"success with stderr warning", `{"functions":[]}`, false},
		{"process failure", `exit:7`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Run(ctx, Command{Path: os.Args[0], Args: []string{"-test.run=TestParserCommandHelper"}, Env: []string{"CODEMOLE_PARSER_HELPER=" + tc.script}})
			if tc.wantErr && err == nil {
				t.Fatal("expected command error")
			}
			if tc.name == "process failure" && (!strings.Contains(err.Error(), "stderr: parser failed") || !strings.Contains(string(out.Stderr), "parser failed")) {
				t.Fatalf("process failure must retain stderr: output=%+v error=%v", out, err)
			}
			if !tc.wantErr && err != nil {
				t.Fatal(err)
			}
			if !tc.wantErr && (!strings.Contains(string(out.Stdout), `"functions"`) || !strings.Contains(string(out.Stderr), "warning")) {
				t.Fatalf("streams not captured: %+v", out)
			}
		})
	}
	malformed, err := Run(ctx, Command{Path: os.Args[0], Args: []string{"-test.run=TestParserCommandHelper"}, Env: []string{"CODEMOLE_PARSER_HELPER={broken"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeFunctionEnvelope(malformed.Stdout); err == nil {
		t.Fatal("expected malformed JSON to be rejected")
	}
}

func TestRunReportsMissingExecutable(t *testing.T) {
	_, err := Run(context.Background(), Command{Path: "missing-parser-executable-codemole"})
	if err == nil || !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("expected executable lookup error, got %v", err)
	}
}

func TestCommandForBuildsLanguageOwnedInvocations(t *testing.T) {
	cases := []struct {
		name     string
		config   RuntimeConfig
		lang     string
		wantPath string
		wantArgs []string
	}{
		{"Java JAR", RuntimeConfig{JavaExecutable: "java", JavaJar: "parser.jar"}, "java", "java", []string{"-jar", "parser.jar", "source"}},
		{"Python normalizer", RuntimeConfig{PythonExecutable: "python3", PythonScript: "normalize.py"}, "python", "python3", []string{"normalize.py", "source"}},
		{"built Go normalizer", RuntimeConfig{GoNormalizer: "go-normalize"}, "go", "go-normalize", []string{"source"}},
		{"Go source fallback", RuntimeConfig{GoExecutable: "go", GoSource: "normalize.go"}, "go", "go", []string{"run", "normalize.go", "source"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.config.CommandFor(tc.lang, "source")
			if err != nil {
				t.Fatal(err)
			}
			if got.Path != tc.wantPath || !reflect.DeepEqual(got.Args, tc.wantArgs) {
				t.Fatalf("CommandFor() = %#v, want path %q args %#v", got, tc.wantPath, tc.wantArgs)
			}
		})
	}
}

func TestDefaultRuntimeConfigFindsPackagedParserPayload(t *testing.T) {
	packageRoot := t.TempDir()
	parserDir := filepath.Join(packageRoot, "parsers")
	if err := os.MkdirAll(filepath.Join(parserDir, "python"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parserDir, "python", "normalize.py"), []byte("# packaged parser"), 0o600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(packageRoot, executableName("codemole"))
	if err := os.WriteFile(executable, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	goNormalizer := filepath.Join(packageRoot, executableName("go-normalize"))
	if err := os.WriteFile(goNormalizer, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultRuntimeConfig(executable, t.TempDir(), "")
	if cfg.PythonScript != filepath.Join(parserDir, "python", "normalize.py") {
		t.Fatalf("Python script path = %q, want packaged path", cfg.PythonScript)
	}
	if cfg.GoNormalizer != goNormalizer {
		t.Fatalf("Go normalizer = %q, want packaged binary %q", cfg.GoNormalizer, goNormalizer)
	}
}

func TestParserCommandHelper(t *testing.T) {
	if script := os.Getenv("CODEMOLE_PARSER_HELPER"); script != "" {
		if strings.HasPrefix(script, "exit:") {
			fmt.Fprint(os.Stderr, "parser failed\n")
			os.Exit(7)
		}
		fmt.Print(script)
		if script == `{"functions":[]}` {
			fmt.Fprint(os.Stderr, "warning\n")
		}
		os.Exit(0)
	}
}
