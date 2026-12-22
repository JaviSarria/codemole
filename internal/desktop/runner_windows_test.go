//go:build windows

package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectRunnerPrefersSiblingAndFallsBackToGoModule(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(binDir, "codemole-desktop.exe")
	bin, dir, err := detectRunner(executable)
	if err != nil || bin != "go" || dir != root {
		t.Fatalf("source fallback = (%q, %q, %v)", bin, dir, err)
	}
	sibling := filepath.Join(binDir, "codemole.exe")
	if err := os.WriteFile(sibling, []byte("stub"), 0600); err != nil {
		t.Fatal(err)
	}
	bin, dir, err = detectRunner(executable)
	if err != nil || bin != sibling || dir != "" {
		t.Fatalf("sibling = (%q, %q, %v)", bin, dir, err)
	}
}
