package parser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDecodeJavaProgramPreservesStructuredOutput(t *testing.T) {
	got, err := DecodeJavaProgram([]byte(`{"version":"1.0","language":"java","types":[{"id":"t1","name":"Worker"}],"functions":[{"id":"f1","name":"run","owner_type_id":"t1","body_ast":{"kind":"block","body":[]}}],"calls":[{"id":"c1","caller_id":"f1","callee_id":"f2","line":8}],"cfgs":[{"function_id":"f1","entry_block":"b1","exit_block":"b2","blocks":[{"id":"b1","statements":[{"kind":"call","call_id":"c1"}],"edges":[{"to":"b2","type":"normal"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "1.0" || got.Language != "java" || len(got.Functions) != 1 || got.Functions[0].Name != "run" || len(got.Calls) != 1 || len(got.CFGs) != 1 || len(got.CFGs[0].Blocks[0].Statements) != 1 {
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
