---
type: decision
area: net
tags: [dns, vpn, resolver]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (package 02 fork gate, advisor review 2026-11-28)
---

# One resolver for the whole process: net.DefaultResolver through the VPN

## Context
[[vpn-kill-switch]] requires every DNS lookup to go through the VPN. anacrolix/torrent v1.63.0 resolves UDP tracker names with `net.ResolveUDPAddr` and has no hook for it (`LookupTrackerIp` exists but is unused). On Windows, Go normally hands lookups to `GetAddrInfoW`, which the Windows DNS Client service answers outside our process and outside our dialer.

## Decision
At start, before any network code runs, quietTorrent sets `net.DefaultResolver.PreferGo = true` and `net.DefaultResolver.Dial` to the VPN-bound dialer, which ignores the DNS server address Go passes and sends the query to the VPN's DNS server. Go 1.27 checks `PreferGo` before any cgo preference, so `GODEBUG=netdns=cgo` cannot undo it (`net/conf.go`, `lookup_windows.go`). It is set once and never restored. The offline gate test in [[02-fork-gate]] shows the library's UDP tracker lookup reaching the hook.

## Alternatives
- Patch the fork to resolve through an injected function — one more patch to rebase, and other library code could still call the default resolver.
- Rewrite tracker URLs to IP literals before adding a torrent — breaks virtual hosting for HTTP(S) trackers and still needs a resolver.

## Consequences
- A dependency that builds its own `net.Resolver{}` bypasses this hook and would ask Windows DNS out of process, invisible to [[tech-process-sockets]]. Package 05 decides whether to build with `-tags netgo`, which forces the Go resolver everywhere and makes such lookups in-process sockets that the socket list sees. Decided in [[netgo-resolver]] (2026-11-28).
- The fork's symbol check ([[engineering-standards]] §4, §6) looks for `net.Lookup*`, `net.Resolve*` and `net.Resolver{}`.
- Tests that touch DNS set the same hook once in `TestMain` and never restore it.
