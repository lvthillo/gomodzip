// Package pack creates Go module proxy compatible zip archives from a local module directory.
package pack

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	if err := removeStaleArtifacts(out, opts.Triplet); err != nil {
		return err
	}

	tmp, err := os.CreateTemp("", "gomodzip-*.zip")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if err := zip.CreateFromDir(tmp, mod, dir); err != nil {
		tmp.Close()
		return fmt.Errorf("create zip: %w", err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		tmp.Close()
		return fmt.Errorf("seek temp: %w", err)
	}

	dst, err := os.Create(out)
	if err != nil {
		tmp.Close()
		return fmt.Errorf("create output: %w", err)
	}
	if _, err := io.Copy(dst, tmp); err != nil {
		tmp.Close()
		dst.Close()
		os.Remove(out)
		return fmt.Errorf("write output: %w", err)
	}
	tmp.Close()
	if err := dst.Close(); err != nil {
		return fmt.Errorf("close output: %w", err)
	}

	if opts.Triplet {
		if err := writeTriplet(dir, out, opts.Version); err != nil {
			return err
		}
	}
	return nil
}

func removeStaleArtifacts(out string, triplet bool) error {
	paths := []string{out}
	if triplet {
		base := strings.TrimSuffix(out, filepath.Ext(out))
		paths = append(paths, base+".mod", base+".info")
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove stale %s: %w", p, err)
		}
	}
	return nil
}

func writeTriplet(srcDir, zipPath, version string) error {
	base := strings.TrimSuffix(zipPath, filepath.Ext(zipPath))

	modSrc, err := os.ReadFile(filepath.Join(srcDir, "go.mod"))
	if err != nil {
		return fmt.Errorf("read go.mod for triplet: %w", err)
	}
	if err := os.WriteFile(base+".mod", modSrc, 0o644); err != nil {
		return fmt.Errorf("write .mod: %w", err)
	}

	info := struct {
		Version string    `json:"Version"`
		Time    time.Time `json:"Time"`
	}{Version: version, Time: time.Now().UTC()}
	infoBytes, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("marshal .info: %w", err)
	}
	if err := os.WriteFile(base+".info", infoBytes, 0o644); err != nil {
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
