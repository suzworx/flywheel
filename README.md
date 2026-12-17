<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-lockup-dark.svg">
    <img src="assets/logo-lockup.svg" alt="flywheel — own the factory" width="380">
  </picture>
</p>

<p align="center"><strong>Own the factory. Rent the agents and the intelligence.</strong></p>

[![CI](https://github.com/suzworx/flywheel/actions/workflows/ci.yml/badge.svg)](https://github.com/suzworx/flywheel/actions)
[![Latest release](https://img.shields.io/github/v/release/suzworx/flywheel)](https://github.com/suzworx/flywheel/releases)
[![License](https://img.shields.io/github/license/suzworx/flywheel)](LICENSE)
[![Docs](https://img.shields.io/badge/docs-suzworx.github.io%2Fflywheel-1f6feb)](https://suzworx.github.io/flywheel/)

flywheel is a factory for AI coding work, and the harness that runs it: a small Go CLI plus agent
skills, with a desktop app. The factory (work orders, gauges, the event log, its memory) is files
you own; the harness dispatches agents and models rented from any vendor, records every step they
take, and swaps them at will. Cheap disposable agents build, deterministic gauges re-measure
every claim, and one frontier lead makes only the critical calls. It is for engineers who run
coding agents in parallel and want every change measured, recorded and recoverable.

See it run: the [live demo](https://suzworx.github.io/flywheel/demo.html) replays a real session and lets you drive the real factory view.

![flywheel shell: workshops, units in flight, the live ledger, and the browser and desktop actions agents took](docs/assets/demo-shell.svg)

Prefer a window? **flywheel desktop** is the same harness as a conversational app for Windows, macOS and Linux: describe the work, the lead proposes units, you approve, dispatch, accept or send back, and land with buttons, while each worker's turns stream in like a chat. It reads and acts only through the flywheel CLI, so every click is a ledger event. [Click through the preview](https://suzworx.github.io/flywheel/desktop-preview/) (sample data, in the browser) or read the [desktop guide](docs/desktop.md).

![flywheel desktop: a unit as a conversation, its checks measured by flywheel, and the verdict panel with Accept and Send back](docs/assets/desktop-unit.png)

For agents: [llms.txt](https://suzworx.github.io/flywheel/llms.txt) indexes the docs; the house rules are in [AGENTS.md](AGENTS.md), and the lead's loop is in the [flywheel skill](skills/flywheel/SKILL.md).

## Install

Download **flywheel-\<version\>-\<os\>-\<arch\>.zip** from the
[latest release](https://github.com/suzworx/flywheel/releases/latest) (Windows binaries ship as
`flywheel-<version>-windows-amd64.exe.zip`) plus `checksums.txt`, verify the SHA-256, and put the
binary on PATH renamed to `flywheel` (the archive holds a single binary named after the release).
Or install with Go (the module is `github.com/suzworx/flywheel`; the binary lands in
`$(go env GOPATH)/bin`), or build from source:

```bash
go install github.com/suzworx/flywheel/cmd/flywheel@latest
# or
git clone https://github.com/suzworx/flywheel.git && cd flywheel
mkdir -p bin && go build -o bin/flywheel ./cmd/flywheel
```

The desktop app is on the same release page: `flywheel-desktop-<version>-windows-amd64.zip` and `flywheel-desktop-<version>-linux-amd64.tar.gz` for Windows and Linux, and `flywheel-desktop-<version>-macos-universal.dmg` for macOS. See [docs/desktop.md](docs/desktop.md) for how to install and run it.

`flywheel upgrade --check` tells you whether a newer release exists and `flywheel upgrade`
installs it, checksum-verified. It refuses (exit 6) while a run's lease is live in `--dir`
(default `.`), since swapping the binary can crash that run; wait for it (`flywheel wait`) or pass
`--force`. Then install the skills into your agent, one per skill folder ([Skills](#skills)):

```bash
npx skills add suzworx/flywheel --skill flywheel
npx skills add suzworx/flywheel --skill flywheel-worker
# ... flywheel-planner, flywheel-foreman, flywheel-inspector, flywheel-reviewer,
#     flywheel-auditor, flywheel-steward, flywheel-operator
```

## 60-second tour

Offline, no API key: the `sim` adapter replays a recorded worker run instead of calling a model.
In an empty git repository:

```bash
flywheel init
flywheel config set workers.default.adapter sim
flywheel config set workers.default.model .flywheel/sim.jsonl
cat > .flywheel/sim.jsonl <<'EOF'
{"type":"text","sessionID":"ses_demo","part":{"type":"text","text":"Wrote hello.txt. Gate passes."}}
{"type":"step_finish","sessionID":"ses_demo","part":{"type":"step_finish","reason":"stop","tokens":{"input":120,"output":40},"cost":0.001}}
EOF
cat > .flywheel/briefs/hello.txt <<'EOF'
owns: hello.txt (new)
needs: none
gate: grep -q "Hello from flywheel" hello.txt

# TASK: hello — write a greeting file

Write hello.txt containing the line "Hello from flywheel". At most one write per response.

## Checks

Report the commands you ran and their real exit status.
EOF
flywheel lint .flywheel/briefs/hello.txt          # 0 problems, 0 warnings
flywheel log --task hello --kind planned --brief .flywheel/briefs/hello.txt
flywheel run hello
```

```text
hello r1 dispatched sim .flywheel/sim.jsonl
hello r1 finished rc=0 reason=stop model=.flywheel/sim.jsonl steps=1 tokens=160 cost=$0.0010
hello r1 finished without writing a file
hello r1 never ran gate(s) 1
```

The worker says the gate passes. The gauges measure instead of believing it:

```text
$ flywheel validate hello                                  # exit 5
hello gate 1: failed (rc=2)
hello note: the worker never ran gate(s) 1 itself; its report's claims about them are unmeasured
hello owns: ok
hello validate: fail: gate 1 (rc=2)
$ flywheel inspect hello --verdict pass --session lead-1   # exit 6
flywheel inspect: T3: no passing supervisor validated reading for gate 1 on tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904 after the latest finished event; run: flywheel validate hello
$ echo "Hello from flywheel" > hello.txt
$ flywheel validate hello                                  # exit 0
hello gate 1: pass (399ms)
hello owns: ok
hello validate: pass
$ flywheel inspect hello --verdict pass --session lead-1   # exit 0
hello inspected pass
$ flywheel factory --once
units (1)
  TASK               STAGE     ATT  SESSION      MODEL                    STEPS   AGE RUN
  hello              passed    r1                .flywheel/sim.jsonl         1    0s done
```

With a real worker (`claude`, `codex`, `opencode` or `pi`) the file is written by the agent; see the
[Quickstart](docs/quickstart.md) for the full path to a landed unit.

## Docs

The site renders all of these: **[suzworx.github.io/flywheel](https://suzworx.github.io/flywheel/)**.

- [Quickstart](docs/quickstart.md) — from a binary to one landed unit through the loop.
- [Concepts](docs/concepts.md) — work orders, `owns:`, gates, the event log, the poka-yoke rules.
- [Protocol](docs/PROTOCOL.md) — the normative contract: every event kind, rule and exit code.
- [Features](docs/features.md) — the long walkthrough: adapters, routing, limits, recover,
  worktrees, the review agent and panel, freeze and resume, the wake schedule, ship.
- [Factory screens](https://suzworx.github.io/flywheel/screens.html) ([docs/screens.html](docs/screens.html))
  — the approved k9s-style design for `flywheel factory`, each screen marked shipped, building or
  planned.
- [HUMAN.md](HUMAN.md) — leading the agents yourself from the terminal.
- [Desktop](docs/desktop.md) — the flywheel harness as a desktop window: install (including the
  macOS dmg), open a project, the views, drilling into tool calls and diffs, history, shortcuts.
  The [clickable preview](https://suzworx.github.io/flywheel/desktop-preview/) runs in a browser.
- Design docs:
  - [Autonomous shipping](docs/design/autonomous-shipping.md) — the factory model, the required
    events, the poka-yoke transition rules, and the enforcement layers.
  - [Flywheel at scale](docs/design/flywheel-at-scale.md) — personas, many parallel workers,
    per-task worktrees and landing, native feedback, and offline use.
  - [Factory as files](docs/design/factory-as-files.md)
  - Runtime: [architecture](docs/design/runtime/01-architecture.md),
    [gaps](docs/design/runtime/02-gaps.md), [design](docs/design/runtime/03-design.md),
    [plan](docs/design/runtime/04-plan.md)
- [Review calibration](docs/calibration/README.md) — the review agent measured against past PRs.
- [Skills](#skills) — one skill folder per factory role; [AGENTS.md](AGENTS.md) holds the house rules.

## Built by flywheel

Flywheel is built by flywheel. Sujeet ([@suzworx](https://github.com/suzworx)) runs its
development as a factory: the flywheel harness dispatches the workers, measures their work and
lands it, and Sujeet makes the calls that need judgement.

- From v0.3.0 on, flywheel's own features (`flywheel run`, the gauges `validate`, `inspect` and
  `verify`, the `flywheel factory` view), the CLI help and flag fixes, and the factory design
  docs were built as work orders by disposable OpenCode workers on DeepSeek v4 flash (variant
  max).
- Since September 2026 the workers are `claude-haiku-4-5` agents dispatched through the `claude`
  adapter, and the lead is Claude. From 2026-12-13 the builders are `claude-haiku-5-5`. Across 30 units (33 attempts) a unit cost a median $0.55
  (range $0.27-1.63) and took a median 14 minutes; every attempt finished cleanly, yet the
  lead's review and an independent PR reviewer still caught defects in most units, which is
  why every claim is re-measured rather than trusted.
- Each work order is a brief with `owns:`, `needs:` and `gate:` lines. flywheel's own gauges
  re-run the gates on the exact tree hash and check `owns:`; inspection and `flywheel verify`
  (rules T1, T3, T4, T5 and T8) gate every commit. Workers never commit.
- One frontier lead seat outlines work orders, reviews diffs, runs checks against the built
  binary and signs off. The lead seat changed hands between vendors mid-project and the work
  continued from the files.
- Measured worker cost: the CLI help and flag work took 7 units, 1.7M tokens and $0.33; a
  design doc was drafted, corrected and extended by 5 units for about $0.03; a code unit costs
  $0.03-0.08 and takes 15-29 minutes.

The house rules the workers follow are in [AGENTS.md](AGENTS.md).

## The factory

Flywheel is a factory for AI coding work: a small Go CLI plus agent skills that run a durable
**orchestrator-to-worker loop**. A frontier lead agent plans, briefs and judges; cheap disposable
worker agents (Claude Code, Codex or OpenCode) do the reading, writing and testing. The **control plane** dispatches
work and enforces policy; the **data plane** keeps traceability, telemetry and accountability for
every session.

### Roles

| Factory role | Persona | Does | Never |
| --- | --- | --- | --- |
| Plant manager | lead | sets goals and policy, handles escalations, signs off | implements |
| Production planner | planner | turns a spec into work orders (`owns:`/`needs:`/gates) | dispatches or inspects |
| Line supervisor | foreman | runs a line of workers, retries by policy, pulls the cord | plans or implements |
| Line worker | worker (any agent CLI) | builds one work order at its own station | plans, inspects, commits |
| Machine gauges | supervisor (CLI, no model) | measures every unit: runs gates, checks `owns:` | judges intent |
| QC inspector | inspector | inspects a unit against its work order | runs gauges or fixes units |
| External auditor | auditor | audits first articles and samples, files nonconformances | works the line |
| Continuous improvement | steward | turns signals and nonconformances into learnings | changes units |
| Owner | operator | installs, assigns roles, sets merge and publish policy | — |

### A unit's path

```mermaid
flowchart LR
    WO["Work order"] --> W["Worker (agent CLI)"]
    W --> G["Machine gauges"]
    G --> I["QC inspector"]
    I --> A["Auditor (first articles, samples)"]
    A --> L["Landing"]
    I -. "rework" .-> W
```

### Set up, run, watch

- **Set up** — `flywheel init` scaffolds `flywheel.md` plus the `.flywheel/` state files and ends
  with a factory summary: worker lines, limits, audit policy and the enforcement layers installed
  (with the command for each missing one). The default worker uses the first agent CLI it finds
  on PATH (claude, opencode, codex, then [pi](https://pi.dev): `npm install -g @earendil-works/pi-coding-agent`,
  models `provider/id`), or the one `--adapter NAME` chooses. The full factory is
  [epic #69](https://github.com/suzworx/flywheel/issues/69).
- **Run** — the lead records each work order with `flywheel log --kind planned`; `flywheel run`
  dispatches it through the `claude`, `codex`, `opencode`, `pi` or `sim` adapter and records the run;
  `--worktree` builds each unit in its own `.flywheel/worktrees/<task>` on branch `fw/<task>`.
- **Watch** — `flywheel state` derives the floor from the log, `flywheel factory` opens an
  interactive k9s-style view of it, `flywheel watch` streams every event as one line, and
  `flywheel wait <task>...` blocks until the named units finish. In the view, `:pulse` and
  `:metrics` chart the [metrics](docs/metrics.md) and drill to the units behind each number
  ([factory view](docs/factory-view.md)); `flywheel fleet status` merges every factory on the
  machine into one table ([fleet](docs/fleet.md)). `flywheel shell` puts workshops, units, the
  live log and the browser and desktop bridges in one terminal workspace, down to a phone over SSH
  ([shell, browser and desktop](docs/shell.md)); `flywheel-desktop` shows the same floor as a
  window, each unit a conversation ([desktop](docs/desktop.md)).

The details (bases, `--notify`, the TREE column, withdrawing a plan) are in
[docs/features.md](docs/features.md#dispatch-watch-and-wait). The planned screens of the factory
view, each marked with what exists today, are on the [screens page](https://suzworx.github.io/flywheel/screens.html).
- **Know when a unit finishes** — never background a dispatch with a bare `&` and hope to notice:
  `flywheel wait <task>... [--timeout D] [--notify CMD]` blocks until each named task finishes its current (or
  first) attempt, printing `<task> <attempt> finished reason=<r>` as each lands (exit 0 all clean,
  4 any unclean, 8 timeout), and `flywheel run <task> --notify CMD` runs `CMD` through the shell
  when the run returns on any path, with `FLYWHEEL_FINISHED="<task> <attempt> reason=<r> exit=<code>"`
  in its environment; a failing notify only warns. `flywheel wait --notify CMD` runs `CMD` the same
  way once per task whose finish is not a clean `stop` (a `rate-limited` or `error` unit), and a
  provider-error finish is retried once in process after 2 minutes (`limits.provider_error_retries`,
  default 1) ([#830](https://github.com/suzworx/flywheel/issues/830)).

Design priorities, in order: **efficiency and consistency**, then **speed, reliability and
recoverability** — the lead spends tokens only where judgment is needed, gauges and telemetry cost
no tokens, and everything replays from the log after any crash.

## Why flywheel

Frontier-quality results at a fraction of frontier cost — measured, not promised: the field run
behind the skills used **99 worker runs across 44 tasks, up to 7 workers in parallel, and about
90 % of all worker input across the field run served from the model cache**. `max_parallel` caps
concurrent *workers*, not concurrent *gates*: units whose `gate:` lines name the same expensive
command serialise on it, and the contention manufactures false findings (phantom timeouts) that
read as code defects — `flywheel run` prints a shared-gate warning at dispatch whenever an
in-flight unit declares the same gate line.

The goal is to ship with no human in the loop. That is only safe if every step is **recorded** (an
append-only event log), **measured** by the machine (gauges run by the CLI, never self-reported by
an agent), and **audited** by independent checkers. Today all three are in place: the append-only
event log is hash-chained, so an edited record, or one removed from the middle, is detected
(`flywheel verify --log`; cutting records off the end needs an outside anchor such as a pushed
commit); the gauges `validate`, `inspect` and `verify` measure
every unit, with `flywheel supervise` measuring each finished unit nobody has measured yet; and
`flywheel audit` re-measures a unit in a clean copy from a session that neither built nor inspected
it, selecting first articles and seeded samples
([#61](https://github.com/suzworx/flywheel/issues/61)). Enforcement sits in more than one layer:
the CLI refuses illegal transitions (exit 6), an agent Stop hook runs `flywheel gate`, and git
hooks check every commit and push (`flywheel init --git-hooks`; the pre-push hook runs
`flywheel verify --shipped`, so a unit that was only planned, never built and judged in flywheel,
cannot be pushed); whatever the worker's adapter,
`flywheel run` flags an attempt that moved HEAD, switched branch or stashed with a `git-write`
signal, which blocks landing until the lead triages it (it compares the attempt's end points, so a
push or a write undone before exit needs the command-level guard,
[#319](https://github.com/suzworx/flywheel/issues/319)). That guard is in place: `flywheel run`
puts a `git` shim first on the worker's PATH that passes only read-only commands (status, diff, log,
show, grep, blame, rev-parse, … and the listing forms of branch, tag, config, stash) to the real
git and refuses everything else — commit, push, stash, reset, checkout, add, rm, clean, an alias —
in the unit's repository (git in a test's own temporary repository runs normally, and flywheel's
temporary-index tree hashing is allowed), and a run whose guard cannot be installed is refused; a worker that calls git by an absolute path
bypasses it, and the end-point check still applies.

Any agent can lead. The loop lives in repository files and shell commands, not inside any one
vendor's session, so a new head — Claude Code, Codex, OpenCode, or a human — reads the same state
and continues the same work.

## How it works

The loop is five steps: **Plan → Brief → Dispatch → Review → Correct-or-land**. Steps 1, 4 and 5
are lead judgment; 2 and 3 are mechanical.

**Repo is the session.** All state lives in the repository as files — the event log, work orders,
worker plans, reports — not inside any vendor session. That is what makes agents swappable and the
loop crash-safe: run out of tokens, hit a host timeout, lose a watcher; the next head reads the
same files and continues, and nothing is lost.

1. **Plan** — the lead turns a goal into work orders: a brief with `owns:`, `needs:` and `gate:`
   lines, plus `skills:` naming the agent skills the unit's area needs and, optionally, `agent:`
   naming the Claude Code agent a claude worker runs as (#755) (`flywheel brief
   --from-issue N` writes one from a tracker issue), recorded `planned`.
2. **Brief** — `flywheel lint` checks each brief before it is dispatched, including a problem
   for each existing path the brief's text names outside the checkout, which a confined worker
   cannot read ([#746](https://github.com/suzworx/flywheel/issues/746)).
3. **Dispatch** — `flywheel run` sends it to a worker, in its own worktree, and records the run.
4. **Review** — the gauges (`validate`, `inspect`, `verify`) re-measure every claim; the review
   agent and its panel read the diff (`flywheel review --agent`).
5. **Correct or land** — a correction delta goes back to the worker's session, or the unit lands
   (`flywheel land --merge`) and ships (`flywheel ship`).

`flywheel recover` starts every lead session: it checks the ledger against the world and prints
one next action per unit. Adapters, routing, budgets and rate limits, the controller, checkpoints,
worktree setup, the review panel and more, with screenshots, are in
**[docs/features.md](docs/features.md)**.

To stop the whole factory, `flywheel suspend --session S --reason TEXT` freezes it: every dispatch
refuses, `flywheel next` offers no dispatch, and the controller's auto-resume of rate-limited units
starts nothing, while `flywheel status` and the floor's andon say so first. `flywheel resume
--session S` thaws it (or `--until` thaws it at a set time); the ledger keeps both records. With
`--stop` the running workers stop too, each at its next lease tick: the attempt finishes
`suspended` (exit 6) with its owned files checkpointed and its session kept, and `flywheel resume`
continues each one in its own session (`--no-redispatch` only thaws).

The controller does this by itself when the tokens run out: once every configured worker model is
paused by a rate limit, a tick suspends the factory with `--stop` until the earliest reset
(`froze: tokens exhausted until HH:MM`), and the first tick past that reset thaws it and resumes
every stopped and rate-limited unit exactly once, each in its own session (`thawed: tokens
returned; resumed <task> <attempt>`). With `flywheel schedule install` this needs no live process.
A manual `flywheel suspend` thaws only by `flywheel resume` or its own `--until`, and the
controller never re-dispatches its units;
`controller.auto_freeze: false` turns the automatic freeze and thaw off.

## Drive it with a lead agent

Ask your lead agent to load the `flywheel` skill and drive the loop: plan → brief → dispatch →
review → correct-or-land. The lead writes precise bounded briefs, dispatches workers through the
configured adapter, and judges the evidence. `flywheel run` records each dispatch automatically;
the lead records the other events (reviews, landings) with `flywheel log` and the commands below.
Leading the agents yourself from the terminal instead? [HUMAN.md](HUMAN.md) walks you through it.

## Upgrading

- Swap the binary; renaming the old executable is safe while a unit runs.
- Keep symlinked skill installs rather than copies — the skills installer can replace symlinks
  with copies.
- Commit `skills-lock.json`, or any tracked file the skills installer touched, before the next
  `flywheel validate`, because files the lead changes after a unit's dispatch count against that
  unit's owns check. A lead-side edit made after dispatch can be declared afterwards with
  `flywheel claim-edit --paths <p1,p2> --session <session>`, so the owns check attributes it
  instead of refusing the unit; the claim is bound to the content it declared, so a later change
  to the same path is outside again (issue #258); validate's owns output and inspect's T3 refusal
  name this command for an own-tree outside path (#750). Another session's edit in a sibling worktree is
  claimed the same way with `--worktree <dir>`, which hashes the paths in that worktree (issue #362).
- Run `flywheel status` afterwards.

## CLI

One row per command, in `flywheel help` order. The usage column shows each command's main forms;
every command also takes `--dir DIR` (default `.`), and `flywheel help <command>` (or `<command> -h`)
prints every flag. Exit codes are in [PROTOCOL.md](docs/PROTOCOL.md). Bare `flywheel` opens the
factory view when the directory has `.flywheel/`, and prints the help otherwise.

| Command | What it does |
| --- | --- |
| `flywheel attest <task> --commit SHA --evidence URL --session S [--scope tasks:a,b]` | Record the gate readings an external run (CI on the PR) measured on a merged commit, marked `source: external`; `--scope` covers a multi-unit squash with no trailers. |
| `flywheel audit (<task> \| --sample RATE \| --first-article \| --wave) --session S [--list]`<br>`flywheel audit --release VERSION --session S [--prev TAG] [--calibration FILE --min-recall F]` | Independent audit from a session that never planned, built or inspected the unit: re-runs its gates in a clean copy and checks its record (exit 0/5). `--release` audits a published release's changelog, binary, commands, docs and calibration (exit 8 when inconclusive). |
| `flywheel brief <task> --from-issue N [--repo OWNER/REPO] --owns a,b [--needs t1,t2] [--gate CMD]... [--kind K] [--force] [--no-plan]` | Turn a tracker issue into a linted brief at `.flywheel/briefs/<task>.txt` and record it `planned`. |
| `flywheel browser open <url> \| snapshot \| click <ref> \| type <ref> <text> \| eval <js> \| screenshot <file> \| run <script\|-> --task ID [--lent] [--headed]` | Drive a headless Chrome, Edge or Chromium over the DevTools protocol. Each step is a `browser` ledger event of the unit named by `--task`, whose brief has `tools: browser`; typed text is never recorded. `--lent` drives a tab you lent with the bridge extension. |
| `flywheel browser-host [install [--browser chrome,edge] [--dry-run] \| status]` | The native messaging host for the bridge extension: it drives only the tabs you lend it, through a mailbox directory (no server, no port). `install` registers it (an HKCU key on Windows, a NativeMessagingHosts file on macOS and Linux). |
| `flywheel checkpoint list [<task>] \| diff\|restore\|drop <task> [<attempt>] [--force]` | List, diff, restore or drop the snapshots of interrupted attempts at `refs/flywheel/checkpoints/<task>/<attempt>`. `--force` restores over uncommitted changes to the checkpoint's paths. |
| `flywheel claim <task> [--session S] [--ttl D] [--note TEXT] [--force]` | Claim a task for a session (30 minutes by default) so another lead sharing the tree knows it is driven. `--force` takes over a live claim. |
| `flywheel claim-edit --paths P1,P2 --session S [--worktree DIR \| --workdir DIR] [--note TEXT]` | Declare a lead's own mid-wave edit so the owns check attributes it; the claim is bound to the content declared. `--worktree` names the sibling worktree (or the unit's own `--workdir` tree) the edit is in. |
| `flywheel claims [--json]` | List every claim: task, session, note, age, and whether it is live or expired. |
| `flywheel clock <goal> [--json] [--no-signal]` | Print a goal's wall time per workshop against each workshop's budget. Each over-budget workshop records one `workshop-over` signal (`--no-signal` only prints). |
| `flywheel config <get\|set\|show\|validate>` | `get <key>`, `set <key> <value>`, `show` and `validate` on `.flywheel/config.json`. Bare keys (`adapter`, `model`) set the default worker; `workers.<name>.<key>` sets another. `set` with an unknown key lists every settable key, and `validate` lists every problem, including a model outside the catalog. `workers.<name>.models_allowed` pins the models a worker may run. |
| `flywheel context [--role R] [--json] [--learnings N]` | A compact pack of the factory's state for a joining agent. `--role` (lead, planner, foreman, inspector, steward or auditor) limits it to that role's open work. Read-only. |
| `flywheel controller [--once] [--interval D] [--health-every D] [--now RFC3339]` | The controller loop: lock, reconcile, mark lost and blocked, resume rate-limited units, and record `health` events. `flywheel schedule install` keeps it waking with no process running. |
| `flywheel cost [--json]` | Sum finished and agent-reviewed events' tokens and cost per task and per model. |
| `flywheel deliver <goal> [--branch NAME] [--title TEXT] [--body-file PATH] [--repo OWNER/REPO] [--poll DUR] [--json]` | Take a goal from its branch to a verified, deployed build: open or reuse the PR, wait for CI, merge, run `deliver.deploy`, `deliver.smoke` and the `deliver.verify` check, then set the goal met. Exit 0 delivered, 1 error, 2 usage, 3 CI failed, 4 deploy failed, 5 smoke or verify failed. |
| `flywheel desktop windows [--json] \| focus <id\|title> \| click <x> <y> \| keys <text> \| screenshot <file> --task ID` | Drive the desktop: list windows, focus one, click, type, take a screenshot (Windows, macOS and Linux X11; no cgo). Needs `tools: desktop` in the unit's brief; every action is a `desktop` ledger event, and typed text is never recorded. Click and keys refuse while a browser has the keyboard. |
| `flywheel doctor [--worker NAME] [--record]` | Probe every configured model with one small real prompt and classify it: `ok`, `auth missing`, `credits`, `key limit`, `consent required` or `error` (exit 0 or 1). `--record` logs each probe, and an ok probe closes the model's breaker. It also checks the ledger's git setup and the integration branch's host rules. |
| `flywheel explain <task> [--json \| --diff \| --evidence PATH]` | One task's whole story from the ledger, as Markdown or JSON. `--diff` prints the unit's change as a patch; `--evidence` prints one gate log under `.flywheel/evidence/`. Read-only. |
| `flywheel factory [--once \| --json \| --plain] [--ctx NAME] [--readonly] [--keys SEQ --frames]` | The interactive, k9s-style view of the floor. `--plain` keeps the plain redraw, `--once` renders once, and `--json` prints one snapshot. `--readonly` turns off its actions (validate, inspect, resume, withdraw, suspend). `--keys SEQ --frames` renders it headlessly as JSON frames (the live demo). |
| `flywheel feedback` · `add --task ID --severity P0\|P1\|P2 --title T --observed O --evidence E --ask A [--signals a,b]` · `dismiss L-NN --reason WHY` · `regen` · `export [--out PATH]` · `submit [--yes]` | Turn signals into learnings in `learnings.md`: `add` records one, `dismiss` closes one, `regen` rebuilds the file from the log, `export` writes a sanitised report, and `submit` sends it upstream after consent (`--yes` skips the preview). |
| `flywheel fleet add <path> [--name N]` · `remove <name>` · `list [--json]` · `status [--json] [--all]` · `learnings [--pending\|--all] [--done K\|--done-all]` · `watch [--once] [--notify CMD]` | One merged view across factory roots, registered in a user-level `fleet.json` (or `$FLYWHEEL_FLEET`). `status` has one row per ledger, `learnings` syncs every ledger's learnings into one pending queue, and `watch` prints what is new since the last watch. See [docs/fleet.md](docs/fleet.md). |
| `flywheel gate [--json]` | Exit 6 while work is left unjudged (finished units not inspected, untriaged signals); exit 0 when clear. For agent Stop hooks. |
| `flywheel goal add <title> [--id ID] [--accept CMD]... [--require TASK]...` · `list [--json]` · `show <id> [--json]` · `set <id> --status met\|failed\|abandoned [--note TEXT]` | Manage the factory's goals: `add` with acceptance gates and required tasks, `list`, `show`, and `set` to mark one met, failed or abandoned. |
| `flywheel handoff [--stdout]` | The handoff summary for a new head: in-flight tasks, blockers, next ready tasks and untriaged signals. It is written into `flywheel.md` unless `--stdout`. |
| `flywheel init [flags]` | Scaffold `flywheel.md` and `.flywheel/`. `--adapter`, `--model` and `--variant` seed the default worker; `--local MODEL` (with `--local-url`) adds an OpenCode worker `local` on an OpenAI-compatible server; `--hooks` installs agent session hooks; `--git-hooks` the commit-msg and pre-push hooks; `--ci` the `flywheel-audit` workflow; `--factory` the workshops, integration branch, roles, deliver skeleton, Tool room profile and brief templates; `--agents-md` the AGENTS.md block; `--ignore` adds `flywheel.md` to `.gitignore`; `--shard` starts with the sharded event log; `--force` resets `flywheel.md`. |
| `flywheel inspect <task> \| --group <goal\|tasks:a,b> --verdict pass\|rework\|scrap\|escalate --session S [--commit SHA] [--exception WHY] [--note NOTE]` | Record an inspection verdict, refused (exit 6) unless the gauges' readings cover the current tree (or `--commit`'s). A pass is also refused by the rules for a worker session (T4), `red-first`, `ci-escape`, `skills-not-loaded`, `denied-write` and `lead-built`. `--group` inspects every member and records only when all pass. |
| `flywheel land <task> [--merge [--onto BRANCH]] [--commit SHA] [--note TEXT]`<br>`flywheel land --group <goal\|tasks:a,b> --commit SHA`<br>`flywheel land --pr N --session S`<br>`flywheel land <task> --correct SHA --reason TEXT --session S` | Record a landing, refused without an inspected pass (T5). `--merge` rebases the unit's worktree onto the integration branch, re-runs its gates and fast-forwards. `--commit` records a commit already on the integration branch; `--group` lands a passed group on one commit; `--pr` lands every unit a merged PR names. `--by-lead --reason`, `--exception`, `--allow-untriaged REASON` and `--correct` record the exceptions. Exit 8 when the commit cannot be checked. |
| `flywheel ledger backup <path> [--json]` · `move [--json]` | Keep the ledger safe. `backup` writes a verified, point-in-time copy of `.flywheel/` (and the event log in `ledger.dir`) with a sha256 manifest. `move` moves the in-tree event log into `ledger.dir`, verified, then removes it from `.flywheel/`. |
| `flywheel lint <brief>... [--probe [--task ID] [--workdir PATH]] [--base REF]` | Check briefs before dispatch. Each problem or warning is printed under its brief's path; exit 1 means a problem, and warnings alone exit 0. `--probe` runs each gate once on the base tree (a failing gate warns; one that cannot start is a problem), and `--task` records each probe so validate and explain can tell a broken gate from broken work. |
| `flywheel log --task T --kind K [flags]` | Append an event and re-derive state: `planned`, `withdrawn`, `amended`, `rebased`, `note`, `transferred`, `skipped`, `escape` and more. `--shard` switches to per-task shards. A plan warns, never refuses, when another unfinished unit looks like the same work. |
| `flywheel next [--json] [--now RFC3339]` | Print the reconciler's next actions, read-only: lost attempts, inspections, blocks, waits and dispatches, or HOLD on a spent budget, an open breaker or a rate limit. `REVIEW_OWED` marks a lead-built exception with no agent review yet. |
| `flywheel observe <task> --check N --result pass\|fail --evidence REF --session S` | Record a check only a person can make: the brief's `observe:` line N (look at a screen, listen to audio), marked `source: observed`. A worker session is refused. |
| `flywheel rebase <task> [--onto REF]` | Move a unit's branch off a base that landed as a squash, onto the integration branch (default `integration.branch`, else `main`, else `master`). |
| `flywheel recover [--apply] [--all] [--json] [--session ID]` | Start every lead session here: where every unit is, whether the world matches the ledger, and one next action each. `--apply` runs only the safe actions (mark-lost, re-validate, a conflict-free rebase) on units that are not dormant. |
| `flywheel release <task> [--session S] [--force]` | Release a claimed task; refused (exit 6) for a live claim held by another session unless `--force`. |
| `flywheel resume --session S [--note TEXT] [--no-redispatch]` | Thaw a suspended factory and re-dispatch every unit a `--stop` suspension stopped, each in its own session. `--no-redispatch` only thaws. |
| `flywheel retro <task> --session S (--changed P1,P2 \| --none) --note TEXT`<br>`flywheel retro improve \| outcome <I-n> \| improvements [--status open\|kept\|dropped] [--json]` | Record the lead's retrospective on a landed unit: the agents, briefs or skills it changed, or `--none`. `improve` opens one improvement for an overrun, `outcome` closes it kept or dropped with the measured value, and `improvements` lists them. With `lint.retro_required_since` set, `flywheel run` refuses to dispatch until each landed unit has one. |
| `flywheel review <task> --verdict pass\|correct\|reject --session S`<br>`flywheel review <task> --agent --session S [--base REF] [--panel] [--fix]`<br>`flywheel review --group <goal\|tasks:a,b> --agent --session S`<br>`flywheel review <task> --dismiss ID --session S --note WHY`<br>`flywheel review calibrate --cases FILE --session S` | Re-run a task's gates on an isolated copy and record the reviewer's verdict, or run the review agent (`--agent`) over the unit's diff from `--base`. `--panel` runs one persona per dimension; `--fix` loops findings back to the worker. An empty diff is refused (exit 6). `calibrate` measures the review agent against defects an external reviewer found on past PRs ([docs/calibration](docs/calibration/README.md)). |
| `flywheel run <task> [--worker NAME] [--model MODEL] [--worktree [--base REF]] [--workdir PATH] [--resume] [--delta FILE] [--notify CMD] [--session ID]` | Dispatch a worker for a task and record the run. `--worktree` builds it in its own `.flywheel/worktrees/<task>` on `fw/<task>`; `--resume` and `--delta` send a correction. Exit 0 clean, 3 silent start, 4 unclean, 6 refused or stopped by `flywheel suspend --stop`, 7 stall. A `kind: fix` brief is refused until a red gate probe is recorded (rule `red-first`). |
| `flywheel schedule install [--every D] [--fleet [--notify CMD]]`<br>`flywheel schedule status \| remove [--fleet]` | Keep the controller waking with an OS scheduled task (Task Scheduler, crontab or launchd). `install` runs `flywheel controller --once` every `--every` (default 15m); `--fleet` adds a separate task running `flywheel fleet watch --once` (default 5m). |
| `flywheel shell [--plain] [--keys SEQ --frames]` | One terminal workspace: workshops, units, the live log, and the browser and desktop actions, in five panes (`1` to `5`); `:` for commands, `?` for help, `q` to quit. It adapts to narrow terminals, down to a phone over SSH. `--plain` (or a pipe) prints a report for screen readers. See [docs/shell.md](docs/shell.md). |
| `flywheel ship <task> [--integration BRANCH] [--ci-timeout DUR] [--ignore-check NAME]... [--no-merge] [--no-signature] [--repo OWNER/REPO]` | Take a passed unit to landed: commit its leftovers, merge the integration branch into `fw/<task>`, re-run its gates, push, open or reuse the PR, wait for CI, squash-merge, record the landing and close the issue. Each step is a `shipped` event and resumable; a failed check records `ci_failed`. `--no-merge` stops after CI. |
| `flywheel staff --role R --session S [--model M] [--note N]` | Register the lead (or another role, such as foreman) on the floor. |
| `flywheel state [--json]` | Derive and print state from the event log; `--json` gives each task its brief's `title`. |
| `flywheel stats [--by model [--kind]] [--metrics [--window 24h\|7d\|30d]] [--json]` | The factory's own numbers: first-pass rate, corrections, cost and review numbers. `--by model` adds a per-model scoreboard; `--metrics` prints flow, quality, reliability, cost and capacity over a window ([docs/metrics.md](docs/metrics.md)). |
| `flywheel status [--health [--stale-after D]] [--json]` | Summarize the factory: task counts, live and stale attempts, and the andon. `--health` prints the controller's latest health record (exit 1 when stale). |
| `flywheel supervise [--once] [--interval D] [--resume-limited] [--json]` | Validate every finished unit nobody has measured yet (exit 5 if any fails). `--resume-limited` re-dispatches rate-limited units once their reset has passed. Never inspects or lands. |
| `flywheel suspend --session S [--reason TEXT] [--until TIME] [--stop]` | Freeze the factory: every dispatch refuses until `flywheel resume`, or until `--until` (RFC 3339 or HH:MM). `--stop` also stops every live worker at its next lease tick, checkpointed with its session kept. |
| `flywheel toolroom profile [--json]` · `gaps [--json]` · `discover` · `scaffold <skill\|agent\|brief> <name> [--workshop W]` · `vet <path> [--json] [--session S]` · `approve <path> --verdict approve\|reject --session S --note TEXT` · `install <path> --as NAME [--replace]` · `status [--json]` | The Tool room. `profile` detects what the project is built from, `gaps` lists the tools it lacks per workshop, `discover` prints search commands for missing tools (it fetches nothing), and `scaffold` drafts a skill, agent or brief. Outside tools go through `vet` (it lists every file and finding and runs nothing), `approve` and `install`; `status` lists them all. See [docs/toolroom.md](docs/toolroom.md). |
| `flywheel tour <url\|file> --task ID [--script FILE] [--cfg JSON] [--out FILE] [--viewport WxH]` | Run the Design workshop's gauge tour on a prototype in a headless browser, with no server. Its counts are one `browser` event: exit 0 when every gauge count is zero, 5 when one is not. Needs `tools: browser` in the brief. |
| `flywheel trace <session>` | Everything one session did, across tasks. |
| `flywheel unstage <task> [--workdir DIR]` | Remove a unit's staging copies once `validate` has applied its `stage:` lines, keeping the destinations owned. |
| `flywheel upgrade [--check] [--to VERSION] [--force]` | Update flywheel to a release, checksum-verified. Refuses (exit 6) while a run's lease is live in `--dir`, unless `--force`. |
| `flywheel validate <task> [--workdir PATH] [--carry PATH]... [--live]`<br>`flywheel validate --group <goal\|tasks:a,b> --workdir PATH` | Machine gauges: run a task's gates on the exact tree, check `owns:`, and refuse git conflict markers in changed files (exit 0 pass, 5 fail). `--group` runs a group's gates once on one combined tree and records a reading per member; `--live` also runs the `live-gate:` lines. Each gate's output is kept under `.flywheel/evidence/`. |
| `flywheel verify [<task>...] [--all] [--log] [--shipped]` | Check the log against the rules (T1, T3, T4, T5, T8, R1, P1, W1, L1, V1; S1 with `--shipped`); exit 0 or 6. `--log` also checks the hash chain. With no task ids it checks every unit landed or inspected since the latest release tag. Exit 8 (inconclusive) when `ledger.dir` holds no log on this host. |
| `flywheel version` | Print the flywheel version. |
| `flywheel wait <task>... [--timeout D] [--notify CMD]` | Block until each named task finishes its current attempt, printing each finish. Exit 0 all clean, 4 any unclean, 8 timeout. `--notify` runs once per unclean finish, with `FLYWHEEL_FINISHED` set. |
| `flywheel watch [--once] [--last N]` | A readable live stream of the event log, one line per event. Read-only. |
| `flywheel worktree remove <path> [--discard --session S]`<br>`flywheel worktree commit <task> --session S [--note TEXT]` | `remove` takes down a lead's linked worktree safely: a dirty tree is refused (exit 6) unless `--discard` records a `worktree_discarded` event first. `commit` re-runs a task worktree's attempt commit on `fw/<task>` against the owns that validate measures now, after amending them. Never `git worktree remove --force` by hand. |

## Skills

Each role ships as a skill folder any agent can load:

- [`flywheel`](skills/flywheel/SKILL.md) — the lead: drive the loop, judge evidence, never implement.
- [`flywheel-planner`](skills/flywheel-planner/SKILL.md) — write work orders; never dispatch.
- [`flywheel-foreman`](skills/flywheel-foreman/SKILL.md) — run a line of workers; retry by policy.
- [`flywheel-worker`](skills/flywheel-worker/SKILL.md) — execute one brief, run its gates, report evidence.
- [`flywheel-inspector`](skills/flywheel-inspector/SKILL.md) — QC verdicts: pass, rework, scrap, escalate.
- [`flywheel-reviewer`](skills/flywheel-reviewer/SKILL.md) — independent diff review: findings with a failure scenario, never a pass.
- [`flywheel-designer`](skills/flywheel-designer/SKILL.md) — run the design workshop: grill, prototype, tour every screen, review with a persona panel.
- [`flywheel-auditor`](skills/flywheel-auditor/SKILL.md) — independent audit of first articles and samples.
- [`flywheel-steward`](skills/flywheel-steward/SKILL.md) — turn signals and nonconformances into learnings.
- [`flywheel-operator`](skills/flywheel-operator/SKILL.md) — install, configure, assign personas.

## CI/CD

- **`ci`** runs on every PR and push to main: build, vet and tests on Linux, Windows and macOS,
  gofmt, a cross-compile of all release targets, a JSON parse check, and a PR-title check.
- **`scale`** CI job drives 1,000 simulated tasks in one ledger twice: through `flywheel run`
  (`TestScaleWave`), and through the whole loop — `next` picks, `run` dispatches, the gauges
  measure, a lead session inspects and lands, and the log is read back as `flywheel watch` reads it
  (`TestScaleFactoryLoop`) — checking no double dispatch, every task landed, no lead escalations and
  an intact hash chain (`FLYWHEEL_SCALE=1000 go test -run TestScale ./internal/flywheel/`).
- **`release`** keeps one release PR open; merging it tags `vX.Y.Z`, publishes the GitHub release,
  and attaches binaries for five platforms plus `checksums.txt`.
- **`desktop`** builds the desktop app for Windows, Linux and macOS, checks its gofmt and the
  preview script (`scripts/desktop-preview.sh --check`); the release attaches its packages.
- Bump rules, highest wins: `type!` or `BREAKING CHANGE:` → major (minor while major is 0);
  `feat` → minor; `fix`/`perf`/`docs`/`refactor`/`revert` → patch; anything else → no release.
  PRs are squash-merged, so the PR title decides the bump. The release PR is opened by GitHub
  Actions, so CI checks do not run on it (a `GITHUB_TOKEN` limitation).
- **`watch`** monitors feedback channels persistently without checking out code. Its review-bot
  trigger is idle: devin-ai-integration[bot] stopped reviewing on 2026-09-23, when its trial expired
  (issue [#440](https://github.com/suzworx/flywheel/issues/440)), so the workflow now only reconciles
  the `review-findings` label once a day, to match whether the bot still has unresolved review
  threads. When a
  `ci` run for a push to `main` in this repository fails, it opens an issue titled "CI failing on
  main" with the run URL and commit details, or comments on the open one; when a later push run
  succeeds and is still the latest completed run on `main`, it closes that issue with the recovery
  run URL, so the issue records the whole episode. Incident jobs are serialised, so a failure and
  a recovery never race. PR runs and branches named `main` in forks never open an incident.
  (Watching a consumer project's local learnings file, outside this repository, still requires a
  person or a persistent session.)

## Review threads

A unit's review is read in `.flywheel/reviews/<task>.md`, a local markdown file flywheel
regenerates from the event log after every agent review round, every worker answer and every
dismissal ([#389](https://github.com/suzworx/flywheel/issues/389)): one section per round with
each finding, its current status (open, closed, re-reported or dismissed) and the worker's
`fixed`/`disputed` answers, then the open blocking findings. It is a generated view, never edited
by hand and never posted to GitHub; the ledger is the record. While a blocking finding is open,
`flywheel inspect --verdict pass` is refused (rule `review`), `flywheel verify` fails R1 for a
pass recorded anyway, the floor's andon shows `review-open (<count>)`, and `flywheel stats`
reports the review numbers.

## Learnings

Consumer repos keep their learnings in `.flywheel/learnings.md` — the log of what hurt, so friction
becomes spec, curated from signals with `flywheel feedback` (`flywheel feedback regen` rebuilds it
from the event log, [#38](https://github.com/suzworx/flywheel/issues/38)). This repo gitignores that file and tracks
its own learnings as issues under [epic #10](https://github.com/suzworx/flywheel/issues/10).
A learning is scoped `flywheel` (the default; the only kind `feedback export`/`submit` send upstream)
or `project` (`feedback add --scope project`, kept local), and a journal line is a `flywheel log --kind note`,
never a learning ([#409](https://github.com/suzworx/flywheel/issues/409)).

## Roadmap

Three epics drive the factory:

- [#10](https://github.com/suzworx/flywheel/issues/10) — the factory core: the append-only event
  log, project config, and built-in feedback.
- [#35](https://github.com/suzworx/flywheel/issues/35) — flywheel at scale: native feedback,
  personas, many workers, offline.
- [#51](https://github.com/suzworx/flywheel/issues/51) — autonomous shipping: a unit's full path
  from work order to landing, with no human in the loop.

## License

MIT — see [LICENSE](LICENSE).