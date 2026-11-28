---
type: note
tags: [product, scope]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (product planning rounds 0–1 and rules planning, 2026-11-28)
---

# quietTorrent — Overview

## Goal

Download torrents without the PC ever sending file data to other peers.

## Why

qBittorrent 5.3.0 always uploads at least 1 KiB/s to at least one peer: an upload limit of 0 means "unlimited" there, and so does 0 upload slots. No setting gets it to zero ([[build-not-buy]]).

## How it works

1. The owner opens a `.torrent` file in a small Gio window without a browser engine ([[go-gio-stack]]); magnet links come later ([[torrent-files-first]]).
2. With VPN mode on, the client connects only through the VPN adapter (Proton VPN); if the VPN drops, everything stops ([[vpn-kill-switch]]).
3. The client asks the tracker for peers, requests pieces, verifies each hash and writes the files to `Downloads\quietTorrent` ([[download-defaults]]).
4. It never sends file data, never announces its pieces and never serves metadata ([[never-upload]]).
5. When the download is complete, it tells the tracker `stopped` and leaves the swarm.

## Success criteria (MVP)

- A freely licensed test torrent (Debian ISO) downloads completely and its checksum matches.
- The local seeder test shows 0 bytes of file data and no piece announcements from the client ([[seeder-byte-count-test]]).
- After completion the client leaves the swarm at once.
- With VPN mode on, pulling the VPN stops all connections; no socket, DNS lookup or IPv6 packet goes over the normal line.
- One `.exe` on Windows 11; UI in German and English ([[bilingual-de-en]]).

## Non-goals (for now)

- No seeding, no upload of any kind, no ratio features.
- No macOS or Linux.
- No magnet links and DHT in the first version.
- No telemetry and no automatic update check.

## Known tradeoff

Peers that reward uploaders may serve the client slowly; seeds usually still deliver. Whether the speed loss can be avoided is open ([[open-questions]] Q-002).
