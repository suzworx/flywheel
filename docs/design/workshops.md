# Workshops: the whole value stream inside the factory

Status: proposal · 2026-12-12 · builds on autonomous-shipping.md and factory-as-files.md

## Why

Flywheel today runs one shop floor very well: the build line. A brief goes in, a worker builds
it in a worktree, the gauges measure the tree, an inspector judges it, the landing queue lands
it, and T1-T10 make every step provable. Olexa's ledger shows it: 9,194 events, 532 planned
units, 254 landed, 2,916 gauge readings.

Everything before and after that line still runs outside the factory, by hand or in
per-product skills and markdown:

| Work | Olexa today | pilot B today |
| --- | --- | --- |
| Demand and triage | issues, `TASKS.md`, learnings, owner reports | `PRODUCT.md`, `BRIEF.md` |
| Specs and design | `olexa-plan`, `html-spec-planning`, `bob-design-system`, checklists | `PLAN.md`, `DESIGN-NOTES.md`, `contracts/`, the critic lane |
| Independent testing | `olexa-test`, HIL, visual QA, in the same unit as the code | the validator lane, `EVIDENCE.md`, `validate-twice` |
| Release and deploy | `olexa-release`, Railway, the Portal and device flashes | one PR per phase gate, never merged by the lead |
| Production signal | OpenObserve (`olexa-observe`) | none (scripted mode) |
| Feedback | 230 learnings, `learnings-curated.md`, the autowatch | `RETRO.md`, `CRITIQUE.md` |
| Marketing | landing page, waitlist, screenshots, by hand | `the pitch site`, the evidence atlas, by hand |

The cost of that gap is in the records. Olexa's SOP lists the misses: "the owner found it"
(a phone gate that skipped `/groups`), a diagnosis made from an old deployed build, a brief
that asked for an API the library does not have. pilot B's retro records phase 1 with zero
units in parallel and every feature built in the main checkout. Each miss is a defect that an
upstream stage should have caught and no stage owned.

The proposal: model the whole value stream as **workshops** inside one factory. Each workshop
has one purpose, a defined input and output, its own staff, its own deterministic exit gauges,
and a WIP limit. Work moves between workshops only through a recorded transfer, so the
traveler that today covers plan → landed covers idea → shipped → measured → learned from.

## Concepts

- **Workshop.** A stage of the value stream with one purpose. It accepts one kind of item,
  produces one kind of artifact, and owns the gauges that prove the artifact is ready for the
  next workshop. The build line is one workshop; the existing T1-T10 rules are its internals.
