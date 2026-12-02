# AGENTS.md — Operating Rules for AI Agents (and Humans) Working on `mdl`

> This file is the **single source of truth** for how code is written in this repository.
> Every AI agent (Claude, Copilot, Cursor, Codex, Aider, etc.) MUST read it fully before making any change.
> Rules marked **[HARD]** are enforced by CI and cause a failed build. Rules marked **[SOFT]** are strong defaults; deviate only with a written justification in the PR/commit.
> Keywords MUST, MUST NOT, SHOULD, MAY follow RFC 2119.

Project: `mdl` — a Go CLI that downloads media from websites via pluggable extractors.
Full design: `MEDIA_DL_DESIGN.md` (the spec). If this file and the spec conflict, **stop and ask the human**; do not guess.

---

## 0. The Ten Commandments (read this if you read nothing else)

1. **[HARD] No file exceeds 1000 lines.** Target ≤ 400. Split before you hit 800.
2. **[HARD] One responsibility per file, one purpose per package.** If you need "and" to describe it, split it.
3. **[HARD] Dependencies point downward only** (see §4). `core` imports nothing internal.
4. **[HARD] No behavior change without a test.** Write or update the test in the same change.
5. **[HARD] No network, no clock, no randomness, no filesystem in unit tests** unless injected and faked.
6. **[HARD] Adding a site = adding one extractor file + its test + fixtures.** Never edit shared code to special-case a site.
7. **[HARD] Never swallow errors.** Return them, wrapped with context, using typed sentinels (§9).
8. **[HARD] Every exported identifier has a doc comment** that states purpose, inputs, outputs, errors.
9. **[SOFT] Small, reviewable changes.** One logical change per commit, ≤ 400 changed lines where possible.
10. **[SOFT] When uncertain, ask or write an ADR (§19) — do not invent requirements.**

---

## 1. How an AI Agent Must Work (the workflow)

Follow this loop for **every** task. Do not skip steps.

```
 1. UNDERSTAND   read AGENTS.md, the relevant spec section, and the files you will touch
 2. PLAN         write a short plan (≤ 10 lines): files to add/change, tests to add, risks
 3. TEST FIRST   add/modify a failing test that expresses the requirement
 4. IMPLEMENT    smallest change that makes the test pass
 5. REFACTOR     remove duplication, improve names, re-check size limits
 6. VERIFY       run `make check` (must pass) — fix everything before continuing
 7. DOCUMENT     update docs/CHANGELOG/doc-comments affected by the change
 8. REPORT       summarize: what changed, why, tests added, anything unresolved
```

### 1.1 Mandatory pre-flight (before editing any file)
- Run `make check-size` to see current file sizes. Do not start work in a file already > 800 lines without splitting it first.
- Locate existing helpers (`internal/extractor/helpers.go`, `internal/httpx`, etc.) — **search before you write**. Duplicate code is a defect.
- Identify the **narrowest package** where the change belongs (§4). If none fits, propose a new package in your plan; do not dump into `core` or `util`.

### 1.2 Mandatory post-flight
- `make check` passes (fmt, vet, lint, size, imports, tests with `-race`).
- No new TODO without an issue reference (`TODO(#123): ...`).
- No commented-out code, no debug prints, no leftover temp files.
- `git diff --stat` reviewed: nothing unrelated is modified.

### 1.3 What an agent MUST NOT do
- **MUST NOT** run destructive commands (`rm -rf` outside `./tmp` or `./dist`, `git push --force`, `git reset --hard` on shared branches, dropping caches of other projects).
- **MUST NOT** modify `go.mod` to add a dependency without an ADR (§19) and an entry in `docs/DEPENDENCIES.md`.
- **MUST NOT** disable, skip, or weaken a test/lint rule to make a build pass. Fix the cause. Skipped tests require `t.Skip("reason + issue #")`.
- **MUST NOT** change this file (`AGENTS.md`) or CI config except in a change whose sole purpose is that; get human approval.
- **MUST NOT** fabricate APIs, flags, URLs, or site behavior. If unsure how a website works, capture a real response fixture or ask.
- **MUST NOT** bypass DRM or add DRM-circumvention code (see spec §2, D4). Refuse such tasks.
- **MUST NOT** commit secrets, cookies, tokens, personal data, or real account identifiers. Scrub fixtures (§12.4).
- **MUST NOT** make network calls to third-party sites from tests (only `httptest` servers and fixtures).
- **MUST NOT** leave the repo in a non-compiling state between commits.

