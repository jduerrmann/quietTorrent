# quietTorrent — Project rules

Canonical working rules for every contributor and coding agent in this repository; read in full before handling a task. `CLAUDE.md` imports this file; edit shared rules only here. Rule numbers stay stable for existing pointers.

Wording: plain imperatives are binding. `normally`, `prefer` and `by default` mark defaults; deviate only with a stated reason. `never` marks an invariant without exceptions. Where `.claude/settings.json` enforces a rule, do not rephrase a blocked or prompted command to get around it.

quietTorrent is a Windows desktop BitTorrent client that only downloads. It never sends file data to other peers, never tells them which pieces it has, and leaves the swarm as soon as a download is complete. It runs only through a VPN when VPN mode is on and stops every connection when the VPN drops. Product overview: [overview](knowledge-base/overview.md). Paths are relative to the repository root.

## 1. Read relevant context first

- Start at `knowledge-base/INDEX.md`, pick the task row and open only the notes it lists plus the files the task touches: the area's tech note under `tech/`, relevant decisions (`rg -l "^area:.*<area>" knowledge-base/decisions`), the matching section of [engineering-standards](knowledge-base/engineering-standards.md).
- KB work: first read `knowledge-base/CLAUDE.md` (vault conventions and budgets).
- Ongoing multi-session work: `knowledge-base/plans/active-plans.md` → plan map → package "Resume here".
- Unresolved product questions: search `knowledge-base/open-questions.md` before asking again.
- Prefer `rg`; batch independent reads. A trivial local edit (typo, wording, one obvious line that changes no contract, protocol or behavior) may skip these reads; say so in the report.

## 2. Ask instead of inventing

If uncertainty affects the goal, scope, user-visible behavior, what goes over the wire, the stored resume data, or anything irreversible, ask up to three focused questions (with options where useful) and wait before the dependent change. Continue independent work. Decide small, reversible details from existing conventions and state material assumptions. Record open questions in `knowledge-base/open-questions.md`; a TODO does not replace asking.

## 3. Explain materially better alternatives

Point out a materially simpler, safer, faster or more private approach with its benefit and tradeoff. Scope and product decisions belong to the owner.

## 4. Build the simplest solution; remove what it makes obsolete

- Implement what the task needs now: no options, abstraction layers or extension points nobody asked for. Introduce an abstraction at the second real use. Prefer existing patterns and dependencies; every new dependency needs a reason, is pure Go and has a GPL-3.0-compatible licence ([engineering-standards](knowledge-base/engineering-standards.md) §6). `go.sum` and any other lockfile are committed.
- Handle failures at real boundaries (network, peers, trackers, files, the VPN adapter, user input); skip defensive code for states the code rules out. Every byte from a peer or tracker is untrusted input.
- No drive-by refactors or reformatting. When a change makes code, files or dependencies obsolete, remove them in the same task; git keeps history. Never treat downloaded files, resume data or user settings as disposable.

## 5. Download-only invariants

These hold for every change. Breaking one needs the owner's explicit decision first. The exact message lists and settings live only in [engineering-standards](knowledge-base/engineering-standards.md) §4; this list names the invariants.

- **Never upload.** No file data, no piece announcements, no metadata to anyone; incoming requests are ignored without reading from disk ([never-upload](knowledge-base/decisions/never-upload.md)).
- **Fail closed.** Every outgoing frame passes the allowlist; anything else is dropped and the connection closed ([fork-anacrolix-torrent](knowledge-base/decisions/fork-anacrolix-torrent.md)).
- **Leave the swarm when done.** No seeding state; `stopped` to the tracker, then silence.
- **Nothing bypasses the VPN.** With VPN mode on, every socket, every DNS lookup and every IPv6 attempt goes through the VPN or does not happen; no port mapping on the LAN router; VPN gone means everything stops ([vpn-kill-switch](knowledge-base/decisions/vpn-kill-switch.md)).
- **Only Go touches the network.** quietTorrent is one Go process with no browser engine; only the VPN-bound dialer package opens sockets or resolves names ([go-gio-stack](knowledge-base/decisions/go-gio-stack.md)).
- **Local first.** No network access without a user's action: no telemetry, no automatic update check, no crash upload.
- **Proven, not assumed.** The local seeder test ([engineering-standards](knowledge-base/engineering-standards.md) §5) must pass on every change to the wire, discovery, networking code or the fork.
- **No real downloads in reach of agents or the repository.** See rule 6.

## 6. Downloads, torrents and secrets

- Downloaded files, `.torrent` files and magnet links of real downloads never go into the repository, the knowledge base, tests, issues or chats with external services.
- Agents never open the owner's real download folder (`Downloads\quietTorrent`) or the app's data folder (`%APPDATA%\quietTorrent`: settings, resume data); `.claude/settings.json` denies it.
- Test data is generated at test time in a temp folder (random bytes and torrents made from them); nothing binary is committed. The only external test torrent is a freely licensed one (Debian ISO), referenced by URL.
- `go test` never contacts the internet: no real trackers, peers or DNS. The real-swarm check runs only when the owner asks for it, and only with the VPN on.
- Logs contain no file names, torrent names, info hashes or peer IPs by default; a debug switch may enable them locally, and such logs are never committed or shared.
- Never put secrets into the repository (VPN credentials, keys, tokens); never read `.env` files.

