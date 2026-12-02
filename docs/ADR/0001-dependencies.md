# 0001 — Adopt the dependency set from MEDIA_DL_DESIGN.md §3

Status: proposed

Context: the design specification names the libraries for CLI parsing, config, HTML/JSON parsing, JS evaluation, progress display, cookies, HTTP utilities, and testing. AGENTS.md §14 requires a justification and a registry entry before adding third-party packages.

Options considered:
1. Stdlib only — smallest supply chain, but cobra-like flags, CSS selectors, JS execution, and browser cookie stores would need thousands of lines of bespoke code.
2. Adopt the spec's curated set — battle-tested libraries, all MIT/BSD/Apache-2.0, all pure Go (no cgo), matching the spec's normative technology choices.
3. Delegate everything to yt-dlp — rejected: external Python runtime breaks the single-binary goal (spec §30.4 keeps this as an opt-in fallback only).

Decision: adopt option 2. Each dependency and its purpose is recorded in `docs/DEPENDENCIES.md`. No cgo dependency is allowed; `CGO_ENABLED=0` remains a hard build gate.

Consequences: `go.mod` is pinned; upgrades are patch/minor only via dependabot; any new dependency requires a new ADR and a `docs/DEPENDENCIES.md` entry.
