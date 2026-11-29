---
type: decision
area: wire
tags: [protocol, fork, library]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation (owner choice on Q-001) and advisor review 2026-11-28
---

# Fork anacrolix/torrent and close every upload path

## Context
The protocol base was open (Q-001). Writing everything takes months; [[anacrolix-torrent]] already has `NoUpload`, but still sends `bitfield`/`have`, reads requested data from disk and may serve metadata.

## Decision
The client builds on a fork of `anacrolix/torrent`, pinned to a tag (v1.63.0 or newer without GO-2026-6894) and wired in through a `replace` directive. The patch set stays small and listed in the fork. Two conditions are part of the decision:

1. **Fail-closed outgoing allowlist** at the fork's single write point: every frame is checked by message ID and extended ID; anything else is dropped and the connection closed.
2. **One VPN-bound dialer and resolver** for every socket and DNS lookup the library makes: peers, trackers, webseeds, and anything else.

The patch set implements [[engineering-standards]] §4 (allowlist, ignored requests, features that are off, tracker behavior); each patch is listed with its test case in `tech/tech-fork-patches.md` (§6).

**Gate:** if package 02 of [[plan-map]] finds no single write choke point, or not all sockets can be funnelled through one dialer, this decision falls back to an own peer wire protocol with libraries for trackers only.

## Alternatives
- Everything own — the strictest guarantee, months of work.
- Own peer wire protocol, trackers and DHT from libraries — the upload-relevant code is ours; more work than the fork, the fallback if the gate fails.
- `NoUpload` without a fork — breaks [[never-upload]].

## Consequences
Piece picking, storage and speed tuning come from upstream; magnet links and DHT become cheaper later ([[torrent-files-first]]). Upstream updates are rebased onto the patch set; the fork is a public GitHub fork ([[fork-on-public-github]]). The seeder test is allowlist-based and adversarial ([[seeder-byte-count-test]]). Requires Go 1.27 (toolchain download). Gate passed on 2026-11-28 ([[02-fork-gate]]). The location in condition 1 is superseded by [[outgoing-frame-filter]] (2026-11-29): the check sits on the peer connection in our module, not at a write point in the fork.
