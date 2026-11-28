---
type: plan
tags: [package, setup, spike, gio]
status: done
created: 2026-11-28
updated: 2026-11-28
source: conversation
---

# 01 — Setup and Gio spike

Plan: [[plan-map]]

## Goal
A Go module that builds with `CGO_ENABLED=0` and passes all checks, plus a throwaway Gio window that proves or refutes [[go-gio-stack]] on this machine.

## Scope
- Files/areas: `go.mod`, `go.sum`, `internal/sockets/` (list the process's own TCP/UDP sockets from Windows; reused by the seeder test in package 03), `spikes/gio/` (throwaway window), this package note.
- Module path `quiettorrent` until the GitHub repository existed; now `github.com/jduerrmann/quietTorrent`.
- Spike code is exempt from test-first ([[engineering-standards]] §3); `internal/sockets` parsing is not.
- Out of scope: GitHub repository and CI workflow (need the owner's OK, done when the repository is created), engine, real window design (package 07 starts with a planning page).

## Acceptance criteria
- [x] `go.mod` pins Go 1.27 and Gio; `gofmt`, `go vet`, `staticcheck`, `govulncheck`, `go test` clean; `CGO_ENABLED=0` build succeeds.
- [x] `internal/sockets` lists TCP and UDP sockets (IPv4 and IPv6) of a given process ID; tested red first.
- [x] Spike window builds without cgo; exe size recorded.
- [x] File dialog opens and returns a path.
- [x] German umlauts and ß render; screenshot taken.
- [ ] ~~Scaling follows the Windows display scale.~~ Moved to package 07: only 100 % here, and the owner keeps the display settings unchanged.
- [ ] ~~Light and dark follow the Windows app theme.~~ Dark verified; light moved to package 07 for the same reason.
- [x] Zero sockets from the process over the whole run (sampled every 250 ms), including while the file dialog is open.
- [x] One button is exposed to UI Automation with its name, checked with a UIA client (Q-010).
- [x] Results recorded below; [[go-gio-stack]] confirmed or Q-009 reopened.

## Checks
- Rule 12 Go checks; `go test ./internal/sockets` red then green.
- Spike run: socket list sampled every 250 ms for the process; UIA tree read from PowerShell (`System.Windows.Automation`).

## Results
Spike run 2026-11-28 on Windows 11 (100 % scale, dark app theme), Go 1.27.4, Gio v0.10.3, four 30-second runs driven by a PowerShell UIA script.

| Check | Result |
|---|---|
| `CGO_ENABLED=0` build | yes; spike exe 9.4 MB (`-s -w`) |
| File dialog (`gioui.org/x/explorer`, IFileOpenDialog via go-ole) | opens, returns the chosen path of a generated test file |
| Umlauts and ß | render correctly with the Go fonts |
| Scaling | Gio sets per-monitor DPI awareness v2 and handles `WM_DPICHANGED`; only 96 dpi available here, other scales untested |
| Theme | Gio has no theme API; reading `AppsUseLightTheme` from the registry works (dark verified). The title bar stays light: dark title bars need `DwmSetWindowAttribute` (package 07) |
| Sockets | 0 sockets in 4 × 119 samples at 250 ms, including 5–24 s with the file dialog open. Statically, `net` is linked through `golang.org/x/sys/windows` and `net/url` through `gioui.org/app`; no package of ours imports `net` outside `_test.go` |
| UI Automation | a pure-Go provider (WM_GETOBJECT on the subclassed HWND, COM vtables via `syscall.NewCallback`, no cgo) exposes the button with name, AutomationId, control type and bounding box; read with the .NET UIA client. Not covered: Invoke pattern, focus, events, hit-testing by coordinates, object lifetime; Narrator not listened to |
| Memory | about 128 MB working set while the file dialog was open; not measured idle |
| `govulncheck` | Gio pulls `golang.org/x/image` v0.26.0 with four TIFF advisories; pinned to v0.48.0, clean |

Dependency licences: MIT, BSD-2-Clause (dbus), BSD-3-Clause, Unlicense/MIT, Apache-2.0; all GPL-3.0-compatible. Tools pinned in `go.mod` (`go tool staticcheck`, `go tool govulncheck`); `golang.org/x/telemetry` comes only with them. `gioui.org/x/explorer` stays as the planned file dialog; it pulls `go-ole` on Windows and `godbus/dbus` and `git.wow.st/gmp/jni` for Linux and Android, which are not compiled on Windows. `golang.org/x/net` (`idna` only) comes with `gioui.org/app`.

Verdict: nothing found that refutes [[go-gio-stack]]; scaling above 100 % and the light theme move to package 07. For Q-010, exposing a Gio widget to UI Automation without cgo works in principle; a usable screen-reader bridge (actions, focus, events, lifetime) is still unproven work.

## Evidence
- Independent review by the advisor subagent, 2026-11-28: no must-fix. Resolved: OS test now checks remote address, TCP state and UDP over IPv6; tech note names the DNS-client, raw-socket and dual-stack limits; verdicts narrowed; sampling interval and static `net` links recorded; spike-only versus planned dependencies recorded; CONTRIBUTING toolchain wording; `uint64` count check; `Errno(uint32(r))` and full buffer return; double-hook guard in the spike; engineering standards use `go tool govulncheck` and exempt `_test.go` from the import check. Rejected: `status: done` is the package vocabulary of [[planning]].

## Resume here
Done. Scaling above 100 % and the light theme are acceptance criteria of package 07; the owner does not switch Windows settings, so they need another display or machine, or stay unverified. GitHub repository, fork and CI wait for the owner's OK; then package 02.
