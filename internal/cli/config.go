package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/JaviSarria/codemole/internal/finder"
)

type Mode string

const (
	EndpointMode Mode = "endpoint"
	FunctionMode Mode = "function"
)

const Usage = `Usage: codemole --lang <java|python|go> (--endpoint PATH | --funcion NAME) [options]

Options:
  --lang LANG        Language/framework: java, python, or go
  --endpoint PATH    Trace an HTTP endpoint (endpoint mode)
  --funcion NAME     Trace a named function/method (function mode)
  --clase NAME       Class name (Java/Python function mode)
  --paquete NAME     Java package (Java function mode)
  --modulo NAME      Python module or Go module (function mode)
  --path DIR         Source root (default .)
  --output DIR       Base output directory (default OS temp directory)
  --db FILE          Skip-symbol database (default executable sibling)
  --java-parser FILE Java parser JAR (default executable sibling)
`

type Config struct {
	Lang, Endpoint, Function, Class, Package, Module string
	Path, Output, DB, JavaParser                     string
	Mode                                             Mode
	Label                                            string
}

// Parse implements the application CLI contract without terminating the process.
func Parse(args []string, cwd, executable string) (Config, error) {
	var c Config
	f := flag.NewFlagSet("codemole", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&c.Lang, "lang", "", "Language / framework: java | python | go")
	f.StringVar(&c.Endpoint, "endpoint", "", "HTTP endpoint to trace")
	f.StringVar(&c.Function, "funcion", "", "Function/method name to trace")
	f.StringVar(&c.Class, "clase", "", "Class name")
	f.StringVar(&c.Package, "paquete", "", "Package name")
	f.StringVar(&c.Module, "modulo", "", "Module name")
	f.StringVar(&c.Path, "path", ".", "Source root")
	f.StringVar(&c.Output, "output", os.TempDir(), "Base output directory")
	dir := filepath.Dir(executable)
	f.StringVar(&c.DB, "db", filepath.Join(dir, "symbols.db"), "Skip-symbol database")
	f.StringVar(&c.JavaParser, "java-parser", filepath.Join(dir, "java-parser.jar"), "Java parser JAR")
	if err := f.Parse(args); err != nil {
		return Config{}, err
	}
	if f.NArg() != 0 {
		return Config{}, fmt.Errorf("unexpected positional arguments: %s", strings.Join(f.Args(), " "))
	}
	if cwd == "" {
		return Config{}, errors.New("working directory is required")
	}
	if c.Lang != "java" && c.Lang != "python" && c.Lang != "go" {
		return Config{}, fmt.Errorf("invalid --lang %q: expected java, python, or go", c.Lang)
	}
	if (c.Endpoint == "") == (c.Function == "") {
		return Config{}, errors.New("exactly one of --endpoint or --funcion is required")
	}
	if c.Endpoint != "" {
		if c.Class != "" || c.Package != "" || c.Module != "" {
			return Config{}, errors.New("--endpoint cannot be combined with --clase, --paquete, or --modulo")
		}
		c.Mode, c.Label = EndpointMode, c.Endpoint
	} else {
		if c.Lang == "java" {
			if c.Class == "" {
				return Config{}, errors.New("--clase is required with --funcion for lang 'java'")
			}
			if c.Package == "" {
				return Config{}, errors.New("--paquete is required with --funcion for lang 'java'")
			}
			if c.Module != "" {
				return Config{}, errors.New("--modulo is not valid for lang 'java'; use --paquete instead")
			}
			c.Label = fmt.Sprintf("%s.%s#%s", c.Package, c.Class, c.Function)
		} else if c.Lang == "python" {
			if c.Class == "" {
				return Config{}, errors.New("--clase is required with --funcion for lang 'python'")
			}
			if c.Module == "" {
				return Config{}, errors.New("--modulo is required with --funcion for lang 'python'")
			}
			if c.Package != "" {
				return Config{}, errors.New("--paquete is not valid for lang 'python'; use --modulo instead")
			}
			c.Label = fmt.Sprintf("%s.%s#%s", c.Module, c.Class, c.Function)
		} else {
			if c.Module == "" {
				return Config{}, errors.New("--modulo is required with --funcion for lang 'go'")
			}
			if c.Class != "" {
				return Config{}, errors.New("--clase is not valid for lang 'go'")
			}
			if c.Package != "" {
				return Config{}, errors.New("--paquete is not valid for lang 'go'; use --modulo instead")
			}
			c.Label = fmt.Sprintf("%s#%s", c.Module, c.Function)
		}
		c.Mode = FunctionMode
	}
	return c, nil
}

func (c Config) OutputDir() string { return filepath.Join(c.Output, OutputSlug(c.Label)) }

func (c Config) ResolveEntry() (finder.EntryPoint, error) {
	if c.Mode == EndpointMode {
		return finder.FindEndpoint(c.Lang, c.Endpoint, c.Path)
	}
	return finder.FindFunction(c.Lang, c.Function, c.Class, firstNonEmpty(c.Package, c.Module), c.Path)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func OutputSlug(label string) string {
	s := strings.Trim(label, "/")
	s = strings.NewReplacer("/", "_", "{", "", "}", "", ".", "_").Replace(s)
	return s
}
