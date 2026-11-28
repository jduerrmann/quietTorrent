---
type: decision
area: process
tags: [scope]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning round 0)
---

# Own download-only client instead of configuring an existing one

## Context
The owner wants to download torrents without uploading anything. qBittorrent 5.3.0 treats an upload limit of 0 and 0 upload slots as "unlimited", so at least 1 KiB/s to one peer always remains.

## Decision
Build an own client in which no code path sends file data at all.

## Alternatives
- Transmission with upload limit 0 — zero only by setting, not measured, still announces pieces.
- Download through a seedbox or debrid service — the PC never joins the swarm, but costs a subscription and the server uploads instead.
- Keep qBittorrent at 1 KiB/s and 1 slot — not zero.

## Consequences
The guarantee has to be proven by a test ([[seeder-byte-count-test]]), not assumed. Downloads may be slower ([[open-questions]] Q-002). The owner's IP stays visible in the swarm without a VPN ([[vpn-kill-switch]]).
