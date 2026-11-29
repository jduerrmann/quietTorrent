---
type: tech
area: wire
tags: [seeder-test, invariant, testing]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation (package 03)
---

# Local seeder test

`internal/seedertest` is the proof of [[never-upload]] and the other download-only invariants ([[engineering-standards]] §5, [[seeder-byte-count-test]]): a client downloads a generated 4 MiB file from test peers and trackers on loopback while every byte it sends, every socket and every lookup is checked. The package holds only `_test.go` files plus `doc.go`.

## Invariants
- Offline: only 127.0.0.1, the name `tracker.test` (answered by an in-process DNS) and reserved addresses (192.0.2.0/24, 2001:db8::/32); no data from disk, no real torrents (`AGENTS.md` rule 6).
- `net.DefaultResolver` is set once in `TestMain` (`PreferGo`, `Dial` to the test DNS) and never restored ([[process-wide-resolver]]).
- The expected allowlist is written from the BEPs in `wire_test.go`, never taken from the library; extended handshake exactly `{m: {ut_metadata: n}}`.
- No fixed sleeps except windows that show something does *not* happen, each commented.
- Windows' clock is too coarse to order events around one moment: boundaries (client closed, bait delivered, stopped before close) use snapshots and arrival order.

## Build tags
- Untagged: `wire_test.go`, `wire_check_test.go` (frame parser and allowlist with unit tests) — part of every `go test ./...`.
- `windows && seedertest`: everything else, kept out of the default run while it is red (results in [[03-seeder-test]]): `go test -tags seedertest ./internal/seedertest/`.
- CI runs `go vet -tags seedertest ./...` so the tagged files keep compiling.

## Structure
| File | Role |
|---|---|
| `wire_test.go` | handshake and frame reader, `checker` (allowlist), encoders for test peers |
| `dns_test.go` | `TestMain`, test DNS (RFC 1035 stream format over `net.Pipe`), lookup log, DNS-down switch |
| `hooks_test.go` | `netRec`: stand-in for the VPN-bound dialer, UDP listener and resolver; records every call, admits only test endpoints, `dropVPN` closes all and refuses; socket `sampler` over `internal/sockets` and `unexpectedSockets` |
| `storage_test.go` | `countingStorage` around the file backend; classifies each read by call stack (`(*Torrent).hashPiece` = verification) |
| `peers_test.go`, `roles_test.go` | test peers on loopback: handshake, recording of every client frame and byte; `seeder` (unchoke gate, pause after half the blocks); `adversary` (one per phase × bait kind) |
| `tracker_test.go` | HTTP and UDP (BEP 15) tracker recording every contact; self-test in `tracker_selftest_test.go` |
| `client_test.go` | `newClientConfig`: the client under test (the fork with every download-only switch it offers), generated sample torrent |
| `scenario_test.go` | main scenario: before bait → unchoke → pause → during bait → release → completion bait → 5 s leave window → 2 s silence → close |
| `seeder_test.go`, `seeder_net_test.go` | `TestLocalSeeder`: one subtest per invariant of the §5 table |
| `scenarios_test.go` | local first (no network before a torrent is added), simulated VPN drop mid-download |
| `static_test.go` | import check of our module (`dialerPackages` exempt), symbol check of the fork's compiled files (`coveredForkCalls` exempt) |

## Working on X → read Y
- Changing the allowlist or §4 → `wire_test.go` and its unit tests first.
- Adding a fork patch → its case in `TestLocalSeeder`; [[02-fork-gate]] Results for the write paths.
- Adding the VPN dialer → `dialerPackages`; the hook stand-in mirrors its contract.
- Current red cases → [[03-seeder-test]] Results.
