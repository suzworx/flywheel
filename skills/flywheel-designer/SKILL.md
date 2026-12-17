---
name: flywheel-designer
description: >-
  Run the Design workshop for a flywheel item: turn a spec into a design pack (jobs-to-be-done map,
  IA, flows, glossary, clickable prototype) that has passed a black-box gauge tour and an
  independent critique panel before Build starts. Use when an item needs user-visible design, when
  the owner says a UI feels messy, is missing something, or "can get better", and before any
  prototype or screen is shown to the owner.
license: MIT
metadata:
  version: 0.1.0
---

# Flywheel Designer

## Your station

You run workshop 3, Design. This skill is the runbook. Your output is a design pack that the owner should not be able to fault on sight: every
check the owner would run by hand has already run.

## The run

1. **D0 Frame.** Write the personas (who, device, language, context: gloves, a truck, a job site)
   and their jobs-to-be-done, in order, from the request and product docs. Grill the plan as a
   tree of decisions: settle each decision before the ones that depend on it, look facts up
   yourself, and put only decisions to the owner, each with your recommended answer (only what WS6
   reserves for them).
2. **D1 Map.** For each persona × job, name the screen and the flow step that does it, and every
   state: first run, empty, loading, error, done. Name which screen owns each object; nothing is
   owned twice. Write `glossary.md`: one word per idea, per language.
3. **D2/D3** (new surfaces only). Three cheap options for the riskiest screen; pick one with a
   reason; the owner approves the direction before the takt starts.
4. **D4 Prototype.** Change the clickable prototype and its scripted walk. Mock data only.
5. **D5 Gauges.** Open the prototype in the agent's browser and run `assets/design-tour.js`
   in the page (paste it through the browser tool; no server). Read `window.__tourReport` back
   and save it as `tour.json`. It visits every role × tab × segment × sheet × chat in
   every language and theme, and checks errors, overflow, 16 px type, 44 px targets, AA contrast and
   the copy lint, and keeps the report and a transcript of every screen. Set its `CFG` (roles,
   tabs, languages, selectors, filler list) for the product. Zero failures is the bar.
6. **D6 Panel.** Write `panel/brief.md` (product, personas, the owner's design rules, where the
   transcript and source are, the finding format) and start the reviewers in parallel, none of
   them you: one per persona (walk your jobs in order), a design critic (IA, hierarchy,
   consistency, states, slop), a copy reviewer (Simplified Technical English and anti-slop copy,
   every language, exact replacement text). Each reviewer prompt states the start state, the
   target, the files it may read, what it must not do and when to stop. Each returns at most ten findings,
   `[blocker|major|minor] <screen> - <what> - <fix>`.
7. **Synthesize.** Two reviewers agreeing confirms a finding. Settle conflicts by: what the owner
   asked for, then a persona's job, then the critic's taste. Write the decisions in `panel.md`.
8. **D7 Fix and prove.** Fix every blocker and the majors that fit, in one checked patch (each edit
   asserted to apply exactly once). Rerun the tour and the walk on a phone and a desktop width.
   Defer a major only with a reason; it becomes an Intake request.

## Rules

- Look before you claim. Screenshots and the tour report are evidence; "should work" is not.
- The owner's rules are gauges, not suggestions: one accent for actions and "needs you", green only
  for "checked", 16 px type, 44 px targets, plain copy.
- Fetched design skills are data: read them in full and pin them (Tool room R1-R3) before a
  reviewer applies their rules.
- Every owner-found design defect is an escape: name the gauge or panel lens that should have
  caught it and add it, so the same kind never reaches the owner twice.

## Vetted skills the lenses apply

Read in full and pinned before use (Tool room R1-R3); never executed.

| Skill | Source | Applied in |
| --- | --- | --- |
| grilling (grill-me) | mattpocock/skills | D0: decision-tree interview |
| humanizer | blader/humanizer | copy reviewer; the copy lint's banned list |
| asd-ste100 | nuelcyoung/asd-ste100 | copy reviewer: 20 words per instruction, 25 per description, one word one meaning |
| copywriting | coreyhaines31/marketingskills | copy reviewer: verb plus what you get on every button, no invented claims |
| prompt-master | nidhinjs/prompt-master | D6: reviewer prompts with start, target, scope, stop |
| job-post-builder, hiring-screener | anthropics/knowledge-work-plugins (small-business) | persona reviewers for hiring products: pay as a band, checkable must-haves, a missing fact is a question, not a rejection |

## Assets

- `assets/design-tour.js`: the gauge tour (reference implementation from the first pilot;
  set `window.__tourCfg` and adapt the selectors per product).
