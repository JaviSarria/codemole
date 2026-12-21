package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNormalizerCompatibilityFixture(t *testing.T) {
	root := "testdata/compat"
	cmd := exec.Command("go", "run", "normalize.go", root)
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("run Go normalizer: %v", err)
	}
	want, err := filepath.Abs("testdata/compat.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	wantBytes, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("read compatibility baseline: %v", err)
	}
	if !bytes.Equal(got, wantBytes) {
		t.Fatalf("normalizer output differs from baseline\n--- got ---\n%s\n--- want ---\n%s", got, wantBytes)
	}
}
