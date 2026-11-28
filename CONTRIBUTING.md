# Contributing to quietTorrent

Thanks for helping! quietTorrent is a small hobby project, so please keep changes focused.

## Before you start

1. Read the project rules in [AGENTS.md](AGENTS.md), especially the **download-only invariants** (rule 5): never upload, fail closed, leave the swarm when done, nothing bypasses the VPN, only Go touches the network. Pull requests that break one will be closed, however good the code is.
2. For anything bigger than a bug fix, open an issue first so we can agree on the approach.
3. Never put real downloads, `.torrent` files, magnet links, info hashes or IP addresses into code, tests, issues or pull requests. Test data is generated at test time (rule 6).

## Pull requests

- Branch from `main`, one topic per pull request.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix(wire):`, `docs:`, …).
- New dependencies: pure Go, a one-line justification, and a GPL-3.0-compatible licence.
- New logic and bug fixes start with a failing test ([engineering standards §3](knowledge-base/engineering-standards.md)).
- Changes to the wire protocol, trackers, networking or the fork run the local seeder test (§5).
- Checks must pass, all with `CGO_ENABLED=0` like the release: `gofmt -l .` (no output), `go vet ./...`, `go tool staticcheck ./...`, `go tool govulncheck ./...`, `go test ./...`, and a build with `CGO_ENABLED=0`. `go test` never contacts the internet.
- User-facing changes get a line under `[Unreleased]` in [CHANGELOG.md](CHANGELOG.md).

By contributing you agree that your contribution is licensed under GPL-3.0-only.

## Development setup

Go only, Windows 11; no C compiler, no Node.js. Install any recent Go. `go.mod` requires Go 1.27 and names go1.27.4 as the toolchain: an older Go fetches go1.27.4 on first use, a newer one is used as is. The check tools are pinned in `go.mod` and fetched on first use.

```powershell
go test ./...
go tool staticcheck ./...
go tool govulncheck ./...
```

`spikes/` holds throwaway experiments, not product code.
