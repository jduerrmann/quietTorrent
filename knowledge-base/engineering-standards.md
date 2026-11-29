---
type: note
tags: [process, engineering, quality, testing]
status: active
created: 2026-11-28
updated: 2026-11-29
source: conversation; leak and upstream sections added after review 2026-11-28
---

# quietTorrent — Engineering standards

Required practice for six areas. Read **only the section the task touches** — `AGENTS.md` rule 1 routes here. Never invent missing product behavior (limits, timeouts, retention) to satisfy a section — ask (rule 2).

| Task touches… | Read |
|---|---|
| a file or function near or over the size limits | §1 |
| downloaded files, resume data, settings, deleting data | §2 |
| a bug fix or pure logic: wire messages, bencode, hashing, resume, tracker responses | §3 |
| peer connections, trackers, DNS, sockets, the VPN adapter, any new `net` import | §4 |
| anything that changes what is sent to peers, trackers or the DHT | §5 |
| a new dependency, an upstream update of the fork | §6 |

## 1. Code size

Count nonblank, non-comment lines. **Review trigger:** file > 300, function > 40. **Limit:** file > 500, function > 80 — split by responsibility or document an exception before completing the change. Never grow a unit that is already over the limit. A cohesive declarative unit (message table, i18n catalog) may stay together with a stated reason. Forked upstream code is exempt, but changed lines stay minimal.

## 2. Data safety

**Authoritative:** downloaded files, resume data (which pieces are verified), user settings. **Derived (rebuildable):** speed statistics, peer lists, caches.

- **Verify before trusting.** A piece counts as complete only after its hash matches the torrent; unverified data is never reported as done.
- **Crash-safe resume.** Resume data is written with temp file + rename; a crash loses at most the pieces in flight, never the verified ones.
- **Versioned resume data.** It carries `formatVersion`; readers accept every released version and tolerate unknown fields.
- **Never silently default.** Unreadable resume data is kept aside and reported, never replaced by "nothing downloaded" that overwrites files.
- **Destructive operations** (remove a torrent with its files) need the exact target and a confirm step; removing a torrent without files is the default.
- **Paths from torrents are untrusted.** File names are sanitized; nothing is written outside the chosen download folder (no `..`, no absolute paths, no reserved Windows names).

## 3. Test-first

**Applies to:** bug fixes, wire message encoding and parsing, bencode, piece hashing and verification, resume data, tracker and metadata responses, rate and peer limits.

1. **Red:** write the behavior or regression test first; it must fail because the behavior is missing. The red run must fail for the right reason: a missing import, broken setup or malformed fixture is not a red phase; fix the setup first.
2. **Green:** the smallest change that passes; add neighboring boundary cases.
3. **Refactor** while green.

Tests make agreed behavior executable; they never decide unclear behavior. If the expected behavior is unclear, ask (rule 2).

**Exceptions**, kept narrow and named in the report: spikes (the fork-gate investigation, package 02 of the MVP plan; its findings become tests before any patch lands), exploratory UI while the interaction is still being found, docs-only and trivial mechanical changes.

**Test levels** — use the cheapest level that proves the behavior:

| Level | What | Where |
|---|---|---|
| Unit | bencode, wire message encoding and parsing, piece hashing, resume data, tracker responses, rate and peer limits | `go test`, pure functions |
| Seeder | everything that leaves the process: allowlist, ignored requests, tracker behavior, dialer and resolver recording (§5) | `go test`, local seeder and tracker on loopback |
| App | window flows: open a .torrent, progress, errors, language and theme switch | `go test` against Gio's headless renderer where it fits; spike in package 01 decides |
| Real swarm | the Debian test torrent through the VPN | manual, only on the owner's request, never in CI |

One behavior per test, with a name that states it. No fixed sleeps; wait for observable conditions. A fixed wait is allowed only to show that something does *not* happen within it (e.g. no frame after `stopped`), and says why. No retries that hide flakiness.

