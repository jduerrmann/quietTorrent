---
type: note
tags: [questions, product]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation
---

# Open questions

Search here before asking the owner again. Move answered questions to "Answered" with the answer and date, and update the owning note.

## Open

| ID | Question | Blocks | Notes |
|---|---|---|---|
| Q-002 | Can the client reach qBittorrent speeds without uploading? | Expectations for the MVP | Owner 2026-11-28: "check whether we can do it without loss". Ideas to test: more seeds, incoming connections via VPN port forwarding, endgame mode. Measure against qBittorrent with the Debian torrent. |
| Q-003 | How far can Proton VPN be integrated: adapter detection, port forwarding (NAT-PMP on P2P servers), connection state? | [[vpn-kill-switch]] details | Owner 2026-11-28 will use Proton VPN. Proton features from model knowledge, unverified. Port forwarding would talk to the VPN gateway through the tunnel, never to the LAN router. Package 05 (2026-11-28) assumes, unverified: adapter name or description contains "ProtonVPN"; the adapter lists its own DNS server; it disappears or loses its address on disconnect ([[vpn-adapter-detection]]). To check with Proton connected (package 08): `Get-NetAdapter`, `Get-NetIPAddress`, `Get-DnsClientServerAddress`. Open: if the adapter lists no DNS server, tracker names cannot be resolved — what then? |
| Q-004 | When do magnet links and DHT come, and does DHT participation (answering lookups, never `announce_peer`) fit [[never-upload]]? | After the MVP | Owner 2026-11-28: .torrent first ([[torrent-files-first]]). DHT stays fully off in the MVP (advisor 2026-11-28); the fork makes magnet links cheaper later. |
| Q-010 | Screen readers on Windows: Gio has no bridge there. Add our own pure-Go UI Automation provider on the window, or contribute one upstream? In the MVP or after it? | Package 07 of [[plan-map]] | Owner 2026-11-28: "check whether we can manage it". Gio's Android backend has one (`os_android.go`), Windows none (source mirror 2026-11-28). Idea: answer `WM_GETOBJECT` on the window handle with a provider built from our widget tree; COM through `syscall`, no cgo. Spike 2026-11-28: without cgo, a button is read by the .NET UIA client with name and role; actions, focus, events and lifetime unproven; Narrator not yet listened to ([[01-setup-and-gio-spike]]). |

| Q-011 | Should the MVP use web seeds (HTTP servers named in a torrent)? | Package 06 of [[plan-map]] | They upload nothing and can add speed; they go through `HTTPDialContext` and the VPN. `swarm.NewConfig` keeps them off since package 04 because the seeder test does not exercise them; turning them on needs a seeder case first. `PRIVACY.md` says they are not used yet. |

| Q-012 | v2-only torrents (BEP 52 without v1 pieces): refuse them in the MVP, or support them with a seeder case (and, for files without piece layers, `hash request` on the allowlist)? | Package 06 of [[plan-map]] | Since package 04 hybrids run as v1 and are tested. A v2-only `.torrent` with piece layers should need no hash request, but that is untested; if one is sent, the outgoing filter closes the connection and the download stalls. Advisor review 2026-11-29 raised it. |

## Answered

| ID | Question | Answer | Date |
|---|---|---|---|
| Q-001 | Protocol base: everything own, own peer wire with libraries, or a fork of anacrolix/torrent? | Fork with a fail-closed allowlist and one VPN-bound dialer; fallback to an own peer wire if that is not possible ([[fork-anacrolix-torrent]]). | 2026-11-28 |
| Q-006 | Where does the fork live? | Public GitHub fork pinned via `replace` ([[fork-on-public-github]]). | 2026-11-28 |
| Q-007 | Publish quietTorrent as open source, and when? | Public from the start; licence in Q-008 ([[public-from-the-start]]). | 2026-11-28 |
| Q-005 | Wails v2 or v3? | Moot: no Wails ([[go-gio-stack]]). | 2026-11-28 |
| Q-008 | Project licence for own code? | GPL-3.0-only; the fork stays MPL-2.0 ([[gpl-3-licence]]). | 2026-11-28 |
| Q-009 | UI without WebView2? | Gio, one Go process without a browser engine, proven by a spike in package 01 ([[go-gio-stack]]). | 2026-11-28 |
