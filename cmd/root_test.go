package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func writeModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/foo\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// resetFlags clears the package-level flag state, which persists across
// rootCmd.Execute() calls within the same process.
func resetFlags() {
	output = ""
	triplet = false
}

func TestRootCmdPacksWithFlags(t *testing.T) {
	dir := writeModule(t)
	out := filepath.Join(t.TempDir(), "v1.0.0.zip")

	resetFlags()
	rootCmd.SetArgs([]string{"v1.0.0", dir, "-o", out, "-t"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	outDir := filepath.Dir(out)
	for _, p := range []string{
		out,
		filepath.Join(outDir, "v1.0.0.mod"),
		filepath.Join(outDir, "v1.0.0.info"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected %s: %v", p, err)
		}
	}
}

func TestRootCmdDefaultsDirToCurrent(t *testing.T) {
	dir := writeModule(t)
	out := filepath.Join(t.TempDir(), "v1.0.0.zip")

	resetFlags()
	// Only a version arg: dir must default to ".". Run with cwd = the module.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)

	rootCmd.SetArgs([]string{"v1.0.0", "-o", out})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("expected %s: %v", out, err)
	}
}

func TestRootCmdInvalidVersionErrors(t *testing.T) {
	dir := writeModule(t)

	resetFlags()
	rootCmd.SetArgs([]string{"not-a-version", dir})
	if err := rootCmd.Execute(); err == nil {
		t.Fatal("expected error for invalid version, got nil")
	}
}

func TestRootCmdRequiresVersionArg(t *testing.T) {
	resetFlags()
	rootCmd.SetArgs([]string{})
	if err := rootCmd.Execute(); err == nil {
		t.Fatal("expected error when no version arg given, got nil")
	}
}
