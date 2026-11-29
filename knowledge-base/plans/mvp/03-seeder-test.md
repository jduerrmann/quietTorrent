---
type: plan
tags: [package, seeder-test, invariant]
status: done
created: 2026-11-28
updated: 2026-11-29
source: conversation
---

# 03 — Seeder test

Plan: [[plan-map]]

## Goal
The allowlist-based local seeder test of [[engineering-standards]] §5 exists, runs offline, and is red against the unpatched fork for exactly the reasons package 04 must fix.

## Scope
- Files/areas: `internal/seedertest/` (test-only, described in [[tech-seeder-test]]), CI step `go vet -tags seedertest ./...`, this note, the package 03 row in [[plan-map]], [[engineering-standards]] §4 (extended-handshake wording) and §5 (build-tag exception).
- Out of scope: patches (package 04), the VPN-bound dialer (package 05; the test has a stand-in), the product client setup (packages 04/06).

## Acceptance criteria
- [x] Local seeder, HTTP and UDP tracker and test DNS on loopback; every frame the client sends is parsed; any message ID or extended ID outside the §4 allowlist fails, unknown IDs included; exact reserved bits and extended-handshake keys asserted.
- [x] Adversarial peers send `interested`+`request`, `ut_metadata` request, BEP 52 hash request, PEX and holepunch before, during (client holds verified pieces) and at completion, one peer per kind and phase; a subtest fails if a phase did not happen as required.
- [x] Byte budget per peer; storage reads outside hash verification fail.
- [x] Recording dialer, UDP listener and resolver (set once in `TestMain`, never restored) plus the OS socket list; anything outside the test endpoints fails.
- [x] Tracker checks: `uploaded=0`, `stopped` after completion, nothing afterwards; the file downloads and matches.
- [x] One case per invariant of the §5 table, honest identity included; static import and fork symbol checks.
- [x] Red cases recorded below; `main` and CI stay green (build tag `seedertest`).
- [x] Advisor review resolved.
- [ ] Owner's OK to commit.

## Checks
- Default run (CI): `go test ./...` runs only the allowlist unit tests; CI also vets the tagged files.
- Red run: `$env:CGO_ENABLED=0; go test -tags seedertest -count=1 -v ./internal/seedertest/` (~15 s, Windows).
- Rule 12 checks with `CGO_ENABLED=0`; vet and staticcheck also with `-tags seedertest`.

## Results

Run against the unpatched fork with the best upstream config (`newClientConfig`: TCP/uTP/DHT/PEX/WebTorrent/web seeds/LSD/port mapping off, `NoUpload`, no `Seed`, `DisableIPv6`, MSE off, extension bits LTEP only). Stable over 3 runs unless marked.

