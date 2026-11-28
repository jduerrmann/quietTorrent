---
type: decision
area: process
tags: [testing, invariant]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (rules planning round 1)
---

# A local seeder test proves that nothing leaves the client

## Context
"Never upload" ([[never-upload]]) must hold after every change, not only by code review.

## Decision
`go test ./...` includes a test with a local seeder and tracker that parses every frame from the client while it downloads a generated file. It fails on any message outside the outgoing allowlist, on answers to an adversarial peer, on unexpected sockets and on storage reads other than hash verification ([[engineering-standards]] §5; made allowlist-based after the advisor review on 2026-11-28).

## Alternatives
- Rule and code review only — no proof.
- Additionally a Wireshark capture against a real swarm before every release — manual work; optional instead.

## Consequences
The test seeder is written before the first download code. It is required regardless of the protocol base ([[open-questions]] Q-001).
