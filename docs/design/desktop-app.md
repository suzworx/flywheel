# flywheel desktop: requirements

flywheel desktop is the flywheel harness as a desktop app for Windows, macOS and Linux. It
is a conversational agent app in the family of the ChatGPT desktop app, the Claude Code
desktop app and Claude Duet desktop (and, further out, Copilot and Codex): a sidebar of
units listed the way those apps list chats and sessions, a main pane where each unit reads
like a conversation (brief, worker turns, gate results, verdicts), and a composer at the
bottom to plan, dispatch, judge and land work. It is not a terminal in a window;
`flywheel shell` already covers the terminal.

What to take from the reference apps: the chat-list sidebar with a prominent New button
and search; one centred, readable column for the conversation (about 760 px wide) with
generous spacing; a rounded composer pinned to the bottom with a model (worker) picker
beside it; streaming output that appears as it arrives; a side panel that opens for
detail (brief, files, evidence) and closes again; quiet chrome, system fonts, light and
dark themes that follow the OS.

**It is not a CLI on the desktop.** Nobody types `flywheel` commands in it. You say what
you want in plain words ("add a dark mode to settings", "why did claim-effort fail?") to
the **lead**, an agent the app runs for you. The lead plans the work, writes the briefs,
and proposes units as cards for you to approve. Workers build them, and you watch each
worker's real turns stream in: its words, tool calls and file edits, then the gates and
the verdict. Every decision is a button: Approve, Dispatch, Accept, Send back, Land. The
`flywheel` binary still does all the work underneath, so the ledger stays the truth, but it
is an implementation detail, the way git is inside a git GUI.

Status: v0 scaffold landed on `feat/desktop-app` (a terminal-styled window over
`ShellData` with a command line). It is superseded: this document is the target for v1.

## 1. Principles

1. **Conversation and buttons, never syntax.** The main flow needs no command, flag or task
   id typed by hand. Raw `flywheel` commands exist only in the command palette, marked
   Advanced.
2. **The flywheel CLI does both: every read and every write.** The app reads through the
   CLI's JSON output (`flywheel state --json`, `explain <task> --json`, `factory --json`,
   `cost --json`, `next --json`, and so on) and acts only by running `flywheel` commands
   (`log`, `run`, `validate`, `inspect`, `land`). It never imports `internal/flywheel`,
   never parses `.flywheel/events.jsonl` itself and never writes the ledger. Run streams
   (`.flywheel/runs/<task>.<attempt>.jsonl`) are the one exception the app may tail read-only,
   for live worker turns. Anything the window shows a terminal user can reproduce with the
   same command; when the app needs data the CLI does not print, the fix is a new `--json`
   field in the CLI, not a private reader in the app.
3. **The lead is an agent, and you are the owner.** The lead runs through the same
   adapters as workers (claude, opencode, codex, pi; the role in `staffing.lead` or a
   worker chosen in the picker). It may plan, write briefs, dispatch, validate and propose
   verdicts. Landing, withdrawing, and anything the owner policy marks, waits for your click.
4. **One contract, two faces.** The app and `flywheel shell` read the same data
   (`flywheel.ShellFetcher`, `flywheel.ReadEvents`), so they never disagree.
5. **The CLI stays standard library only.** The app is its own Go module, `desktop/`,
   with Wails v3 as its only dependency. Nothing under `cmd/` or `internal/` imports Wails.
6. **Local first.** No server, no open port, no telemetry; the app itself makes no network calls (the lead and workers reach their model providers through their own CLIs). Fonts
   and icons ship inside the binary.

## 2. Platforms and packaging

| OS | Webview | Build | Ships as |
|---|---|---|---|
| Windows 10/11 amd64, arm64 | WebView2 (preinstalled on 11) | `go build -tags production -ldflags "-H windowsgui"` | `flywheel-desktop.exe` + `flywheel.exe` in a zip |
| macOS 13+ arm64, amd64 | WKWebView | cgo, Xcode command line tools | `flywheel.app` bundle with `flywheel` inside `Contents/MacOS` |
| Linux amd64 (Ubuntu 24.04 baseline) | WebKitGTK 6.0 / GTK4 | cgo, `libgtk-4-dev libwebkitgtk-6.0-dev` | tarball with a `.desktop` file and icon |

CI (`.github/workflows/desktop.yml`) builds and tests on all three runners for every change
under `desktop/` or `internal/flywheel/`, and uploads each build as an artifact.

