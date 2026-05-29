package pack

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/foo\n\ngo 1.22\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
	writeFile(t, filepath.Join(dir, "internal", "x.go"), "package internal\n")
	return dir
}

func zipEntries(t *testing.T, path string) []string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	names := make([]string, 0, len(r.File))
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	return names
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}

func TestPackCreatesZipWithModuleProxyLayout(t *testing.T) {
	dir := setupModule(t)
	out := filepath.Join(t.TempDir(), "out.zip")

	if err := Pack(Options{Dir: dir, Version: "v1.0.0", Output: out}); err != nil {
		t.Fatalf("Pack: %v", err)
	}

	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output zip missing: %v", err)
	}

	entries := zipEntries(t, out)
	want := []string{
		"example.com/foo@v1.0.0/go.mod",
		"example.com/foo@v1.0.0/main.go",
		"example.com/foo@v1.0.0/internal/x.go",
	}
	for _, w := range want {
		if !contains(entries, w) {
			t.Errorf("missing entry %q. got: %v", w, entries)
		}
	}
}

func TestPackRejectsInvalidVersion(t *testing.T) {
	dir := setupModule(t)
	out := filepath.Join(t.TempDir(), "out.zip")

	err := Pack(Options{Dir: dir, Version: "not-a-version", Output: out})
	if err == nil {
		t.Fatal("expected error for invalid version, got nil")
	}
}

func TestPackErrorsWhenNoGoMod(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(t.TempDir(), "out.zip")

	err := Pack(Options{Dir: dir, Version: "v1.0.0", Output: out})
	if err == nil {
		t.Fatal("expected error when go.mod missing, got nil")
	}
}

func TestPackDoesNotIncludeOwnOutputZip(t *testing.T) {
	dir := setupModule(t)

	if err := Pack(Options{Dir: dir, Version: "v1.0.0"}); err != nil {
		t.Fatalf("Pack: %v", err)
	}

	entries := zipEntries(t, filepath.Join(dir, "v1.0.0.zip"))
	for _, e := range entries {
		if filepath.Base(e) == "v1.0.0.zip" {
			t.Errorf("zip contains its own output file: %s", e)
		}
	}
}

func TestPackTripletEmitsZipModInfo(t *testing.T) {
	dir := setupModule(t)
	outDir := t.TempDir()
	out := filepath.Join(outDir, "v1.0.0.zip")

	if err := Pack(Options{Dir: dir, Version: "v1.0.0", Output: out, Triplet: true}); err != nil {
		t.Fatalf("Pack: %v", err)
	}

	for _, suffix := range []string{".zip", ".mod", ".info"} {
		p := filepath.Join(outDir, "v1.0.0"+suffix)
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected %s, missing: %v", p, err)
		}
	}

	modData, err := os.ReadFile(filepath.Join(outDir, "v1.0.0.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(modData), "module example.com/foo") {
		t.Errorf(".mod content wrong: %s", modData)
	}

	infoData, err := os.ReadFile(filepath.Join(outDir, "v1.0.0.info"))
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Version string
		Time    time.Time
	}
	if err := json.Unmarshal(infoData, &info); err != nil {
		t.Fatalf(".info not valid JSON: %v", err)
	}
	if info.Version != "v1.0.0" {
		t.Errorf(".info Version = %q, want v1.0.0", info.Version)
	}
	if info.Time.IsZero() {
		t.Errorf(".info Time is zero")
	}
}

func TestPackRerunDoesNotEmbedPriorArtifacts(t *testing.T) {
	dir := setupModule(t)

	if err := Pack(Options{Dir: dir, Version: "v1.0.0", Triplet: true}); err != nil {
		t.Fatalf("first Pack: %v", err)
	}
	if err := Pack(Options{Dir: dir, Version: "v1.0.0", Triplet: true}); err != nil {
		t.Fatalf("second Pack: %v", err)
	}

	entries := zipEntries(t, filepath.Join(dir, "v1.0.0.zip"))
	for _, e := range entries {
		base := filepath.Base(e)
		if base == "v1.0.0.zip" || base == "v1.0.0.mod" || base == "v1.0.0.info" {
			t.Errorf("zip embeds prior-run artifact: %s", e)
		}
	}
}

