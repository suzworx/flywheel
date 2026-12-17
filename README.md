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

For agents: [agents.html](https://suzworx.github.io/flywheel/agents.html) is one page with the roles, the loop as exact commands, the brief format and the rules; [llms.txt](https://suzworx.github.io/flywheel/llms.txt) indexes the docs.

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
  adapter, and the lead is Claude. Across 30 units (33 attempts) a unit cost a median $0.55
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
- **Set up** — `flywheel init` scaffolds `flywheel.md` plus the `.flywheel/` state files
  (available in v0.2.0). It ends with a factory summary — the worker lines, limits, audit policy, which enforcement layers are installed (and the command for each missing one) and how to view the floor. Building the full factory — lines, staffing, and the policy that keeps it
  safe — is [epic #69](https://github.com/suzworx/flywheel/issues/69).
- **Run** — the lead records each work order as an event with `flywheel log --kind planned`;
  `flywheel run` dispatches it to a worker through the `claude`, `codex`, `opencode` or `pi` adapter and
  records the run automatically. For parallel units `flywheel run --worktree` is the default: each
  unit builds in its own `.flywheel/worktrees/<task>` on branch `fw/<task>`, against the main ledger
  (a sibling worktree on `fw/<task>` that the main ledger planned uses it too, without `--dir`).
  Each tree's worker, setup and gates get `FLYWHEEL_SLOT`, a per-tree number for ports and
  databases, so parallel units never share them (#697). A resource they must share (one local
  database, a fixed port) goes on a brief's `resources: e2e, dev-db` line: `flywheel validate`
  then holds an exclusive lock per resource, per repository (all its worktrees on this host),
  while a gate that uses it runs (`gate[resources]:`, or every gate when none is marked), so two
  units never run those gates at once; it serialises validate's gates, not the worker's own runs
  ([#697](https://github.com/suzworx/flywheel/issues/697)). A gate waiting for another unit's
  lock records a `resource_wait` event as the wait starts, and `flywheel factory` shows it live
  in the unit's RUN cell (`waiting for resource e2e (<holder>) 2m`) until the gate's reading ends
  it ([#697](https://github.com/suzworx/flywheel/issues/697)). A gate whose suite already fails
  on the unit's base is written `gate[vs-base]:` with a `fail-match: <regexp>` line naming the
  failing-test lines: validate reruns it at the base (cached) and passes it only when the unit
  adds no failing line the base lacks, printing the debt (`passed vs base <sha>: 24 failing on
  base too`) ([#788](https://github.com/suzworx/flywheel/issues/788)). The debt stays visible as
  `N failing on base too`: the floor shows ` vs-base <n>` on the unit's row, `inspect --verdict
  pass` prints each such gate, and `flywheel verify` checks every vs-base pass (rule V1).
  `--worktree --base REF` branches a new `fw/<task>` from REF, without checking REF out. Without
  `--base` a new `fw/<task>` starts from `origin/<integration.branch>` (else the local branch) when
  `integration.branch` is set, and is refused when neither resolves; otherwise from the main
  checkout's HEAD, with a warning when HEAD carries commits `origin/main` lacks (#550). The
  `dispatched` event's `base` records the commit the unit branched from.
  `flywheel run --workdir PATH` runs the worker in an existing tree the lead prepared (a merge in
  progress, say) while events still go to `--dir`'s ledger; it is refused (exit 6) with `--worktree`
  or `--base`, or when PATH is not a git working tree of the same repository.
  `flywheel run --session ID` (default `$FLYWHEEL_SESSION`) records the dispatching lead session as
  the dispatched event's `lead`, so leads sharing one ledger can tell their units apart.
- **Watch** — `flywheel state` derives the floor from the event log; `flywheel factory` opens an interactive, k9s-style view of the floor (`:units` `:workers` `:andon` `:events` `:lines` to switch, `/` to filter, enter to explain a unit, `l` for its log, `?` for help, `q` to quit; `--plain` keeps the plain redraw), and `flywheel watch` streams every event as one readable line.
  When any unit runs in a worktree, the plain floor's (`flywheel factory --plain`) units table adds a TREE column with that worktree and its base commit (`CP-A@abcdef1`), and the `--json` view carries `workdir` and `base`.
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

One row per command; `flywheel help <command>` (or `<command> -h`) prints its usage and every flag
(a command with subcommands, such as `retro`, lists each subcommand's flags too),
and exit codes are in [PROTOCOL.md](docs/PROTOCOL.md). Bare `flywheel` opens the factory view.

| Command | What it does |
| --- | --- |
| `flywheel init` | Scaffold `flywheel.md` and `.flywheel/`; `--hooks` agent session hooks, `--git-hooks` commit-msg and pre-push hooks, `--ci` the `flywheel-audit` workflow, `--factory` the workshops with budgets measured from your delivery times, integration branch, build and test roles, a deliver skeleton, the Tool room profile, per-workshop agents and context packs, brief templates and a retro baseline, `--local MODEL` an offline worker. |
| `flywheel config <get\|set\|show\|validate>` | Read, set and validate `.flywheel/config.json`, e.g. `flywheel config set integration.branch main2`; an unknown key lists every settable key. `validate` also checks each worker's model against flywheel's catalog, and a typo names the closest known ID; `allow_unknown_model` on a worker accepts a model newer than the list. A worker's `models_allowed` (`flywheel config set workers.<name>.models_allowed m1,m2`) pins the models it may run: `validate` refuses a model, fallback or routing candidate outside it and `flywheel run` refuses (exit 6, rule `models-allowed`) any other model ([#746](https://github.com/suzworx/flywheel/issues/746)). `workers.<name>.allowed_tools` / `disallowed_tools` take claude patterns separated by `;;` (`flywheel config set workers.<name>.allowed_tools "Bash;;WebFetch"`); an explicit list replaces the default, and `set` warns when `allowed_tools` drops `Bash` ([#956](https://github.com/suzworx/flywheel/issues/956)). |
| `flywheel desktop windows [--json] \| focus <id\|title> \| click <x> <y> \| keys <text> \| screenshot <file> --task ID` | Drive the desktop: list windows, focus one, click, type, screenshot (Windows through user32/gdi32, macOS through osascript and screencapture, Linux X11 through xdotool and ImageMagick; no cgo). Needs a `tools: desktop` line in the unit's brief (exit 6 otherwise); every action is a `desktop` ledger event; typed text is never recorded; click and keys refuse while a browser has the keyboard (browsers are read-only to the desktop bridge). |
| `flywheel doctor [--worker NAME] [--record]` | Probe every configured model and classify its availability (exit 0/1), printing why a probe is not ok; warns when the ledger is untracked or lacks `merge=union`, and names the integration branch, warning when `integration.branch` is unset while the checkout is on another branch, or set but stale (the checkout is on another branch, or it is already merged into `origin/<default>`; `flywheel run --worktree` prints the same warning when it starts a new task branch from it, never refusing); it reads the integration branch's host rules and warns when it lacks a pull-request rule, required checks, or "require branches to be up to date" (strict), or when a `ship.required_checks` name is not required. |
| `flywheel version` | Print the flywheel version. |
| `flywheel upgrade [--check] [--to VERSION] [--force]` | Self-update to a release, checksum-verified; refuses (exit 6) while a run's lease is live unless `--force`. |
| `flywheel browser open <url> \| snapshot \| click <ref> \| type <ref> <text> \| eval <js> \| screenshot <file> \| run <script\|-> --task ID` | Drive a headless Chrome, Edge or Chromium over the DevTools protocol on a pipe (no server, no port; on Windows the pipe is passed as inherited handles). `snapshot` prints the accessibility tree with refs (`- button "Save" [ref=e7]`) that `click` and `type` take; `type` refuses password, one-time-code and card fields. Each command starts the browser, acts and exits; the unit's page and profile live in `.flywheel/browser/<task>/`, so the next command continues on the same page, and `run` does many steps in one browser. Every step is a `browser` ledger event of the unit named by `--task`, whose brief must have a `tools: browser` header line (exit 6 otherwise); typed text is never recorded. Set `FLYWHEEL_BROWSER` to pick the browser. |
| `flywheel browser-host [install [--browser chrome,edge] [--dry-run] \| status]` | The native messaging host for the flywheel bridge extension (extension/): it drives only the tabs you lend with the extension's toolbar button, reached by `flywheel browser --lent` through a mailbox directory (no server, no port). `install` writes the host manifest and registers it (HKCU registry key on Windows, a NativeMessagingHosts file on macOS and Linux). |
| `flywheel brief <task> --from-issue N --owns a,b` | Turn a tracker issue into a linted brief at `.flywheel/briefs/<task>.txt` and record it `planned` with the issue number. |
| `flywheel lint <brief>... [--probe [--task ID] [--workdir PATH]] [--base REF]` | Check one or more briefs for problems and warnings, each reported under its own path (exit 1 when any brief has a problem or cannot be read; `--probe` takes exactly one brief, else exit 2); `--probe --workdir PATH` runs the gates in a git working tree of the same repository (the unit's `--workdir` tree, where a red test was added to an existing file) and records the probes, with that tree's commit and tree hash, in `--dir`'s ledger; without `--dir` it resolves owns and probes from the nearest ancestor holding `.flywheel/` (else the git top level), so it works from any subdirectory ([#808](https://github.com/suzworx/flywheel/issues/808)); `--probe` runs each `gate:` once on the base tree before dispatch, and `--task` records each probe so validate and explain can tell a broken gate from broken work. A `kind: fix` brief whose gates all pass on the base tree is a problem (rule `red-first`: it needs a regression test that fails before the fix; `lint.red_first` false turns it off, [#648](https://github.com/suzworx/flywheel/issues/648)). Without `--probe`, a `kind: fix` brief warns that `flywheel run` refuses it until a red base probe is recorded with `--probe --task <id>` ([#896](https://github.com/suzworx/flywheel/issues/896)). A full-suite gate that fails on the base tree while CI is green on that commit is a problem too (rule `host-dependent-gate`: the gate measures local state, not the code; CI pending, `gh` unavailable or uncommitted changes outside `.flywheel/` only warn, since CI vouches for the commit, not the working tree; `lint.probe_ci` false turns it off; `internal/flywheel/probe_ci.go`, [#809](https://github.com/suzworx/flywheel/issues/809)). It warns on a gate running a JavaScript test runner the repository does not use (`lint.test_runners` overrides the detected runners), and on a gate whose last pipeline stage is a filter (grep, tail, ...) without `set -o pipefail`, and on an end-to-end or integration gate with no gate that runs it against a fresh stack. With `lint.full_suite_required` set, no gate running the full suite is a problem and `flywheel run` and `flywheel validate` refuse it (rule `full-suite`, [#652](https://github.com/suzworx/flywheel/issues/652)); `lint.full_suite_paths` gives a monorepo one pattern per owns-path prefix. `lint.required_gates` maps an owns-path prefix (`""` for every brief) to patterns that each need a matching gate; every matching prefix applies, a miss is a problem, and `flywheel run` and `flywheel validate` refuse it (rule `required-gates`, [#751](https://github.com/suzworx/flywheel/issues/751)). `lint.required_live_gates` does the same for `live-gate:` lines only (a `gate:` line never counts), refused with rule `required-live-gates` ([#845](https://github.com/suzworx/flywheel/issues/845)), and `lint.required_observes` for `observe:` lines only, a check only a person can make (a `gate:` or `live-gate:` line never counts), refused with rule `required-observes` ([#848](https://github.com/suzworx/flywheel/issues/848)). `lint.owns_companions` maps an owns-path prefix to files the brief must also own (a workflow and its secrets manifest); a miss is a problem and `flywheel run` and `flywheel validate` refuse it (rule `owns-companions`, [#785](https://github.com/suzworx/flywheel/issues/785)). `lint.retro_required_since` (RFC 3339, `""` off) requires a `flywheel retro` on every unit landed since then before `flywheel run` dispatches again (rule `retro-missing`, [#854](https://github.com/suzworx/flywheel/issues/854)); a value that is not RFC 3339 fails config load. Owns under `.claude/` or on `.mcp.json` for a claude worker are a problem (Claude Code protects those paths; `flywheel run` refuses them too): own a staging path and map it with `stage: staging/claude/ -> .claude/`, which `flywheel validate` copies before the gates (a `staged` event; an invalid stage line is a problem and validate refuses it, rule `stage`, [#781](https://github.com/suzworx/flywheel/issues/781)). A `skills:` skill not installed where the worker loads skills (`.claude/skills` in the tree or home; opencode's own directories too; plugin names such as `engineering:debug` skipped) is a problem, and `flywheel run` refuses it (rule `skills`); the dispatch prompt tells the worker to load every named skill first ([#695](https://github.com/suzworx/flywheel/issues/695)). An `agent:` naming a Claude Code agent with no `.claude/agents/<name>.md` in the tree or home, or for a non-claude worker, is a problem, and `flywheel run` refuses it (rule `agent`); the claude worker gets the file inline as `--agents ... --agent <name>` ([#755](https://github.com/suzworx/flywheel/issues/755)). `--base REF` resolves owns against REF's tree instead of the checkout or the integration ref, so a brief for a unit stacked on an unmerged branch lints clean (epic #960). |
| `flywheel log --task T --kind K` | Append an event and re-derive state: `planned`, `withdrawn` (refused while an attempt is live, rule W1), `amended`, `rebased`, `note`, `transferred` / `skipped` / `escape` (an item moving between workshops, a skipped workshop with its reason, a defect a workshop let through; `--from`, `--to`, `--workshop`, `--artifact`), …; `--shard` switches to per-task shards. A plan (and a first `flywheel run`) warns, never refuses, when another unit not yet landed looks like the same work: two or more shared significant `# TASK` title words plus a shared owns path, or three or more covering 60% of the shorter title, naming the other unit. |
| `flywheel goal` | Manage the factory's goals: add, list, show and set. |
| `flywheel clock <goal> [--json] [--no-signal]` | Print a goal's wall time per workshop against each workshop's `budget`, and record a `workshop-over` signal on the unit that closed each over-budget workshop (once per goal and workshop; `--no-signal` only prints). |
| `flywheel shell [--plain] [--keys SEQ --frames]` | One terminal workspace for the factory: a header bar, five panes (`1` Workshops with their oldest wait, `2` Units, `3` the live ledger Log ending in a "needs you" prompt, `4` Browser and `5` Desktop actions) and a command bar. Three columns at 120+ columns, two at 85-119, one pane with a tab strip at 84 or fewer (down to 40x12, a phone over SSH). Keys need no Ctrl or Alt: `1`-`5`, `Tab`, `:` command, `/` filter, `?` help, `y`/`n`/`o` answer a need (`y` runs `flywheel recover --apply`), `q` quit. `--plain`, `TERM=dumb` or a pipe print a plain report for screen readers; `NO_COLOR` and `FLYWHEEL_REDUCED_MOTION=1` are honoured. |
| `flywheel toolroom profile [--json]` | Detect what the project is built from (stacks, tests, UI, deploy targets, CI, skills, agents, docs) from file markers alone, and write `.flywheel/toolroom/profile.json`; see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom scaffold <skill\|agent\|brief> <name> [--workshop W]` | Write a skill, subagent or brief-template skeleton drafted from the profile (stacks, test and task runners, gate lines) for the lead to complete; never overwrites (exit 6); see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom vet <path> [--json] [--dir DIR]` | Print what a skill or tool tree contains before it is installed: `tree <sha256>` (the hash that pins what was reviewed), every file, and each finding from the pipe-to-shell, install-hook, network, secrets, prompt-injection and executable rules. It lists and flags, never decides, and never runs anything in the tree, and records the hash it showed (`tool_scanned`); see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom approve <path> --verdict approve\|reject --session S --note TEXT` | Record the reviewer's verdict on the exact tree that was vetted (`tool_vetted`, bound to its hash); refused (exit 6) when the tree was never vetted or changed since its vet; see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel tour <url\|file> --task ID [--script FILE] [--cfg JSON] [--out FILE] [--viewport WxH]` | Run the Design workshop's gauge tour (skills/flywheel-designer/assets/design-tour.js) on a prototype in a headless browser, no server; its counts are one `browser` ledger event and `--out` saves the full report. Exit 0 when every gauge count is zero, 5 when one is not. Needs `tools: browser` in the unit's brief. |
| `flywheel toolroom vet <path> [--json] [--dir DIR] [--session S]` | Print what a skill or tool tree contains before it is installed: `tree <sha256>` (the hash that pins what was reviewed), every file, and each finding from the pipe-to-shell, install-hook, network, secrets, prompt-injection and executable rules. It lists and flags, never decides, and never runs anything in the tree, and records the hash it showed (`tool_scanned`); see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom approve <path> --verdict approve\|reject --session S --note TEXT` | Record the reviewer's verdict on the exact tree that was vetted (`tool_vetted`, bound to its hash); refused (exit 6) when the tree was never vetted, changed since its vet, or the reviewer is the session that vetted it (R2, unless `--same-session-reason`); see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom install <path> --as NAME [--replace]` | Copy an approved tree into `.flywheel/toolroom/skills/NAME/` (or `toolroom.skills_dir`) and record `tool_installed`; refused (exit 6) without an approve verdict on its current hash. Nothing is executed; see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom gaps [--json]` | List per workshop which tools the project has or lacks (planning, design, a test skill per runner, a skill per stack, review, UI capture, CI, deploy, observability), from the profile and the installed tools; see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom discover` | Print a `gh search repos` command and a GitHub search URL for each missing tool; it fetches and runs nothing; see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel toolroom status [--json]` | List every vetted, approved, rejected and installed Tool room item from the ledger, with `changed` (the source moved since review) and `drift` (an installed tree edited since install); see [docs/toolroom.md](docs/toolroom.md). |
| `flywheel run <task>` | Dispatch a worker (`--worker`, `--model`, `--worktree [--base REF]`, `--workdir PATH`, `--delta`, `--resume`, `--notify CMD`) and record the run; a `--delta`/`--resume` that continues in the task worktree runs as `--worktree`, so its attempt is committed ([#894](https://github.com/suzworx/flywheel/issues/894)); a `kind: fix` first dispatch with no pre-dispatch red gate probe is refused (rule `red-first`, exit 6) ([#812](https://github.com/suzworx/flywheel/issues/812)), and so is a `--delta`/`--resume` correction whose gates drop the red-probed gate ([#825](https://github.com/suzworx/flywheel/issues/825)); exit 0 clean, 3 silent start, 4 unclean, 6 stopped by `flywheel suspend --stop`, 7 stall. |
| `flywheel wait <task>... [--timeout D] [--notify CMD]` | Block until each named task finishes its current attempt; exit 0 all clean, 4 any unclean, 8 timeout. `--notify CMD` runs once per unclean finish with `FLYWHEEL_FINISHED` set ([#830](https://github.com/suzworx/flywheel/issues/830)). |
| `flywheel validate <task> [--workdir PATH] [--carry PATH]... [--live]`, `flywheel validate --group <goal\|tasks:a,b> --workdir PATH` | Machine gauges: run a task's gates on the exact tree, check owns and refuse git conflict markers in changed files (exit 0/5); `--group` runs a group's distinct gates once on one combined tree and records a reading per member (rule `group-owns`, exit 6, when two members own one path); a pipeline whose filter passed after an earlier stage failed is a failed gate; `--carry` copies a path in first, `--live` adds the `live-gate:` lines. A claude worker that never loaded a skill its brief named prints `skills-not-loaded` and exits 5 even with green gates; correct it with `flywheel run <task> --delta <file>` ([#695](https://github.com/suzworx/flywheel/issues/695)). With `gates.env_allow` set (exact names or `PREFIX*`), every gate (validate, the vs-base run, `lint --probe`, review and audit re-runs) inherits only those variables, the brief's `needs-env:` names and the OS essentials (PATH, HOME, TEMP, ...), so a test that depends on stray host env fails in validate ([#809](https://github.com/suzworx/flywheel/issues/809)). A unit that removes lines an earlier fix commit added prints `fix lines removed`, a reading that never changes the exit code ([#940](https://github.com/suzworx/flywheel/issues/940)). |
| `flywheel supervise [--once] [--resume-limited]` | Validate every finished unit nobody has measured yet (exit 5 if any fails); `--resume-limited` resumes rate-limited units once their reset passes. Never inspects or lands. |
| `flywheel inspect <task>\|--group <goal\|tasks:a,b> --verdict V --session S` | Record an inspection verdict (`--group`: every member of a group, checked first and recorded only when all pass, a refusal naming the member, [#775](https://github.com/suzworx/flywheel/issues/775)), refused (exit 6) unless the gauges' readings cover the current tree (or `--commit`'s); a `kind: fix` pass is refused (rule `red-first`) unless a gate probe recorded before dispatch failed on a gate still in the brief (`lint.red_first` false turns it off, [#648](https://github.com/suzworx/flywheel/issues/648)); a pass is refused (rule `ci-escape`) while the task's newest `ci_failed` event (recorded by `flywheel ship`'s ci step on a failed check, or `flywheel log --kind ci_failed`) still holds every gate of the brief: add a gate that reproduces the CI failure ([#776](https://github.com/suzworx/flywheel/issues/776)); a pass is refused (rule `skills-not-loaded`) when the claude worker never loaded a skill its brief's `skills:` named (`skills.require_loaded` false turns it off, [#695](https://github.com/suzworx/flywheel/issues/695)); a pass is refused (rule `denied-write`) when a path whose write the harness denied changed anyway with no lead claim ([#757](https://github.com/suzworx/flywheel/issues/757)). A unit with no dispatched attempt is lead-built: the inspected event records `lead_built` and its `changed_lines`, and a pass over `lead_built.max_changed_lines` (default 10) is refused (rule `lead-built`) unless `--exception "<why>"` records why ([#722](https://github.com/suzworx/flywheel/issues/722)). A unit planned as lead-built says so in its brief header, `built-by: lead: <why>`: its pass is not capped and records `declared in brief: built-by: lead: <why>` as the exception, and validate gives its gates the planned base as `FLYWHEEL_BASE`. |
| `flywheel verify [<task>...] [--all] [--log] [--shipped]` | Check the log against the rules T1, T3, T4, T5, T8, R1, P1, W1, L1 and V1 (exit 0/6); `--log` also checks the hash chain; `--shipped` (the pre-push hook's check) also requires every named task to have an inspected pass (rule S1); exit 8 (inconclusive) when `ledger.dir` holds no log on this host. |
| `flywheel inspect <task>\|--group <goal\|tasks:a,b> --verdict V --session S` | Record an inspection verdict (`--group`: every member of a group, checked first and recorded only when all pass, a refusal naming the member, [#775](https://github.com/suzworx/flywheel/issues/775)), refused (exit 6) unless the gauges' readings cover the current tree (or `--commit`'s); a `kind: fix` pass is refused (rule `red-first`) unless a gate probe recorded before dispatch failed on a gate still in the brief (`lint.red_first` false turns it off, [#648](https://github.com/suzworx/flywheel/issues/648)); a pass is refused (rule `ci-escape`) while the task's newest `ci_failed` event (recorded by `flywheel ship`'s ci step on a failed check, or `flywheel log --kind ci_failed`) still holds every gate of the brief: add a gate that reproduces the CI failure ([#776](https://github.com/suzworx/flywheel/issues/776)); a pass is refused (rule `skills-not-loaded`) when the claude worker never loaded a skill its brief's `skills:` named (`skills.require_loaded` false turns it off, [#695](https://github.com/suzworx/flywheel/issues/695)); a pass is refused (rule `denied-write`) when a path whose write the harness denied changed anyway with no lead claim ([#757](https://github.com/suzworx/flywheel/issues/757)). A unit with no dispatched attempt is lead-built: the inspected event records `lead_built` and its `changed_lines`, and a pass over `lead_built.max_changed_lines` (default 10) is refused (rule `lead-built`) unless `--exception "<why>"` records why ([#722](https://github.com/suzworx/flywheel/issues/722)). |
| `flywheel verify [<task>...] [--all] [--log] [--shipped]` | Check the log against the rules T1, T3, T4, T5, T8, R1, P1, W1, L1 and V1 (exit 0/6); `--log` also checks the hash chain; `--shipped` (the pre-push hook's check) also requires every named task to have an inspected pass (rule S1); exit 8 (inconclusive) when `ledger.dir` holds no log on this host. With no task ids and no `--all` it checks every unit with a `landed` or `inspected` event since the latest `v*` release tag and says so on stderr (`verify: <n> units landed or inspected since <tag> (<date>)`); `--log` alone still checks only the chain. |
| `flywheel attest <task> --commit SHA --evidence URL --session S [--scope tasks:a,b]` | Record gate readings an external run (CI on the PR) measured on a merged commit, marked `source: external`; `--scope` attests a multi-unit squash with no trailers, scoped across the listed units ([#908](https://github.com/suzworx/flywheel/issues/908)); config `attest.lead_paths` names lead-maintained files (`TASKS.md`) its T3 path check skips ([#895](https://github.com/suzworx/flywheel/issues/895)). `flywheel land --pr N --session S` does attest, `inspect --commit` and `land --commit` for every unit a merged, CI-green PR names in its `Flywheel-Task:` trailers ([#831](https://github.com/suzworx/flywheel/issues/831)). |
| `flywheel observe <task> --check N --result pass\|fail --evidence REF --session S` | Record a check only a person can make, the brief's `observe:` line N (look at a screen, listen to audio), on the unit's current tree, marked `source: observed`. A pass is refused (T3) until every `observe:` line has a passing observation after the latest finished event; a worker's session is refused (exit 6) ([#842](https://github.com/suzworx/flywheel/issues/842)). |
| `flywheel review <task> --verdict V --session S` | Re-run a task's gates and owns check on an isolated copy of the tree and record the reviewer's verdict. |
| `flywheel review <task> --agent --session S [--base REF] [--fix] [--panel]` | Run the review agent (or `--panel`, one persona per dimension) over the unit's diff from `--base` (default: its dispatch base, a lead-built unit's planned base; exit 8 when the ref does not resolve); an empty diff is refused (rule `review-empty`, exit 6) before any reviewer runs; `--fix` loops findings back to the worker; `--dismiss ID --note` closes one. Exit 0 pass, 1 correct ([#789](https://github.com/suzworx/flywheel/issues/789)). |
| `flywheel review --group <goal\|tasks:a,b> --agent --session S [--base REF]` | Merge a group's units onto `--base` (default `integration.branch`, else `main`), run `review.group_gates` and review the combined diff. |
| `flywheel review calibrate --cases FILE --session S [--sample N] [--panel [dims]]` | Measure the review agent's recall against defects an external reviewer found on past PRs ([docs/calibration](docs/calibration/README.md)). |
| `flywheel audit (<task>\|--sample R\|--first-article\|--wave\|--release V) --session S` | Independent audit: re-run a unit's gates in a clean copy and check its record (exit 0/5), or audit a published release (exit 8 inconclusive). |
| `flywheel land <task> [--merge [--onto BRANCH]] [--commit SHA] [--note TEXT]` | Land a passed unit: `--merge` rebases its worktree onto the integration branch, re-runs gates (skipped, and noted on the landing as `gates reused`, when the tree still equals the tree of the latest passing inspection) and fast-forwards; then it removes the worktree (retried for about 3s, for a folder another process holds open) and deletes the branch, and a cleanup that still fails is a `warning:` naming the command that finishes it, never a failed landing (exit 0); refused without a passing inspection (T5). A `--commit` must be on the integration branch and touch the unit's files (else T5; exit 8 when it does not resolve); `--session S` records the lead session that landed it on the `landed` event (a worker session of the unit refuses T4). `flywheel land --group <goal\|tasks:a,b> --commit SHA` lands every passed member of a group on one merge commit (a member not passed refuses T5 before anything lands; a rerun skips members already landed, [#775](https://github.com/suzworx/flywheel/issues/775)). `flywheel land --pr N --session S` lands every unit named in a merged PR's `Flywheel-Task:` trailers (with none, the head branch `fw/<task>` names the unit when that task is planned) on its merge commit, with the PR's checks (all must have succeeded, else rule `pr-evidence`) as evidence; it prints `landed`, `skipped` or `refused` per unit and exits 6 when any unit was refused ([#831](https://github.com/suzworx/flywheel/issues/831)). |
| `flywheel land <task> --commit SHA --by-lead --reason TEXT` | Record a unit the lead implemented itself; `--exception TEXT --session S` lands a hand-verified unit, `--allow-untriaged REASON` past untriaged signals (T9). |
| `flywheel land <task> --correct SHA --reason TEXT --session S` | Correct a landing recorded with the wrong commit: appends a `land_corrected` event (the old one stays) after the same commit checks as `--commit`; refused when the task never landed (T5) or from a worker session (T4). |
| `flywheel ship <task> [--integration BRANCH] [--ignore-check NAME]...` | Local shipping steps: preflight, commit leftovers, merge the integration branch into `fw/<task>`, re-run gates; one `shipped` event each, resumable; preflight prints the integration branch's host rules line and warns, never refuses, when they let stale greens merge ([#686](https://github.com/suzworx/flywheel/issues/686)); its ci step waits for the checks CI actually runs (`ship.required_checks`, else the checks run on the last 3 merged PR heads), and `--ignore-check NAME` disregards one; a failed check records a `ci_failed` event (the PR, its failing checks and the brief's gates) that `flywheel inspect` and `quality.ci_escapes` read ([#776](https://github.com/suzworx/flywheel/issues/776)); opens its PR as a draft and marks it ready when CI passes (`ship.draft` false: ready at once); signs what it lands with a `Shipped-by:` trailer and a PR footer (off: `ship.signature` false or `--no-signature`). |
| `flywheel deliver <goal> [--branch NAME] [--json]` | Take a goal from its branch to a verified deployed build: open or reuse the PR, wait for CI of the PR head (only `deliver.ci_workflow`'s runs when set), merge (`deliver.merge`: squash, merge, rebase or none), run `deliver.deploy`, `deliver.smoke` and the `deliver.verify` check (`command`, `expect`), then set the goal met; each step a `note` `delivery: <step> <result>` on the goal that `flywheel clock` reads; exit 0 delivered, 3 CI failed, 4 deploy failed, 5 smoke or verify failed, 1 other error. |
| `flywheel unstage <task> [--workdir DIR]` | Remove a unit's staging copies once `validate` applied its `stage:` lines, keeping the destinations owned; records an `unstaged` event (exit 6 when the staged content changed since validate). |
| `flywheel rebase <task> [--onto REF]` | Move a `stacked` unit's `fw/<task>` onto the integration branch and record the new base (exit 1 on conflicts, aborted). |
| `flywheel recover [--apply] [--json]` | After a crash or a new session: integrity plus every unit's world against the ledger, with one next action and command each; `--apply` runs only the safe ones. A unit with no dispatched attempt prints `built by lead: <n> changed lines` (JSON `lead_built`, [#722](https://github.com/suzworx/flywheel/issues/722)); one passed with `--exception` prints `review owed: <command>` (JSON `review_owed`) until an agent review is recorded ([#789](https://github.com/suzworx/flywheel/issues/789)). |
| `flywheel checkpoint list\|diff\|restore\|drop` | The snapshots of interrupted attempts at `refs/flywheel/checkpoints/<task>/<attempt>`. |
| `flywheel retro <task> --session S (--changed P1,P2 \| --none) --note TEXT` | Record the lead's retrospective on a landed unit: the agents, briefs or skills it refined (repo-relative paths that must exist), or `--none`, as a `retro` event (exit 0; a task not landed exits 6, rule `retro-not-landed`; 2 usage). With `lint.retro_required_since` set (RFC 3339; `""`, the default, is off), every unit landed since then needs one: `flywheel run` refuses any other dispatch (rule `retro-missing`) and `flywheel status` prints `retro due: ...` ([#854](https://github.com/suzworx/flywheel/issues/854)). |
| `flywheel retro improve [--task T] [--goal G] --session S --cause TEXT --change TEXT --metric NAME --expected N [--note TEXT]` | Open one improvement for an overrun: its cause, the change made for it, the metric that change should move and that metric's expected value, as an `improvement` event (`I-n`); a `--task` must be landed (rule `retro-not-landed`) and a `--goal` must have a goal event (rule `improvement-goal`; 2 usage). |
| `flywheel retro outcome <I-n> --session S (--kept \| --dropped) --measured N [--note TEXT]` | Close one open improvement as kept or dropped with the metric's measured value, as an `improvement_outcome` event (an unknown or closed id exits 6, rules `improvement-unknown` and `improvement-closed`; 2 usage). |
| `flywheel retro improvements [--status open\|kept\|dropped] [--json]` | List the improvements with their outcomes, filtered by status when given; `--json` prints the list as JSON, `[]` when empty. |
| `flywheel worktree remove <path> [--discard --session S]` | Remove a lead's linked worktree safely: links unlinked first, a dirty tree refused (exit 6, rule `worktree-dirty`, every dirty path listed) unless `--discard` records a `worktree_discarded` event before force-removing ([#851](https://github.com/suzworx/flywheel/issues/851)). Never raw `git worktree remove --force`. |
| `flywheel worktree commit <task> --session S [--note TEXT]` | Re-run a task worktree's attempt commit on `fw/<task>` against the owns validate measures now (amendments included), after amending owns to cover paths a clean stop left uncommitted; records a `recommitted` event and names any path still outside owns ([#897](https://github.com/suzworx/flywheel/issues/897)). Never a hand-made commit on `fw/<task>`. |
| `flywheel ledger backup <path>` | Write a verified, point-in-time copy of `.flywheel/` (plus the event log in `ledger.dir`, when set) with a sha256 manifest; the ledger itself is committed to git unless `ledger.dir` moves it. |
| `flywheel ledger move` | Move the in-tree event log into `ledger.dir`: a locked, byte-verified copy, a chain check, then the in-tree files removed; resumable, and exit 6 when the destination holds another log. |
| `flywheel state [--json]` | Derive and print state from the event log; `--json` gives each task a `title` read from its brief (the same title as `explain --json`, the leading `<task>:` dropped; never written to `.flywheel/state.json`). |
| `flywheel status [--health]` | Summarize the factory: task counts, live and stale attempts, andon; `--health` prints the controller's latest health record (exit 1 when stale). |
| `flywheel factory [--once\|--json\|--plain] [--ctx NAME] [--readonly] [--keys SEQ --frames]` | Interactive, k9s-style view of the floor; `--plain` keeps the plain redraw, `--once` renders once; `:ctx` lists every fleet ledger and Enter switches to one, `--ctx` starts in one. Acts on the unit under the cursor or the marked units, each confirmed: `v` validate, `i` inspect, `r` resume, `x` withdraw, `space` mark, `Z`/`R` suspend/resume; `--readonly` turns the actions off, and `.flywheel/hotkeys.json` binds keys to view commands. `--keys SEQ --frames` renders the view headlessly as JSON frames (the live demo). A unit with no dispatched attempt shows `built by lead, <n> changed lines` where a worker's session and model go (JSON `lead_built`, [#722](https://github.com/suzworx/flywheel/issues/722)). |
| `flywheel watch [--once] [--last N]` | A readable live stream of the log, one line per event. Read-only. |
| `flywheel next` | Print the reconciler's next actions read-only: lost attempts, inspections, blocks, waits, dispatches, or HOLD on a spent budget, open breaker or rate limit; then a `REVIEW_OWED` action (review owed) per lead-built exception unit with no agent review yet. |
| `flywheel controller [--once] [--health-every D]` | The controller loop: mark lost attempts, block scrapped needs, resume rate-limited units, record `health` events. `flywheel schedule install` keeps it waking even when no process is running. |
| `flywheel schedule install [--every D] \| status \| remove` | Register, inspect or delete an OS scheduled task (Task Scheduler, crontab or launchd) that runs `flywheel controller --once` every `--every` (default 15m), one task per repository. |
| `flywheel fleet add <path> [--name N] \| remove <name> \| list [--json] \| status [--json] \| learnings \| watch` | One merged view across factory roots: a user-level registry (`fleet.json` under the user config directory, or `$FLYWHEEL_FLEET`) of roots, discovery of every ledger under them (the root, its git worktrees, `.flywheel/worktrees/*`, `.claude/worktrees/*`), and one status table (NAME, KIND, EVENTS, RUNNING, PASSED, FINISHED, ANDON, STATE, HEALTH, LAST), where a worktree row shows only its own events after the fork, not its root's history (#608); `flywheel factory`'s `:ctx` lists the same ledgers and switches between them. `fleet learnings` syncs every ledger's learnings into one de-duplicated pending queue and lists it (`--done KEY` or `--done-all` drains it, `--all` lists every learning); `fleet watch` prints what is new since the last watch: learnings, andons, state changes, stale health (`--once` runs once, `--notify CMD` runs per item). See [docs/fleet.md](docs/fleet.md). |
| `flywheel suspend --session S [--reason TEXT] [--until TIME] [--stop]` | Freeze the factory: `run` refuses (exit 6, rule `suspended`), `next` dispatches nothing and auto-resume stops until `flywheel resume` or `--until` (RFC3339 or HH:MM). `--stop` also stops every live worker at its next lease tick: finished reason `suspended`, owned files checkpointed, session kept; its `flywheel run` exits 6. |
| `flywheel resume --session S [--note TEXT] [--no-redispatch]` | Thaw a suspended factory (exit 6 when it is not suspended) and continue every unit a `--stop` stopped: `flywheel run <task> --resume` in the background with a continue delta, one `resumed <task> <attempt> (log <path>)` line each. `--no-redispatch` only thaws. |
| `flywheel explain <task> [--json \| --diff \| --evidence PATH]` | One task's whole story from the ledger as Markdown or JSON; `--json` adds the brief's `title` (its `title:` header line, else its first heading, else its first non-boilerplate line) and `brief_text` and the unit's changed `files` with line counts, and `--diff` prints the unit's change as a patch (its landed commit, else its worktree against its base; exit 1 when there is none), and `--evidence PATH` prints one gate log the task's events recorded (only under `.flywheel/evidence/`, capped at 1 MiB; exit 1 when refused). Read-only. |
| `flywheel trace <session>` | Everything one session did, across tasks. |
| `flywheel context [--role R]` | A compact pack of the factory's state for a joining agent. Read-only. |
| `flywheel handoff [--stdout]` | The handoff summary for a new head: in-flight tasks, blockers, next ready tasks, untriaged signals. |
| `flywheel gate` | Exit 6 while work is left unjudged (finished units not inspected, untriaged signals); for agent Stop hooks. |
| `flywheel staff --role R --session S` | Register the lead (or another role) on the floor. |
| `flywheel claim <task>` | Claim a task for a session so another lead sharing the tree knows it is driven. |
| `flywheel release <task>` | Release a claimed task; refused (exit 6) for a live claim held elsewhere unless `--force`. |
| `flywheel claims` | List every claim: task, session, note, age, live or expired. |
| `flywheel claim-edit --paths P1,P2 --session S [--worktree\|--workdir DIR]` | Declare a lead's own edit made after a unit's dispatch so the owns check attributes it; bound to the content declared. `--worktree DIR` (or `--workdir DIR`) names the tree the edit is in: a sibling worktree, or the unit's own `--workdir` tree, where the claim then covers the lead's doc edits in that unit's owns check. |
| `flywheel cost` | Sum finished events' and agent review rounds' tokens and cost per task and per model; a row with review spend shows `review=$X`. |
| `flywheel stats [--by model [--kind]] [--metrics [--window 24h\|7d\|30d]] [--json]` | The factory's own numbers: first-pass rate, corrections, cost per landed task, review numbers; `--by model` adds a per-model scoreboard. `--metrics` prints the flow, quality and cost metrics over the window, including `quality.ci_escapes` (units that landed after a `ci_failed` event, [#776](https://github.com/suzworx/flywheel/issues/776)), `quality.group_landed` (units landed by `land --group`, never counted as first pass, [#775](https://github.com/suzworx/flywheel/issues/775)) and `stage_series` (units per stage per bucket, the factory view's flow bands); `--json` prints them as JSON. |
| `flywheel feedback [add\|dismiss\|regen\|export\|submit]` | Turn signals into learnings in `learnings.md`; `regen` rebuilds it from the log, `export` and `submit` send a sanitised report upstream, consent-first. |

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
- Bump rules, highest wins: `type!` or `BREAKING CHANGE:` → major (minor while major is 0);
  `feat` → minor; `fix`/`perf`/`docs`/`refactor`/`revert` → patch; anything else → no release.
  PRs are squash-merged, so the PR title decides the bump. The release PR is opened by GitHub
  Actions, so CI checks do not run on it (a `GITHUB_TOKEN` limitation).
- **`watch`** monitors feedback channels persistently without checking out code: when
  devin-ai-integration[bot] submits a review or comment on a PR, it adds the `review-findings`
  label, and an hourly reconcile (also run on every push to a PR from this repository) adds or
  removes that label so it matches whether the bot still has unresolved review threads. When a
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