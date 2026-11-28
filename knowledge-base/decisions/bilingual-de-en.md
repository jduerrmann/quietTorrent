---
type: decision
area: ui
tags: [i18n]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation (rules planning round 1); catalogue as Go package since the go-gio-stack decision
---

# All visible text in German and English from the start

## Context
Recommended was German only for a private tool; the owner chose both languages.

## Decision
Every visible text exists in German and English through one i18n catalogue (a Go package); nothing is hard-coded in widgets or other Go code.

## Alternatives
- German only, texts collected in one place — less work, translation later.

## Consequences
Error messages from Go that reach the UI travel as keys plus parameters, not as finished sentences.
