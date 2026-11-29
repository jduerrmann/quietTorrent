---
type: moc
tags: [decisions]
created: 2026-11-28
updated: 2026-11-29
source: conversation
---

# Decisions — MOC

For browsing. Retrieval by area: `rg -l "^area:.*<area>" knowledge-base/decisions`.

## Process
- [[build-not-buy]] — Own download-only client instead of qBittorrent, Transmission at 0 or a seedbox
- [[go-wails-stack]] — Archived: Go with a Wails window in WebView2; superseded by [[go-gio-stack]]
- [[fork-on-public-github]] — The fork is a public GitHub fork of anacrolix/torrent, pinned via `replace`, rebased for updates
- [[seeder-byte-count-test]] — A local seeder records every message; any piece, bitfield, have or unchoke fails `go test`

## Wire
- [[never-upload]] — No piece, bitfield, have, unchoke or metadata ever; requests ignored; leave the swarm when done
- [[fork-anacrolix-torrent]] — Fork anacrolix/torrent with a fail-closed allowlist and one VPN-bound dialer; else own peer wire
- [[outgoing-frame-filter]] — The fail-closed allowlist is a stream filter on every peer connection in our module, not in the fork

## Discovery
- [[torrent-files-first]] — MVP opens .torrent files with HTTP/UDP trackers; magnet links and DHT later

## Storage
- [[download-defaults]] — Downloads\quietTorrent, data in %APPDATA%\quietTorrent, resume after interruption, 50 peers

## Dist
- [[gpl-3-licence]] — Own code GPL-3.0-only; the fork stays MPL-2.0
- [[public-from-the-start]] — Open source and public from the first commit; licence in [[gpl-3-licence]]

## Net
- [[process-wide-resolver]] — net.DefaultResolver with PreferGo and a VPN-bound Dial catches every in-process lookup, the library's too
- [[vpn-kill-switch]] — Sockets, DNS and IPv6 only through the VPN; VPN gone means everything stops
- [[netgo-resolver]] — `godebug netdns=go` in go.mod: every resolver uses Go's DNS client; release adds `-tags netgo`
- [[vpn-adapter-detection]] — Exactly one usable matching adapter or down; Proton by name; DNS and IPv6 only from that adapter
- [[fallback-roots]] — Go verifies every TLS certificate against embedded roots; the Windows verifier never fetches
- [[no-incoming-connections-mvp]] — MVP only dials out: no listener, `AcceptPeerConnections` off until VPN port forwarding

## UI
- [[go-gio-stack]] — One Go process with a Gio window, no browser engine; spike in package 01 proves it
- [[bilingual-de-en]] — All visible text in German and English through one i18n system
- [[plain-own-look]] — Plain look with light and dark tokens, own name, no borrowed branding
