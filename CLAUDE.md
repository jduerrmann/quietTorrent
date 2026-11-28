# quietTorrent — Working rules

@AGENTS.md

This file is the Claude entry point: it imports the shared rules above and adds the Claude-only sections below. Edit shared rules only in `AGENTS.md`.

## Claude-only: plan visually

Use the `visual-plan` skill (a user-level skill; without it, follow AGENTS.md rule 7 and write the page by hand) whenever it applies: a new feature, a new window or view, a changed layout or behavior with more than one design decision, an architecture or stack question, and before any multi-step implementation. The page replaces question rounds in chat; build only after the owner has approved it, then turn the result into decisions, a plan map and packages (`knowledge-base/planning.md`). Pure execution (rename, typo, a fix with one obvious solution) and single factual questions stay in chat.

## Claude-only: advisor and coder

When the main session runs Opus 5.5, it leads and uses two project subagents (`.claude/agents/`); with any other main model it works directly and uses `advisor` only for second opinions and the independent review.

| Role | Agent | Model | Does |
|---|---|---|---|
| Lead | main session | Opus 5.5 | scope, questions, briefs, integration, diff review, verification, report |
| Worker | `coder` | Sonnet 5.5, effort high, cannot spawn agents | one bounded package or slice: code, tests, assigned docs |
| Adviser and reviewer | `advisor` | Fable 5.2, effort high, read-only | second opinion (AGENTS.md rule 11) and independent review |

- `coder` assignments within the current task need no extra OK. They never authorize adjacent features, new dependencies, commits or publishing.
- Give `coder` work that can be specified up front with acceptance criteria and test cases. Work directly when the solution emerges while working (debugging, the fork-gate spike, UI fine-tuning) or when briefing and review cost more than the work. The brief names the package ID, writable files, confirmed behavior, non-goals, test cases with expected results, checks, and open points not to guess. The lead keeps understanding the code; it never delegates that away. Changes to the fork's write point, allowlist or dialer stay with the lead.
- Brief `advisor` neutrally with the problem, constraints, options and relevant files. If it contradicts the chosen path, tell the owner.
- Review: `advisor` has no shell, so write the diff (`git diff main -- <files>`) plus the full text of new, untracked files (`git ls-files --others --exclude-standard`) to a file in the scratchpad and name it in the brief, with the package ID, intended outcome, risks to examine (the invariants of AGENTS.md rule 5 first) and the return format. Treat its output as findings to verify, not as acceptance.
- New or changed agent files take effect in a new session.

`.claude/settings.json` asks before every `git commit` and `git push` and denies destructive Git commands and blanket staging. It guards against slips and does not replace the owner's explicit authorization in chat; never rephrase a command to get around it.