### 1.4 When to stop and ask the human
Stop and ask when: the spec is ambiguous or contradictory; a change needs a new dependency; a change crosses 3+ packages; a public interface (§5) must change; a legal/ToS-sensitive feature is requested; tests cannot be written deterministically.

---

## 2. Repository Map (where things live)

```
cmd/mdl/              entry point only (≤ 30 lines)
internal/core/        pure types, errors, options — imports NOTHING internal
internal/config/      config loading and precedence
internal/cli/         cobra commands, flag → Options mapping (no business logic)
internal/httpx/       HTTP client: retry, cookies, proxy, rate limit
internal/extractor/   Extractor interface, registry, shared parsing helpers
internal/extractors/  ONE FILE PER SITE (+ _test.go per site)
internal/manifest/    m3u8/ and mpd/ parsers (pure, no I/O)
internal/selector/    -f expression parser/evaluator/sorter (pure)
internal/template/    output filename templates + sanitizer (pure)
internal/download/    http, hls, dash, segment engine
internal/mux/         ffmpeg wrapper
internal/archive/     download archive
internal/ui/          logger and progress rendering
internal/jsrt/        sandboxed JS runtime (goja)
internal/testutil/    fakes, fixture loader, golden helpers (test-only)
testdata/             fixtures/ and golden/
docs/                 human + agent documentation
scripts/              repo tooling (size check, import check, scaffolds)
```

If you add a directory, add it here in the same change.

---

## 3. File and Function Size Rules

| Rule | Limit | Level |
|---|---|---|
| Lines per file (any language, incl. tests, docs, JSON fixtures excluded) | **≤ 1000 hard**, ≤ 400 target | **[HARD]** |
| Lines per function | ≤ 60 target, ≤ 100 hard | **[HARD at 100]** |
| Cyclomatic complexity per function | ≤ 12 | **[HARD]** (gocyclo) |
| Parameters per function | ≤ 5 (use an options struct beyond that) | **[SOFT]** |
| Nesting depth | ≤ 3 levels (use early returns) | **[SOFT]** |
| Exported symbols per file | ≤ 12 | **[SOFT]** |
| Files per package | ≤ 25 (split into sub-packages beyond that) | **[SOFT]** |
| Line width | ≤ 120 columns | **[SOFT]** (`gofumpt` + `lll`) |

**Exclusions from the 1000-line rule:** generated files (`*_gen.go` with `// Code generated` header), `testdata/` fixtures, `go.sum`, lockfiles. Everything else counts, including tests and Markdown docs.

### 3.1 How to split a growing file (decision guide)
1. **By responsibility** — parsing vs. fetching vs. building results → separate files (`youtube_player.go`, `youtube_signature.go`, `youtube_playlist.go`).
2. **By type** — each major type with its methods in its own file (`type Foo` → `foo.go`).
3. **By layer** — pure logic in one file, I/O in another.
4. **Tests mirror source** — `x.go` ↔ `x_test.go`; if the test file nears 800 lines, split by behavior (`x_parse_test.go`, `x_errors_test.go`).
5. **Extractors with many strategies** — promote to a sub-package only if > 5 files; keep `Register` in a single `<site>.go`.

### 3.2 Enforcement
`scripts/check_size.sh` (run by `make check-size` and CI) fails on any file > 1000 lines and warns on > 800. Example implementation:

```bash
#!/usr/bin/env bash
# scripts/check_size.sh — fails when a tracked file exceeds the line limit.
set -euo pipefail
HARD=1000; WARN=800; fail=0
while IFS= read -r f; do
  case "$f" in testdata/*|*go.sum|*_gen.go) continue;; esac
  n=$(wc -l < "$f")
  if   [ "$n" -gt "$HARD" ]; then echo "FAIL  $n  $f"; fail=1
  elif [ "$n" -gt "$WARN" ]; then echo "WARN  $n  $f"; fi
done < <(git ls-files '*.go' '*.md' '*.sh' '*.toml' '*.yaml' '*.yml')
exit $fail
```

---

## 4. Architecture Rules (modularity)

