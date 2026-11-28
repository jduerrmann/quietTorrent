# quietTorrent

A BitTorrent client for Windows that only downloads. It never sends file data to anyone, never tells other peers which pieces it has, and leaves the swarm as soon as a download is complete. With VPN mode on, every connection goes through the VPN, and when the VPN drops, everything stops.

> **Status: in planning.** There is no release and no working code yet. The rules, decisions and the MVP plan are in [`knowledge-base/`](knowledge-base/INDEX.md).

## Why

In qBittorrent, an upload limit of 0 means "unlimited", and no setting gets uploading to zero. Other clients can be set to 0 but still announce the pieces they have. quietTorrent is built so that it cannot upload, for people who must not or do not want to:

- metered, slow or upload-restricted connections,
- networks where uploading is not allowed,
- privacy: the less a client sends, the less it reveals.

quietTorrent does not change the legal status of any content. Download only what you are allowed to download.

## What it will send, and what it never sends

The authoritative list is in [engineering standards §4](knowledge-base/engineering-standards.md); this table is a summary.

| Sends | Never sends |
|---|---|
| handshake, keep-alive, interested / not interested | file data (`piece`) |
| `request` and `cancel` for blocks it still needs | `bitfield`, `have`, `have all` |
| an extended handshake that offers only metadata, and metadata requests | `unchoke`, `reject`, `allowed fast`, `suggest` |
| tracker announces with `uploaded=0`, then a final `stopped` | anything after `stopped` |

Incoming requests are ignored without reading from disk. DHT, PEX, uTP, holepunch and port mapping on your router are off. Every outgoing message passes an allowlist; anything else is dropped and the connection closed. A local test seeder will check all of this on every change ([engineering standards §5](knowledge-base/engineering-standards.md)).

What this costs: peers that reward uploaders may serve quietTorrent more slowly. Private trackers usually require uploading and may ban clients like this one. quietTorrent reports an honest client ID of its own.

## How it is built

- Go, one `.exe`, built with `CGO_ENABLED=0`.
- The protocol comes from a public fork of [anacrolix/torrent](https://github.com/anacrolix/torrent) with every upload path to be closed ([decision](knowledge-base/decisions/fork-anacrolix-torrent.md)).
- The window is drawn with [Gio](https://gioui.org): one process, no browser engine, so nothing in the app is meant to talk to the network except the VPN-bound Go code ([decision](knowledge-base/decisions/go-gio-stack.md)).
- German and English.

**Known gap:** Gio has no screen-reader support on Windows yet. Closing it is an open question ([Q-010](knowledge-base/open-questions.md)).

## Privacy

No telemetry, no update check, no crash upload. Details: [PRIVACY.md](PRIVACY.md).

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md). The project rules for people and coding agents are in [AGENTS.md](AGENTS.md).

## Licence

GPL-3.0-only ([LICENSE](LICENSE)). The fork of anacrolix/torrent stays under MPL-2.0.
