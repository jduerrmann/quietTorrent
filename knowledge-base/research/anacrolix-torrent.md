---
type: research
tags: [library, wire, fork]
status: active
created: 2026-11-28
updated: 2026-11-28
source: url (pkg.go.dev and github.com/anacrolix/torrent, fetched 2026-11-28)
---

# anacrolix/torrent

**Verification:** points 1–3 verified against the source on master (`config.go`, `peerconn.go`, `LICENSE`, `go.mod`) on 2026-11-28; `client.go` not read; cgo status partly inferred. Check again before relying on it.

## Findings

- **Switches:** `ClientConfig.NoUpload` ("Never send chunks to peers."), `Seed`, `DisableAggressiveUpload`, `UploadRateLimiter`, `DisableUTP`, `DisableTCP`, `DisablePEX`; DHT off via the embedded `ClientDhtConfig`.
- **NoUpload stops piece sends:** `PeerConn.uploadAllowed()` returns false, `upload()` chokes the peer, `sendChunk` is not reached.
- **NoUpload does not stop:** `bitfield` (`postBitfield`) and `have` messages; accepting incoming `request` messages and reading their data from storage into `readyPeerRequests` (`onReadRequest` → `servePeerRequest`), so requests stall without a reject.
- **Metadata:** `ut_metadata` is handled in `cl.gotMetadataExtensionMsg` (`client.go`, not read); whether it serves metadata with NoUpload is unverified.
- **Licence:** MPL-2.0 for `anacrolix/torrent` and `anacrolix/dht` (file-level copyleft: changed MPL files must be published when the binary is distributed; private use is unaffected).
- **Versions:** v1.63.0 (2026-11-17), v1.62.0 (2026-11-10); advisory GO-2026-6894 (bencode recursion DoS) listed on v1.61.0 and older. `go.mod` requires Go 1.27.0.
- **cgo (inferred):** `go-libutp` (uTP) and a crawshaw sqlite driver need cgo; file, bolt and mmap storage are pure Go. Test with `CGO_ENABLED=0 go build` plus `DisableUTP`.
- **Activity:** 4,460 commits, 6.1k stars, releases in November 2026.

## Consequences for quietTorrent

- `NoUpload` alone breaks [[never-upload]]: a fork must at least drop `bitfield`/`have`, reject requests at `onReadRequest` without reading data, and gate `ut_metadata` serving.
- Magnet links, DHT, piece picking and storage would come for free; the price is a large codebase, rebasing on upstream and an audit of every send path.
- The local seeder test ([[seeder-byte-count-test]]) is the guarantee either way.
- Chosen on 2026-11-28 with conditions: [[fork-anacrolix-torrent]].