### 4.1 Dependency direction **[HARD]**
```
core        <- imports no internal package
httpx       <- core
manifest/*  <- core
extractor   <- core, httpx, jsrt
extractors  <- core, extractor, httpx, manifest/*
selector    <- core
template    <- core
download    <- core, httpx, manifest/*
mux         <- core
archive     <- stdlib only
ui          <- stdlib + progress lib
config      <- core
cli         <- everything (composition root)
```
- **Never** import upward or sideways outside this table. No import cycles.
- `internal/extractors` MUST NOT import `internal/download`, `internal/mux`, `internal/cli`, or `internal/ui`.
- `core` MUST NOT import `httpx`, `net/http` clients, or any third-party package except tiny pure ones approved in `docs/DEPENDENCIES.md`.
- Enforced by `scripts/check_imports.sh` (uses `go list -deps` + an allow-list file `scripts/import_rules.txt`) and `depguard` in `.golangci.yml`.

### 4.2 Composition root
Only `internal/cli` (and `cmd/mdl`) may construct concrete implementations and wire them together. Every other package receives its dependencies through constructors or `Deps` structs (**dependency injection by interface**, no service locators, no singletons).

### 4.3 Interfaces
- **Define interfaces where they are consumed**, not where they are implemented. Keep them small (1–3 methods).
- Accept interfaces, return concrete types.
- Public cross-package interfaces are listed in §5 and are **frozen**: changing one needs an ADR and a human review.
- Every interface that touches the outside world (HTTP, filesystem, clock, process execution, randomness) MUST have a fake in `internal/testutil`.

### 4.4 No global mutable state **[HARD]**
- No package-level `var` that is mutated after `init()`. Exception: the extractor registry, guarded by a mutex and written only in `init()`.
- No `init()` with side effects other than `extractor.Register(...)`.
- No `os.Getenv`, `time.Now`, `rand.*`, `os.Exit` outside `internal/cli`, `internal/config`, and clearly named injected providers (`Clock`, `Rand`, `Env`).

### 4.5 Packages stay small and cohesive
- Names are short, lowercase, singular nouns (`selector`, not `selectorutils`).
- **Banned package names:** `util`, `utils`, `common`, `helpers` (top-level), `misc`, `base`, `shared`. Put code where it belongs, or create a purposeful package.
- Keep public API surface minimal: unexport by default. If a symbol is only used within a package, it is lowercase.

---

## 5. Frozen Public Contracts

These are the seams that make extension safe. Changing them requires an ADR (§19), a changelog entry, and human approval.

1. `extractor.Extractor` — `Name()`, `Match(*url.URL) bool`, `Extract(ctx, url, *Deps) (*core.Result, error)`
2. `extractor.Deps` — injected dependencies for extractors
3. `core.MediaInfo`, `core.Format`, `core.Subtitle`, `core.Result` — JSON field names are part of the CLI's `--json` output (stable API)
4. `download.Downloader` and `download.EventSink`
5. `selector` expression grammar (spec §13)
6. Output template syntax (spec §14)
7. CLI flag names and exit codes (spec §17, §21)
8. Config file keys (spec §18)

Additive changes (new optional fields, new flags) are allowed; renames/removals/semantic changes are breaking and need a deprecation path (keep the old name working for one minor release, emit a warning).

---

## 6. Code Style and Readability

- **Formatting [HARD]:** `gofumpt` + `goimports`. No manual formatting debates.
- **Naming:**
  - Names explain *what*, not *how*. `parseManifest`, not `doStuff`. No abbreviations except universal ones (`ctx`, `err`, `url`, `id`, `ok`, `i`).
  - Receivers: short, consistent (`c *Client`).
  - Booleans read as predicates: `isLive`, `hasAudio`.
  - Constants and enums are typed (`type Protocol string`), never bare strings in logic.
- **No magic numbers/strings:** name them (`const defaultChunkSize = 10 << 20`). Group tunables in a `defaults.go`.
- **Early returns** over nested `else`. Happy path left-aligned.
- **Pure functions first:** separate computing from doing. A function that parses should not fetch.
- **Comments explain WHY, not WHAT.** Complex algorithms (HLS IV derivation, DASH timeline expansion, signature solving) require a short rationale comment and a spec link.
- **Doc comments [HARD for exported]:**
  ```go
  // ParseDuration converts "1:23:45", "PT1H23M45S" or "5025" to a time.Duration.
  // It returns ErrInvalidDuration (wrapped) when s matches none of these forms.
  func ParseDuration(s string) (time.Duration, error)
  ```
- **File header** for every non-trivial file: 1–3 lines stating the file's single responsibility.
  ```go
  // Package m3u8 parses HLS playlists (RFC 8216). It performs no I/O.
  ```
