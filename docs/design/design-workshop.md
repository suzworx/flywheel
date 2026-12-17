# The Design workshop

Status: proposal, piloted on pilot B · 2026-12-13 · part of workshops.md (workshop 3)

## Why

Design is where the owner finds the most defects, and every one of them reaches the owner because
no stage owns it. In one day on the pilot B prototype, before this workshop existed, the owner
found five design escapes by looking at the published build:

| Escape | What the owner saw | Which check would have caught it |
| --- | --- | --- |
| The Jobs tab crashed on open, in two published versions | "I don't see job listing discovery options" | a tour that opens every tab and fails on any console error |
| No way to browse jobs or find workers | the same message | a jobs-to-be-done map: every persona job needs a screen |
| Screens felt busy | "it still feels messy" | an IA review: one owner per object, one primary action per screen |
| No overview for either side | "there are no dashboards" | the same map: "what needs me now" is a job |
| Chatbot filler, decoration, a button that did nothing | "I think it can get better" | a slop audit and a copy lint |

None of these needs taste to catch; each needs a station that looks. The Design workshop is that
station: it turns a spec into a design pack that has already been through the checks the owner
would otherwise run by hand.

## Purpose, input, output

- **Purpose.** Decide how the product looks, reads and behaves for each person who uses it, and
  prove it before Build starts.
- **Input.** A spec from Planning: the request, the personas, the acceptance criteria.
- **Output.** A design pack, committed, hashed, and handed to Test design and Build:

| File | What it holds |
| --- | --- |
| `design.md` | personas, the jobs-to-be-done map, the IA (tabs, routes, which screen owns which object), flows with their empty, error and done states, decisions with the reason for each |
| `glossary.md` | one word per idea, in every language the product ships (the copy lint reads it) |
| `prototype/` | a clickable prototype on mock data, with a scripted walk through the main story (the pilot B "Play") |
| `tour.json` | the gauge report: every screen visited, every check, zero failures |
| `panel.md` | the critique panel's findings, the synthesis, and what was fixed or deferred, each with a reason |

## Stations

| # | Station | Does | Staff | Budget (delta / new product) |
| --- | --- | --- | --- | --- |
| D0 | Frame | Interview the spec until every persona, job and constraint is written down. Answer from the request and product docs first; only a WS6 question goes to the owner | designer (Opus) | 1 min / 10 min |
| D1 | Map | The jobs-to-be-done map (persona × job → screen → flow step), the IA, the flows, and every state of each flow | designer | 1 min / 15 min |
| D2 | Diverge | Three cheap options for the riskiest screen, side by side | Haiku workers, in parallel | skip / 5 min |
| D3 | Converge | Pick one with a written reason; the owner approves user-visible direction here, before the takt starts (WS6) | lead; owner | skip / async |
| D4 | Prototype | Build or change the clickable prototype and its scripted walk | Haiku builder | 3 min / 30 min |
| D5 | Gauges | Run the tour: every role × tab × segment × sheet × chat, in every language and theme, with the deterministic checks below | script | 1 min |
| D6 | Panel | Independent critique, in parallel: one reviewer per persona, a design critic, a copy reviewer | Opus reviewers, none of them the designer (WS3) | 2 min |
| D7 | Fix and prove | Fix every blocker and the majors that fit; rerun D5 and the scripted walk; record deferrals | Haiku builder, lead checks | 3 min |

A delta (one screen, one flow) fits the 2-minute Design budget in workshops.md only because D0-D3
are short for it and D5-D6 run in parallel with Test design. A new product or a new surface is a
Feature-size item and takes the longer column; it runs before the item's takt starts, the same way
WS6's owner approval does.

## Gauges (no model)

The tour is a black-box script: it clicks through the prototype like a person and reads the page.
Product facts (roles, tabs, languages) are its only configuration. Thresholds are the owner's own
rules, so a pass means the owner's checklist passed.

| Gauge | Pass when |
| --- | --- |
| Reach | every role × tab × segment × sheet × open item renders; the count of screens is recorded and must not drop between versions |
| Errors | zero console errors and unhandled rejections across the whole tour |
| Overflow | no screen wider than the viewport at 375 px |
| Type | no visible text under 16 px |
| Targets | no control under 44 × 44 px |
| Contrast | text at WCAG AA: 4.5:1, or 3:1 for large text, in light and dark |
| Copy lint | no em dash, no filler words from the list, no sentence over 25 words (Simplified Technical English limits: 20 for instructions, 25 for descriptions), no term outside the glossary |
| Walk | the scripted main story runs to the end with no error, on a phone and a desktop width |
| Jobs map | every row of the jobs-to-be-done map names a screen the tour reached |

## The panel

Taste cannot be a script, so it is a panel: independent reviewers who did not design the thing,
each with one lens and the same short brief.