| Case | Result | Reason (input for package 04) |
|---|---|---|
| FailClosed/SendsOnlyAllowlistedFrames | red | `have` to every peer after each verified piece; extended-handshake keys (next row); `ut_holepunch` messages (relay to the seeder, replies to adversaries); `ut_metadata` data |
| FailClosed/ExtendedHandshakeHasExactlyUtMetadata | red | keys `v`, `reqq`, `e`, `yourip`, `metadata_size`; `m` advertises `ut_holepunch` |
| FailClosed/HandshakeHasOnlyTheExtensionBit | green | config `Extensions` |
| NeverUpload/AnswersNothingToAdversarialPeers | red | `ut_metadata` request → metadata data (all phases); holepunch rendezvous → `connect` relayed to the seeder; holepunch connect → a dial attempt to the named address (refused by the hook) and a reply. `request` (peer with a full bitfield, re-request on unchoke), hash request and PEX: no answer |
| NeverUpload/StaysUnderTheByteBudgetPerPeer | green | `NoUpload` |
| NeverUpload/ReadsStorageOnlyToVerifyHashes | green | `NoUpload` |
| LeaveTheSwarm/ReportsUploadedZero | green | |
| LeaveTheSwarm/SendsStoppedWhenDone | red | no `stopped` on completion; HTTP gets one only from `Client.Close`, UDP none |
| LeaveTheSwarm/IsSilentAfterStopped | red | follows from the missing `stopped` |
| LeaveTheSwarm/ClosesPeerConnectionsWhenDone | red | the six adversaries that received `ut_metadata` or holepunch bait stay connected until `Client.Close`; the others are dropped at completion |
| LeaveTheSwarm/OpensNoConnectionAfterCompletion | red 2 of 3 | the dial caused by the holepunch connect bait at completion |
| HonestIdentity/PeerIDHasOwnAzureusPrefix | red | `-GT0003-` (upstream's code) in handshake and announces |
| HonestIdentity/UserAgentNamesQuietTorrent | red | `anacrolix-torrent/v1.63.0` |
| NoVPNBypass/UsesOnlyTestEndpointsAndTestDNS | red | the holepunch dial attempts above |
| NoVPNBypass/DialsNoIPv6WithoutATunnel | red | despite `DisableIPv6`, a dial to the IPv6 peer from the tracker's `peers6` (refused by the hook) |
| OnlyGo/OpensNoSocketOutsideTheHooks | green | |
| Setup/EveryPhaseRanAsRequired, DownloadsTheFileWithMatchingContent | green | |
| TestLocalFirstNoNetworkBeforeTheFirstUserAction | green | |
| TestNoVPNBypassVPNDropStopsEverything | green | against the hook stand-in, which refuses by construction once down; rerun with the real dialer (05) |
| TestOurModuleImportsNoNetworkPackages | green | `dialerPackages` lists `internal/vpnnet` (package 05, added at the merge) |
| TestForkOpensNoSocketsOutsideHooks | red | `bep14.go` (5: resolve, multicast listen, dial); nil-hook fallbacks `client.go:344,348`, `tracker/http/client.go:75,77`, `wstracker.go:75,76` (`http.Client`/`Transport`), `tracker/udp/socket.go:56` (`net.ListenPacket`); `dialer/dialer.go:20`, `dialer/socks5.go:65`, `socket.go:49,74` |

**Controls** (run once, not committed): with `NoUpload=false` and `Seed=true`, `piece` and `unchoke` frames, the byte budget, storage reads (from `storagePieceReader.ReadAt`) and `uploaded=32768` all turn red; with built-in TCP on, the socket list reports the library's own listener and dials. So the green cases can fail.

**Open points for package 04:** replace `newClientConfig` with quietTorrent's own setup and remove the build tag once green; IPv6 — honour `DisableIPv6` for tracker peers or accept a refusal at the dialer and relax the case; leaving the swarm — patch or engine, the test expects the client to do it itself; tighten the peer-ID check to the chosen prefix and the byte budget (a metadata answer of ~400 bytes fits today's budget, the allowlist catches it); per-site decision (patch or named exception) for each fork symbol finding; HTTPS tracker certificate fetches have no case yet.

**Limits:** `bitfield` never appears because the client holds no piece when it connects (no resume case); v1 torrent only, so v2's own outgoing hash requests are untested; a path both the hooks and the socket list miss would send a real SYN or DNS query to a reserved address; the socket list samples every 50 ms; `lookupsSince` can catch a straggler of an earlier test under `-count>1`.

## Evidence
- Owner decision 2026-11-28: the extended handshake carries exactly `m` with only `ut_metadata` (recorded in [[engineering-standards]] §4).
- Tracker and static checks written by the `coder` subagent from a brief; the lead read the code and fixed a missing `uploaded` counting as 0 and an out-of-range UDP event being masked.
- Advisor review 2026-11-29: 2 must-fix (IPv6 case red for a reason stored on allowed calls; bait counted on dead connections), 7 should-fix (positional extension IDs, parser aborts, phase preconditions, leave-swarm gaps, incomplete handshakes, symbol-check gaps, §5/CI). All fixed. Measuring the "flaky" leave case found a coarse-clock false green, now snapshot-based. Not taken: a nil-hook runtime case; the symbol check lists the fallbacks and 04 defines the error.
- Rule 12 checks green with `CGO_ENABLED=0`; `go mod tidy` leaves `go.mod`/`go.sum` unchanged.

## Resume here
Done once committed. Package 04 starts from the Results table and open points; package 05 adds its dialer directory to `dialerPackages` in `internal/seedertest/static_test.go` and reruns `TestNoVPNBypassVPNDropStopsEverything` with the real dialer.