- **No clever code.** Prefer explicit loops over dense generic gymnastics. Generics only when they remove real duplication (≥ 3 uses).
- **No reflection** except in encoding/serialization boundaries.
- **Language:** all identifiers, comments, commit messages, and docs in English. User-facing strings (messages) live in one place per package for future i18n; do not scatter them.

---

## 7. AI-Friendliness Rules (make the code easy for agents to modify safely)

1. **Locality of change:** a feature should touch the fewest files. If adding a feature requires edits in 5+ files, the design needs refactoring — raise it.
2. **Explicit over implicit:** no magic registration beyond the documented `init()` + `Register`. No struct-tag DSLs for control flow. No code generation unless documented in `docs/CODEGEN.md`.
3. **Predictable file naming:** `<thing>.go`, `<thing>_test.go`, `<site>.go`. Sub-concerns: `<thing>_<aspect>.go`.
4. **Every package has a `doc.go`** (≤ 60 lines) describing: purpose, key types, invariants, how to extend, what NOT to put here. Agents read this first.
5. **Every directory with non-obvious conventions has a `README.md`** (≤ 80 lines). `internal/extractors/README.md` is mandatory (how to add a site; links to `docs/WRITING_EXTRACTORS.md`).
6. **Stable, greppable error messages and log keys.** Use constants for log field names (`logkey.URL`, `logkey.Extractor`).
7. **Deterministic outputs:** sort map iterations before output; stable ordering in JSON and golden files.
8. **Examples are tests:** each package with a non-obvious API has `example_test.go` with runnable `Example...` functions — agents learn usage from them.
9. **Table-driven tests with descriptive case names** so a failing test explains itself: `"hls master with separate audio group"`.
10. **Error messages are actionable:** state what failed, the likely cause, and what the user can do (`use --cookies-from-browser firefox`).
11. **Context budget friendliness:** keep related code within ~400 lines so it fits comfortably in an agent's context; never require reading > 3 files to understand one function.
12. **Machine-readable project facts** live in `docs/FACTS.md` (supported Go version, ffmpeg min version, platform matrix, supported protocols). Update it when facts change.
13. **No hidden coupling:** if file A's correctness depends on constants in file B, reference the constant, never duplicate the literal.

---

## 8. Extensibility Rules

### 8.1 Open/Closed principle
Add behavior by **adding** code (a new extractor, a new post-processor, a new sort key), not by modifying shared code paths with `if site == "x"` branches. Special-casing a site in shared code is a **[HARD]** violation.

### 8.2 Extension points (the only sanctioned ones)
| To add… | Do this | Touch nothing else |
|---|---|---|
| A website | new `internal/extractors/<site>.go` + test + fixtures | — |
| A download protocol | implement `download.Downloader`, register in `download.For` | — |
| A post-processor | implement `mux.PostProcessor`, register by name | — |
| A sort key for `-S` | add an entry to the `sortKeys` table in `selector/sort.go` | — |
| An output template field | add a case to `template/fields.go` | — |
| A CLI flag | add to `cli/flags_<group>.go`, map to `core.Options`, document in spec | — |
| A config key | add to `config/schema.go` with default + doc | — |

### 8.3 Feature flags and options
- New options go through `core.Options` (a plain struct with defaults in `config/defaults.go`). Never read flags/env deep inside libraries.
- Prefer **functional options** for constructors with > 3 optional settings.

### 8.4 Plugin-readiness
Keep extractors free of CLI/UI dependencies so they can later be loaded from external modules or WASM. They receive everything through `Deps`.

---

## 9. Error Handling Rules **[HARD]**

- Return errors; do not `panic` in library code (exception: unrecoverable programmer errors at init, e.g., duplicate extractor registration).
- Wrap with context: `fmt.Errorf("fetch player config: %w", err)`. Never lose the original error.
- Use sentinel/typed errors from `core/errors.go` (`ErrNotFound`, `ErrLoginRequired`, `ErrGeoBlocked`, `ErrDRM`, `ErrRateLimited`, `ErrExtractor`, …) so the CLI can map them to exit codes (spec §21).
- Distinguish **expected** failures (user/site conditions: set `Expected: true`) from **bugs** (probable site-change or code defect).
- Check with `errors.Is` / `errors.As`, never string comparison.
- Never ignore an error return, even in `defer` (use a helper `closeQuietly(c io.Closer, logger)` that logs at debug).
- Every extractor call is wrapped by the pipeline with `recover()`; extractors themselves still must not panic.
- Messages: lowercase, no trailing punctuation, no stack traces in user output (stack only at `-v`).

