---
type: note
tags: [knowledge-base, documentation, conventions]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation
---

# Knowledge base — Conventions

The knowledge base of **quietTorrent**, for the owner and coding agents. Notes are written in English. Shared agent workflow lives in the root `AGENTS.md`; this note owns vault conventions and documentation budgets. The vault opens in Obsidian (templates folder linked).

## What belongs where

| Content | Lives in |
|---|---|
| Working rules for agents | root `AGENTS.md`, `engineering-standards.md` |
| Product overview and scope | `overview.md` |
| Operative code docs (architecture, protocol, invariants) — current state only, created with the code | `tech/` |
| Decision rationale (ADR-style) | `decisions/` (MOC: `decisions.md`) |
| Multi-session work plans | `plans/` (entry: `plans/active-plans.md`, rules: `planning.md`) |
| Open product and technical questions | `open-questions.md` |
| Research and reference material | `research/` |
| Transferable lessons learned | `learnings/` (created on first use) |
| Inactive material | `archive/` — moved here, never deleted |
| Real downloads, torrent names, info hashes, peer IPs | nowhere — never (`AGENTS.md` rule 6) |
| Secrets, VPN credentials, tokens | nowhere — never |

Grow lazily: new folders and MOCs only when a topic reaches ~5 notes. Images pasted in Obsidian land in `attachments/`.

## Budgets

- Hook lines (INDEX/MOC one-liners): ≤ 140 characters.
- Tech notes: target ≤ 16 KB; above 24 KB split into sub-notes plus a parent with a "working on X → read Y" map.
- Notes > 8 KB are read via section map (`rg -n "^## "`) plus the relevant sections; the head/invariants section always.
- Plan packages: 2–6 KB; plan map ~4 KB; a package's "Resume here" ~1 KB.

## Frontmatter (every note)

```yaml
---
type: note | decision | research | tech | plan | moc
area: wire            # decisions and tech notes; vocabulary below
tags: [..]
status: draft | active | done | archived
created: YYYY-MM-DD
updated: YYYY-MM-DD
source: conversation | url | manual | split from …   # origin only, one short phrase
---
```

`area:` vocabulary (fixed): `wire | discovery | storage | net | ui | dist | process` — one primary value, a second only for genuinely cross-area notes.

| Area | Covers |
|---|---|
| `wire` | peer wire protocol, handshake, extensions, the outgoing allowlist, metadata exchange |
| `discovery` | .torrent parsing, trackers (HTTP/UDP), magnet links, DHT, PEX |
| `storage` | piece hashing, writing files, resume data, download folder |
| `net` | sockets, VPN binding and kill switch, Proton VPN, port forwarding |
| `ui` | Gio window, widgets, i18n catalogue, design tokens, accessibility |
| `dist` | build, single exe, signing, updates |
| `process` | stack, languages, workflow, cross-cutting product rules |

## Naming and linking

- kebab-case, descriptive, no dates in names: `vpn-kill-switch.md`.
- Tech notes: `tech-<area-or-topic>.md`, flat in `tech/`.
- Wikilinks `[[note-name]]`. Every note is reachable from `INDEX.md` directly or via a MOC; plan packages via their plan map.
- New decision → hook line in `decisions.md`; new tech note → hook line in `INDEX.md`.

## Writing rules

- One concept per note; split instead of growing forever.
- Tech notes describe the current state only — no "coming soon", no dated status sections. History lives in git, rationale in `decisions/`.
- Preserve historical decision rationale; link a superseding decision instead of rewriting.
- Research notes say how verified their facts are; unverified claims are marked as such.
- AI-written or AI-edited notes carry `source:`; bump `updated:` on every edit.
- Search first; update an existing note instead of creating a near-duplicate. Archive, never delete.
