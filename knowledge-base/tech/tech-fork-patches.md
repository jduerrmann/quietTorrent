---
type: tech
area: wire
tags: [fork, patches, allowlist, seeder-test]
status: active
created: 2026-11-29
updated: 2026-11-29
source: conversation (package 04)
---

# Fork patch set

The fork `github.com/jduerrmann/torrent`, branch `quiettorrent` on upstream v1.63.0 (`876900f`), carries the patches below (pinned commit `6b7042d`); quietTorrent pins it with the `replace` in `go.mod` ([[fork-on-public-github]]). Every patch is marked `quietTorrent:` in a comment, so `git grep "quietTorrent:"` lists them all. Rules: [[engineering-standards]] §4 (what may be sent), §6 (update checklist). Rationale: [[fork-anacrolix-torrent]], [[never-upload]].

## Invariants
- A patch removes a source; it never adds a config switch, so no setting can turn a source back on.
- Every patch has a seeder case ([[tech-seeder-test]]); a patch without one is not done.
- The fork's write side is not trusted alone: our stream filter checks every byte ([[outgoing-frame-filter]]).

## Patches
| Upstream site | Change | Reason | Seeder case |
|---|---|---|---|
| `peerconn.go` `(*PeerConn).have` | no-op | never announce pieces | `FailClosed/SendsOnlyAllowlistedFrames` |
| `peerconn.go` `(*PeerConn).postBitfield` | no-op | never announce pieces | same, with the late peer |
| `client.go` `(*PeerConn).sendInitialMessages` | extended handshake is exactly `{m: …}`; no have-all, have-none, bitfield, allowed-fast set or DHT port | §4 handshake keys | `FailClosed/ExtendedHandshakeHasExactlyUtMetadata` |
| `peerconn.go` `makeBuiltinLtepProtocols` | only `ut_metadata` (no `ut_holepunch`, no `ut_pex`) | §4 `m` holds only `ut_metadata` | same |
| `peerconn.go` `(*PeerConn).onReadExtendedMsg`, case `ut_holepunch` | ignored | holepunch off, no relay, no dial | `NeverUpload/AnswersNothingToAdversarialPeers` |
| `client.go` `(*Client).dialAndCompleteHandshake` | no rendezvous request when a dial fails | holepunch off | same |
| `client.go` `(*Client).gotMetadataExtensionMsg`, request case | ignored, neither answered nor rejected | never send metadata | same |
| `client.go` `(*Client).dialAndCompleteHandshake` | dial context cancelled when the torrent closes; no handshake on a closed torrent | silence after `stopped` | `LeaveTheSwarm/DialInFlightAtCompletionSendsNothing` |
| `client-tracker-announcer.go` `nextAnnounceEvent` | no `completed` event | §4 trackers | `LeaveTheSwarm/SendsStoppedWhenDone` |
| `client.go` `(*Client).initiateHandshakes` | never sets the BEP 52 upgrade bit | hybrids run as v1; the filter allows only the extension bit | every case (the sample is a hybrid) |
| `torrent.go` `(*Torrent).startScrapingTracker` | one announce stream per tracker, for the canonical (v1) info hash | hybrids leave with one `stopped` | `LeaveTheSwarm/IsSilentAfterStopped` |
| `peerconn.go` `(*PeerConn).onHashRequest` | ignored, nothing read | §4 ignored requests | `NeverUpload/AnswersNothingToAdversarialPeers` (hash request bait) |
| `peerconn.go` `(*PeerConn).fastEnabled` | always false | no have-all, have-none, reject, allowed fast | `FailClosed/SendsOnlyAllowlistedFrames` |
| `peerconn.go` `(*PeerConn).uploadAllowed` | always false | never upload, whatever `NoUpload` says | `NeverUpload/*` |
| `pexconn.go` `(*pexConnState).Init` | never enables PEX | PEX off, whatever `DisablePEX` says | `NeverUpload/AnswersNothingToAdversarialPeers` (PEX bait) |
| `client.go` `NewClient` | error if `TrackerDialContext`, `HTTPDialContext` or `TrackerListenPacket` is nil | no fallback to the standard library | `TestForkOpensNoSocketsOutsideHooks` |
| `tracker/udp/socket.go` `(*Socket).getConn` | error instead of `net.ListenPacket` | same | same |

## Our side
| Package | Role |
|---|---|
| `internal/wirefilter` | pure allowlist parser: handshake bytes released as judged, frames when complete; extended payloads judged by content (exact `{m: {ut_metadata: n}}` or a BEP 9 request), so the peer's ID mapping is not needed; first violation is final |
| `internal/vpnnet` `Filtered`, `PeerDialer(report)` | every peer connection writes through the filter; a violation closes it and is passed to `report` (message type only), so a source the patches miss shows instead of silently stalling ([[tech-vpn-net]]) |
| `internal/swarm` `NewConfig` | download-only switches, peer ID `-QU0010-`, user agent `quietTorrent/0.1.0`, empty client version, MSE off, only the extension bit, discard logger; no hooks (the caller adds vpnnet's) |
| `internal/swarm` `LeaveWhenComplete` | drops the torrent when every piece is verified and keeps it reachable until the client closes, because the announcer holds dropped torrents weakly and would skip `stopped` |
| `go.mod` | `godebug x509usefallbackroots=1` and the fallback root bundle imported by `swarm` ([[fallback-roots]]) |

Settings that stay off by config are named exceptions in the symbol check, with their count per file ([[tech-seeder-test]]).

## Working on the fork
- Clone next to the repository (`C:\Projects\torrent`), branch `quiettorrent`. A local, uncommitted `go.work` with `use .` and `replace github.com/anacrolix/torrent => ../torrent` builds against the clone; it must repeat every `godebug` line of `go.mod`, which workspace mode ignores. CI has no `go.work` and builds the pinned fork.
- If the Go proxy could not reach GitHub on its first lookup, `sum.golang.org` keeps a 404 for that version for up to an hour; wait and retry, never turn the checksum database off.
- New pin: push the branch (owner's OK), set the `replace` line to the new pseudo-version `v0.0.0-<UTC commit time>-<12-char commit>`, then `GOWORK=off go mod tidy` and the checks without the workspace.
- Upstream's own tests: most build a client without hooks and fail on the `NewClient` check by design; the seeder test is the acceptance, not upstream's suite.

## Limits
- v2-only torrents are not tested: with piece layers in the `.torrent` no hash request should be needed, but if one is sent the filter closes the connection (Q-012 in [[open-questions]]).
- The fork lays out a hybrid by its v2 file tree, so a single-file hybrid lands in a folder named after the torrent.
- A dial that completes in the instant between the closed check and the handshake write can still send one handshake; the window is a few instructions.
- The filter sees MSE ciphertext as an invalid handshake, so MSE must stay off (it closes such a connection).
- `sentHaves` bookkeeping, `sendAllowedFastSet`, `trySendHolepunchRendezvous`, the holepunch handler, the v2 hash answer and the PEX and upload paths stay as dead code behind an early return (`if true { return … }`), to keep the rebase small.
