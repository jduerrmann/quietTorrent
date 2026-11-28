---
type: note
tags: [process, planning]
status: active
created: 2026-11-28
updated: 2026-11-28
source: conversation
---

# Planning

How multi-session work is cut, tracked and resumed (`AGENTS.md` rule 10).

## Structure

- `plans/active-plans.md` — the resume entry: list of active plan maps plus loose follow-ups.
- `plans/<plan-id>/plan-map.md` — goal, package list with status and dependencies (~4 KB).
- `plans/<plan-id>/<nn>-<package>.md` — one package per independently verifiable outcome (2–6 KB), from `templates/t-package.md`.

## Packages

- A package has: goal, scope (files/areas), acceptance criteria, checks, status (`todo | doing | done | blocked`) and a **Resume here** section (~1 KB: where it stands, next step, open decisions).
- Create package files when work on them starts; the plan map lists future packages as one line each.
- Update the package at phase boundaries and before a handoff; handoffs point to its Resume section instead of copying it.
- Acceptance criteria and constraints are never dropped to meet a budget.

## Approval artefacts

Planning pages (artifacts) and drafts in `.claude/plans/` are approval artefacts. Once approved, their decisions go into `decisions/` and the work into a plan map; the artefacts stay as history.

## Completion

A finished package is marked `done` in the map; when the whole plan is done, the plan folder moves to `archive/plans/<plan-id>/`.
