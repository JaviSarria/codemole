// Package parser owns process orchestration and decoding for language-owned parsers.
package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
)

type Command struct {
	Path string
	Args []string
	Env  []string
}

type Output struct{ Stdout, Stderr []byte }

func Run(ctx context.Context, c Command) (Output, error) {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	if c.Env != nil {
		cmd.Env = append(cmd.Environ(), c.Env...)
	}
	var out Output
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out = Output{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err != nil {
		return out, fmt.Errorf("run parser %q: %w (stderr: %s)", c.Path, err, bytes.TrimSpace(out.Stderr))
	}
	return out, nil
}

type JavaProgram struct {
	Version   string           `json:"version"`
	Language  string           `json:"language"`
	Modules   []map[string]any `json:"modules"`
	Types     []JavaType       `json:"types"`
	Functions []JavaFunction   `json:"functions"`
	Calls     []JavaCall       `json:"calls"`
	CFGs      []JavaCFG        `json:"cfgs"`
}
type JavaType struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Implements []string `json:"implements"`
}
type JavaFunction struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	OwnerTypeID *string         `json:"owner_type_id"`
	ReturnType  *string         `json:"return_type"`
	BodyAST     json.RawMessage `json:"body_ast"`
}
type JavaCall struct {
	ID       string `json:"id"`
	CallerID string `json:"caller_id"`
	CalleeID string `json:"callee_id"`
	CallType string `json:"call_type"`
	Line     *int   `json:"line"`
}
type JavaCFG struct {
	FunctionID string      `json:"function_id"`
	EntryBlock string      `json:"entry_block"`
	ExitBlock  string      `json:"exit_block"`
	Blocks     []JavaBlock `json:"blocks"`
}
type JavaBlock struct {
	ID         string          `json:"id"`
	Statements []JavaStatement `json:"statements"`
	Edges      []JavaEdge      `json:"edges"`
}
type JavaStatement struct {
	Kind       string  `json:"kind"`
	CallID     *string `json:"call_id"`
	Expression *string `json:"expression"`
}
type JavaEdge struct {
	To   string `json:"to"`
	Type string `json:"type"`
}

func DecodeJavaProgram(data []byte) (JavaProgram, error) {
	var p JavaProgram
	if err := decodeOne(data, &p); err != nil {
		return JavaProgram{}, fmt.Errorf("decode Java parser output: %w", err)
	}
	if p.Language != "java" {
		return JavaProgram{}, fmt.Errorf("decode Java parser output: language must be java, got %q", p.Language)
	}
	return p, nil
}

func ParseJava(ctx context.Context, c Command, sourceRoot string) (JavaProgram, Output, error) {
	c.Args = append(append([]string(nil), c.Args...), sourceRoot)
	out, err := Run(ctx, c)
	if err != nil {
		return JavaProgram{}, out, err
	}
	program, err := DecodeJavaProgram(out.Stdout)
	return program, out, err
}

type FunctionEnvelope struct {
	Functions []NormalizedFunction `json:"functions"`
}
type NormalizedFunction struct {
	File    string          `json:"file"`
	Name    string          `json:"name"`
	Line    int             `json:"line"`
	BodyAST json.RawMessage `json:"body_ast"`
}

func DecodeFunctionEnvelope(data []byte) (FunctionEnvelope, error) {
	var envelope FunctionEnvelope
	if err := decodeOne(data, &envelope); err != nil {
		return FunctionEnvelope{}, fmt.Errorf("decode function parser output: %w", err)
	}
	if envelope.Functions == nil {
		return FunctionEnvelope{}, fmt.Errorf("decode function parser output: missing functions array")
	}
	for i, f := range envelope.Functions {
		if f.File == "" || f.Name == "" || f.Line < 1 || len(f.BodyAST) == 0 || bytes.Equal(bytes.TrimSpace(f.BodyAST), []byte("null")) {
			return FunctionEnvelope{}, fmt.Errorf("decode function parser output: function %d is missing file, name, positive line, or body_ast", i)
		}
	}
	return envelope, nil
}

func Normalize(ctx context.Context, c Command, sourceRoot string) (FunctionEnvelope, Output, error) {
	c.Args = append(append([]string(nil), c.Args...), sourceRoot)
	out, err := Run(ctx, c)
	if err != nil {
		return FunctionEnvelope{}, out, err
	}
	envelope, err := DecodeFunctionEnvelope(out.Stdout)
	return envelope, out, err
}

func decodeOne(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if err := d.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}
