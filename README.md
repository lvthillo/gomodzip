# gomodzip

[![Go Reference](https://pkg.go.dev/badge/github.com/lvthillo/gomodzip.svg)](https://pkg.go.dev/github.com/lvthillo/gomodzip)
[![Go Report Card](https://goreportcard.com/badge/github.com/lvthillo/gomodzip)](https://goreportcard.com/report/github.com/lvthillo/gomodzip)

Pack a local Go module into a [Go module proxy](https://go.dev/ref/mod#module-proxy) compatible zip file.

The output zip conforms to the layout required by any Go module registry that accepts module zip uploads — Cloudsmith, JFrog Artifactory, custom GOPROXY servers, Athens, etc.

Thin wrapper around the official [`golang.org/x/mod/zip`](https://pkg.go.dev/golang.org/x/mod/zip) library.

## Install

```bash
go install github.com/lvthillo/gomodzip@latest
```

Or grab a release binary from [Releases](https://github.com/lvthillo/gomodzip/releases).

## Usage

```bash
gomodzip <version> [<dir>] [-o <output>]
```

From inside a Go module directory:

```bash
gomodzip v1.0.0
# -> ./v1.0.0.zip
```

Pack a module that lives elsewhere, write to a custom path:

```bash
gomodzip v1.2.3 ../some/module -o /tmp/some-module-v1.2.3.zip
```

The resulting zip uses the module-proxy layout: `<module-path>@<version>/...`.

### Triplet mode

Some registries (and any file-based GOPROXY) expect three files per version: `<version>.zip`, `<version>.mod`, `<version>.info`. Pass `-t` / `--triplet` to emit all three:

```bash
gomodzip -t v1.0.0
# -> v1.0.0.zip
# -> v1.0.0.mod  (copy of go.mod)
# -> v1.0.0.info ({"Version":"v1.0.0","Time":"..."})
```

Drop those three files into `<proxy-root>/<module-path>/@v/` and the version is immediately served.

### Version format

Versions must follow [Go module semver](https://go.dev/ref/mod#versions): `vMAJOR.MINOR.PATCH`. Major versions ≥ 2 require a matching `/vN` suffix in the module path (`go.mod`).

```bash
gomodzip v1.0.0      # ok
gomodzip v2.0.0      # error unless module path ends with /v2
gomodzip not-semver  # error
```

## Uploading to a registry

`gomodzip` only produces the zip. Upload uses the registry's own API.

### Cloudsmith

```bash
gomodzip v1.0.0
cloudsmith push go <org>/<repo> v1.0.0.zip
```

### JFrog Artifactory

```bash
gomodzip v1.0.0
curl -u "$JF_USER:$JF_PASS" \
  -T v1.0.0.zip \
  "https://<host>/artifactory/<repo>/github.com/<org>/<mod>/@v/v1.0.0.zip"
```

You also need to upload the `go.mod` (and optionally `.info`) alongside the zip — see the [Artifactory Go docs](https://jfrog.com/help/r/jfrog-artifactory-documentation/go-registry).

### Generic GOPROXY (file-based)

Drop the zip into the proxy directory structure:

```
<root>/<module-path>/@v/<version>.zip
<root>/<module-path>/@v/<version>.mod
<root>/<module-path>/@v/<version>.info
```

## What's in the zip

- All tracked source files
- `go.mod`
- Excludes (per official `x/mod/zip`): `.git`, `.bzr`, `.hg`, `.svn`, vendored deps, symlinks, special files, nested submodules

## Comparison to alternatives

| Tool | Pack | Triplet (.zip/.mod/.info) | Registry-agnostic | Maintained |
|---|---|---|---|---|
| `go` toolchain | no (git-tag only) | — | — | — |
| `golang.org/x/mod/zip` | library only | no | yes | yes |
| `jf go-publish` (JFrog CLI) | yes | n/a (uploads) | no (Artifactory) | yes |
| `cloudsmith-io/gopack` | yes | no | yes | stale |
| `plexsystems/pacmod` | yes | yes | yes | abandoned 2024 |
| **gomodzip** | yes | yes (`-t`) | yes | yes |

## License

MIT
