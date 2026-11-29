---
type: plan
tags: [plan-map, mvp]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation (after the fork decision and advisor review)
---

# MVP — Plan map

## Goal
A single `.exe` that downloads a `.torrent` through Proton VPN without sending file data or piece information, proven by the local seeder test ([[overview]] success criteria).

## Packages

| # | Package | Outcome | Depends on | Status |
|---|---|---|---|---|
| 01 | [[01-setup-and-gio-spike|setup-and-gio-spike]] | Go module, Go 1.27 toolchain, staticcheck, govulncheck, `CGO_ENABLED=0` build; Gio spike: file dialog, umlauts, DPI, light/dark, zero sockets, one button read by Narrator (Q-010), OS socket list of the process; with the owner's OK: GitHub repository with private vulnerability reporting, CI workflow — else Q-009 returns ([[go-gio-stack]]) | — | done |
| 02 | [[02-fork-gate|fork-gate]] | Public fork `github.com/jduerrmann/torrent` wired in via `replace` ([[fork-on-public-github]]); licence inventory of its module graph ([[engineering-standards]] §6); spike confirms a single write choke point and that every socket and DNS lookup can go through one dialer and resolver — else fall back ([[fork-anacrolix-torrent]] gate) | 01 | done |
| 03 | [[03-seeder-test|seeder-test]] | Allowlist-based local seeder test with adversarial peer, recording dialer and resolver, tracker checks; red against unpatched upstream ([[tech-seeder-test]]) | 02 | done |
| 04 | patch-set | Patches for [[engineering-standards]] §4 with `tech/tech-fork-patches.md` (patch → test case); seeder test green | 03 | todo |
| 05 | [[05-vpn-dialer|vpn-dialer]] | One VPN-bound dialer and resolver, DNS through the tunnel, IPv6 only if tunnelled, kill switch, Proton adapter detection (Q-003); no listener ([[no-incoming-connections-mvp]]) | 02 | done |
| 06 | engine | Open a .torrent, download to Downloads\quietTorrent, resume data in %APPDATA%\quietTorrent, 50 peers, events for the UI | 04, 05 | todo |
| 07 | window | Planning page for the window first (`AGENTS.md` rule 7), then the Gio UI in DE/EN with tokens and bundled fonts, light and dark following Windows, dark title bar, correct at display scales above 100 %; screen-reader support as decided in Q-010 | 06 | todo |
| 08 | real-swarm | Owner-run: Debian ISO through Proton VPN, checksum, VPN pull test, DNS and IPv6 leak check, speed against qBittorrent (Q-002) | 07 | todo |
| 09 | exe | One release `.exe`, build notes in a dist tech note | 08 | todo |

Packages 03 and 05 can run in parallel after 02. Package files are created when work on them starts ([[planning]]).

## Risks
- Gate in 02 fails → own peer wire protocol; 03 stays valid, 04 and 06 grow.
- Speed without upload far below qBittorrent → owner decides on expectations after 08.
- Upstream security fixes → rebase the patch set; the seeder test decides.

## Resume here
Package 01 done; scaling and light theme moved to 07. Repository `github.com/jduerrmann/quietTorrent` and fork `github.com/jduerrmann/torrent` exist (2026-11-28). CI workflow added. Package 02 done: gate passed, the fork route holds. Next: packages 03 and 05 in parallel.
