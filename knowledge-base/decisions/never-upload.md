---
type: decision
area: wire
tags: [invariant, privacy]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning round 1, preset "stumm")
---

# The client never sends file data and never announces pieces

## Context
Even with upload throttled, a client that sends `bitfield` and `have` invites requests and shows peers it holds pieces. The owner wants a client that uploads nothing.

## Decision
The client looks like a peer that has nothing: it sends no file data, no piece announcements and no metadata, ignores incoming requests without reading from disk, and leaves the swarm when done. Every outgoing frame passes a fail-closed allowlist. The exact message list lives in [[engineering-standards]] §4.

Updated 2026-11-28 after the advisor review: requests are ignored instead of rejected, since a reject is itself a message outside the allowlist.

## Alternatives
- Throttle upload to a minimum — still uploads.
- Upload nothing but announce pieces honestly — invites requests that stall and reveals the download state.

## Consequences
Peers see a client that has nothing; tit-for-tat peers may serve it less. Every change to wire code runs [[seeder-byte-count-test]]. Listed as invariant in `AGENTS.md` rule 5.
