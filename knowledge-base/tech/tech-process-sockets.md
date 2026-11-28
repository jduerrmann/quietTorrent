---
type: tech
area: net
tags: [sockets, leak-check, windows]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (package 01)
---

# Process socket list

`internal/sockets` asks Windows which TCP and UDP sockets, IPv4 and IPv6, belong to one process. It is the OS-level half of the leak check planned in [[engineering-standards]] §4–5; today the Gio spike (`spikes/gio`) samples it.

## Interface
- `ForProcess(pid uint32) ([]Socket, error)` — all sockets of `pid` from `GetExtendedTcpTable` (`TCP_TABLE_OWNER_PID_ALL`) and `GetExtendedUdpTable` (`UDP_TABLE_OWNER_PID`), loaded from `iphlpapi.dll` in System32.
- `Socket` holds protocol (`tcp4`, `tcp6`, `udp4`, `udp6`), local and remote `netip.AddrPort` (remote is zero for UDP), the TCP state (`MIB_TCP_STATE`) and the owning PID.

## Invariants
- Read-only: the package opens no socket and imports no `net` package outside its tests (`net/netip` only).
- Table parsing is pure and tested against hand-built buffers that follow the iphlpapi row layouts (24, 56, 12 and 28 bytes); a table shorter than its entry count is an error, never a partial read.
- The Windows test opens loopback sockets only (TCP connections over IPv4 and IPv6, UDP over IPv4 and IPv6) and checks every field, including remote address and TCP state, against the OS tables for the test's own PID.

## Limits
- A sample is a snapshot; a socket opened and closed between two samples is missed. Callers sample often (the spike used 250 ms); the planned seeder test also records through the dialer.
- UDP rows carry no remote address, so a UDP `connect` target is not visible here.
- DNS through the Windows resolver is sent by the DNS Client service under another PID; it never shows up here. A lookup that bypasses our resolver must be caught by the dialer and resolver recording instead.
- Raw sockets and helper processes are not listed.
- IPv6 scope IDs are dropped, and dual-stack sockets appear in the IPv6 tables with 4-in-6 addresses; compare with `Addr().Unmap()`.