---

## 10. Concurrency Rules **[HARD]**

- Every goroutine accepts a `context.Context` and exits on cancellation. No fire-and-forget goroutines.
- Use `errgroup` for fan-out; bound parallelism (worker pools), never spawn one goroutine per item unbounded.
- Share memory by communicating; if you lock, keep critical sections tiny and document what the mutex protects (`mu protects items`).
- `go test -race ./...` MUST pass.
- No `time.Sleep` for synchronization in code or tests; use channels, `sync.WaitGroup`, or an injected `Clock`.
- Close channels from the sender side only. Document channel ownership.
- Cancellation must leave resumable state on disk (`.part`, `.state`) — never delete partial data on cancel.

---

## 11. Logging and Output Rules

- Use `slog` via an injected `*slog.Logger`. No `fmt.Println`, `log.Printf`, or `println` in library code **[HARD]**.
- Data output (`--json`, `--print`, `-F`) → **stdout**. Everything else (logs, progress, warnings) → **stderr**.
- Log structured fields using the constants in `internal/ui/logkey`.
- **Never log secrets:** cookies, `Authorization`, passwords, signed URL query tokens (redact). Use `httpx.Redact()`.
- Levels: `debug` for detail useful to maintainers; `info` for user-visible progress; `warn` for recoverable problems; `error` for failures.
- Library packages never decide output format; they return data/errors and let `cli`/`ui` render.

---

## 12. Testing Rules (max testability)

### 12.1 Principles
- **Test pyramid:** many fast unit tests, fewer integration tests, very few live tests.
- **Deterministic [HARD]:** no real network, real time, real randomness, or reliance on map ordering. Inject `Clock`, `Rand`, `HTTP`, `FS`, `Exec`.
- **Hermetic:** tests create temp dirs via `t.TempDir()`; never write outside them; never depend on the current working directory or environment variables (use `t.Setenv`).
- **Independent:** tests must pass in any order and in parallel (`t.Parallel()` where safe).
- **Fast:** the whole unit suite runs in < 30 s; any single unit test < 1 s.

### 12.2 Required tests by change type
| Change | Required tests |
|---|---|
| Bug fix | A failing regression test first, then the fix |
| New extractor | Fixtures + golden (happy path), not-found, login-required, geo-block, malformed-page (no panic) |
| Parser (m3u8, mpd, selector, template) | Table-driven cases + **fuzz test** (`FuzzXxx`) asserting no panic |
| Downloader change | `httptest` scenarios: 200, 206 resume, 416, mid-body drop, stall, slow, redirect |
| CLI flag | Flag parsing test + `Options` mapping test + help-text golden |
| Public contract change | Updated golden JSON + migration note |

### 12.3 Fakes and helpers (`internal/testutil`)
- `FakeHTTP` — routes `METHOD URL → fixture file`, records requests, can inject errors/latency.
- `FakeClock`, `FakeRand`, `FakeFS` (or `afero`-style abstraction), `FakeExec` (records ffmpeg argv, returns scripted output).
- `LoadFixture(t, "site/case/file.html")`, `AssertGolden(t, name, got)` with `-update` flag.
- Prefer hand-written fakes over mocking frameworks; they read better and survive refactors.

### 12.4 Fixtures
- Stored under `testdata/fixtures/<site>/<case>/`; golden under `testdata/golden/<site>/<case>.json`.
- **Scrub before commit:** cookies, tokens, session ids, emails, usernames, IPs, signed query strings → replace with `REDACTED`. CI runs `scripts/scan_secrets.sh` on `testdata/`.
- Keep fixtures minimal (trim irrelevant megabytes of HTML to what the extractor needs, but keep the real structure).
- Fixtures capture a **dated snapshot**: add `meta.json` (`{"captured":"YYYY-MM-DD","url":"…"}`).

### 12.5 Quality gates **[HARD]**
- Coverage floors: `selector`, `template`, `manifest/*`, `httpx`, `download`, `archive` ≥ 80%; others ≥ 70%.
- Mutation-style sanity: a new test must fail when the fix is reverted (agents: verify this once by hand).
- Tests assert behavior, not implementation. Don't assert on private call counts unless that is the behavior (e.g., retry count).
- One logical assertion focus per test; failure messages include inputs (`t.Fatalf("Parse(%q) = %v, want %v", in, got, want)`).
- Build tags: `integration` (needs ffmpeg/localhost servers), `live` (real sites, manual/nightly only, never in default CI).

