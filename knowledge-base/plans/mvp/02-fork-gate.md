---
type: plan
tags: [package, fork, gate, spike]
status: done
created: 2026-11-28
updated: 2026-11-28
source: conversation
---

# 02 — Fork gate

Plan: [[plan-map]]

## Goal
Decide the gate of [[fork-anacrolix-torrent]]: does the fork have a single write point for everything sent to peers, and can every socket and DNS lookup go through injected functions? Pass → packages 03–04 build on the fork; fail → own peer wire protocol.

## Scope
- Files/areas: `go.mod` (require v1.63.0, `replace` with the fork), `spikes/forkgate/` (offline experiments), this note.
- Upstream: anacrolix/torrent v1.63.0 (commit `876900f`, 2026-11-17), pinned through the fork `github.com/jduerrmann/torrent` at the same commit; no patch yet.
- Spike: exempt from test-first; its findings become seeder-test cases in package 03.
- Out of scope: patches (package 04), the VPN-bound dialer itself (package 05).

## Acceptance criteria
- [x] Fork wired in via `replace`; all rule 12 checks green.
- [x] Every path that writes to a peer connection is listed; a single write point for messages is named.
- [x] Every socket, listen and lookup path of the library is listed with the injection that covers it or the patch it needs.
- [x] An offline test shows tracker (HTTP and UDP), web seed, peer and DNS paths reaching injected recorders, with no socket of the process outside them; a control shows the socket list sees a real listener.
- [x] Licence inventory of the module graph.
- [x] Advisor second opinion on the gate verdict; owner informed.

## Results

**Write side.** All peer-wire messages (21 call sites) pass `peerConnMsgWriter.writeToBuffer` (`peer-conn-msg-writer.go`); the only other bytes on a peer connection are the keep-alive written in `run()`, the BitTorrent handshake (`connBtHandshake` → `pp.Handshake`: protocol string, reserved bits, info hash, peer ID) and the MSE handshake. So condition 1 holds as four fixed byte paths, not one function: `writeToBuffer` (whose error `write()` discards, so a filter there can drop but not close), the keep-alive, the handshake (reserved bits from `ClientConfig.Extensions`) and MSE (off with `HeaderObfuscationPolicy{RequirePreferred: true, Preferred: false}`). Since quietTorrent supplies the only dialer and listener, a stream filter around their `net.Conn` in our own module (68-byte handshake, then length-prefixed frames checked by ID) would be one point covering all four paths, able to close the connection, and outside the patch set that is rebased on updates (advisor 2026-11-28). Package 04 chooses between the two.

**Network side** (v1.63.0, product code only):

| Path | Covered by |
|---|---|
| peer TCP/uTP sockets, listen and dial (`socket.go`) | `DisableTCP`, `DisableUTP`; own `Client.AddDialer` / `AddListener` |
| HTTP trackers | `TrackerDialContext` |
| UDP trackers: socket | `TrackerListenPacket` |
| UDP trackers: name lookup (`net.ResolveUDPAddr` in `tracker/udp/socket.go`) | no hook: `LookupTrackerIp` exists but is unused. Covered by [[process-wide-resolver]] |
| HTTPS trackers and web seeds: certificate check | not covered: `tracker/http/client.go` sets no `RootCAs`, so Windows builds the chain and may fetch intermediates or revocation lists outside the dialer. Web seeds can get our own `WebTransport`; trackers need a patch (embedded roots) |
| nil hooks | fail open: a nil `TrackerListenPacket`, `TrackerDialContext` or `HTTPDialContext` falls back to the standard library. Package 04 makes a nil hook an error |
| web seeds, metainfo fetches | `HTTPDialContext` (`WebTransport` nil) |
| WebSocket trackers, WebRTC (pion) | `DisableWebtorrent`; pion is still linked |
| DHT | `NoDHT` |
| UPnP port mapping | `NoDefaultPortForwarding` |
| BEP 14 local service discovery (multicast) | off unless `LocalServiceDiscovery` is set |
| PEX | `DisablePEX` |
| holepunch (`ut_holepunch`) | always advertised in `makeBuiltinLtepProtocols`: needs a patch |

**Offline test** (`spikes/forkgate`, reserved names and addresses, every recorder refuses, resolver hook set once in `TestMain`): HTTP tracker, DNS, web seed, peer and UDP-tracker listen all reached their recorders; sampled every 100 ms until then and one second more, Windows listed no socket of the process. Control: with TCP on loopback, the socket list sees the library's listener. Limits: a missed path would still send a real DNS query or SYN; the list cannot see lookups made by the Windows DNS service; only `http://` was exercised.

**Licences** (`CGO_ENABLED=0`, Windows, 80 modules): MIT, BSD, ISC, Apache-2.0, MPL-2.0 (anacrolix), Unlicense/MIT; all GPL-3.0-compatible. No Go file carries an MPL "Incompatible With Secondary Licenses" notice. `go-llsqlite/adapter` (no licence file) and `go-libutp` are cgo-only and not built.

**Verdict:** gate passed; the fork route holds (advisor concurs). Inputs for package 04: where the allowlist sits (four paths in the fork, or one stream filter in our module), extension bits, holepunch advertisement, nil hooks as errors, embedded roots for HTTPS trackers, consider dropping the pion/WebTorrent code. Inputs for package 05: [[process-wide-resolver]] and the `-tags netgo` question.

## Evidence
- Advisor second opinion and independent review, 2026-11-28: verdict sound with two qualifications (four byte paths; dependencies building their own `net.Resolver`), both recorded above. Resolved: resolver hook set once in `TestMain` (must-fix, a late announcer could otherwise reach Windows DNS), HTTPS and nil-hook rows, test limits stated, CI builds every step with `CGO_ENABLED=0` on a pinned `windows-2025` runner with a timeout and no cancelling of `main` runs, decision [[process-wide-resolver]] with `net.Resolve*` in the symbol check, polling instead of a fixed 6 s wait.
- `govulncheck -show verbose` listed four advisories in required but uncalled modules; raised `go.opentelemetry.io/otel*` to v1.47.0, `pion/dtls/v3` to v3.1.4 and `pion/stun/v3` to v3.1.5 (same licences); clean, build and tests green.

## Resume here
Gate passed. Package done once committed; next packages 03 (seeder test) and 05 (VPN dialer), which can run in parallel.
