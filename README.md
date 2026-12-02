# mdl — media downloader CLI

`mdl` takes URLs, finds the media behind them, lets you choose a format, downloads it, merges streams when needed, and writes a properly named file. It is a single static Go binary; `ffmpeg` is optional and only required for merging separate audio/video streams.

> Downloading content may violate a website's Terms of Service and copyright law. This tool is intended for personal archiving, content you own, and content licensed for download. You are responsible for compliance. DRM circumvention is explicitly out of scope.

## Status

Implementation follows the milestones in `MEDIA_DL_DESIGN.md` §26. See `CHANGELOG.md` for progress.

## Quickstart

```console
go build -o bin/mdl ./cmd/mdl
./bin/mdl version
./bin/mdl --help
./bin/mdl -F <url>
./bin/mdl <url>
```

## Development

Go 1.22+ is required. `make check` runs formatting, vet, lint, size/import/name checks, secret scan, race tests, coverage floors, vulnerability scan, and a `CGO_ENABLED=0` build. `make build` builds the binary.

Architecture and rules: `AGENTS.md`. Normative design: `MEDIA_DL_DESIGN.md`. Dependency rationale: `docs/ADR/0001-dependencies.md`.
