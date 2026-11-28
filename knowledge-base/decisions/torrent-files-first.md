---
type: decision
area: discovery
tags: [scope, magnet]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning round 1)
---

# The first version opens .torrent files; magnet links come later

## Context
Magnet links need metadata exchange and, without trackers in the link, DHT, the largest part of a client.

## Decision
The MVP opens `.torrent` files and talks to HTTP and UDP trackers. Magnet links and DHT follow later.

## Alternatives
- Magnet links with trackers from the start — medium effort, links without trackers fail.
- Magnet links with DHT — works almost always, most effort.

## Consequences
When magnet support comes, metadata is only requested, never served ([[never-upload]]); DHT participation is open ([[open-questions]] Q-004).
