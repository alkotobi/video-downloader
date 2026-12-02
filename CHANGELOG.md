# Changelog

All notable changes to this project are documented here. Format: Keep a Changelog.

## [Unreleased]

### Added
- M0 skeleton: Go module, agent/CI scripts, core data models and typed errors, CLI root and version command, structured logger.
- M1: HTTP client with retries/cookies/redaction, resumable HTTP downloader, filename templates/sanitizer, extractor registry/helpers, direct and generic-HTML extractors.
- M2/M3: format expression parser/evaluator/sorter with fuzz tests, `-F` table, CLI download pipeline with info modes and selector.
- Download archive: persistent `<extractor> <id>` log with duplicate suppression and advisory file locking.
- CLI wires the download archive: completed items are recorded after post-processing and skipped on the next run (`--download-archive FILE`, `--no-download-archive`); `--break-on-existing` stops the whole batch at the first recorded item.
- `--ignore-errors` now exits with code 3 when it masks one or more item failures (via a `core.BatchError` carrying the per-item errors, §21.2).
- Config file + environment resolution (`--config`/`-c`, `--no-config`): precedence flag > env > config > default, resolved before flag defaults are bound so a config value acts as the default the flags override.
- Metadata sidecars (§16): `--write-info-json` (`<name>.info.json`), `--write-description` (`<name>.description`), `--write-thumbnail` (`<name>.thumb.jpg`), and `--write-subs`/`--write-auto-subs` (subtitle tracks under a `<name>.subtitles/` directory); all are no-overwrite by default.
- Post-download command (`§15.4`): `--exec CMD` runs after each downloaded file, substituting the output path for `{}`; by default the command is split into argv and run without a shell (no injection), and `--exec-shell` runs it through the system shell instead.
- M8 Facebook extractor: `internal/extractors/facebook.go` (+ tests, synthetic fixtures) matches watch/video/reel/story/share/fb.watch URLs, resolves short links, parses embedded HD/SD/playable URLs and DASH manifests, detects login walls as `ErrLoginRequired`, uses desktop UA + mbasic fallback.
- M9 YouTube extractor: `internal/extractors/youtube.go` + `youtube_sig.go` (+ tests, synthetic fixtures) matches watch/shorts/live/embed/youtu.be/music URLs, parses `ytInitialPlayerResponse` formats/adaptiveFormats, resolves `signatureCipher` via goja with pluggable regex strategies, and reports playlists/channels as `ErrUnsupportedURL` (deferred).

### Removed
- Dropped the opt-in `yt-dlp` delegation fallback (spec §30.4): `internal/extractors/ytdlp_fallback.go`, the `--allow-ytdlp-fallback`/`--ytdlp-location` options (`core.Options.AllowYtdlpFallback`/`YtdlpLocation`), `core.ErrYTDLPNotInstalled`, and the `Depsexec` injection point. The tool now relies only on its native extractors (`direct`, `generic_html`, `facebook`, `youtube`).
