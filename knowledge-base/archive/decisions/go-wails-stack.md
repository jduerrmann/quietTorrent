---
type: decision
area: process
tags: [stack]
status: archived
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning round 1, rules planning round 1)
---

# Go with a Wails window, delivered as one .exe

Superseded on 2026-11-28 by [[go-gio-stack]]: WebView2 reaches Microsoft outside the VPN dialer.

## Context
The owner wants a slim app with its own window on Windows 11. WebView2 is part of Windows 11, and the owner is used to web frontends.

## Decision
The client is written in Go. The window is a Wails app: Go backend, HTML/TypeScript frontend in WebView2. The build produces a single `.exe`.

## Alternatives
- Python 3.12 — every start needs Python.
- Fyne — Go only, but its own non-Windows look and limited design.
- Native Win32 controls from Go — tiny, but dated and hard to style.

## Consequences
Two languages and a frontend build. Wails v2 or v3 is open ([[open-questions]] Q-005). WebView2 could load web resources on its own and bypass the VPN dialer, so the frontend bundles everything, sets `default-src 'self'` and reaches the network only through Go ([[engineering-standards]] §4).
