---
type: tech
area: wire
tags: [seeder-test, invariant, testing]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation (packages 03, 04)
---

# Local seeder test

`internal/seedertest` is the proof of [[never-upload]] and the other download-only invariants ([[engineering-standards]] §5, [[seeder-byte-count-test]]): a client downloads a generated 4 MiB file from test peers and trackers on loopback while every byte it sends, every socket and every lookup is checked. The package holds only `_test.go` files plus `doc.go`.

## Invariants
- Offline: only 127.0.0.1, the name `tracker.test` (answered by an in-process DNS) and reserved addresses (192.0.2.0/24, 2001:db8::/32); no data from disk, no real torrents (`AGENTS.md` rule 6).
- `net.DefaultResolver` is set once in `TestMain` (`PreferGo`, `Dial` to the test DNS) and never restored ([[process-wide-resolver]]).
- The expected allowlist is written from the BEPs in `wire_test.go`, never taken from the library; extended handshake exactly `{m: {ut_metadata: n}}`. Because the outgoing filter keeps forbidden frames from the test peers, `FailClosed/SendsOnlyAllowlistedFrames` also fails on every violation the filter reports.
- No fixed sleeps except windows that show something does *not* happen, each commented.
- Windows' clock is too coarse to order events around one moment: boundaries (client closed, bait delivered, stopped before close) use snapshots and arrival order.

## Running
- Part of every `go test ./...` on Windows (about 8 s); `wire_test.go` and `wire_check_test.go` build on any OS, the rest is `//go:build windows`.
- The symbol check lists the fork as the build sees it: the pinned fork in CI, the local clone when a `go.work` points at it ([[tech-fork-patches]]).

## Structure
| File | Role |
|---|---|
| `wire_test.go` | handshake and frame reader, `checker` (allowlist), encoders for test peers |
| `dns_test.go` | `TestMain`, test DNS (RFC 1035 stream format over `net.Pipe`), lookup log, DNS-down switch |
| `hooks_test.go` | `netRec`: stand-in for the VPN-bound dialer, UDP listener and resolver; records every call, admits only test endpoints, refuses IPv6 peers, wraps peer conns with the real `vpnnet.Filtered` and records every violation it reports, holds dials to the slow peer until released, `dropVPN` closes all and refuses; socket `sampler` over `internal/sockets` and `unexpectedSockets` |
| `storage_test.go` | `countingStorage` around the file backend; classifies each read by call stack (`(*Torrent).hashPiece` = verification) |
| `peers_test.go`, `roles_test.go` | test peers on loopback: handshake, recording of every client frame and byte; `seeder` (unchoke gate, pause after half the blocks); `adversary` (one per phase × bait kind) |
| `tracker_test.go` | HTTP and UDP (BEP 15) tracker recording every contact; self-test in `tracker_selftest_test.go` |
| `client_test.go` | `newClientConfig`: `swarm.NewConfig` with the recording hooks; generated sample torrent, a BEP 52 hybrid (v1 pieces, v2 file tree and piece layers hashed by the test itself) |
| `scenario_test.go` | main scenario: before bait → unchoke → pause → during bait and the late peer (added while the client holds pieces, never named by a tracker) → release → completion (`swarm.LeaveWhenComplete`) and completion bait → 5 s leave window → release of the held dial to the slow peer → 2 s silence → close |
| `seeder_test.go`, `seeder_net_test.go` | `TestLocalSeeder`: one subtest per invariant of the §5 table |
| `scenarios_test.go` | local first (no network before a torrent is added), simulated VPN drop mid-download |
| `static_test.go` | import check of our module (`dialerPackages` exempt), symbol check of the fork's compiled files (`coveredForkCalls` exempt, each with its reason and expected count per file) |

## Limits
- The hooks are a stand-in: the real `vpnnet.Guard` cannot be driven on loopback here, so IPv6 refusal and the kill switch are proven in `internal/vpnnet`'s own tests; this test shows the fork's IPv6 attempt reaches the hook and no IPv6 socket exists.
- The VPN-drop scenario runs against the stand-in, which refuses by construction once down.
- `bitfield` is covered for a peer that arrives mid-download; resuming with pieces on disk comes with resume data (package 06).
- Hybrid torrent only (which runs as v1); v2-only torrents and web seeds (off in `swarm.NewConfig`) are not exercised.

## Working on X → read Y
- Changing the allowlist or §4 → `wire_test.go` and its unit tests first.
- Adding a fork patch → its case in `TestLocalSeeder`, its row in [[tech-fork-patches]].
- Changing the VPN dialer → the hook stand-in mirrors its contract.