Keep this logic in pure functions without sockets, so it runs in `go test` and fast. Expected values come from the specification (BEP 3, 9, 10, 15, 23, 52 …) or an independent source, never from the new implementation's output. Deterministic tests: controlled clocks, temp folders, no sleeps (one exception under test levels), no internet (`AGENTS.md` rule 6). Report the red reason and the green result.

## 4. Networking

This section is the single source for message lists and network settings; other notes link here.

### Peers and trackers
- **Honest identity.** The peer ID uses quietTorrent's own Azureus-style prefix and version, and the HTTP user agent names quietTorrent; neither imitates another client. Peer ID prefix `-QU` plus four version digits (`-QU0010-` for 0.1.0); user agent `quietTorrent/<version>`.
- **Outgoing allowlist.** The client may send only: handshake (extension-protocol bit only), keep-alive, interested, not interested, request, cancel, extended handshake (exactly the key `m` holding only `ut_metadata`: no `v`, `reqq`, `e`, `p`, `metadata_size`, `yourip`, `ipv4`, `ipv6`, `upload_only`), `ut_metadata` request. A stream filter on every peer connection in quietTorrent's own module enforces this fail-closed ([[outgoing-frame-filter]]): any other message ID or extended ID is not written, the connection is closed and the event logged (message type only). The fork's patches remove the sources; the filter is the backstop.
- **Ignored, not answered:** incoming `request`, `ut_metadata` request and BEP 52 `hash request`; no storage read happens for them.
- **Off:** uTP, DHT, PEX, holepunch, the BEP 6 fast extension, the BEP 52 v2 upgrade (hybrid torrents run as v1, one announce per tracker), UPnP/NAT-PMP port mapping on the LAN router, seeding.
- **Trackers:** `uploaded=0`, no `completed` event, `stopped` on completion, no announce and no scrape afterwards.
- **TLS:** every certificate is verified by Go against embedded roots, never by the Windows verifier ([[fallback-roots]]).
- **Untrusted peers.** Message lengths are bounded before allocating; malformed messages close the connection; bencode decoding has a depth and size limit.
- **Timeouts everywhere.** Every connection, handshake and tracker request has a deadline.

### Nothing bypasses the VPN
- **One place opens sockets.** Every TCP/UDP socket (peers, trackers, webseeds) is created through one dialer/listener that applies the VPN binding ([[vpn-kill-switch]]); no other code calls `net.Dial`, `net.Listen` or `http.DefaultClient`.
- **DNS through the VPN.** Tracker and webseed host names are resolved by a resolver whose queries go through the bound dialer to the VPN's DNS server; never through the Windows system resolver. No VPN, no resolution. Because the library calls `net.ResolveUDPAddr` for UDP trackers without a hook, this resolver is `net.DefaultResolver` itself, set at start with `PreferGo` and a VPN-bound `Dial` that ignores the server address it is given ([[process-wide-resolver]]).
- **IPv6 only if tunnelled.** IPv6 peers and trackers are used only when the VPN adapter has a routable IPv6 address; otherwise IPv6 is off.
- **No other network code.** The Gio window bundles its fonts and icons and has no network access of its own ([[go-gio-stack]]). In quietTorrent's own module, no package outside the dialer imports `net`, `net/http` or a resolver directly (`net/netip` is fine; `_test.go` files may use loopback sockets). Dependencies such as `golang.org/x/sys/windows` link `net` without opening sockets, so the static check covers only our direct imports; the OS socket list covers the rest. In the fork, every dial, listen, lookup and HTTP client goes through the injected dialer and resolver; no `net.Dial*`, `net.Listen*`, `net.Lookup*`, `net.Resolve*`, `net.Resolver{}` or `http.DefaultClient` remains except where [[process-wide-resolver]] covers it (§6 checklist).
- **Sockets the dialer cannot see.** A recording dialer only sees what passes it. Package 01 and the seeder test also list the process's own sockets from the OS (TCP and UDP tables for the process ID) and fail on any socket the dialer did not record. Two suspects are checked there: shell extensions loaded by the Windows file dialog, and Windows certificate verification for HTTPS trackers fetching intermediates or revocation lists.