- **One reviewer per persona.** Each walks their own jobs-to-be-done, in order, and says where each
  fails. This is the station that catches "there is no way to do X".
- **A design critic.** IA (one owner per object, nothing shown in two places), hierarchy (one
  primary action per screen), consistency, empty and done states, and the slop rules from vetted
  skills.
- **A copy reviewer.** Simplified Technical English (one meaning per word, short sentences, active
  voice) and anti-slop copy rules, in every language, with exact replacement text.

Rules:

1. Each reviewer returns at most ten findings, most severe first, as
   `[blocker|major|minor] <screen> - <what is wrong> - <the fix>`, plus the one change that would
   help most. No praise, no preamble, only findings they can point to.
2. Reviewers read a transcript of every screen (written by the tour) and grep the source; they do
   not share a browser and never see each other's findings.
3. **Synthesis is the lead's.** Findings two reviewers share are confirmed. Conflicts are settled
   in this order: what the owner asked for, then a persona's job, then the critic's taste. Example
   from the pilot: the critic said "Home should be only the next step"; the owner-persona reviewer said "Home
   should show the funnel". The owner had asked for dashboards, so Home kept the funnel and lost
   the rows that other tabs already show.
4. Every blocker is fixed before transfer. A major is fixed or deferred with a reason in
   `panel.md`; a deferred major becomes a request in Intake.

## Exit and transfer

The Design workshop transfers to Test design and Build when: the tour passes with zero failures,
the walk passes on both widths, no blocker is open, every deferral has a reason, and (for
user-visible direction) the owner approved D3. The transfer names the design pack's hash; a
changed pack needs fresh readings (WS1).

## Metrics

- **Design escapes:** defects the owner or a downstream workshop finds that a Design gauge or the
  panel should have caught. Target: zero reaching the owner.
- **Panel yield:** blockers and majors found per run, and how many were confirmed by two reviewers.
- **Gauge trend:** screens reached and failures per version (reach must not drop).
- **Clock and cost:** wall time per station against budget; tokens per run by role.

## Tool room

The workshop's tools are built and kept by the Tool room, like any gate script:

- `design-tour.js`: the gauges above. It runs inside the page through the agent's browser and hands its report back to the browser tool; no server.
  Configured per product with roles, tabs, languages, themes and the filler list.
- The panel brief template, the reviewer prompts and the finding format.
- The vetted design skills each reviewer applies (anti-slop UI, copy and mobile rules), pinned by
  hash after a full read (toolroom.md R1-R3).
- Per product: the glossary and the persona sheets. pilot B's are a Spanish-first
  tradesperson on a phone, gloves on, and a small-business owner who posts by voice.

## Pilot: pilot B, 2026-12-13

One full run on the pilot B prototype, on the version the owner had just called messy.

| Station | Result |
| --- | --- |
| D5 gauges, before | 76 screens, 0 errors; 7 controls under 44 px (every on/off switch); 1 false alarm (the filler word "journey" inside "Journeyman", fixed in the lint) |
| D6 panel | 4 reviewers in parallel, 1-2.3 min each; 40 findings; 4 blockers, 3 distinct (the profile on Home contradicted the You tab; the owner's two applicants could not be seen; the worker could not tell which employers are licensed, and messages were not translated) |
| Confirmed by two or more reviewers | the dead-end applicant list, the same act called five names, the two job-row designs, the profile contradiction, stiff Spanish, the credential wording that read as done |
| D7 fixes | about 50 edits in one checked patch: the employer credential on every job card, messages shown in the reader's language and marked "Translated", applicant cards, one word list for every stage (with Offer on both sides), "Waiting on you" on Home, no rows shown twice, one job-row design, the accent kept for actions, US spelling, Texas trade Spanish, dates by locale |
| D5 gauges, after | 75 screens, 0 errors, 0 failures |
| Deferred majors, with reasons | screening answers on applicant cards, offer conditions, close or pause a post, tap-to-start recording, a shareable profile link: each is a flow change, sent to Intake |

## Flywheel changes it calls for

| # | Change | Why |
| --- | --- | --- |
| D-F1 | `workshop: design` units whose gates are the tour and the walk, bound to the design pack's hash | the pack is the artifact; a gate on a tree hash cannot name it |
| D-F2 | `flywheel toolroom scaffold --workshop design` writes the tour config, the panel brief and the persona sheets from the profile | the pilot wrote them by hand |
| D-F3 | A `panel` event: reviewer, lens, finding count by severity, confirmed count; and the synthesis decisions | the panel's yield is the metric that shows the workshop works |
| D-F4 | Escape attribution to Design: an owner-found UI defect records which gauge or lens should have caught it, and the Tool room adds that check | the five escapes above each became a gauge or a lens; that loop should be recorded, not remembered |
