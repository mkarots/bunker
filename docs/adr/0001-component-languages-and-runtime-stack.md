# ADR 0001: Component Languages and Core Runtime Stack

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

`bunker` lets developers run coding agents inside isolated Linux microVMs on macOS (Apple Silicon) and Linux (`README.md`). The system consists of four runtime components across three distinct execution boundaries:

1. **`bunker`** — host CLI used to create, run, observe, and stop sandboxes.
2. **`bunkerd`** — host daemon exposing HTTP/SSE over `~/.bunker/bunkerd.sock`, supervising microVM subprocesses, managing SQLite state, bounded log capture, OCI image caching, copy-on-write storage, and userspace egress filtering.
3. **`bunker-vm`** — per-sandbox host launcher that configures `libkrun` (`Hypervisor.framework` on macOS, `KVM` on Linux) and enters the guest VM.
4. **`bunker-guest-init`** — guest Linux `PID 1` process running inside each microVM to mount `0..N` `virtiofs` volumes, report readiness over `vsock`, forward `SIGTERM`, reap zombie processes, and detect guest OOM kills via `/proc/vmstat`.

We need a language and technology split that fits each runtime boundary without introducing unnecessary cross-language synchronization or build/install friction in v1.

## Considered Options

### Option A: Go Daemon + Python CLI/SDK + C `bunker-vm`
- `bunkerd` and `bunker-guest-init` in Go; `bunker` CLI as a thin wrapper over a Python `BunkerClient` SDK; `bunker-vm` in C; shared `contracts/` JSON fixtures validated by both `go test` and `pytest`.
- **Pros:** One HTTP/SSE client codebase if a Python SDK is built on day 1; every CLI invocation exercises the Python SDK.
- **Cons:** Splits installation across a native macOS/Linux package (`bunkerd`, `bunker-vm`, `libkrun`) and a Python/`uv` runtime; adds a third language and a cross-language `contracts/` sync layer for a Python SDK that is not required by v1 (`README.md` scopes v1 to a local CLI + daemon); adds ~60–100 ms Python interpreter startup per CLI call.

### Option B: Single Go Module (`bunker`, `bunkerd`, `bunker-guest-init`) + C `bunker-vm` (Chosen)
- One Go module (`github.com/mkarots/bunker`) containing `cmd/bunker`, `cmd/bunkerd`, and `cmd/bunker-guest-init`, paired with a small C `bunker-vm` binary linked against `libkrun`.
- **Pros:** Zero cross-language wire sync (`bunker` and `bunkerd` share `internal/api` Go structs directly); single native install path with no Python prerequisite; fast CLI startup (~5 ms); cross-compiles static `linux/arm64` `bunker-guest-init` from macOS with `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`; native Go ecosystem for OCI pulls (`google/go-containerregistry`), userspace egress proxy (`gvisor-tap-vsock` / `gvproxy`), and pure-Go SQLite (`modernc.org/sqlite`).
- **Cons:** When a Python SDK (`BunkerClient`) is added in *Future*, it will be a second HTTP/SSE client against the Unix-socket API; `bunker-vm` must parse its `--spec-fd` JSON payload in C.

### Option C: All-Go (calling `libkrun` via `cgo` inside `bunkerd`) or Rust `bunker-vm`
- **Calling `libkrun` directly inside `bunkerd`:** Not viable — `krun_start_enter()` takes over the calling process and calls `exit()` when the microVM shuts down, so `bunkerd` could only run one sandbox and would exit when it finished.
- **Separate Go `bunker-vm` via `cgo`:** Go's runtime starts background OS threads and installs signal handlers before `main()`, which conflicts with VMM setup before `krun_start_enter()`.
- **Rust `bunker-vm` (prototyped in `spike-rs/`):** Solves the same thread/runtime issue with safe JSON parsing (`serde_json`), at the cost of requiring Cargo/Rust in the build toolchain for a single ~150-line launcher binary.

## Decision

We adopt **Option B**:

| Component | Language / Tech | Rationale |
| --- | --- | --- |
| **`bunker` (CLI)** | Go (`cmd/bunker`) | Shares `internal/api` types with `bunkerd`; ships in the same native install; ~5 ms startup; no Python runtime required. |
| **`bunkerd` (daemon)** | Go (`cmd/bunkerd`, pure-Go SQLite `modernc.org/sqlite`) | Goroutines/channels for concurrent `waitpid` supervision + pipe log capture + SSE fan-out; native `google/go-containerregistry` (OCI pull) and `gvisor-tap-vsock` / `gvproxy` (unprivileged egress proxy); cgo-free builds. |
| **`bunker-guest-init` (`PID 1`)** | Go (`cmd/bunker-guest-init`, `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`) | Cross-compiles cleanly from macOS in the same `go.mod`; works inside minimal OCI images lacking `/bin/sh`, `mount`, or `ip`; ~5–15 ms init overhead. |
| **`bunker-vm` (VMM launcher)** | C + `libkrun` (`entitlements.plist` on macOS) | Isolated per-sandbox process required by `krun_start_enter()`; only this binary needs `com.apple.security.hypervisor`; `< 2 ms` startup; no Go runtime thread conflicts; builds with system `cc` without Cargo. |
| **Rootfs storage (v1)** | Sparse raw `ext4` (`krun_add_disk3` + `krun_set_root_disk_remount`) + APFS `clonefile` | Enforces `disk_mb` quotas natively, preserves Linux POSIX permissions/xattrs, clones in `< 1 ms` as a single file, and enables `overlayfs` for future nested containers; host workspaces stay on `krun_add_virtiofs3`. |

The programmatic Python SDK (`BunkerClient`) is explicitly deferred to *Future* (`ROADMAP.md`) and will sit cleanly on top of the stabilized HTTP/SSE Unix-socket API.

## Consequences

- **Positive:** Two languages total (Go + a tiny C launcher), one `go.mod` with compile-time type safety between CLI and daemon, one native distribution artifact, and direct access to Go's container/networking libraries.
- **Negative:** Parsing the `--spec-fd` JSON spec in C requires care (small bounded schema or a minimal single-file parser such as `cJSON`), and adding a Python SDK later will introduce a second client implementation.
- **Reversibility:** High for `bunker-vm` — because `bunkerd` communicates with `bunker-vm` strictly over `--spec-fd` JSON, `stdin`/`stdout`/`stderr` pipes, and `vsock`, `bunker-vm` can be swapped to Rust (`spike-rs/`) without changing `bunkerd` or `bunker`.