---

## 13. Extractor Rules (the most-edited area)

- One site = one primary file `<site>.go`, registering with `extractor.Register` in `init()`. Large sites split into `<site>_<aspect>.go` (stay < 400 lines each).
- `Match` is pure (no I/O), anchored, and uses a compiled package-level `regexp.MustCompile` (the only allowed package-level regex vars).
- Every network call uses `deps.HTTP`. **Never** `http.Get`, never a private client.
- **Multiple parsing strategies, ordered, each its own function** with its own fixture. Log which strategy succeeded at `debug`.
- Never regex-parse nested JSON. Extract the balanced JSON blob (`extractor.ParseJSONFromHTML`) and read with `gjson`/typed structs.
- Always set `Format.Headers` (Referer/Origin/UA) when the CDN requires them.
- Return typed errors with hints (`ErrLoginRequired` + "use --cookies-from-browser").
- Never hardcode secrets/API keys that rotate; derive them from the page and keep a documented fallback.
- Validate output with `MediaInfo.Validate()` before returning.
- Document supported URL shapes in the file's doc comment and in `docs/SUPPORTED_SITES.md` (generated by `mdl extractors --markdown`; do not hand-edit).
- When a site changes: update fixture → fix extractor → keep the old fixture as a regression case if the old layout may still be served.
- Extractors MUST be idempotent and side-effect free (no writing files, no global caches except via `Deps`).

---

## 14. Dependencies Rules

- Prefer the standard library. A third-party package needs: (1) justification, (2) license compatibility check (MIT/BSD/Apache-2.0 preferred; no GPL/AGPL), (3) maintenance health check, (4) an entry in `docs/DEPENDENCIES.md`, (5) an ADR for anything > 5k lines of code.
- No `cgo`. Everything builds with `CGO_ENABLED=0` **[HARD]**.
- Pin versions in `go.mod`; run `go mod tidy` and `go mod verify` in CI. Dependabot/renovate allowed for patch/minor updates only.
- Wrap third-party APIs behind our own small interface when they appear in more than one package (so they can be swapped/faked).

---

## 15. Security Rules **[HARD]**

- Never invoke a shell with interpolated user data. Use `exec.CommandContext(ctx, bin, args...)` with an argv slice. `--exec` splits argv itself; the shell variant requires explicit `--exec-shell`.
- Sanitize every filename component from remote data; verify the final path stays inside the target directory (`filepath.Rel` check, reject `..`).
- Limit response sizes for non-media bodies (`io.LimitReader`, 64 MiB).
- TLS verification on by default; disabling it prints a warning.
- JS runtime (`jsrt`) is sandboxed: no filesystem/network/`require`, 5 s timeout, memory cap.
- Cookie and credential files are written `0600`.
- Reject non-HTTP(S) schemes from manifests and redirects.
- Run `govulncheck ./...` in CI; fix or document every finding.
- Treat all remote content (HTML, JSON, manifests, subtitles) as **untrusted input**: parse defensively, bound recursion/size, never `eval`.

---

## 16. Performance and Resource Rules

- Stream, don't buffer: media bodies are never fully loaded into memory.
- Bound memory in segment pipelines (in-flight window ≤ `workers*2`).
- Reuse the shared `http.Client` (connection pooling); never create clients per request.
- Close every `Body`, file, and process; check `defer` placement in loops (use helper functions to scope defers).
- Benchmarks (`BenchmarkXxx`) for hot paths: m3u8/mpd parsing, selector evaluation, template rendering. Regressions > 20% need explanation.
- Avoid premature optimization: correct → clear → fast, in that order, with a benchmark to justify.

---

## 17. Documentation Rules

- Update docs **in the same change** as the code. A PR that changes behavior without docs is incomplete.
- Required living docs: `README.md`, `MEDIA_DL_DESIGN.md` (spec), `docs/WRITING_EXTRACTORS.md`, `docs/FORMAT_SELECTION.md`, `docs/DEPENDENCIES.md`, `docs/FACTS.md`, `docs/ADR/NNNN-title.md`, `CHANGELOG.md` (Keep-a-Changelog format).
- Each doc ≤ 1000 lines (target ≤ 400); split by topic.
- Docs use runnable, copy-pasteable examples; examples are verified by tests where feasible (`example_test.go`).
- Keep a "How to verify" section in each feature doc: a command and expected output.

