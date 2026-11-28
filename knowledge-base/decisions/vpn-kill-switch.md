---
type: decision
area: net
tags: [vpn, privacy]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning round 1)
---

# With VPN mode on, the client connects only through the VPN adapter

## Context
Without upload the owner's IP still appears in tracker and peer lists. The owner will use Proton VPN and wants it integrated where possible.

## Decision
In VPN mode every socket binds to the VPN adapter through one dialer/listener. DNS lookups go through the tunnel to the VPN's DNS server, never through the Windows resolver. IPv6 is used only if the VPN tunnels it. If the adapter disappears or loses its address, all connections stop and the downloads pause; they resume only when the VPN is back. There is never a fallback to the normal line. Details: [[engineering-standards]] §4.

Updated 2026-11-28: DNS and IPv6 added after the rules review; a bound socket alone would still leak tracker names through system DNS and could leak over IPv6.

## Alternatives
- Keep running over the normal line when the VPN drops — exposes the real IP.
- No VPN support — the IP is always visible.

## Consequences
Proton-specific integration (adapter detection, port forwarding) is open ([[open-questions]] Q-003). A VPN hides the IP; it does not change what content may legally be downloaded.
