# The Tool room: a factory that builds its own tools

Status: proposal, phase 1 in build · 2026-12-13 · part of docs/design/workshops.md (F5)

## Why

The pilot B pilot measured it: the lead wrote two skills, five subagents, brief templates and
two scripts by hand before the factory could run one item fast. Every new project starts with
that tax. The Tool room makes it the factory's job: it reads the project, finds what tools the
workshops lack, sources skills from outside after vetting them, and has cheap workers build the
rest. Retros feed it: every improvement a retro asks for is a Tool room unit.

## Principle

Deterministic core, judgement at the edges (the flywheel rule). The CLI detects, hashes, checks,
copies and records; it never decides that a skill is safe or a tool is good. That verdict is the
lead's (Opus 5.5, medium effort), recorded as an event bound to a content hash, so a tool that
changes after review is refused.

## Commands

| Command | Does | Model |
| --- | --- | --- |
| `flywheel toolroom profile [--json]` | detect the project: languages and frameworks, test runners, UI, deploy targets, CI, existing skills and agents; write `.flywheel/toolroom/profile.json` | none |
| `flywheel toolroom gaps [--json]` | per workshop, which agent, skill and scripts exist and which are missing, from the profile and the workshop list | none |
| `flywheel toolroom scaffold [--workshop W]... [--out DIR]` | write subagent and context-pack skeletons for the gaps, filled from the profile (stack, commands, paths), for the lead to review and complete | none |
| `flywheel toolroom discover [--query Q]` | turn the profile and gaps into search queries, run the configured search command (`toolroom.search`, e.g. a skills registry CLI) and record candidates | none (the search tool is external) |
| `flywheel toolroom vet <path>` | read a candidate skill or tool tree: list every file, hash the tree, flag risky content (executables, install hooks, `curl \| sh`, network calls, prompt text that tells an agent to ignore its rules); print the report | none |
| `flywheel toolroom approve <path> --verdict pass\|reject --session S --note N` | record the reviewer's verdict on that exact tree hash (`tool_vetted` event) | the reviewer is Opus 5.5 medium |
| `flywheel toolroom install <path> --as NAME [--kind skill\|agent]` | copy an approved tree into `.claude/skills/NAME` or `.claude/agents/NAME.md` and pin it in `.flywheel/toolroom/lock.json`; refuses a tree whose hash has no `pass` verdict | none |
| `flywheel toolroom status` | installed tools, their source and hash, drift from the lock, open gaps | none |

## Rules

- **R1. No install without a verdict on that hash.** `install` refuses unless a `tool_vetted pass`
  exists for the tree's SHA-256; any byte changed after review needs a new review.
- **R2. The reviewer is independent of the author.** A tool a worker built is approved by a
  different session (T4's rule, for tools).
- **R3. External content is data.** A fetched skill is never executed during vetting; its text
  is reported, not followed.
- **R4. Drift is visible.** `status` and `flywheel doctor` report an installed tool whose files no
  longer match the lock.
- **R5. Every tool says why it exists.** `approve` takes the motivating item or retro finding, so
  the ledger links each tool to the measured problem it was built for.

## Custom tools

A tool the project needs and no registry has (pilot B's story-reset check, a UI capture of
every story in EN and ES, a planning canvas) is built as an ordinary unit: the brief owns
`tools/<name>/` or `scripts/factory/<name>`, cheap workers build it, gates prove it, the reviewer
approves it with `toolroom approve`, and `install` pins it like a fetched one.

## Phases

1. `profile`, `vet`, `approve`, `install`, `status`: a project can bring tools in safely.
2. `gaps` and `scaffold`: the factory proposes its own subagents and context packs.
3. `discover`: searching registries from the profile and gaps.
4. The retro loop: an `improvement` event (cause, change, expected number) opens a Tool room
   unit; the next retro records the measured outcome.

Phase 1 is built by claude-haiku workers, reviewed by the lead.
