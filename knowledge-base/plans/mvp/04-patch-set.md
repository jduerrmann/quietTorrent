---
type: plan
tags: [package, fork, allowlist, wire]
status: done
created: 2026-11-29
updated: 2026-11-29
source: conversation (planning page package 04, round 1)
---

# 04 — Patch set

Plan: [[plan-map]]

## Goal
The fork sends only what [[engineering-standards]] §4 allows and the client leaves the swarm by itself, proven by a green seeder test without the build tag.

## Scope
- Fork: local clone `C:\Projects\torrent`, branch `quiettorrent` on upstream v1.63.0 (`876900f`); used through an uncommitted `go.work`; push and the new `replace` pin only after the owner's OK.
- Our module: the frame filter ([[outgoing-frame-filter]]) called from `internal/vpnnet`; one package that builds the client config for the seeder test and the engine (06), including leaving the swarm; `go.mod` for [[fallback-roots]]; `internal/seedertest`; tech notes `tech-fork-patches` (new), [[tech-seeder-test]], [[tech-vpn-net]].
- Out of scope: the engine and resume data (06), the window (07), removing pion/WebTorrent (stays linked, off), a listener ([[no-incoming-connections-mvp]]).

## Decisions (owner, planning page 2026-11-29)
- Backstop: stream filter in our module; the owner left the choice to the lead, advisor's pick ([[outgoing-frame-filter]]).
- Leaving the swarm: our module watches completion, drops the torrent and keeps the handle; a fork patch only if the test shows a gap.
- No `completed` event, only `stopped`.
- IPv6 without tunnel: the VPN-bound dialer refuses before any socket; the seeder case becomes "refused at the guard, no socket".
- HTTPS: [[fallback-roots]], no fork patch.
- Identity: peer ID `-QU0010-`, user agent `quietTorrent/0.1.0`, both through config. `QU` was not found in public client lists (search 2026-11-29).
- Symbol findings: a missing hook is an error (`tracker/udp/socket.go`, a check in `checkConfig`); the rest are named exceptions with an expected count per file.

## Acceptance criteria
- [x] Sources patched in the fork: `have`, `bitfield`, extended-handshake keys other than `m`/`ut_metadata`, `ut_metadata` data, holepunch (advertised and handled), `completed` event, nil hooks; every patch listed with its test case in [[tech-fork-patches]].
- [x] Frame filter: pure parser, own tests (test first, expected values from BEP 3/9/10), holds frames until judged, caps buffered payload, closes on violation; a test through the real `PeerDialer` on loopback shows a forbidden frame never reaches the peer and closes the connection.
- [x] A seeder case connects a peer mid-download (`bitfield` with pieces held).
- [x] Leaving the swarm: `stopped` over HTTP and UDP, connections closed, no dial or byte after `stopped`, including a dial in flight at completion.
- [x] Every seeder case green with quietTorrent's own config; build tag `seedertest` removed.
- [x] Rule 12 checks green with `CGO_ENABLED=0` (against the local clone); `golang.org/x/crypto/x509roots/fallback` is BSD-3-Clause.
- [x] Advisor review resolved; owner OK for the fork push, the pin and the commit (2026-11-29); checks rerun without `go.work` against the pushed pin `6b7042d`.

## Checks
- Rule 12 Go checks, the seeder test (§5) in the normal `go test ./...`; real-swarm check not run (package 08).

## Risks
- A source the patches miss closes connections in a real swarm (owner marked relevant): the mid-download case and the filter's violation (message type only) find it; package 06 logs the violation, package 08 watches for it.

## Results
- With `swarm.NewConfig` and `LeaveWhenComplete`: `stopped` reaches both trackers, connections close, silence follows. The new in-flight case was red first (68-byte handshake to the slow peer after `stopped`), green after the dial-context patch.
- Filter tests red against a stub (16 of 16), then green.
- Hybrid sample: red first (the filter closed all 17 connections on the v2 upgrade bit; a second announce stream for the v2 hash after `stopped`), green after the upgrade-bit and one-announce patches.
- Control: with the `bitfield` call put back, `SendsOnlyAllowlistedFrames` fails on the filter's report for the late peer; reverted.
- Seeder test green 10 of 10 runs (`-count=10`), about 8 s each.
- Upstream's own tests in the fork mostly fail on the nil-hook check by design ([[tech-fork-patches]]).
- Workspace mode ignores `godebug` in `go.mod`; the local `go.work` repeats it (found by `TestEveryResolverUsesGoDNS`).

## Evidence
- Advisor second opinion 2026-11-29 before building (filter in our module, leaving in our module with the handle kept, `bitfield` as a source, process-wide fallback roots, nil-hook patches plus counted exceptions): adopted.
- Independent review (advisor, read-only) 2026-11-29: no leak path found. Fixed: hybrid/v2 (must-fix: upgrade bit, hash request answered with a storage read; now a hybrid sample, one announce per tracker), violations hidden from the test and from our module (`PeerDialer(report)`, `checkAllowlist` fails on a report), config-held sources patched (`fastEnabled`, `uploadAllowed`, PEX `Init`), IPv6 case asserts the attempt reaches the hook, in-flight setup counts a dial the drop cancelled, a failed underlying write ends the filtered conn, fallback-roots wording. Open for the owner: v2-only torrents (Q-012).

## Inputs for package 06
- `cfg := swarm.NewConfig(store)`, then the hooks from [[05-vpn-dialer]] ("Inputs for package 06"), `cl.AddDialer(g.PeerDialer(report))` with `report` logging the `*wirefilter.Violation` (message type only); after `AddTorrent`, `swarm.LeaveWhenComplete(cl, t)`. On exit: wait a bounded time for `stopped` before `Client.Close`, which sends no UDP `stopped`.
- Web seeds stay off until Q-011 is answered; v2-only torrents per Q-012. Refuse to start if `GODEBUG` in the environment sets `x509usefallbackroots` or `netdns`.

## Resume here
Done. Fork commit `6b7042d` on `quiettorrent` is pinned; package 06 starts from "Inputs for package 06" above. Q-011 and Q-012 open for 06.
