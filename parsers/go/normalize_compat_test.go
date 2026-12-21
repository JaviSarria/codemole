package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNormalizerCompatibilityFixture(t *testing.T) {
	fixtureDir := filepath.Join("testdata", "compat")
	cmd := exec.Command("go", "run", "normalize.go", fixtureDir)
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("run Go normalizer: %v", err)
	}
	wantBytes, err := os.ReadFile(filepath.Join("testdata", "compat.golden.json"))
	if err != nil {
		t.Fatalf("read compatibility baseline: %v", err)
	}
	if !bytes.Equal(got, wantBytes) {
		t.Fatalf("normalizer output differs from baseline\n--- got ---\n%s\n--- want ---\n%s", got, wantBytes)
	}
}
