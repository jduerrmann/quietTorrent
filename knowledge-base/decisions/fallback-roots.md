---
type: decision
area: net
tags: [tls, certificates, vpn]
status: active
created: 2026-11-29
updated: 2026-11-29
source: conversation (planning page package 04; advisor second opinion 2026-11-29)
---

# Go verifies every certificate against embedded roots

## Context
With nil `RootCAs`, Go on Windows hands chain building to the Windows verifier, which may fetch intermediates or revocation lists outside the VPN-bound dialer ([[02-fork-gate]]). The fork builds one `tls.Config` (HTTP tracker) and two transports with no TLS config.

## Decision
`go.mod` sets `godebug x509usefallbackroots=1` and `internal/swarm`, which every build with the torrent client links, imports `golang.org/x/crypto/x509roots/fallback`, so every TLS connection in the process is verified by Go's own verifier against the embedded root bundle. No fork patch.

## Alternatives
- Patch `RootCAs` into the fork's HTTP tracker — leaves the other transports, and any future site, with the Windows verifier.
- Refuse `https://` trackers in the MVP — some torrents would not load at all.

## Consequences
Roots age with the release; a release takes the current module version. A `GODEBUG` in the environment could switch it off, which joins the start-up refusal planned for `netdns` in package 06. A test checks that the setting is built into the binary; offline tests cannot show that Windows would have fetched anything.
