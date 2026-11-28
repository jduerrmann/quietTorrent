---
type: note
tags: [glossary, bittorrent]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation; BitTorrent terms from the BEP specifications (model knowledge, check the BEP before relying on details)
---

# Glossary

BitTorrent terms as used in this knowledge base, with what quietTorrent does with each.

## Swarm and roles

| Term | Meaning | quietTorrent |
|---|---|---|
| swarm | all peers sharing one torrent | joins while downloading, leaves when done |
| peer | any other client in the swarm | — |
| seed | a peer that has the whole torrent | the main source of data |
| leecher | a peer that is still downloading | is one, never becomes a seed |
| tracker | server that hands out peer lists (HTTP: BEP 3, UDP: BEP 15) | asks for peers, reports `uploaded=0`, sends `stopped` |
| announce / scrape | ask a tracker for peers / for swarm statistics | announce only while downloading, never scrape after `stopped` |
| info hash | SHA-1 (v1) or SHA-256 (v2) of the torrent's info dictionary; identifies the torrent | never logged by default |
| piece / block | the hashed unit of a torrent / the 16 KiB part of a piece that is requested | requests blocks, verifies pieces |

## Peer wire messages (BEP 3)

| Message | Meaning | quietTorrent |
|---|---|---|
| handshake | protocol name, reserved bits, info hash, peer ID | sends; only the extension-protocol bit set |
| choke / unchoke | "I will / will not serve your requests" | never unchokes anyone |
| interested / not interested | "you have pieces I want" | sends |
| bitfield | the full list of pieces a peer has | never sends |
| have | "I now have piece N" | never sends |
| request / cancel | ask for / withdraw a block | sends; ignores incoming requests |
| piece | carries block data | receives, never sends |

## Extensions

| Term | BEP | quietTorrent |
|---|---|---|
| extension protocol, extended handshake | 10 | sends, advertising only `ut_metadata` |
| `ut_metadata` (metadata exchange, for magnet links) | 9 | may request, never serves |
| fast extension (`have all/none`, `reject`, `allowed fast`, `suggest`) | 6 | off |
| DHT (distributed peer lookup, `announce_peer`) | 5 | off in the MVP ([[open-questions]] Q-004) |
| PEX (peer exchange) | 11 | off |
| holepunch | 55 | off |
| uTP (UDP transport) | 29 | off |
| webseed (HTTP source) | 19 | download only, through the VPN dialer |
| v2 torrents, `hash request` | 52 | ignores incoming hash requests |
| magnet link | 9 | later ([[torrent-files-first]]) |

## Strategy terms

- **tit-for-tat:** peers prefer to serve those who upload to them; the reason downloads without upload can be slower ([[open-questions]] Q-002).
- **optimistic unchoke:** a peer occasionally serves a random peer to discover new partners; one way a non-uploading client still gets data.
- **endgame mode:** near the end, the last blocks are requested from several peers at once.
- **ratio:** uploaded / downloaded; always 0 here.
