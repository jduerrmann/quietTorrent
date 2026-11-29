---
type: plan
tags: [package, vpn, dialer, dns, kill-switch]
status: done
created: 2026-11-28
updated: 2026-11-29
source: conversation
---

# 05 — VPN dialer

Plan: [[plan-map]]

## Goal
One package that opens every socket and answers every lookup bound to the VPN adapter, with DNS through the tunnel, IPv6 only if tunnelled and a kill switch, ready for package 06 to wire into the client.

## Scope
- Files/areas: `internal/vpnnet/`, `go.mod` (`godebug netdns=go`), [[tech-vpn-net]], decisions [[netgo-resolver]], [[vpn-adapter-detection]], [[no-incoming-connections-mvp]], this note, row 05 of [[plan-map]], Q-003 in [[open-questions]].
- Out of scope: wiring into the client (06), the window and any adapter choice in the UI (07), the real check with Proton VPN (08), the release build with `-tags netgo` (09), a listener ([[no-incoming-connections-mvp]]).
- Test-first for the pure selection logic ([[engineering-standards]] §3); socket tests on loopback only, no internet (`AGENTS.md` rule 6).

## Acceptance criteria
- [x] Adapter detection behind an injected interface list: exactly one usable match or down; Proton recognised by name (unverified, Q-003); IPv6 only with a routable IPv6 address on the adapter; DNS only from the adapter.
- [x] Dialer, UDP packet listener and DNS dial bind to the VPN address and force the interface (`IP_UNICAST_IF` / `IPV6_UNICAST_IF`), read back from the socket in tests.
- [x] `net.DefaultResolver` with `PreferGo` and a `Dial` that ignores the passed server reaches the VPN DNS; the library's call pattern `net.ResolveUDPAddr` is tested.
- [x] `-tags netgo` question decided with an advisor second opinion ([[netgo-resolver]]).
- [x] Kill switch: going down or a changed binding closes every connection and packet conn and cancels dials in flight; nothing opens and nothing resolves until the VPN returns; an unchanged list keeps connections.
- [x] Adapters satisfy the fork's hook signatures (`torrent.Dialer`, `TrackerDialContext`, `HTTPDialContext`, `TrackerListenPacket`); a nil or down guard refuses, never falls back.
- [x] All rule 12 checks green with `CGO_ENABLED=0`.
- [x] Independent review resolved; committed after the owner's OK.

## Checks
- `gofmt -l .`, `go vet ./...`, `go tool staticcheck ./...`, `go tool govulncheck ./...`, `go test ./...`, `go build ./...`, all with `CGO_ENABLED=0`; `go mod tidy` leaves `go.sum` unchanged.
- The local seeder test (§5) does not exist yet (package 03); not run. Real-swarm check: not run (package 08).

## Results
- Selection tests red first (stubs: every assertion failed), then green.
- Windows readback of `IP_UNICAST_IF`: set takes network byte order, get returns host order, a host-order or unknown index is rejected with an error. So a vanished adapter makes the socket fail, not leak.
- Without `godebug netdns=go` the resolver test fails on the missing `DefaultGODEBUG` before any lookup; with it, a `net.Resolver{}` without `PreferGo` calls its own `Dial`.
- The library's accept loop spins on a closed listener, so no listener ([[no-incoming-connections-mvp]]).

## Inputs for package 06
- At start, before any network code: `g := vpnnet.New()`, `vpnnet.InstallDefaultResolver(g)`, then `go g.Watch(ctx, time.Second, vpnnet.Interfaces, vpnnet.IsProton, onChange)` (1 s is a proposal, a reaction time, not a leak window); `onChange(false)` pauses downloads, `onChange(true)` resumes them. `onChange` runs in the poll loop and must not block; it also sees the final `false` when `Watch` ends.
- `ClientConfig`: `TrackerDialContext` and `HTTPDialContext` = `g.DialContext`, `TrackerListenPacket` = `g.ListenPacket`, `DisableTCP`, `DisableUTP`, `NoDHT`, `DisablePEX`, `DisableWebtorrent`, `NoDefaultPortForwarding`, `AcceptPeerConnections = false`; then `cl.AddDialer(g.PeerDialer())`. No listener; IPv6 needs no config switch, the guard refuses it unless tunnelled.
- Open for 06: which port is announced without a listener; whether a "VPN mode off" exists and how it would get sockets (this package has no unbound mode); refusing to start if `GODEBUG` in the environment sets `netdns`.

## Evidence
- Advisor second opinion 2026-11-28 before building: keep UDP DNS conns a `PacketConn`, check every `WriteTo` destination, define and read back the socket options, explicit refusal on a nil guard; `godebug netdns=go` plus the tag in the release build; no listener; one `tcp` peer dialer; polling acceptable. All adopted.
- Independent review (advisor, read-only) 2026-11-28: no must-fix, no leak path found. Fixed: an interface index 0 now turns its family off (red, then green); the down and no-DNS lookup tests assert the cause (`ErrDown`, `ErrNoDNS`) instead of any error; a dial waiting for DNS ends within 2 s of the VPN dropping (end-to-end test); IPv6 `ListenPacket` test; zoned and broadcast dial destinations; `Watch` reports its final down; `Current` copies the DNS list; file names `_windows.go`; tech note limits. Not changed: `engineering-standards` §4 and [[vpn-kill-switch]] keep "dialer/listener", since a future listener must still come from this package. The owner confirmed [[no-incoming-connections-mvp]] on 2026-11-29.

## Resume here
Done. Package 06 starts from "Inputs for package 06" above. Proton detection by name stays unverified until package 08.
