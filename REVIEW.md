---
extends:
- SnishaperTeam/review-guidelines:frontend.md
- SnishaperTeam/review-guidelines:backend/api.md
- SnishaperTeam/review-guidelines:core.md
---

# REVIEW.md

## What matters in this repository

- Preserve per-instance isolation of the elevated core RPC. The token lives in the per-user config dir (`core_rpc_token`, mode 0600), is compared with `subtle.ConstantTimeCompare`, and is verified by `verifyHandshake` before `ServeConn` on every connection. Never relax the handshake, move the token beside the executable, or drop the ownership check when the token file is removed.
- Treat ECH injection, TLS-RF fragmentation, QUIC reconstruction, MITM routing, and `rules/config.json` grouping as protocol-critical: a change that silently alters mode semantics (direct / MITM / ECH / SNI-fake) can break connectivity without any compile error.
- Treat proxy start/stop, `EnableSystemProxy` / `DisableSystemProxy`, and TUN up/down as high-risk state transitions. Restart paths must restore proxy and log-capture state and wait for the old process to exit before starting a new one; zero-gap restarts can race TUN teardown and degrade the dataplane.
- Keep `snishaper-core` pinned in `go.mod`. No local copies of core packages, no `replace` directives, no runtime reading of build metadata — `buildChannel` and `buildVersion` are injected via Go ldflags.
- Keep zh / en / ru key trees identical with matching `{param}` placeholders. Because `t()` returns the key itself on a miss, use `label === key ? fallback : label` and guard dynamic keys; `t(key) || 'fallback'` is dead code.

## Severity calibration

- **Critical**: RPC token exposure or bypass that lets a local unprivileged process drive the elevated core; privilege escalation; traffic interception/downgrade; data loss from config or rules overwrites; system proxy left enabled after proxy shutdown.
- **Warning**: missing validation, unsafe defaults, untested edge cases, i18n drift, state not restored after core restart, unbounded goroutine or retry loops, missing `recover` on TUN/Wintun paths.
- Do not flag formatting-only differences when tooling already enforces them.

## Core-specific review focus

- The core runs elevated on a fixed loopback port (`127.0.0.1:18933`). `AuthArgs` alone is not sufficient protection — every RPC must be gated by `verifyHandshake` plus `peerProcessAllowed`.
- `StartTUN` / `StopTUN` and their RPC handlers need `recover`: Wintun device and gvisor stack operations can panic, which otherwise kills the child core and drops all GUI RPCs.
- All Go builds need the `with_gvisor` tag; without it TUN fails with "gVisor is not included in this build". Headless CLI builds use `-tags "with_gvisor headless"`.
- `pkg/sysproxy` is only a thin facade over the core `sysproxy.Manager`; keep call sites unchanged and route `SUDO_USER` through `sysproxy.WithRunAsUser`.
- Core-owned functionality belongs in `snishaper-core`, not in this repository. Changes there require a version bump in `go.mod`.

## Verification expectations

- Any Go change: `go build -tags with_gvisor ./...` passes. Existing Go tests under `app/` and `core/` are run in CI with `go test -tags with_gvisor ./...`; add or update tests for RPC token, TUN status, and restart behavior when touching those paths.
- Frontend changes: `tsc --noEmit` is authoritative — `vite build` does not type-check. Cover aria-label / placeholder / title / toast strings with `t()` and keep all three locale files in sync.
- `app_system.go` / `app_api.go`: verify proxy start/stop and system proxy toggle end to end.
- Core client changes: verify TUN readiness and that `wintun.dll` is present; confirm a stale token cannot shut down a newly started core.
- `rules/config.json`: verify site grouping and MITM / ECH mode selection.
- Release assets: confirm `buildChannel` comes from ldflags (not manifest at runtime), no x86 packages for Linux/Darwin, and no pfx or password is shipped with signed packages.
