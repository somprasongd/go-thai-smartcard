# AGENTS.md

Go agent that reads a Thai national ID card and broadcasts the data (and face
image) to clients over socket.io and WebSockets.

## Setup commands

- Install deps: `go mod download`
- Build:        `go build ./...`
- Test:         `go test ./...`
- Race check:   `go test -race ./pkg/server/ ./cmd/tray/` (see Testing instructions)
- Lint:         `go vet ./...` and `gofmt -l .` (no linter config in the repo)
- Run agent:    `go run ./cmd/agent` — add `--config <path>` to choose a config
  file; without it the service config directory is used. `make dev` runs with a
  git-ignored `config.dev.toml`, written with the defaults on first run.
  `go run ./cmd/agent service install|uninstall|start|stop|restart|status`
  manages the system service (`service_desktop.go`)
- Library demo: `cd examples/read-card && GOWORK=off go run .`

Go 1.27+ per `go.mod`. `make dev`, `make example`, the `build-*` targets and
`make check` (the whole local gate) wrap the same commands.

## Project layout

- `cmd/agent` — the daemon: resolves the transport, reads cards on a loop, broadcasts events; `service.go` manages the system service
- `cmd/tray` — the tray app, a thin client of the agent's `/api`; needs cgo (fyne-io/systray), kept out of the agent so the agent stays cross-compilable
- `cmd/record` — captures a real card session to a trace file, for tests and for checking readers
- `examples/read-card` — standalone library consumer with its own go.mod; uses a pinned remote dependency without replace
- `pkg/config` — the config.toml loader: defaults, strict validation, the templated writer, the fingerprint the settings API round-trips
- `internal/discovery` — public local endpoint metadata, instance verification and publisher locks; no config or token data
- `internal/logfile` — private bounded logs with size/count/age retention, daily rotation, idle cleanup and process exclusion
- `internal/atomicfile` — staged file replacement, including Windows share/delete and private-file ACL handling
- `pkg/smc` — card logic only: applet selection, command/GET RESPONSE, TIS-620, parsing
- `pkg/transport` — the `Transport`/`Card`/`Status` interface `pkg/smc` talks to
- `pkg/transport/pcsc` — the PC/SC backend (native PC/SC)
- `pkg/apdu` — command APDU constants
- `pkg/model` — response types and raw-field parsers
- `pkg/ctl` — the tray's start/stop/restart of the agent service: systemctl (Linux, polkit-authorised), the Windows SCM (ACL-authorised), and the macOS control-helper socket
- `pkg/server` — socket.io, WebSocket and the bundled pages (`pkg/server/web`, embedded)
- `pkg/util` — `GetResponseCommand` and `Base64Encode`
- `packaging/` — the nfpm config, systemd unit, polkit rule and install scripts the packages ship
- `docs/plan/` — written plans for larger changes, kept as the record of what was decided
- `testdata/` — trace files, **gitignored**

## Architecture constraints

`pkg/smc` must not import `github.com/ebfe/scard` or anything else backend
specific. All reader access goes through `pkg/transport.Transport`, which hands
back plain reader names and `[]byte` APDUs so a non-PC/SC backend can satisfy it
unchanged. Resolve the backend in one place (`smc.NewTransport()`), not in
callers. `cmd/record` needs the transport itself rather than a `SmartCard`, which
is why it takes the transport path.

Only `cmd/*` reads the config file. `pkg/config` is the loader; everything
below it receives plain values — `pkg/smc` keeps receiving `Options` and a
reader name, `pkg/server` a listen address and a transport list.

Tray discovery reads endpoint metadata, never agent config. The agent publishes
after a successful listener start/apply. Foreground runs use the user's cache;
managed services use the shared OS path. Explicit tray `--url` overrides discovery.
Settings saves are serialized by one process coordinator: reserve listeners,
persist/apply/publish, flush the response, then retire old connections. A failed
apply restores original config bytes unless a later hand edit prevents rollback;
that conflict must be reported, never overwritten. Keep legacy `OnChange` callers
working when the transactional callback is absent.

The agent supports native Linux, macOS and Windows. Browser clients connect
to the native agent; there is no WebAssembly card-reading backend.


## Code style

- `gofmt` clean, no linter configured — keep it that way
- Doc comments on exported identifiers explain *why* and what breaks, not what the
  signature already says
- Names match the card's own vocabulary: `Read`, `StartDaemonCtx`, `Options`
- Card data is TIS-620, not UTF-8. Decode at the boundary, in `pkg/smc`

## Testing instructions

- Unit tests: `go test ./...` (standard library `testing`, no assertion library)
- Run concurrency tests under the race detector: `go test -race ./pkg/server/ ./cmd/tray/`.
  `TestWebSocketBroadcastWhileClientsChurn` is written for it, and a plain
  `go test` is not a reliable check on its own
- Settings script navigation tests execute Node.js when available and skip with
  an explicit reason otherwise; run `node pkg/server/web/settings_test.cjs` to
  verify port navigation and one-time token preservation directly.
- Config tests (`pkg/config`) are table-driven and need no reader; the settings
  and auth tests in `pkg/server` use `httptest`, no reader either
- Logging limits in `[logging]` apply on restart; the settings API edits them and preserves them when older clients omit logging. Managed auto mode writes beside the selected config; foreground auto mode stays on stderr.
- **No reader is required.** `pkg/transport.FakeCard` replays a recorded trace,
  and `NewFakeTransport` injects it via `smc.NewSmartCardWith`