## 3. The window

```
┌───────────────────────────────────────────────────────────────────────────────────────┐
│ ◉ flywheel  [suzworx/flywheel ▾]  main   takt 3:42/15:00   ● 2 working  ✓ 3 landed  $2.07 │  top bar
├──────────────────┬───────────────────────────────────────────────┬────────────────────┤
│ [+ New unit]      │  design-tour · Build · haiku · r1             │ Brief Gates Files  │
│ 🔍 search units    │                                               │ Evidence Cost      │
│                   │  ○ planned by lead · 19:30                    │                    │
│ NEEDS YOU  1      │    "Tour every screen in 2 roles × 5 tabs"     │ owns:              │
│  ▸ panel-review   │  ○ dispatched · claude-haiku-5-5 · 19:31       │  web/tour.js       │
│ IN FLIGHT  2      │  ● worker · 22 steps · 1m ago                  │ gates:             │
│  ● design-tour    │  ✓ gate 1 go build        0.7s                │  ✓ go build        │
│  ● claim-effort   │  ✕ gate 3 go test         failed — open log   │  ✕ go test         │
│ IN REVIEW  1      │  ◆ needs you: converge Home keeps funnel?     │                    │
│ LANDED TODAY  3   │      [Yes] [No] [Open]                         │                    │
│                   │                                               │                    │
│ ─ Workshops ─     │ ┌───────────────────────────────────────────┐ │                    │
│ Planning 0 Build 2│ │ Plan a unit or run a command…   [deepseek▾]│ │                    │
│ QC 1  Delivery 3  │ └───────────────────────────────────────────┘ │                    │
└──────────────────┴───────────────────────────────────────────────┴────────────────────┘
```

### 3.1 Top bar
Project switcher (repo name, a menu of recent projects and "Open folder…"), current
branch, takt clock when a goal is active, working / landed today / cost today, a
"needs you" badge that jumps to the first unit needing you, and the browser and desktop
bridge status.

### 3.2 Sidebar: units as sessions
- **New unit** button (Ctrl+N) opens the composer in Plan mode.
- **Search** filters units by id, stage or text in their latest event.
- Groups, in order, each with a count, collapsible: **Needs you** (andon entries),
  **In flight** (planned, building), **In review** (finished, passed, rejected,
  inspecting), **Landed today**, **Earlier** (collapsed by default).
- Each row: a state dot (colour plus shape, so it reads without colour), the task id,
  the model short name, and the age of the last event. A live row animates its dot.
- Below the groups, a compact **Workshops** strip: Planning, Build, QC, Delivery with
  counts; clicking one filters the sidebar to it.
- With no unit selected the main pane shows **Home** (3.4).

### 3.3 Main pane: the unit's timeline
The selected unit's events, oldest first, as a timeline that follows new events while
scrolled to the bottom:
- **Planned**: the brief's title line and first paragraph, expandable to the whole brief.
- **Dispatched**: worker, model, attempt, base commit, worktree path.
- **Worker progress**: steps, last tool call and stall or silence state, updating live.
- **Gates**: one row per gate with pass or fail, duration and a link that opens its
  evidence log in the inspector.
- **Verdicts, reviews, signals, landed**: one card each, with the note.
- **Needs you**: an inline card with the action buttons (3.6).
- Each item shows its time; hovering shows the raw ledger line.

### 3.4 Home
The factory at a glance when nothing is selected: the four workshops as a flow with
counts and the oldest wait in each, units in flight, first-pass rate, rework, landed
today, cost today, and the last 20 events. Each element links to its units.

### 3.5 Inspector (right pane, collapsible)
Tabs for the selected unit:
- **Brief**: the brief file, rendered (header lines as chips, body as text).
- **Gates**: each gate command, its latest result and evidence log.
- **Files**: owned files and the files the attempt changed, with line counts; clicking
  one opens it in the user's editor (`code`, else the OS default).
- **Evidence**: files under `.flywheel/evidence/<task>/`.
- **Cost**: tokens and cost for the unit from `flywheel cost --json`.

### 3.6 Composer and actions
- One multi-line input at the bottom of the main pane, with two modes:
  - **Plan a unit**: the text becomes a brief draft. The app writes nothing itself: it
    opens the draft in a brief editor with header fields (owns, needs, gates) and on
    **Save and plan** runs `flywheel brief` / `flywheel log --kind planned`.
  - **Command**: runs `flywheel <text>` in the project; output streams into a result card
    in the timeline (or Home), with exit code and duration, and a Stop button.
