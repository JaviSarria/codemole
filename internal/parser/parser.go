// Package parser owns process orchestration and decoding for language-owned parsers.
package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type Command struct {
	Path string
	Args []string
	Env  []string
}

type Output struct{ Stdout, Stderr []byte }

// RuntimeConfig keeps language-specific process choices explicit. Overrides are
// intended for deterministic integration tests and embedding applications.
type RuntimeConfig struct {
	JavaExecutable, JavaJar              string
	PythonExecutable, PythonScript       string
	GoNormalizer, GoExecutable, GoSource string
	Overrides                            map[string]Command
}

type Result struct {
	Language  string
	Java      *JavaProgram
	Functions *FunctionEnvelope
}

func DefaultRuntimeConfig(executable, cwd, javaJar string) RuntimeConfig {
	root := locateParserRoot(cwd, executable)
	cfg := RuntimeConfig{JavaExecutable: "java", JavaJar: javaJar}
	cfg.PythonExecutable = firstExecutable("python3", "python")
	cfg.PythonScript = filepath.Join(root, "parsers", "python", "normalize.py")
	cfg.GoSource = filepath.Join(root, "parsers", "go", "normalize.go")
	for _, candidate := range []string{
		filepath.Join(filepath.Dir(executable), executableName("go-normalize")),
		filepath.Join(root, "target", "release", executableName("go-normalize")),
		filepath.Join(root, "target", "debug", executableName("go-normalize")),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			cfg.GoNormalizer = candidate
			break
		}
	}
	if cfg.GoNormalizer == "" {
		cfg.GoExecutable = "go"
	}
	return cfg
}

func firstExecutable(names ...string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return names[0]
}

func locateParserRoot(cwd, executable string) string {
	for _, start := range []string{cwd, filepath.Dir(executable)} {
		for dir := start; dir != ""; dir = filepath.Dir(dir) {
			pythonParser := exists(filepath.Join(dir, "parsers", "python", "normalize.py"))
			goParserSource := exists(filepath.Join(dir, "parsers", "go", "normalize.go"))
			goParserBinary := exists(filepath.Join(dir, executableName("go-normalize")))
			if pythonParser && (goParserSource || goParserBinary) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	return cwd
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }
func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func (c RuntimeConfig) CommandFor(lang, sourceRoot string) (Command, error) {
	if override, ok := c.Overrides[lang]; ok {
		return override, nil
	}
	switch lang {
	case "java":
		if c.JavaJar == "" {
			return Command{}, fmt.Errorf("Java parser JAR path is empty")
		}
		java := c.JavaExecutable
		if java == "" {
			java = "java"
		}
		return Command{Path: java, Args: []string{"-jar", c.JavaJar, sourceRoot}}, nil
	case "python":
		if c.PythonScript == "" {
			return Command{}, fmt.Errorf("Python normalizer script was not found")
		}
		python := c.PythonExecutable
		if python == "" {
			python = firstExecutable("python3", "python")
		}
		return Command{Path: python, Args: []string{c.PythonScript, sourceRoot}}, nil
	case "go":
		if c.GoNormalizer != "" {
			return Command{Path: c.GoNormalizer, Args: []string{sourceRoot}}, nil
		}
		if c.GoSource == "" {
			return Command{}, fmt.Errorf("Go normalizer source was not found")
		}
		goExec := c.GoExecutable
		if goExec == "" {
			goExec = "go"
		}
		return Command{Path: goExec, Args: []string{"run", c.GoSource, sourceRoot}}, nil
	default:
		return Command{}, fmt.Errorf("unsupported parser language %q", lang)
	}
}

func Dispatch(ctx context.Context, lang, sourceRoot string, cfg RuntimeConfig) (Result, Output, error) {
	command, err := cfg.CommandFor(lang, sourceRoot)
	if err != nil {
		return Result{}, Output{}, err
	}
	out, err := Run(ctx, command)
	if err != nil {
		return Result{}, out, err
	}
	switch lang {
	case "java":
		program, err := DecodeJavaProgram(out.Stdout)
		if err != nil {
			return Result{}, out, err
		}
		return Result{Language: lang, Java: &program}, out, nil
	case "python", "go":
		envelope, err := DecodeFunctionEnvelope(out.Stdout)
		if err != nil {
			return Result{}, out, err
		}
		return Result{Language: lang, Functions: &envelope}, out, nil
	default:
		return Result{}, out, fmt.Errorf("unsupported parser language %q", lang)
	}
}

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
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	ModuleID    string   `json:"module_id"`
	Kind        string   `json:"kind"`
	Extends     *string  `json:"extends"`
	Implements  []string `json:"implements"`
	Annotations []string `json:"annotations"`
}
type JavaFunction struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	ModuleID     string          `json:"module_id"`
	OwnerTypeID  *string         `json:"owner_type_id"`
	Params       []string        `json:"params"`
	ReturnType   *string         `json:"return_type"`
	Visibility   string          `json:"visibility"`
	IsEntrypoint bool            `json:"is_entrypoint"`
	Route        *string         `json:"route"`
	Annotations  []string        `json:"annotations"`
	Location     *JavaLocation   `json:"location"`
	BodyAST      json.RawMessage `json:"body_ast"`
}
type JavaLocation struct {
	File string `json:"file"`
	Line int    `json:"line"`
}
type JavaCall struct {
	ID              string   `json:"id"`
	CallerID        string   `json:"caller_id"`
	CalleeID        string   `json:"callee_id"`
	CallType        string   `json:"call_type"`
	Line            *int     `json:"line"`
	PossibleTargets []string `json:"possible_targets"`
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
	if p.Version != "1.0" {
		return JavaProgram{}, fmt.Errorf("decode Java parser output: unsupported version %q", p.Version)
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