- `TestReadFromRecordedTrace` skips itself until `testdata/trace-real.json`
  exists, so a green run does not prove the trace-backed path works
- To capture one, you need a real reader and a physical card:
  `go run ./cmd/record -out testdata/trace-real.json`
- `cmd/record -list` prints the readers PC/SC can see — run it first when a
  capture fails, since a reader PC/SC cannot see will never work
- Replay is strict: every command must match the recorded one at the same
  position, so an intentional APDU change means re-recording the trace
- Add tests alongside the code they cover; keep raw-field parsers table-driven

## PR & commit conventions

- Branch from `main`; never push feature or fix work to it directly. The one
  exception is a release: the versioned-changelog commit and its tag are pushed
  to `main`, as the release workflow below says — that push wins for a release
  commit only. A change too large for one PR uses an integration branch (the
  v3 work uses `v3`, see `docs/plan/`): each PR targets it, and it merges into
  `main` once, so `main` never holds half of a breaking change
- Test CI runs on PRs and main on Linux, macOS and Windows. Keep this local gate
  before a PR — or
  `make check`, which wraps it:
  `go build ./... && go test ./... && go vet ./... && test -z "$(gofmt -l .)"`,
  plus `go test -race ./pkg/server/` when you touch the server
- `.github/workflows/test.yml` runs build/tests/vet/format, Node behavior tests
  on all three OSes, plus race checks on Linux/macOS. It uses synthetic
  reader tests, not physical hardware. Merge only after the exact PR revision
  passes. `.github/workflows/package.yml` remains packaging only: triggered by a
  pushed release tag, one job per OS on hosted runners, attaching the packages
  to the hand-cut GitHub release. It never cuts a release and never runs tests
- Commit messages in this repo are short, lowercase and imperative, without
  conventional-commit prefixes — e.g. `add get laser id`, `check card.Status
  before card.Transmit`. Match that rather than introducing a new format
- `CHANGELOG.md` follows Keep a Changelog. Add an entry under `[Unreleased]`
  for user-visible or breaking changes, then follow the release workflow below

## Release workflow

Order matters: **changelog → commit → tag → release**. Tag the commit that
already contains the versioned changelog, so the tag always describes the whole
release and never points at a commit whose changelog still reads `[Unreleased]`.
Release steps remain manual. Verify the intended revision in test CI before
tagging, then check the packaging workflow and uploaded assets.

### 1. Pick the version

Semantic Versioning, on the API surface rather than the commit count:

- **MAJOR** — an exported symbol is removed or changed incompatibly, or
  something a deployment relies on changes: a default, a configuration source, a
  protocol action. v2.0.0 deleted the `pkg/util` PC/SC helpers and `cmd/wasm`;
  v3.0.0 stopped reading `SMC_*`, changed the default listen address and the
  default transport, and removed the socket write actions
- **MINOR** — new capability, e.g. a new config key or a new broadcast event
- **PATCH** — bug fixes only

The module path carries the major version: `/v6` since the 6.x releases, in
`go.mod` and in every import. A MAJOR release changes both to `/vN` in the same
commit. `go build` does not check this — `v2.0.0` to `v6.2.0` were tagged
without the suffix and can not be required. Before tagging, resolve the pushed
commit through the new path:
`go list -m github.com/somprasongd/go-thai-smartcard/vN@<commit>` must succeed.

### 2. Version the changelog, then commit it

In `CHANGELOG.md`, replace the `[Unreleased]` heading with
`## [X.Y.Z] - YYYY-MM-DD`, leave `[Unreleased]` empty above it, and add the
compare link at the bottom:

```md
[1.4.0]: https://github.com/somprasongd/go-thai-smartcard/compare/v1.3.1...v1.4.0
```

Then verify and commit, in the repo's own message style:

```sh
go build ./... && go test ./... && go vet ./... && test -z "$(gofmt -l .)"
git add CHANGELOG.md && git commit -m "update changelog for vX.Y.Z"
```

### 3. Tag the release commit

Use an annotated tag with a short imperative message, matching the style of the
existing `v1.1.0`/`v1.2.0` tags:

```sh
git tag -a vX.Y.Z -m "<one-line summary of the release>"
git push origin main && git push origin vX.Y.Z
```

### 4. Publish the release, using the changelog as the body

The changelog section is the release notes. Extracting it keeps the two from
drifting, which is what happened before — older release bodies are free-form
Thai or English text that matches no changelog entry.

```sh
awk '/^## \[X.Y.Z\]/{f=1;next} /^## \[/{f=0} f' CHANGELOG.md > /tmp/notes.md
gh release create vX.Y.Z --title "vX.Y.Z" --notes-file /tmp/notes.md
```

Title it with the bare tag. Earlier releases mix `Version 1.2.1` with a bare
`v1.3.1`; do not add new variants.

### 5. Confirm, and know how to undo

```sh
gh release view vX.Y.Z
```

`v1.2.0` carries a tag but has no GitHub release at all, which is exactly what
step 4 exists to prevent — if a release is created under the wrong tag or with
the wrong notes, fix it rather than tagging around it:

```sh
gh release delete vX.Y.Z --yes && git push --delete origin vX.Y.Z
```

## Security

- **Never commit a trace.** A trace holds a real person's name, address, ID
  number and photograph. `/testdata` is gitignored for this reason; `dist/`
  contains built binaries and is ignored too
- If a trace is ever pushed, deleting it in a later commit is not enough — the
  data is public once pushed and history has to be rewritten
- Keep secrets out of the repo. The agent is configured from one `config.toml`
  (see `pkg/config`); no environment variables are read
