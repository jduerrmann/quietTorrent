---
type: decision
area: dist
tags: [open-source, repository, publishing]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (owner choice on Q-007, planning page "Open Source und Aufbau" round 1)
---

# quietTorrent is open source and public from the start

## Context
Q-007 asked whether and when to publish. "Never upload" is a claim that only open code lets others check.

## Decision
The repository is public from the start. Every commit is visible; the first release follows package 09 of [[plan-map]]. The repository carries the usual public files (README, LICENSE, CONTRIBUTING, SECURITY, PRIVACY, CHANGELOG, issue and pull request templates). Licence: [[gpl-3-licence]].

## Alternatives
- Private first, public after package 08 (real-swarm and leak checks passed) — calmer while building, two steps.
- Stay private — no upkeep for others, but the exe may not be passed on without the fork's sources.

## Consequences
- Nothing personal goes into the repository: no real downloads (rule 6), no account names, no details of the owner's machine beyond what the project needs. The repository is `github.com/jduerrmann/quietTorrent` (created 2026-11-28, private vulnerability reporting on).
- The README names legitimate uses (metered or upload-restricted links, privacy), states that the tool does not change the legal status of any content, and says plainly what quietTorrent does on the wire. The peer ID is honest.
- Expect pushback from parts of the BitTorrent community and bans on private trackers; the README says so.
- CI on GitHub Actions starts once the remote exists (`AGENTS.md` rule 12).