---

## 18. Git, Commits, and Review Rules

- **Branch names:** `feat/<scope>-<short>`, `fix/<scope>-<short>`, `ext/<site>` (extractor work), `docs/<topic>`, `chore/<topic>`.
- **Commits:** Conventional Commits — `type(scope): imperative summary` (≤ 72 chars), body explains *why*. Types: `feat, fix, refactor, test, docs, chore, perf, build, ci`. Scopes mirror packages (`extractors/youtube`, `download`, `selector`).
- **One logical change per commit.** Refactors are separate commits from behavior changes.
- **PR size:** ≤ 400 changed lines (excluding fixtures/golden). Larger work is split into a stack.
- **PR template** (agents must fill it): Summary · Motivation · Changes · Tests added · Docs updated · Risks · How to verify · Checklist (§20).
- Agents must not merge their own PRs; a human (or a designated review agent in a separate session) approves.
- **Review checklist** is §20. Reviewers (human or AI) must run `make check` locally or confirm CI.

---

## 19. Decisions: ADRs

For any non-trivial decision (new dependency, public contract change, new package, algorithm choice, deviation from a [SOFT] rule), add `docs/ADR/NNNN-short-title.md` (≤ 100 lines):

```
# NNNN — Title
Status: proposed | accepted | superseded by NNNN
Context: what problem, constraints
Options considered: 2–3 options with trade-offs
Decision: what and why
Consequences: positive, negative, follow-ups
```
Agents may **propose** ADRs (status: proposed); only a human sets `accepted`.

---

## 20. Definition of Done and Review Checklist

A change is **done** only when all boxes are true.

**Correctness**
- [ ] Behavior matches the spec section referenced in the PR.
- [ ] Edge cases handled: empty input, huge input, malformed input, cancellation, partial failure.
- [ ] Errors are typed, wrapped, actionable.

**Structure**
- [ ] No file > 1000 lines (none > 800 without a split plan); functions within limits.
- [ ] Imports follow §4.1 (CI `check-imports` green); no new banned package names.
- [ ] No duplicated logic; shared code lives in the right package.
- [ ] Public contracts unchanged, or ADR + human approval attached.

**Tests**
- [ ] New/changed behavior has tests; bug fix has a regression test.
- [ ] `go test -race ./...` green; coverage floors met; fuzz tests exist for parsers.
- [ ] No network/time/random/FS nondeterminism in unit tests.

**Quality**
- [ ] `gofumpt`, `golangci-lint`, `go vet`, `govulncheck` clean.
- [ ] Doc comments on all exported identifiers; `doc.go` updated if package purpose changed.
- [ ] Logs structured, no secrets, no `fmt.Print*` in libraries.

**Docs & hygiene**
- [ ] README/spec/docs/CHANGELOG updated.
- [ ] No TODO without issue ref; no commented-out code; no stray files.
- [ ] Fixtures scrubbed; `scan_secrets.sh` clean.

---

## 21. Tooling and Enforcement (make the rules executable)

`make check` runs, in order, and stops at the first failure:

| Step | Command | Purpose |
|---|---|---|
| 1 | `gofumpt -l -d .` | formatting |
| 2 | `go vet ./...` | static checks |
| 3 | `golangci-lint run` | lint suite (see below) |
| 4 | `scripts/check_size.sh` | file-size rule |
| 5 | `scripts/check_imports.sh` | dependency direction |
| 6 | `scripts/check_names.sh` | banned package/file names |
| 7 | `scripts/scan_secrets.sh` | secrets in repo/fixtures |
| 8 | `go test -race -cover ./...` | tests |
| 9 | `scripts/check_coverage.sh` | coverage floors |
| 10 | `govulncheck ./...` | vulnerabilities |
| 11 | `go build ./cmd/mdl` with `CGO_ENABLED=0` | build |

**Recommended `.golangci.yml` linters:** `errcheck, govet, staticcheck, gosimple, unused, ineffassign, gocyclo (12), funlen (100 lines / 50 statements), lll (120), gocritic, revive (exported, package-comments), errorlint, wrapcheck (at package boundaries), noctx, bodyclose, contextcheck, forbidigo (ban `fmt.Print*`, `log.Print*`, `os.Exit` outside cli), depguard (import rules), gosec, misspell, goconst, prealloc, unparam, thelper, tparallel, paralleltest, testpackage (black-box tests for public APIs)`.

