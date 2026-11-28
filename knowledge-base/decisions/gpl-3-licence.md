---
type: decision
area: dist
tags: [licence, open-source]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (owner choice on Q-008, planning page "Open Source und Aufbau" round 2)
---

# quietTorrent's own code is GPL-3.0

## Context
The repository is public from the start ([[public-from-the-start]]). The fork of anacrolix/torrent stays MPL-2.0 ([[fork-on-public-github]]). The promise "never upload" is only worth as much as others can check it, also in modified builds (Q-008).

## Decision
quietTorrent's own code is licensed under GPL-3.0-only. The fork keeps MPL-2.0; MPL-2.0 §3.3 allows combining it into a GPL work.

## Alternatives
- MPL-2.0 — one licence for app and fork, but a modified build may add closed files.
- MIT — a closed build could carry the "never upload" label unchecked.

## Consequences
Anyone distributing a modified build must publish its full source. New dependencies need a GPL-3.0-compatible licence (MIT, BSD, Apache-2.0, MPL-2.0, Unlicense); `AGENTS.md` rule 4 and [[engineering-standards]] §6. Contributions are accepted under the same licence (CONTRIBUTING.md).