- A worker picker next to the input lists the workers in `.flywheel/config.json`
  (for example `deepseek`, `claude-haiku`).
- Contextual buttons on the selected unit, each showing its exact `flywheel` command in
  its tooltip: **Dispatch** (`run <id> --worker W --worktree`), **Validate**,
  **Inspect** (pass or fail with a note), **Land**, **Recover**, **Withdraw**. Land,
  Withdraw and a failing Inspect ask for confirmation first.
- **Command palette** (Ctrl+K / Cmd+K): every action and every unit, searchable.

### 3.7 Notifications
An OS notification when a unit needs you, finishes, or lands, if the window is not
focused. Clicking it focuses the window on that unit. A setting turns them off.

### 3.8 Look and feel
- Follows the OS light or dark theme; a setting overrides it.
- UI text in the system sans-serif font; monospace only for commands, logs, paths and code.
- Calm and dense like the agent apps it joins: neutral surfaces, one accent colour
  (flywheel amber `#f0b429`), green for pass, red for fail, 8 px spacing grid, 6 px radii.
- Keyboard: Ctrl+K palette, Ctrl+N new unit, Ctrl+1–9 jump to the nth unit, Ctrl+Enter
  sends the composer, Esc closes the topmost panel, ↑/↓ moves through the sidebar.
- Accessible: real `<button>`s and `<input>`s with labels, visible focus, 4.5:1 text
  contrast, states never conveyed by colour alone, animations off under
  `prefers-reduced-motion`.
- Remembers window size, panel widths and the last project per OS user
  (`os.UserConfigDir()/flywheel-desktop/state.json`, written atomically).

## 4. The Go service contract

The frontend calls these methods on `main.App` (Wails bindings); all return JSON-ready
structs and errors that name the file or command.

| Method | Returns |
|---|---|
| `Snapshot()` | `ShellData` plus dir, binary and read time (exists in v0) |
| `Units()` | every unit including landed, grouped as in 3.2 |
| `Timeline(task)` | that task's ledger events, oldest first, each with its `HumanLine` |
| `Brief(task)` | the brief text and parsed header from the latest planned event |
| `Evidence(task)` | the evidence files with sizes; `EvidenceFile(task, name)` returns one |
| `Workers()` | worker names, adapters and models from the config |
| `Run(command)` / `Stop()` | runs `flywheel <command>` in the project (exists in v0); v1 streams output as `run:output` events |
| `Projects()` / `OpenProject(dir)` | recent projects; switches the ledger the app reads |
| `OpenInEditor(path)` | opens a path inside the project in the user's editor |

Every method that takes a task or path validates it: task ids match the ledger, paths stay
inside the project.

## 5. Non-goals for v1
An embedded terminal, a code editor or diff editor, remote or multi-user factories,
sign-in, auto-update, and running workers inside the app process.

## 6. Acceptance
1. The three CI builds pass; the Windows build runs from a fresh checkout with
   `go build` in `desktop/`.
2. Opened on this repository, the sidebar lists every unit in the ledger in the right group,
   and selecting `land-cleanup-warn` shows its planned, dispatched, gate, inspected and
   landed events in order.
3. A command typed in the composer runs through the `flywheel` binary, its output appears
   in a result card, and its ledger event (if any) appears in the timeline within 2 s.
4. Dispatch, Validate, Inspect and Land on a test ledger produce the same ledger events as
   the same commands typed in a terminal.
5. Light and dark themes both pass a 4.5:1 contrast check, and every control is reachable
   by keyboard.
6. `go vet`, `go test` and gofmt are clean in `desktop/`; the root module's checks are
   unchanged.

## 7. Delivery units
Built by flywheel workers, one brief each, in this order (each needs the one before):

1. **desktop-service**: `Units`, `Timeline`, `Brief`, `Evidence`, `Workers`, `Projects`,
   `OpenProject`, `OpenInEditor` with tests on fixture ledgers.
2. **desktop-gui**: the window in section 3 (top bar, sidebar, timeline, Home, inspector),
   light and dark, replacing the v0 terminal styling.
3. **desktop-actions**: composer modes, the brief editor, action buttons, the command
   palette, streamed `Run` output.
4. **desktop-platform**: notifications, saved window state, icons, the macOS `.app`
   bundle and the Linux `.desktop` file in the CI artifacts.
5. **desktop-docs**: README section and screenshots for all three operating systems.
