# ADR 0002: Use `github.com/spf13/cobra` for the `bunker` CLI

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

The `bunker` CLI needs to support a Docker-like command surface from v1:

```bash
bunker run -d \
  --image python:3.12-slim \
  --mount ./examples:/workspace:ro \
  -- python /workspace/rogue_agent.py --mode hang
```

Alongside `run`, v1 also includes `ps`, `inspect`, `logs` (with `-f`), and `stop`. That requires:

1. **Subcommand dispatch** (`run`, `ps`, `inspect`, `logs`, `stop`)
2. **Paired short and long flags** (`-d` / `--detach`, `-f` / `--follow`)
3. **Repeatable flags** (`--mount`, and later `--env` and `--allow-net`, passed `0..N` times)
4. **Order-independent flags** (both `bunker logs -f <id>` and `bunker logs <id> -f`)
5. **Pass-through arguments after `--`** so guest flags (such as `--mode hang`) are forwarded untouched to the sandbox command rather than parsed by `bunker`

We want to choose a CLI parsing approach before implementing `cmd/bunker`.

## Considered Options

### Option A: Go Standard Library (`flag.NewFlagSet`)

Dispatch subcommands manually on `args[0]` and create a `flag.NewFlagSet` per subcommand.

**Pros:**
- Zero third-party dependencies in `go.mod`.
- Small, explicit control flow with no framework magic.
- Handles `--` pass-through natively via `fs.Args()`.

**Cons:**
- **Strict flag ordering:** `flag` stops parsing flags at the first positional argument, so `bunker logs <id> -f` silently treats `-f` as a positional argument instead of a flag.
- **No native short + long flag pairs:** `-d` and `--detach` must be registered separately and produce duplicated help output.
- **Manual repeatable flags:** Every repeatable flag (`--mount`, `--env`, `--allow-net`) requires a custom `flag.Value` implementation (`String()` and `Set(string) error`).
- **Manual help & usage text:** Subcommand trees, usage formatting, and shell completion must be hand-maintained.

### Option B: `github.com/spf13/cobra` (Chosen)

Define the CLI command tree with `github.com/spf13/cobra` (built on `github.com/spf13/pflag`).

**Pros:**
- **POSIX/GNU flag ergonomics out of the box:** Paired short/long flags (`BoolVarP`), order-independent flags (`bunker logs <id> -f` works), and built-in repeatable flags (`StringArrayVar`).
- **Explicit `--` support:** `cmd.ArgsLenAtDash()` cleanly separates `bunker` flags from the guest command argv.
- **Consistent help and extensibility:** Auto-generated `--help` per subcommand, clean subcommand growth (`pull`, `daemon`, `doctor`), and shell completion for free.
- **Industry standard in Go infrastructure CLIs:** Matches the mental model developers already have from `docker`, `kubectl`, `podman`, and `gh`.

**Cons:**
- Adds `github.com/spf13/cobra` and `github.com/spf13/pflag` to `go.mod`.
- Slightly larger compiled `bunker` binary and transitive dependency surface than stdlib `flag`.
- Easy to couple business logic to Cobra if handlers are written inline inside `RunE` without a clean layer boundary.

## Decision

We adopt **Option B (`github.com/spf13/cobra`)** for `cmd/bunker`.

To prevent Cobra from leaking into application logic, we enforce a strict four-layer split:

1. **Entrypoint (`main`)** — passes OS args, `stdout`/`stderr`, and signals into the root command and maps returned errors to process exit codes.
2. **Parse & Normalize (`cmd/bunker`)** — the *only* layer that imports `cobra`/`pflag`. Parses flags, validates CLI inputs, resolves caller-shell context (relative `--mount` paths via `filepath.Abs`, `--env KEY` from the caller's environment), and constructs typed API request structs.
3. **Command Handler** — executes user-facing workflows (`run -d`, foreground `run`, `ps`, `logs`, `stop`) against a small `Client` interface and writes formatted output to `io.Writer`.
4. **Daemon Client (`internal/api`)** — speaks HTTP/SSE over `~/.bunker/bunkerd.sock` with zero dependency on Cobra.

### Implementation Guardrails
- Use `StringArrayVar` (not `StringSliceVar`) for `--mount`, `--env`, and `--allow-net` so commas inside values are never split unexpectedly.
- Configure `SilenceUsage: true` and `SilenceErrors: true` on the root command so runtime errors from `bunkerd` do not dump full CLI usage text and error printing stays owned by the entrypoint.
- Construct commands via constructor functions (`newRootCmd(...)`) rather than package-level globals so tests can execute commands cleanly in parallel with isolated `bytes.Buffer` streams.

## Consequences

- **Positive:** Developers get familiar POSIX flag behavior (`-d`, `--mount`, `bunker logs <id> -f`, `-- <guest cmd>`) immediately without hand-rolling flag plumbing, and future `bunker.yaml` loading plugs cleanly into the Parse & Normalize layer.
- **Negative:** `go.mod` takes on `spf13/cobra` and `spf13/pflag`, and contributors must respect the boundary keeping Cobra out of `internal/`.
- **Reversibility:** High — because Cobra is isolated to `cmd/bunker`'s Parse & Normalize layer, swapping parsers later would not affect command handlers, `internal/api`, or `bunkerd`.
