// Package pack creates Go module proxy compatible zip archives from a local module directory.
package pack

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

type Options struct {
	Dir     string
	Version string
	Output  string
	// Triplet, when true, also emits <version>.mod and <version>.info next to the zip,
	// matching the layout of a Go module proxy's @v/ directory.
	Triplet bool
}

func Pack(opts Options) error {
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}

	modPath, err := readModulePath(dir)
	if err != nil {
		return fmt.Errorf("read go.mod: %w", err)
	}

	mod := module.Version{Path: modPath, Version: opts.Version}
	if err := module.Check(mod.Path, mod.Version); err != nil {
		return fmt.Errorf("invalid module version: %w", err)
	}

	out := opts.Output
	if out == "" {
		out = filepath.Join(dir, opts.Version+".zip")
	}

	// Remove prior-run artifacts before walking dir, otherwise stale
	// <version>.zip/.mod/.info inside dir get embedded into the new archive.
	if err := removeStaleArtifacts(dir, out, opts.Version, opts.Triplet); err != nil {
		return err
	}

	// Build into a temp file outside dir, then copy into place. Writing the
	// archive directly to a destination inside dir (the default output path)
	// would walk the half-written output into the archive itself.
	tmp, err := os.CreateTemp("", "gomodzip-*.zip")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	defer tmp.Close()

	if err := zip.CreateFromDir(tmp, mod, dir); err != nil {
		return fmt.Errorf("create zip: %w", err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek temp: %w", err)
	}

	dst, err := os.Create(out)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	if _, err := io.Copy(dst, tmp); err != nil {
		dst.Close()
		os.Remove(out)
		return fmt.Errorf("write output: %w", err)
	}
	if err := dst.Close(); err != nil {
		os.Remove(out)
		return fmt.Errorf("close output: %w", err)
	}

	if opts.Triplet {
		if err := writeTriplet(dir, out, opts.Version); err != nil {
			// Keep Pack all-or-nothing: drop the zip we just wrote.
			os.Remove(out)
			return err
		}
	}
	return nil
}

// tripletSiblings returns the proxy-canonical <version>.mod / <version>.info
// paths that accompany zipPath. They are named after the module version (what
// a file-based GOPROXY requires), not after the zip's filename, and live in the
// zip's directory.
func tripletSiblings(zipPath, version string) (modPath, infoPath string) {
	outDir := filepath.Dir(zipPath)
	return filepath.Join(outDir, version+".mod"), filepath.Join(outDir, version+".info")
}

func removeStaleArtifacts(dir, out, version string, triplet bool) error {
	seen := map[string]struct{}{}
	add := func(p string) { seen[p] = struct{}{} }

	add(out)
	if triplet {
		modPath, infoPath := tripletSiblings(out, version)
		add(modPath)
		add(infoPath)
	}

	// zip.CreateFromDir walks dir, so any default-named <version>.* artifacts
	// left inside dir from a PRIOR run would be embedded into the new archive.
	// Whether they exist depends on a prior run, not the current run's flags,
	// so clean all three unconditionally. (Paths overlap with out in the
	// default-output case; the map dedupes them.)
	inDir := filepath.Join(dir, version)
	add(inDir + ".zip")
	add(inDir + ".mod")
	add(inDir + ".info")

	for p := range seen {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove stale %s: %w", p, err)
		}
	}
	return nil
}

func writeTriplet(srcDir, zipPath, version string) error {
	modPath, infoPath := tripletSiblings(zipPath, version)

	modSrc, err := os.ReadFile(filepath.Join(srcDir, "go.mod"))
	if err != nil {
		return fmt.Errorf("read go.mod for triplet: %w", err)
	}

	info := struct {
		Version string    `json:"Version"`
		Time    time.Time `json:"Time"`
	}{Version: version, Time: time.Now().UTC()}
	infoBytes, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("marshal .info: %w", err)
	}

	// Both payloads are ready before we touch disk, so a marshal failure leaves
	// nothing to undo. The only rollback we need is dropping the .mod if the
	// subsequent .info write fails, keeping the triplet all-or-nothing.
	if err := os.WriteFile(modPath, modSrc, 0o644); err != nil {
		return fmt.Errorf("write .mod: %w", err)
	}
	if err := os.WriteFile(infoPath, infoBytes, 0o644); err != nil {
		os.Remove(modPath)
		return fmt.Errorf("write .info: %w", err)
	}
	return nil
}

func readModulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	path := modfile.ModulePath(data)
	if path == "" {
		return "", fmt.Errorf("module path not found in go.mod")
	}
	return path, nil
}
