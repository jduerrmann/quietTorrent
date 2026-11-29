---
type: decision
area: net
tags: [dns, vpn, resolver, build]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (package 05, advisor second opinion 2026-11-28)
---

# Every resolver in the process uses Go's DNS client: `godebug netdns=go`

## Context
[[process-wide-resolver]] catches every lookup through `net.DefaultResolver`. A dependency that builds its own `net.Resolver{}` without `PreferGo` would still go to `GetAddrInfoW`: the Windows DNS Client service asks the system's DNS servers out of process, invisible to [[tech-process-sockets]]. [[process-wide-resolver]] left open whether to build with `-tags netgo`.

## Decision
`go.mod` carries `godebug netdns=go`. Go stamps it as `DefaultGODEBUG` into every main package and test binary of the module, so the Go resolver is used for every `net.Resolver`, also in `go test` and `go vet`, without extra flags (`net/conf.go`: `netGo` makes `mustUseGoResolver` true). A foreign resolver then calls its own `Dial` or opens an in-process socket the socket list can see, instead of a lookup nobody can observe. The release build in package 09 adds `-tags netgo`, which an environment variable `GODEBUG=netdns=cgo` cannot undo. `TestEveryResolverUsesGoDNS` (`internal/vpnnet`) asserts the stamp and then the behaviour; without the line it fails before any lookup.

## Alternatives
- `-tags netgo` on every command — also immune to the environment, but every build, test, vet and check command must repeat it; a forgotten flag silently tests another configuration.
- Neither — relies on the fork's symbol check alone; a lookup that slips past it is invisible.

## Consequences
- A foreign resolver still leaks: under netGo it queries the DNS servers of the machine's adapters from an unbound socket. Only its visibility changes, and the socket lives milliseconds, so sampling can miss it. The fork's symbol check ([[engineering-standards]] §6) stays the real control.
- `GODEBUG=netdns=cgo` in the environment overrides the go.mod default for non-release builds; package 09 builds with the tag.
