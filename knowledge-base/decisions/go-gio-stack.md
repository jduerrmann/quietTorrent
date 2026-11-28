---
type: decision
area: ui
tags: [stack, gio, privacy]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (owner choice on Q-009, planning page "Open Source und Aufbau" round 2); advisor review 2026-11-28
---

# Go with a Gio window: one process, no browser engine

## Context
[[go-wails-stack]] planned a Wails window in WebView2. WebView2 is a Microsoft Chromium runtime that contacts Microsoft on its own (component updater, diagnostics), outside the VPN-bound dialer, and keeps doing so when the VPN drops. `go test` cannot see it, and its behavior changes with runtime updates. The owner asked for a more protected alternative (Q-009).

## Decision
The window is drawn with Gio (`gioui.org`, pure Go, Direct3D 11 on Windows, licence MIT or Unlicense). quietTorrent is one Go process with no browser engine and no Node toolchain. Design tokens and the DE/EN text catalogue are Go packages. Package 01 of [[plan-map]] is a spike that proves the choice before anything else is built on it: `CGO_ENABLED=0` build, file dialog, umlauts, DPI scaling, light and dark, zero sockets from the process, and a first screen-reader test (Q-010).

## Alternatives
- Wails with WebView2 sealed off (dead proxy, `--disable-background-networking`, navigation denied, disclosure) — fastest to style, screen readers work, but the runtime stays outside our tests and needs a traffic capture per release.
- Native Win32 controls through a pure-Go binding (`windigo`) — screen readers work, but dark mode is awkward and the look dated.
- Fyne — needs cgo and a C compiler on Windows.

## Consequences
- "Only Go touches the network" becomes testable: an import check in our module, a symbol check in the fork, and the OS socket list of the process compared with the recording dialer ([[engineering-standards]] §4–5). The Windows file dialog and certificate verification are checked for sockets of their own.
- Untrusted strings (torrent, file and tracker names) are drawn as text, never parsed by a browser engine.
- Gio has no screen-reader bridge on Windows (its Android backend has one; checked in the source mirror on 2026-11-28). Closing that gap is Q-010; until then the README says so.
- Widgets are built from Gio's material set and our tokens; the API is pre-1.0, so the version is pinned and updates are deliberate.
- If the spike fails, Q-009 comes back to the owner. Supersedes [[go-wails-stack]].
