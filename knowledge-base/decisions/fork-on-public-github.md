---
type: decision
area: process
tags: [fork, repository, licence]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (owner choice on Q-006, planning page "Open Source und Aufbau" round 1)
---

# The fork lives as a public GitHub fork of anacrolix/torrent

## Context
[[fork-anacrolix-torrent]] needs a home for the patch set (Q-006). GitHub forks of a public repository are always public; MPL-2.0 requires the changed files to be available once a binary is distributed.

## Decision
The fork is a public GitHub fork of `anacrolix/torrent` on the owner's account. The patch set lives on a branch on top of the pinned upstream tag; quietTorrent pins it with a `replace` directive in `go.mod`. Upstream updates are rebased onto the patch set ([[engineering-standards]] §6).

## Alternatives
- Private copy as its own repository — GitHub cannot make a fork of a public repository private; updates only through a second remote.
- Copy under `third_party/` in this repository — every update by hand; the advisor advised against it.

## Consequences
The fork shows only the patches and satisfies MPL-2.0 from the start. The fork is `github.com/jduerrmann/torrent`, created on 2026-11-28 with the owner's OK. The `replace` pin and the patch list (`tech/tech-fork-patches.md`) are created in package 02 of [[plan-map]].