func TestPackTripletSiblingsNamedAfterVersionWithCustomOutput(t *testing.T) {
	dir := setupModule(t)
	outDir := t.TempDir()
	// Custom output name unrelated to the version, with a dotted stem that the
	// old filepath.Ext-based logic would mangle.
	out := filepath.Join(outDir, "my.module.bundle.zip")

	if err := Pack(Options{Dir: dir, Version: "v1.0.0", Output: out, Triplet: true}); err != nil {
		t.Fatalf("Pack: %v", err)
	}

	// The .mod/.info must use the proxy-canonical <version> base, regardless of
	// the zip's filename, so a file-based GOPROXY can resolve them.
	for _, p := range []string{
		out,
		filepath.Join(outDir, "v1.0.0.mod"),
		filepath.Join(outDir, "v1.0.0.info"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected %s, missing: %v", p, err)
		}
	}
	// The mangled names the old code produced must NOT exist.
	for _, bad := range []string{"my.module.mod", "my.module.info", "my.module.bundle.mod"} {
		if _, err := os.Stat(filepath.Join(outDir, bad)); err == nil {
			t.Errorf("unexpected mis-named sibling: %s", bad)
		}
	}
}

func TestPackDoesNotEmbedStaleArtifactsWhenOutputOutsideDir(t *testing.T) {
	// The current run's triplet flag must not influence whether stale in-dir
	// <version>.mod/.info (left by a PRIOR run) get cleaned: triplet=false is
	// the regression case, where gating the in-dir cleanup on the flag would
	// re-embed them.
	for _, triplet := range []bool{true, false} {
		name := "non-triplet-rerun"
		if triplet {
			name = "triplet"
		}
		t.Run(name, func(t *testing.T) {
			dir := setupModule(t)

			// Simulate leftovers from a prior (triplet) default-output run.
			for _, n := range []string{"v1.0.0.zip", "v1.0.0.mod", "v1.0.0.info"} {
				writeFile(t, filepath.Join(dir, n), "stale")
			}

			// Output points outside dir, so removing only the output path would
			// leave the in-dir artifacts to be walked into the archive.
			out := filepath.Join(t.TempDir(), "v1.0.0.zip")

			if err := Pack(Options{Dir: dir, Version: "v1.0.0", Output: out, Triplet: triplet}); err != nil {
				t.Fatalf("Pack: %v", err)
			}

			entries := zipEntries(t, out)
			for _, e := range entries {
				base := filepath.Base(e)
				if base == "v1.0.0.zip" || base == "v1.0.0.mod" || base == "v1.0.0.info" {
					t.Errorf("zip embeds stale in-dir artifact: %s", e)
				}
			}

			// Directly assert the in-dir stale files were removed, not merely
			// absent from the archive for some unrelated library reason.
			for _, n := range []string{"v1.0.0.mod", "v1.0.0.info"} {
				if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
					t.Errorf("stale in-dir %s not removed: stat err = %v", n, err)
				}
			}
		})
	}
}

// TestWriteTripletCleansModWhenInfoFails exercises writeTriplet's rollback
// directly: Pack can't reach it because removeStaleArtifacts pre-clears the
// sibling paths, but the cleanup branch (remove the .mod when the .info write
// fails after it) is reachable by calling writeTriplet itself. We force the
// .info write to fail by pre-creating <version>.info as a directory.
func TestWriteTripletCleansModWhenInfoFails(t *testing.T) {
	dir := setupModule(t)
	outDir := t.TempDir()
	zipPath := filepath.Join(outDir, "v1.0.0.zip")

	if err := os.Mkdir(filepath.Join(outDir, "v1.0.0.info"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := writeTriplet(dir, zipPath, "v1.0.0")
	if err == nil {
		t.Fatal("expected error when .info write fails, got nil")
	}

	// The .mod written before the failure must be cleaned up.
	if _, statErr := os.Stat(filepath.Join(outDir, "v1.0.0.mod")); !os.IsNotExist(statErr) {
		t.Errorf(".mod left behind after .info failure: stat err = %v", statErr)
	}
}

func TestPackDefaultOutputPath(t *testing.T) {
	dir := setupModule(t)

	if err := Pack(Options{Dir: dir, Version: "v1.2.3"}); err != nil {
		t.Fatalf("Pack: %v", err)
	}

	expected := filepath.Join(dir, "v1.2.3.zip")
	if _, err := os.Stat(expected); err != nil {
		t.Fatalf("default output zip missing at %s: %v", expected, err)
	}
}