**Git hooks:** `scripts/install_hooks.sh` installs a pre-commit hook running `gofumpt`, `check-size`, and `go vet`; pre-push runs `make check`. Agents running in sandboxes without hooks MUST run `make check` manually before reporting completion.

**CI (GitHub Actions) jobs:** lint · test (matrix: ubuntu/macos/windows) · race · build matrix (6 targets) · vuln · fuzz-smoke (30 s per fuzz target) · docs-links · nightly live-smoke (allowed to fail → opens issue).

---

## 22. Agent Task Templates (copy into prompts)

### 22.1 Add a new site
```
Task: add extractor for <site> (<example URLs>).
Rules: follow AGENTS.md §13 and docs/WRITING_EXTRACTORS.md.
Steps: 1) scaffold `make new-extractor NAME=<site>`  2) save fixtures (scrubbed)
3) write failing golden test  4) implement Match+Extract  5) add error-path tests
6) run `make check`  7) update docs/SUPPORTED_SITES.md via generator + CHANGELOG.
Touch ONLY: internal/extractors/<site>*.go, testdata/**/<site>/**, CHANGELOG.md.
Done when: DoD §20 satisfied.
```

### 22.2 Fix a broken extractor
```
Task: <site> extractor fails with <symptom>.
Steps: 1) capture the new response as a fixture  2) add a failing test reproducing it
3) fix with a NEW strategy function (keep the old one if still valid)
4) verify old fixtures still pass  5) make check  6) CHANGELOG "fix(extractors/<site>)".
```

### 22.3 Refactor / split an oversized file
```
Task: split <file> (<N> lines) per AGENTS.md §3.1.
Constraints: no behavior change; public API unchanged; tests pass before and after;
each new file < 400 lines with a header comment; update doc.go if needed.
Commit: refactor(<pkg>): split <file> by responsibility (no functional change).
```

### 22.4 Add a CLI flag
```
Task: add flag --<name>.
Touch: cli/flags_<group>.go, core/options.go, config/schema.go + defaults.go,
help golden, spec §17, CHANGELOG. Add: parse test, precedence test (flag>env>config>default).
```

### 22.5 Implement a spec milestone
```
Task: implement milestone M<n> from MEDIA_DL_DESIGN.md §26.
Deliver in small PRs (≤ 400 lines each) in the order: types → pure logic + tests → I/O → CLI wiring → docs.
Exit criteria are the milestone's "Exit" line; demonstrate with the demo command output.
```

---

## 23. Agent Reporting Format

At the end of every task the agent MUST output:

```
## Summary
<1–3 sentences: what and why>

## Changes
- path/to/file.go — <what changed>

## Tests
- <tests added/updated>; `make check`: PASS | FAIL (details)

## Docs
- <docs updated>

## Risks / Follow-ups
- <known gaps, TODO(#issue), questions for the human>

## Verification
- <exact command(s) to reproduce/verify>
```
Never claim a command passed unless it was actually run in this session. If something could not be run, say so explicitly.

---

## 24. Conflict Resolution and Precedence

1. Direct human instruction in the current task (unless it violates §1.3 security/legal rules).
2. This `AGENTS.md`.
3. `MEDIA_DL_DESIGN.md` (spec).
4. `docs/**` guides and ADRs.
5. Existing code conventions in the touched package.
6. General Go idioms (Effective Go, Go Code Review Comments).

If two sources of the same level conflict, stop and ask. If you believe a rule here is wrong, say so in your report and propose an ADR — do not silently deviate.

---

## 25. Quick Reference Card

```
SIZE     file ≤ 1000 (aim 400) · func ≤ 60 (hard 100) · complexity ≤ 12 · params ≤ 5
LAYERS   core ← httpx/manifest/selector/template/mux ← extractor ← extractors; cli wires all
SITES    new site = new file in internal/extractors + test + fixtures (nothing else)
ERRORS   wrap with %w · typed sentinels · never ignore · no panic in libs
TESTS    no net/time/rand/fs in unit tests · table-driven · fuzz parsers · -race
OUTPUT   stdout = data · stderr = logs · slog only · no secrets in logs
SECURITY argv not shell · sanitize paths · untrusted input · sandboxed JS · scrub fixtures
PROCESS  plan → failing test → implement → refactor → make check → docs → report
ASK      new dependency · public contract change · spec ambiguity · legal/DRM doubts
```

---
*End of AGENTS.md. Last reviewed by a human: <date>. Changes to this file require human approval.*