## 5. Local seeder test

The proof for [[never-upload]]. Run on every change to wire, discovery, networking code or the fork; it is part of `go test ./...` ([[tech-seeder-test]]). All test data (files, torrents) is generated in a temp folder at test time.

- A test seeder and tracker on localhost serve a generated file (several MB, random bytes); the test peer parses every frame the client sends.
- **Allowlist, not denylist:** the test fails on any message ID or extended ID outside the allowlist in §4, unknown IDs included; it asserts the exact reserved bits and the exact keys of the extended handshake.
- **Adversarial peer:** a second peer sends `interested`, `request`, a `ut_metadata` request, a BEP 52 `hash request`, PEX and holepunch messages — before, during (the client already holds pieces) and at completion. No answer may leave the client.
- **Budgets:** total bytes from the client to each peer stay under a small cap; storage reads other than for hash verification count as failure.
- **Sockets and DNS:** a recording dialer/listener and resolver are injected; any socket or lookup not going to the test seeder, tracker or test DNS fails the test.
- **Tracker:** asserts `uploaded=0`, a final `stopped`, and nothing afterwards.
- The client downloads the file completely and the hash matches.
- Written red first against unpatched upstream, then green with the patch set.

### Invariant → test case

Every invariant in `AGENTS.md` rule 5 has a case; a new invariant gets a case before the code.

| Invariant | Test case |
|---|---|
| Never upload | adversarial peer, byte budget, storage-read count |
| Honest identity | peer ID prefix and tracker user agent asserted |
| Fail closed | allowlist check on every frame, unknown IDs, a peer arriving mid-download; the filter's own tests and a forbidden frame closing a real peer connection (`internal/wirefilter`, `internal/vpnnet`) |
| Leave the swarm | tracker `stopped` and no `completed`, nothing afterwards, connections closed, a dial in flight at completion sends nothing |
| Nothing bypasses the VPN | recording dialer, listener and resolver; IPv6 refused at the dialer and no IPv6 socket without tunnel; kill-switch case drops the adapter mid-download |
| Only Go touches the network | import check in our module, symbol check in the fork, OS socket list of the process matches the recording dialer |
| Local first | recording dialer shows no connection before the first user action, except resuming downloads the user started earlier |

A manual real-swarm check with the Debian test torrent is optional per release, only with the VPN on, and reported as run or not run.

## 6. Dependencies and upstream updates

- **Pure Go only.** Every dependency must build with `CGO_ENABLED=0`; the release is one `.exe`. A dependency needs a reason (rule 4) and a clean `govulncheck`.
- **Licence inventory.** Package 02 lists the licence of every module in the fork's dependency graph and checks MPL-2.0 files for an "Incompatible With Secondary Licenses" notice; the list is redone on every upstream update.
- **Licences.** A new dependency's licence must be compatible with GPL-3.0 (the project licence, [[gpl-3-licence]]); the fork stays MPL-2.0; record the licence in the commit message. `go.sum` is committed.
- **Fork patch list.** `tech/tech-fork-patches.md` lists every patch: upstream function, reason, and the §5 test case that covers it. A patch without a test case is not done.

**Checklist for an upstream update of the fork:**

1. Read the upstream changelog and diff since the pinned commit.
2. Search the diff for new message types and extension names, new writes outside the single write point, and new `net.Dial`, `net.Listen`, `net.Lookup`, `net.Resolve`, `net.Resolver`, `http.Client`, TLS or port-mapping code.
3. Rebase the patch set; update `tech-fork-patches.md`.
4. `go tool govulncheck ./...`, the full checks of `AGENTS.md` rule 12, the seeder test.
5. Advisor review of the result (`AGENTS.md` rule 11) before the new pin is committed.
