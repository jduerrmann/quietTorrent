---
type: decision
area: net
tags: [vpn, listener, incoming, scope]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation (package 05, advisor second opinion 2026-11-28, owner confirmed 2026-11-29)
---

# The MVP accepts no incoming peer connections; no listener in vpnnet

## Context
Package 05 was to provide a VPN-bound listener for `Client.AddListener`. Behind a VPN, peers can reach us only through a forwarded port, which is open (Q-002, Q-003). And the library's accept loop retries at once on every `Accept` error (`client.go` `acceptConnections`, fork v1.63.0), so a listener closed by the kill switch would make it spin at full CPU.

## Decision
`internal/vpnnet` has no listener. Package 06 sets `AcceptPeerConnections = false` and adds no listener; the client only dials out. The listener comes with VPN port forwarding, and must then block in `Accept` while the VPN is down and listen again when it returns.

## Alternatives
- A listener that blocks while down and re-listens on the same port — about 60 lines and its tests for connections nobody can make yet.
- A listener that simply closes — the accept loop spins.

## Consequences
Package 06 checks which port the client announces to trackers without a listener. Speed ideas that need incoming connections (Q-002) wait for port forwarding.
