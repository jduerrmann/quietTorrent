# Privacy

quietTorrent has no server, no account, no telemetry, no analytics, no crash upload and no automatic update check.

quietTorrent is still in planning; this page describes how the first release is built to behave, and it changes in the same commit as the code.

## Connections the app makes

Only for torrents you opened, also when quietTorrent resumes them at the next start:

| To | Why | What it learns |
|---|---|---|
| the torrent's trackers (HTTP, HTTPS or UDP) | get a list of peers | your IP address (with VPN mode on: the VPN's), that you use quietTorrent (peer ID, and the user agent for HTTP), the torrent's info hash, `uploaded=0`, how much you still need, and a final `stopped` |
| peers from those lists | download blocks | your IP address (VPN's), that you use quietTorrent (peer ID), that you are interested in the torrent, which blocks you request |
| the VPN's DNS server, through the tunnel | resolve tracker host names | the host names |

With VPN mode on, all of these go through the VPN; if the VPN drops, they stop. Nothing else in quietTorrent is meant to open a connection: the window has no browser engine, HTTPS certificates are checked against certificates built into quietTorrent (Windows fetches nothing for them), and tests compare the process's sockets, as Windows lists them, with what the VPN-bound dialer recorded. Web seeds (HTTP servers named in a torrent) are not used yet.

Windows itself (updates, Defender, other apps) is outside quietTorrent and not covered by its kill switch.

## Data on your PC

- Downloads: `Downloads\quietTorrent`.
- Settings and resume data: `%APPDATA%\quietTorrent`. Nothing leaves your PC.
- Logs contain no file names, torrent names, info hashes or peer IPs unless you switch on debug logging.

## When you report a problem

Never paste torrent names, magnet links, info hashes, `.torrent` files or IP addresses into an issue.