- **Line.** A product area (`Line` in config.json, issue #69): Olexa `api`, `ai`, `ui-v2`,
  `firmware`, `portal`; pilot B `rails`, `agent`, `ui`. Lines and workshops are the two axes:
  a unit is built *on* a line *in* a workshop. Lines own paths; workshops own process.
- **Item.** The thing flowing through the factory. It starts as a request in Intake and is a
  goal from Planning on (`flywheel goal`, which already holds acceptance commands and required
  tasks). Units (today's tasks) are children of an item and live in Design, Test and Build.
- **Artifact.** What a workshop hands to the next: a spec, a design, a test pack, a landed
  tree, a release, a learning. Every artifact is a committed file with a SHA-256, so a transfer
  names exactly what was handed over, like a gauge reading names a tree hash.
- **Transfer.** The event that moves an item from one workshop to the next. It records the
  artifact hash and the exit gauge readings it relies on. It is the only way in.
- **Escape.** A defect found in a workshop downstream of the one whose gauges should have
  caught it (an e2e failure that a spec omission caused; a bug the owner found in production).
  Escapes are counted per workshop and route back to the workshop that let them through.

## The workshops

Ten production workshops in flow order, plus two support shops. Every workshop names who
drafts (cheap) and who decides (frontier or owner), following the split in factory-as-files.md:
cheap workers do volume, the lead spends tokens only on judgment, the owner only on outward or
irreversible calls.

| # | Workshop | Purpose | Input → output | Exit gauges (no model) | Staff: drafts / decides |
| --- | --- | --- | --- | --- | --- |
| 1 | Intake | Turn raw demand into ranked, deduplicated requests | issues, learnings, feedback, incidents, owner notes → request | required fields, evidence link resolves, not a duplicate, priority set | steward / lead |
| 2 | Planning | Decide what and why, and how done is proven | request → spec + acceptance criteria | every criterion is a runnable check, scope names lines, capacity fits the WIP limits | planner / lead |
| 3 | Design | Decide how: contracts, UX, architecture, schema | spec → design pack (contracts, mockups, ADRs) | contracts parse, design-system and a11y lint, library APIs exist (`go doc`, typings), critic review recorded | designer + critic / lead; owner for user-visible design |
| 4 | Test design | Write the acceptance tests from the spec before the code | spec + design → test pack, red | tests fail on the current tree for the stated reason, every criterion has a test | tester / lead |
| 5 | Build | Make the test pack green on a line | work orders → landed-ready units | today's gauges: gates, owns, T1-T3 | planner + builders / inspector |
| 6 | QC | Prove the units meet the order and the item meets the spec | units → inspected units, integrated item | T3-T7, review panel, integration gates, visual QA, HIL | inspector, reviewer panel, auditor / lead |
| 7 | Delivery | Ship it: land, release, deploy, verify the deployed build | integrated item → release | CI green, release notes generated, deployed sha = landed sha, smoke checks on the deployed build, rollback path recorded | foreman / lead; owner for publish |
| 8 | Operate | Watch it run and catch what escaped | release → health report, incidents | SLA queries, error budget, crash and latency thresholds per release | observer / lead |
| 9 | Feedback | Turn signals, escapes and users into learnings | incidents, escapes, retros, user reports → learnings, requests | every signal triaged, every escape assigned to the workshop that let it through | steward / lead |
| 10 | Marketing | Tell people what shipped, truthfully | release + evidence → changelog, landing copy, screenshots, demo, posts (drafts) | claims link to evidence, screenshots from the released build, copy lint, no secrets or PII | marketer / owner publishes |

Support shops, which serve every workshop and own no items:

| Shop | Purpose | Owns |
| --- | --- | --- |
| Control room | The plant manager's seat: goals, capacity, policy, escalations, the factory view | the lead's session, `flywheel factory`, `flywheel.md` |
| Tool room | Keep the tools sharp: skills, gate scripts, worker config, calibration, flywheel upgrades | `skills/`, `.flywheel/config.json`, gate scripts; turns Feedback's corrective actions into tool changes |

### Why these boundaries

- **Test design is separate from Build.** Today a builder writes the code and the test that
  judges it, in one unit. Tests written by a different worker from the spec, before the code,
  cannot be shaped to the implementation. This is the single change most likely to cut
  escapes, and it reuses what exists: the test pack is a unit whose gate is "fails for the
  stated reason", and the build unit's `needs:` names it.
- **QC is separate from Build** even though inspection already exists: QC also owns the
  integration of several units into one item (Olexa's catalog regeneration, pilot B's sync
  points and `validate-twice`), which no single unit's gauges see.
- **Delivery ends at the deployed build, not the merge.** "Deployed sha equals landed sha" is a
  gauge, so a diagnosis is never made from an old build again.
- **Operate and Feedback close the loop.** Feedback writes requests back into Intake; that is
  the flywheel. Escapes are routed to the workshop at fault, and the Tool room turns repeated
  escapes into a new gauge, so the factory gets stricter where it has failed.
- **Marketing is in the factory** because its claims are product claims: every claim links to
  the evidence a gauge produced, screenshots come from the released build, and nothing is
  published without the owner (publishing is outward-facing and stays a human call).

## Rules

The workshop rules extend T1-T10 the same way: commands refuse, `flywheel verify` checks.

- **WS1. Transfers only.** An item enters a workshop only through a `transferred` event from the
  previous one, naming the artifact hash and passing exit readings recorded after the artifact
  last changed. A changed artifact needs an `amended` event and fresh readings.
- **WS2. Skips are recorded.** A workshop may be skipped for an item (a typo fix needs no
  Design) only by a `skipped` event with a reason, written by the lead. Line policy can make
  skips default per item size (see Sizes).
- **WS3. Independence per workshop.** The critic is not the designer; the tester is not any of
  the item's builders; the inspector is not the builder (T4); the marketer's evidence is not
  self-reported. Same session check as T4, keyed by workshop role.
- **WS4. Pull, not push.** Each workshop has a WIP limit; a transfer into a full workshop
  queues. A workshop whose queue grows is the bottleneck the factory view shows first.
- **WS5. Escapes route back.** A failure found downstream records an `escape` event naming the
  workshop whose gauges should have caught it. An open escape blocks that workshop's next
  transfer of the same kind until Feedback records a corrective action (as T7 does for
  nonconformances).
- **WS6. Human gates are fixed and few.** The owner decides only at: user-visible design
  approval, release publish, outward marketing publish, and sensitive domains (T6). Everything
  else is decided by the lead or the gauges, so the owner is paged by policy, not by habit.

The workshop rules are WS1-WS6 so they never collide with the verify rule that forbids the
withdrawal of a live attempt ([PROTOCOL](../PROTOCOL.md) section 2) (issue #1043).

## The 15-minute takt

Hard limit: an item goes from inception (a request accepted in Intake) to delivery (the
deployed build verified) in **15 minutes of wall time**. Everything in this design is shaped
by it: workshops are thin, judgment is pre-packed into skills and templates, checks are
scripts, and work is sliced so that it fits, not stretched so that it is complete.

**Baseline.** the pilot B repository's ledger (12 landed units, 2026-12-08, OpenCode DeepSeek flash):
plan → land 13-42 min per unit, median about 27, for the build line alone. Where it went:

| Segment | Median | Note |
| --- | --- | --- |
| queue (planned → dispatched) | 1.1 min | already fine |
| build (dispatched → finished, all attempts) | 16.8 min | the worker exploring and writing; 2 of 12 needed a correction |
| finish → land (gauges, inspection, land) | 6.7 min | the gates themselves run in 1-5 s; the rest is waiting on the lead |

So the gauges are not the problem. The worker's build time and the lead's attention are.

**Budget on the critical path** (the item's route, not every unit):

| Workshop | Budget | How it fits |
| --- | --- | --- |
| Intake + Planning | 2 min | a request template and a spec template; the lead fills, a script checks; acceptance criteria are written as commands |
| Design | 2 min, in parallel with Test design | only the delta: a contract diff, the copy keys, one mock; the critic runs in parallel and does not block unless it finds a WS6 issue |
| Test design | 2 min, in parallel with Design | red tests from the criteria, one worker, a red-first gate |
| Build | 5 min | units sliced to fit 5 min (see below), all in parallel, each in its own worktree |
| QC | 2 min | gauges (seconds), an automatic inspector on the gauge evidence; the lead samples after delivery, off the path |
| Delivery | 2 min | land, deploy, smoke check on the deployed build |
| Operate, Feedback, Marketing | off the path | run after delivery, on their own clock |

That is 13 minutes with a 2-minute reserve. An item that cannot fit is split in Intake into
items that can, each shipping on its own.

**What makes it possible**, each one measured in the pilots:

- **Slicing to the takt.** A unit's expected build time comes from the ledger (median build
  time by kind, line and changed-line count). Planning refuses a unit whose estimate exceeds
  5 minutes and splits it: fewer files, one concern, at most about 60 changed lines.
- **Workers that do not explore.** Each line has a context pack (the files, conventions and
  commands a worker needs, generated and refreshed by the Tool room) so a worker starts writing
  in its first minute. Today most of the 17 minutes is reading.
- **The right worker per workshop.** A fast model for Test design and small Build units, a
  stronger one only where the ledger shows corrections; the pilots compare build minutes and
  first-pass yield per model.
- **No human or lead on the path.** Inspection on the path is automatic (gauges plus a
  cheap inspector reading their evidence); the lead's review is a sample after delivery and
  becomes a WS5 escape if it finds something. WS6's owner gates are scheduled outside the takt:
  user-visible design is approved before the item starts, and publishing happens after
  delivery to a preview.
- **Templates for every artifact.** Request, spec, design delta, test pack, release note:
  each is a fill-in file with a lint script, so an upstream workshop takes minutes, not a
  conversation.
- **The clock is a gauge.** Every transfer records the time; an item that exceeds a
  workshop's budget raises a signal, and the factory view shows the item's clock.

## Sizes

Not every item visits every workshop. The size, set in Intake, picks the default route, and
WS2 records any change. Every size fits the 15-minute takt; a feature that does not is split into
changes that ship one by one behind a flag:

| Size | Example | Route |
| --- | --- | --- |
| Patch | a copy fix, a flaky test | Intake → Build → QC → Delivery |
| Change | one endpoint, one screen | Intake → Planning → Test design → Build → QC → Delivery → Feedback |
| Feature | one slice of a new pilot B flow or Bob skill | all ten, Design and Test design in parallel |
| Incident | a production failure | Operate → Feedback → Intake (patch, expedited) |

## Per product

### Olexa

| Workshop | What it means for Olexa | Existing pieces it absorbs |
| --- | --- | --- |
| Intake | issues, owner reports, autowatch learnings, OpenObserve alerts → requests | `TASKS.md`, the autowatch |
| Planning | spec and acceptance per issue; route enumeration as a gauge (every route component listed) | `olexa-plan`, `dry-run-gate` |
| Design | API contracts, schema expand/contract plans, Bob Design System screens, Bob's feelings and moves | `bob-design-system`, `olexa-schema`, `html-spec-planning`, `bob-character` |
| Test design | red Vitest, db scenario, Playwright and live-eval tests from the criteria; HIL scenarios for firmware | `olexa-test` |
| Build | lines `api`, `ai`, `ui-v2`, `firmware`, `portal`, each with its worker and WIP | `olexa-develop`, today's flywheel loop |
| QC | inspection, review checklist, `npm run validate`, visual gate, HIL, Portal evidence rows | `olexa-review`, `olexa-validate`, `bob-visual-qa`, `portal-evidence` |
| Delivery | squash merge, land, Railway deploy, deployed-sha check, Portal install, device flash | `olexa-release`, `portal-device-ops`, `bob-device-ops` |
| Operate | OpenObserve saved views as gauges: turn latency, errors, cost per session, per release | `olexa-observe` |
| Feedback | learnings, escapes, owner reports | `learnings-curated.md`, `flywheel feedback` |
| Marketing | landing page, waitlist copy, release notes, demo captures from the released build | landing and waitlist repos |

The shared hardware (Cardputer, :7444, the Portal) becomes a workshop resource with a capacity
of one, so QC and Delivery queue for it instead of colliding.

### pilot B

pilot B already has the shape, by hand: phases with gates, lanes with owns, a critic, a
validator, stop-the-line, a retro. Onboarding maps it directly:

| pilot B today | Workshop |
| --- | --- |
| `PRODUCT.md`, `BRIEF.md` | Intake and Planning |
| `PLAN.md` phases and gates G0-G7 | Planning; each gate becomes a goal with `--accept` commands |
| `DESIGN-NOTES.md`, `contracts/`, the critic lane, `CRITIQUE.md` | Design, with the critic as the independent reviewer |
| lanes `rails`, `agent`, `ui` | Build lines |
| the validator lane, `EVIDENCE.md`, `validate-twice`, the evidence atlas | Test design and QC |
| one PR per phase | Delivery |
| scripted vs live mode | Operate starts when live mode does |
| `RETRO.md` | Feedback |
| `the pitch site`, the stories atlas | Marketing |

`lanes.json` becomes `lines` in `.flywheel/config.json`; `scripts/lane-start` and `lane-merge`
become `flywheel run --worktree` and `flywheel land`; STOP in `STATUS.md` becomes a signal. The
retro's own target ("parallelism 0, must improve") becomes a measured workshop metric.

## In flywheel: what changes

Kept small and in the existing grain: files for setup, the event log for what happened, the
CLI for enforcement, skills for judgment.

- **Config.** `workshops` in `.flywheel/config.json` next to `lines`: name, purpose, WIP limit,
  exit gates (commands, like a brief's `gate:` lines), the role that drafts and the role that
  decides, and whether the owner signs. `flywheel init` writes the default ten; a project may
  drop or rename them.
- **Events.** `transferred`, `skipped`, `escape`. Goals gain a `workshop` field derived from
  their transfers. Brief headers gain `workshop:` (default `build`), which `flywheel lint`
  checks against the config.
- **Gauges.** A workshop's exit gates run through the same `validated` path, bound to the
  artifact hash instead of a tree hash where the artifact is a file.
- **Views.** `flywheel factory` gains a workshop row: queue, WIP against limit, cycle time,
  first-pass yield and open escapes per workshop; `flywheel.md` gets a `## Workshops` section;
  `flywheel explain <goal>` shows the item's route across workshops.
- **Skills.** One skill per drafting role, like the persona skills today: `flywheel-designer`,
  `flywheel-tester`, `flywheel-observer`, `flywheel-marketer`, plus the existing planner,
  inspector, reviewer, auditor and steward. Product skills (`olexa-*`) stay as overlays that
  name the workshop they serve.
- **Metrics.** Per workshop: throughput, cycle time, WIP, first-pass yield, escape rate, cost.
  Per item: lead time from intake to shipped. These are the numbers that show whether the whole
  factory, not only the build line, is getting better.

## Proof of concept: Olexa and pilot B first

The workshops are proven on the two products before anything becomes generic. Each pilot is a
real use case that has already cost something, runs through the workshops by hand-held
convention (rollout phase 1), and is measured against the same kind of work done the old way.
What works is lifted into flywheel skills and config; what does not is dropped.

| # | Product | Use case | Workshops exercised | Baseline (old way) | Proves |
| --- | --- | --- | --- | --- | --- |
| P1 | Olexa | A ui-v2 change that touches many routes (the phone gate that skipped `/groups`) | Planning (route enumeration as a gauge), Test design (one Playwright check per route, red first), Build, QC | the owner found the miss after landing | spec gauges and separate test design stop escapes |
| P2 | Olexa | An API change with a schema expand/contract migration | Design (contract + migration plan, critic), Test design (db scenario suite), Build on `api`, QC, Delivery (deployed-sha check on Railway) | `olexa-schema` + one unit doing code and tests | contracts before code; Delivery ends at the deployed build |
| P3 | Olexa | A new Bob feeling or scene on the Portal | Design (bob-design-system screens, owner approval), Build on `portal`, QC (visual gate, frame strips, the Portal as a capacity-one resource), Marketing (demo capture from the released build) | design and visual review mixed into the build unit | design and visual QC as their own shops; shared hardware queueing |
| P4 | Olexa | A production incident from OpenObserve (a slow turn, a missed answer) | Operate (saved view as a gauge), Feedback (escape attributed to a workshop), Intake (expedited patch), Tool room (a new gauge) | ad hoc diagnosis, a learning by hand | the outer loop: an escape becomes a stricter gauge |
| P5 | pilot B | Onboard to flywheel: `lanes.json` → lines, phase gates → goals, STOP → signals | Control room, Tool room | hand-run lanes and scripts, 0 units in parallel (RETRO phase 1) | the model fits a second product with no Olexa assumptions |
| P6 | pilot B | One new end-to-end story (EN/ES, light and dark) from brief to atlas | all ten, the critic as Design's independent reviewer, the validator as Test design and QC, Marketing from the stories atlas | `PLAN.md` phase with critic and validator lanes by hand | the full route on a feature, end to end |

Measured for every pilot, from the ledger, against its baseline:

- **Escapes**: defects found after the workshop that should have caught them (target: none
  reaching the owner).
- **Lead time**: intake to delivered (target: at most 15 minutes), and cycle time per workshop
  against its budget (where the item waited).
- **First-pass yield**: units passing QC without a correction round.
- **Cost**: tokens per landed item by role, and the lead's share (target: lower than today).
- **Parallelism**: units in flight at once (pilot B's own retro target).

What graduates into flywheel after the pilots: the workshop skills that held up
(`flywheel-designer`, `flywheel-tester`, `flywheel-observer`, `flywheel-marketer`), the gauges
that caught real escapes, written generically (route enumeration, deployed-sha check, red-first
check, evidence-linked claims), the default route per size, and the `workshops` config the
pilots actually used. Product facts stay in the `olexa-*` and pilot B overlays.

## Rollout

Each phase is usable on its own and measured before the next.

1. **Convention (no code): run the pilots.** A `workshop:` tag in brief headers, draft workshop
   skills, and the Olexa SOP and pilot B EXECUTION updated to name the workshop for each step.
   Run P1-P6 and measure them as above.
2. **Record.** `workshops` config, `transferred`/`skipped`/`escape` events, the factory view
   row. No refusals yet; `flywheel verify` warns.
3. **Enforce.** WS1-WS6 in `verify` and the commands, the way T1-T10 are enforced.
4. **Generalize.** Lift what the pilots proved into the default `workshops` config,
   `flywheel init` and the generic skills; leave product facts in the overlays; document the
   route for a new project in the quickstart.

## The self-building factory

The goal is a factory that improves itself and builds its own tools for the project in front of
it. Three loops, all recorded in the ledger:

1. **Retro after every item (Feedback).** The clock shows which workshop ran over; the retro names
   the cause and one change per cause, each with the number it should move. The next retro checks
   whether it moved, and the change is kept or dropped. Improvement is a measured unit of work,
   not a note.
2. **Tool room builds tools.** Each improvement is a unit like any other: a script (delivery,
   clock, story reset), a gate, a CI change, a context pack, a subagent, or a custom tool for the
   product (UI automation, visual capture, a planning canvas, a data fixture builder). Cheap
   workers build them, gates prove them, the lead approves them.
3. **Tool room sources skills.** On a new project, and whenever a workshop lacks a capability,
   the Tool room profiles the repository (stack, test frameworks, UI, deploy target), searches
   skill registries and plugin catalogs for that stack, reads each candidate in full, pins it by
   hash, and installs it only after review. A skill that fails review, or wants to run
   unreviewed code, is rejected. Fetching from the internet is a supply chain, so it gets the same
   gates as code.

Staffing rule: every judgement (intake, planning, design critique, inspection, review, QA,
retro, tool review) runs on Opus 5.5 at medium effort; every volume task (building, writing tests,
drafting tools, capturing evidence) runs on the cheapest Claude model that passes the gates,
which is Haiku 5.5 today. Claude Code only.

## Pilot results so far (pilot B, 2026-12-13)

| Item | Outcome | Clock |
| --- | --- | --- |
| I1 a persona's credential | stopped in Intake: an owner decision (which state's credential), no worker spent | 1:01 |
| I2A board days | delivered to production; story F shows the computed 22 days | 22:22 (through QC 7:26; CI 10:07, deploy 2:56) |
| Tool room r1 | clock and deliver scripts, two skills, brief templates, five subagents, CI split into four parallel jobs | measured on I2B |

## Flywheel changes the pilot calls for

Ranked by what the pilot measured. Today each one is a pilot B script or a manual workaround.

| # | Change | Why (evidence) | Today's workaround |
| --- | --- | --- | --- |
| F1 | Workshops first-class: `workshops` config, `workshop:` brief header, `transferred`/`skipped`/`escape` events, budgets, a factory-view row | the route and budgets live only in a markdown playbook | brief title tags |
| F2 | `flywheel clock <goal>`: per-workshop time against budget from the ledger, plus a signal when a workshop runs over | the pilot B clock script; I2A's overrun was found after the fact | `scripts/factory/clock` |
| F3 | `flywheel deliver <goal>`: PR, CI, merge, deploy command, smoke, production check, each a ledger event; deploy and verify commands in config | Delivery took 14:56 by hand; nobody had deployed for five days | `scripts/factory/deliver` |
| F4 | Retro and improvements as events: `improvement` (cause, change, expected number) and its measured outcome (kept or dropped) | the retro is markdown no tool can check | `docs/factory/items/<id>/retro.md` |
| F5 | Tool room: `flywheel toolroom profile` (detect stack), `discover` (search registries for skills), `vet` (read, pin hash, record), `scaffold` (generate per-workshop subagents and context packs from the repository) | the pilot B skills and subagents were written by hand | the lead writes them |
| F6 | Model policy per role: role → model and effort; lint refuses a build unit on an expensive model unless excepted | I2A ran builders on Sonnet ($0.39) where Haiku costs about $0.02 | worker `variant` → `claude --effort` (#959) |
| F7 | Gate profiles per unit kind: a test-only unit runs its own test and lint, not the full suite | QC ran 3:28 against 2:00, with the suite run twice per unit | brief templates |
| F8 | Fix: the owns check after `land --merge`'s rebase counts commits already on the new base | I2A-TEST detour | fast-forward plus `land --commit` (L-07) |
| F9 | Fix: warn on a stale `integration.branch` at dispatch, not at landing | T5 refusal at delivery | set it by hand (L-08) |
| F10 | Fix: `cmd/flywheel` flag tests fail inside a `.flywheel/worktrees/` worktree (ledger redirect leaks into `--dir`); `land.sh` cannot validate from a sibling worktree | the claude-effort land failed twice | open the PR and let CI gate |

## Open questions

- Whether Test design always precedes Build, or runs in parallel with a merge gate (faster,
  weaker independence).
- How artifact hashes bind for artifacts that are not files (a deployed build, a dashboard
  query result).
- Whether Marketing should have its own repository-level line (landing pages live in other
  repos for Olexa).
- Escape attribution: who decides which workshop let a defect through, and how a disputed
  attribution is resolved.
