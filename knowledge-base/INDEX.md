---
type: moc
tags: [index]
created: 2026-11-28
updated: 2026-11-29
source: conversation
---

# Index — Master map

Entry point for agents and the owner. Working rules: root `AGENTS.md`. Conventions and budgets: `CLAUDE.md` in this folder.

## Working on X → read Y

| Task | Read |
|---|---|
| Any code change | root `AGENTS.md`, [[engineering-standards]] (§1 size, §3 test first) |
| Wire messages, the allowlist, the fork's patch set | [[tech-fork-patches]], [[outgoing-frame-filter]], [[never-upload]], [[fork-anacrolix-torrent]], [[fork-on-public-github]], [[engineering-standards]] §4–6, [[anacrolix-torrent]] |
| Trackers, .torrent files, magnet links, DHT | [[torrent-files-first]], [[engineering-standards]] §4, [[glossary]] |
| Sockets, DNS, VPN, kill switch, Proton VPN | [[tech-vpn-net]], [[vpn-kill-switch]], [[process-wide-resolver]], [[engineering-standards]] §4, [[open-questions]] Q-003 |
| Seeder test, leak checks | [[seeder-byte-count-test]], [[engineering-standards]] §5, [[tech-process-sockets]] |
| Downloads, resume data, settings | [[download-defaults]], [[engineering-standards]] §2 |
| Window, texts, look, accessibility | [[go-gio-stack]], [[bilingual-de-en]], [[plain-own-look]], [[open-questions]] Q-010 |
| Publishing, licence, releases | [[public-from-the-start]], [[gpl-3-licence]], root `README.md`, `PRIVACY.md` |
| Multi-session work, resuming | [[active-plans]], [[planning]] |
| A product or scope question | [[overview]], [[decisions]], [[open-questions]] |
| Delegating work, independent review | root `CLAUDE.md`, `AGENTS.md` rule 11 |
| Writing a note | `CLAUDE.md` in this folder, `templates/` |

## Rules

- root `AGENTS.md` — project rules for every contributor and agent: context, invariants, data, design, docs, agents, checks, commits
- [[engineering-standards]] — code size, data safety, test first and test levels, networking and leaks, seeder test, dependencies

## Product

- [[overview]] — what quietTorrent is, success criteria, MVP scope and non-goals
- [[decisions]] — MOC of all decision records
- [[open-questions]] — unresolved product and technical questions; search before asking
- [[active-plans]] — ongoing multi-session work → plan maps → packages
- [[planning]] — how plans are cut into packages, tracked, resumed and archived
- [[glossary]] — BitTorrent terms (choke, bitfield, BEPs …) and what quietTorrent does with each

## Tech

- [[tech-process-sockets]] — `internal/sockets`: the process's TCP/UDP sockets from Windows, for the leak check
- [[tech-seeder-test]] — `internal/seedertest`: local seeder test with allowlist, adversarial peers, recording hooks; how to run it
- [[tech-vpn-net]] — `internal/vpnnet`: the one place that opens sockets and resolves names, bound to the VPN, with kill switch
- [[tech-fork-patches]] — the fork's patch set with its seeder cases, our filter and client setup, how to work on the fork

## Research

- [[anacrolix-torrent]] — Go library: NoUpload behavior, what still leaves the client, licence, cgo, versions (partly verified)

## Approval artefacts

Planning pages from 2026-11-28 in `.claude/plans/`: `product-plan.md` (rounds 0–1), `rules-and-knowledge-base.md` (round 1) and `open-source-and-structure.md` (rounds 1–2). The answers are recorded in [[decisions]] and root `AGENTS.md`.
