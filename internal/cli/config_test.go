package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDefaultsAndFunctionMode(t *testing.T) {
	cfg, err := Parse([]string{"--lang", "go", "--funcion", "GetHealth", "--modulo", "handlers"}, "/work", "/bin/codemole")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Path != "." || cfg.Output != os.TempDir() {
		t.Fatalf("defaults = path %q output %q", cfg.Path, cfg.Output)
	}
	if cfg.Mode != FunctionMode || cfg.Label != "handlers#GetHealth" {
		t.Fatalf("mode/label = %q/%q", cfg.Mode, cfg.Label)
	}
	if cfg.DB != filepath.Join("/bin", "symbols.db") || cfg.JavaParser != filepath.Join("/bin", "java-parser.jar") {
		t.Fatalf("executable defaults = %q, %q", cfg.DB, cfg.JavaParser)
	}
}

func TestParseRejectsInvalidModeAndLanguageArguments(t *testing.T) {
	cases := [][]string{
		{"--lang", "java"},
		{"--lang", "java", "--endpoint", "/x", "--funcion", "f"},
		{"--lang", "java", "--funcion", "f", "--clase", "C"},
		{"--lang", "go", "--funcion", "f", "--modulo", "m", "--clase", "C"},
		{"--lang", "ruby", "--endpoint", "/x"},
	}
	for _, args := range cases {
		if _, err := Parse(args, "/work", "/bin/codemole"); err == nil {
			t.Errorf("Parse(%q) unexpectedly succeeded", args)
		}
	}
}

func TestOutputSlugMatchesRustContract(t *testing.T) {
	if got, want := OutputSlug("/api/{id}.json"), "api_id_json"; got != want {
		t.Fatalf("OutputSlug() = %q, want %q", got, want)
	}
}
