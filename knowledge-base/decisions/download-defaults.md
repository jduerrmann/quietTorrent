---
type: decision
area: storage
tags: [defaults]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning round 1 presets)
---

# Downloads land in Downloads\quietTorrent, resume after interruption, at most 50 peers

## Context
Small defaults agreed as presets in the product planning. The folder was first called `Downloads\Leech`; renamed on 2026-11-28 to match the app name.

## Decision
- Default download folder: `%USERPROFILE%\Downloads\quietTorrent`. Settings and resume data live in `%APPDATA%\quietTorrent`.
- Interrupted downloads resume at the next start; verified pieces are kept ([[engineering-standards]] §2).
- At most 50 peer connections per torrent.

## Alternatives
- Ask for a folder at first start — one more step for a private tool.

## Consequences
Resume data is versioned and crash-safe. The folder and peer limit may later become settings.