## 7. Design

New UI starts with a planning page before any UI code: a new window or view, a new visible component or a changed layout. The page shows 2–3 proposals as mockups, in light and dark, each with its tradeoff and one recommendation; the owner picks on the page. Publish it as an artifact where the client can, otherwise write it to `.claude/plans/<slug>.html`. The look is plain and calm with its own name, no borrowed branding ([plain-own-look](knowledge-base/decisions/plain-own-look.md)). UI code uses design tokens from one Go package, never hard-coded colors, sizes or fonts in widgets. Fixes that restore the intended look and copy changes need no page.

## 8. Languages and comments

Communicate with the owner in German. Code, identifiers, comments, commit messages and `knowledge-base/` are English. All visible text exists in German and English through the i18n system ([bilingual-de-en](knowledge-base/decisions/bilingual-de-en.md)); no visible text is hard-coded in widgets or other Go code. Comments normally use one sentence explaining why.

## 9. Keep documentation accurate

- After code changes, update affected tech notes in the same session when behavior, interfaces, invariants or workflows change. Tech notes describe the current state only; history lives in git, rationale in `decisions/`.
- Record significant decisions (a choice among real alternatives, a stored format, a deliberate non-goal) from `knowledge-base/templates/t-decision.md`, with a hook line in `knowledge-base/decisions.md`.
- User-facing changes get a plain-language line under `[Unreleased]` in `CHANGELOG.md`. `PRIVACY.md` lists every connection the app can make and changes in the same commit as the code that adds or removes one.
- No session journals or chat summaries.

## 10. Plan multi-session work as small packages

Multi-session work gets a plan map plus small work packages under `knowledge-base/plans/<plan-id>/` ([planning](knowledge-base/planning.md)). Each package owns its status, acceptance criteria, checks and a **Resume here** section; update it at phase boundaries and before a handoff. Completed plans move to `knowledge-base/archive/plans/`. Simple fixes need no plan.

## 11. Agents and MCP servers

- The main session leads: scope, questions, briefs, integration, diff review, verification and the report stay with it. It delegates only bounded work with a clear advantage, at most two subagents at a time, a reviewer included. Parallel writers own disjoint files. Workers never delegate further, commit or push; their success report is not acceptance — the main session reads the diff and runs the checks itself. Return compact findings, not transcripts.
- A read-only second opinion comes before hard-to-reverse decisions: changes to the fork's patch set or the fallback gate, every upstream update of the fork, anything that touches the invariants in rule 5, the resume data format, distribution.
- **Independent review:** every work package and every other change to code, tests, build configuration or these rules gets a read-only review of its diff by a second agent before the commit proposal. Pure execution (rename, typo, one obvious fix) and changes only to notes need none. Resolve each material finding — fix and re-check, or reject it with evidence — and record reviewer and resolution in the package's evidence, or for work outside a package in the report and the commit message. If no reviewer is available, say so and record your own review.
- Runtime-specific roles and models: `CLAUDE.md` for Claude. Do not use MCP servers unless the owner asks for them for the concrete task; tools built into the agent client, such as the browser pane or desktop control, are not MCP servers in this sense.

## 12. Verify before reporting completion

- Go, all with `CGO_ENABLED=0` like the release: `gofmt -l .` (no output), `go vet ./...`, `go tool staticcheck ./...`, `go tool govulncheck ./...`, `go test ./...`, `go build ./...`. Tool versions are pinned in `go.mod`.
- Test first for pure logic: wire message encoding and parsing, bencode, piece hashing and verification, resume data, tracker responses ([engineering-standards](knowledge-base/engineering-standards.md) §3, with test levels and named exceptions).
- Changes to wire, discovery, networking or the fork: run the local seeder test ([engineering-standards](knowledge-base/engineering-standards.md) §5). A real-swarm check with the Debian test torrent is named as run or not run.
- Upstream update of the fork: the checklist in [engineering-standards](knowledge-base/engineering-standards.md) §6.
- Once the repository has a remote, GitHub Actions runs the Go checks and the local seeder test on every push and pull request; never the real-swarm check, never anything that reaches the internet beyond fetching Go modules and tools and the vulnerability database for `govulncheck`.
- For documentation-only work, check paths, links and consistency. Report what was verified and what was not; never describe an unrun check as passed.

Completion order: checks (this rule) → tech notes (9) → decisions and open questions (9, 2) → final diff review → independent review (11) → commit proposal (13).

## 13. Propose commits; preserve others' work

Inspect `git status` before editing. After a completed task, propose an English Conventional Commit subject and the exact file list; commit only after the owner's explicit OK, push only on explicit request. One task normally means one commit including its documentation. No AI attribution lines (`Co-Authored-By`, `Generated with`). Stage only your own changes — never `git add -A`/`.`; never revert or sweep in another session's work.
