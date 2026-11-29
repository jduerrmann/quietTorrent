// Package seedertest is the local seeder test of engineering standards §5:
// a client downloads a generated file from a test seeder and tracker on
// loopback while test peers parse every frame it sends, an adversarial peer
// tries to make it upload, and recording hooks plus the OS socket list catch
// every socket and lookup. It holds only tests; nothing here is product code.
//
// The wire allowlist unit tests run in every `go test ./...`. The download
// scenarios and static checks are red against the unpatched fork and sit
// behind the build tag `seedertest` until package 04 turns them green:
//
//	go test -tags seedertest ./internal/seedertest/
package seedertest
