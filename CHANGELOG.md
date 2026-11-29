# Changelog

User-facing changes, in plain language. Format based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- quietTorrent never tells other peers which pieces it has, never sends them metadata, and checks every byte it sends against a short allowlist; anything else closes the connection.
- When a download is complete, quietTorrent tells the tracker it is leaving and disconnects from every peer.
- Peers and trackers see quietTorrent under its own name (peer ID `-QU0010-`, user agent `quietTorrent/0.1.0`).
- Certificates of HTTPS trackers are checked with certificates built into quietTorrent, so Windows does not fetch anything outside the VPN.
