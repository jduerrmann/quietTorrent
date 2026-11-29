---
type: decision
area: net
tags: [vpn, proton, adapter, ipv6, dns]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (package 05, advisor second opinion 2026-11-28)
---

# The VPN adapter is the one usable match; DNS and IPv6 come from that adapter

## Context
[[vpn-kill-switch]] binds every socket to the VPN adapter, but no VPN is installed yet and Proton VPN's adapter names, DNS server and IPv6 behaviour on Windows are model knowledge only ([[open-questions]] Q-003).

## Decision
- **Selection:** `vpnnet.Pick` takes an injected match function and accepts exactly one adapter that is up, matches and has a routable address. None or several means down; the choice is never guessed. The default match `IsProton` looks for "protonvpn" in the friendly name or driver description (unverified names: "ProtonVPN", "ProtonVPN TUN", "TAP-ProtonVPN Windows Adapter V9").
- **Addresses:** the first routable address per family: not loopback, link-local, multicast, unspecified or site-local `fec0::/10`. Private IPv4 and unique local IPv6 (`fc00::/7`) count, since a socket bound to them stays inside the tunnel. IPv6 is on only when the adapter has such an IPv6 address ("routable" in [[engineering-standards]] §4).
- **DNS:** only the adapter's own DNS servers, filtered the same way and to the families that are on (this drops Windows' placeholder `fec0:0:0:ffff::1-3`). No server means every lookup is refused; there is no hard-coded Proton DNS and no fallback to other adapters.

## Alternatives
- Hard-code Proton's DNS (believed to be 10.2.0.1) — unverified, and wrong for other configurations.
- Any adapter that looks like a VPN (WireGuard, TAP, Wintun) — guesses between several VPNs; the injected match allows it later without a change here.
- Let the user pick the adapter in the window — possible later through the same match function; a UI question for package 07.

## Consequences
Package 08 checks the Proton facts with Proton connected (`Get-NetAdapter`, `Get-NetIPAddress`, `Get-DnsClientServerAddress`). If Proton sets no DNS server on its adapter, tracker names cannot be resolved and the owner decides on a remedy (Q-003).
