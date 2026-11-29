---
type: decision
area: wire
tags: [allowlist, fail-closed, fork]
status: active
created: 2026-11-29
updated: 2026-11-29
source: conversation (planning page package 04, owner left the choice to the lead; advisor second opinion 2026-11-29)
---

# The outgoing allowlist is a stream filter in our module

## Context
[[fork-anacrolix-torrent]] condition 1 puts a fail-closed check "at the fork's single write point". Package 02 found four byte paths instead of one (`writeToBuffer`, keep-alive, BitTorrent handshake, MSE), and `write()` discards the error of `writeToBuffer`, so a check there can drop but not close ([[02-fork-gate]]).

## Decision
The fail-closed check is a stream filter in quietTorrent's own module, applied to every peer connection the VPN-bound dialer hands to the fork. It parses the 68-byte handshake and then length-prefixed frames, holds bytes until a frame is judged, and on anything outside the allowlist of [[engineering-standards]] §4 writes nothing more and closes the connection. It is a pure parser without `net`, shares no code with the seeder test's parser, and caps the buffered payload. The fork's patches still remove every source of disallowed frames; the filter is the backstop.

## Alternatives
- Checks inside the fork at the four byte paths — needs an extra patch to close on violation, and an upstream change can add a fifth path that the rebase does not flag.
- Both layers — two parsers, two sets of tests; no path the filter misses is known.

## Consequences
Supersedes the location in condition 1 of [[fork-anacrolix-torrent]]; the gate verdict stands. The filter sees MSE ciphertext if MSE were ever on, so MSE stays off. A source the patches miss closes connections in a real swarm instead of leaking; the log names the message type.
