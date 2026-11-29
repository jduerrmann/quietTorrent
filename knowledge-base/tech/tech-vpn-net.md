---
type: tech
area: net
tags: [vpn, dialer, dns, kill-switch, ipv6, windows]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation (packages 05, 04)
---

# VPN-bound networking

`internal/vpnnet` is the only package of quietTorrent that opens sockets and resolves names. A `Guard` binds every socket to the selected VPN adapter, sends every lookup to that adapter's DNS server through the tunnel, and refuses everything while the VPN is gone. Rationale: [[vpn-kill-switch]], [[process-wide-resolver]], [[netgo-resolver]], [[vpn-adapter-detection]], [[no-incoming-connections-mvp]].

## Invariants
- **Fail closed.** A new or nil `*Guard` is down: every method returns `ErrDown` and opens nothing. There is no unbound mode and no fallback to other adapters.
- **Bound twice.** Every socket gets the VPN address of its family as local address and `IP_UNICAST_IF` / `IPV6_UNICAST_IF` with the adapter's index in its `Control` hook. Windows takes the IPv4 index in network byte order (host order is rejected) and refuses an index that no longer exists, so a stale binding cannot open a socket on another route. Networks are always explicit (`tcp4`, `udp6` …); no socket is dual-stack.
- **IPv6 only if tunnelled.** A v6 address, `tcp6` or `udp6` is refused with `ErrFamilyOff` unless the binding has a routable IPv6 address.
- **Destinations inside the tunnel.** Loopback, link-local, multicast, broadcast, unspecified and zoned destinations are refused (`ErrNoRoute`), on dial and on every UDP `WriteTo`, because the library picks UDP tracker addresses per datagram.
- **DNS through the tunnel.** `DialDNS` ignores the server Go passes and dials the binding's first DNS server on port 53 through the same bound path; no server means `ErrNoDNS`. The UDP conn it returns stays a `net.PacketConn`, which Go's resolver needs to frame queries as UDP. `go.mod` has `godebug netdns=go`, so every resolver in the process uses Go's DNS client ([[netgo-resolver]]).
- **Allowlist on every peer connection.** `PeerDialer(report)` returns its conns wrapped by `Filtered`: every write passes `internal/wirefilter`, and the first forbidden frame is not written, closes the connection and is passed to `report` (message type only) ([[outgoing-frame-filter]]). After a violation or a failed write every later write fails. The wrapper embeds the `net.Conn` interface, so no `ReadFrom` fast path bypasses `Write`.
- **Kill switch.** Each binding is a generation. When the binding goes away or changes (index, address or DNS), the old generation's context is cancelled (dials in flight stop) and every conn and packet conn opened in it is closed. A socket that finishes dialling after that is closed on registration. An unchanged list keeps every connection.

## Structure
- `select.go` (pure, any OS): `Interface`, `Binding`, `Pick(ifs, match)`, `IsProton`, `routable`. Rules in [[vpn-adapter-detection]].
- `ifaces_windows.go`: `Interfaces()` from `GetAdaptersAddresses`; only addresses in the DAD state "preferred", plus each adapter's DNS list.
- `guard_windows.go`: `Guard`, `New`, `InstallDefaultResolver`, `Update`, `Watch`, `Current`; generations and their bookkeeping.
- `dial_windows.go`: `DialContext`, `DialDNS`, `ListenPacket`, `PeerDialer`, `Filtered`, and the conn wrappers that leave the books on `Close`.
- `bind_windows.go`: the `unicastIf` socket option.

Data flow: `Watch` calls the list function at the interval the caller passes, runs `Pick` and swaps the generation on change; a failing list counts as down; when `Watch` ends the guard is down. Polling is enough because the binding, not the poll, prevents leaks; the interval is only the reaction time. Host names in `DialContext` are resolved by the guard's own `net.Resolver{PreferGo, Dial: DialDNS}` and the allowed addresses are tried one after another.

## Library hooks
| Hook (fork v1.63.0) | Guard method |
|---|---|
| `ClientConfig.TrackerDialContext`, `HTTPDialContext` | `DialContext` |
| `ClientConfig.TrackerListenPacket` | `ListenPacket` |
| `Client.AddDialer` | `PeerDialer(report)` (network `tcp`; the library tries every dialer for every peer) |
| `net.DefaultResolver` (UDP tracker names) | `InstallDefaultResolver(g)` once at start |
| `Client.AddListener` | none: `AcceptPeerConnections = false` ([[no-incoming-connections-mvp]]) |

## Limits
- Tests run on loopback: 127.0.0.2 and ::1 stand in for the tunnel, a fake DNS server answers on 127.0.0.1, `reach` and `dnsPort` are test knobs. They do not show that the binding forces traffic into a real tunnel, nor Proton's adapter facts ([[vpn-adapter-detection]]).
- `ListenPacket("udp")` takes IPv4 whenever it is on, so such a socket cannot reach an IPv6-only UDP tracker even when IPv6 is tunnelled; `udp6` can.
- `Watch` calls `onChange` in its poll loop; a blocking callback delays the next poll.
- An interface index of 0 turns its family off: as `IP_UNICAST_IF` it would mean any interface.
- Wrapped TCP conns are no `*net.TCPConn`, so the library's `SetLinger(0)` is skipped; closes are graceful.
- Only the first DNS server is used; lookups fail if it does not answer.
- Lookup errors from Go name the DNS server from the Windows configuration, which may be a LAN address; keep them out of default logs.
- The Go resolver still reads the local hosts file.

## Working on X → read Y
- Wiring the guard into the client → this note's hook table, [[02-fork-gate]] Results, [[05-vpn-dialer]] inputs for 06
- Adapter rules, Proton → [[vpn-adapter-detection]], [[open-questions]] Q-003
- Leak checks → [[tech-process-sockets]], [[engineering-standards]] §4–5
