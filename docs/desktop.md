# flywheel desktop

A desktop window over a flywheel factory: the harness as a conversational agent-app instead of a
terminal. One sidebar of units, a main pane where each unit reads like a conversation (the lead's
plan, each worker's turns, the gates, the verdict), and a composer at the bottom to plan, dispatch,
judge and land work. You describe work in plain words; the app's lead plans units, and you approve,
dispatch and land them with buttons. `flywheel shell` covers the terminal.

It is built with Wails v3 as its own Go module under `desktop/`, so the CLI stays standard library
only. The binary is `flywheel-desktop`.

## Install and run

The app builds from `desktop/`. It needs Go (the module targets Go 1.27) and the Wails v3
dependency, which `go build` fetches. Wails uses the operating system's webview, so each OS has its
own prerequisite.

### Windows

The webview is WebView2, preinstalled on Windows 11. Build and run:

```sh
mkdir -p dist
cd desktop
CGO_ENABLED=1 go build -tags production -ldflags "-H windowsgui -s -w" -o ../dist/flywheel-desktop.exe .
cd ..
go build -o dist/flywheel.exe ./cmd/flywheel
./dist/flywheel-desktop.exe [DIR]
```

`-H windowsgui` drops the console window; the CLI children the app starts run with their console
hidden, so nothing flashes over the window.

### macOS

The webview is WKWebView. Wails needs cgo, so install the Xcode command line tools first. The build
is the same, with `-s -w` as the linker flags and no `.exe`:

```sh
mkdir -p dist
cd desktop
CGO_ENABLED=1 go build -tags production -ldflags "-s -w" -o ../dist/flywheel-desktop .
cd ..
go build -o dist/flywheel ./cmd/flywheel
./dist/flywheel-desktop [DIR]
```

### Linux

The webview is WebKitGTK 6.0 / GTK4. Wails needs cgo and the GTK4 and WebKitGTK development
packages:

```sh
sudo apt-get install -y libgtk-4-dev libwebkitgtk-6.0-dev
mkdir -p dist
cd desktop
CGO_ENABLED=1 go build -tags production -ldflags "-s -w" -o ../dist/flywheel-desktop .
cd ..
go build -o dist/flywheel ./cmd/flywheel
./dist/flywheel-desktop [DIR]
```

`DIR` is the project to open (default `.`, or `--dir`); the window shows its `.flywheel` ledger.
The flywheel binary the app runs commands through is found next to `flywheel-desktop`, else on PATH;
`--flywheel` (or `FLYWHEEL_BIN`) sets it explicitly. If `DIR` has no `.flywheel` ledger, the app
warns and opens anyway, with commands failing until one exists.

## The three views

### Home

The starting point, shown when no unit is selected. A composer asks "What should the factory
build?"; you describe the work, the lead answers with one or more proposed units as cards, and you
approve each one to plan it, then dispatch it. Below sit the factory's numbers at a glance —
Planning, Build, QC and Delivered, each with its count and oldest wait, plus first-pass rate,
rework, cost today and the worker lines. Every number links to The line at its workshop.

### A unit conversation

Selecting a unit in the sidebar opens its timeline as a conversation. The lead's message ("I
planned …") carries the brief card — id, `owns:`, gate count — then, per attempt, the worker's
turns stream in: its words, its thinking, and each tool call, ending in the gates (measured by
flywheel, not claimed by the worker), the verdict, and the landing. A stepper across the top shows
the unit's position through the workshops, with the takt clock when a goal is active. Buttons run
the loop: Dispatch (a worker builds it in its own worktree), Validate (re-measure the gates),
Accept, Send back (with a note), and Land (which asks first). A worker picker sits in the composer,
next to a box to message the lead about the unit.

### The line

The floor at a glance. The workshops — Intake, Planning, Design ∥ Test design, Build, QC, Delivery
— run on a 15-minute takt, each a card with its count, oldest wait, budget and the units in it.
Above them, a takt ring (elapsed vs budget), the andon count (units that are failed, stalled or
lost) and WIP (busy workers vs capacity). Below the path: the andon list, History, the off-the-path
shops (Operate, Feedback, Marketing), the shops (Control room, Tool room), and the routes by size
(Patch, Change, Feature, Incident).

## Drilling in

Each tool call in a conversation is a row; clicking it opens the tool's full input and output in
monospace panes, copyable, and file edits show their +/− line counts with a "View diff" button.
"View the changes" on a unit (its menu, its commit, or the landing) shows the unit's unified patch file
by file. Gates expand to their command and evidence log; a timeline event expands to its raw ledger
line.

## History

The sidebar groups every unit — Needs you, In flight, In review, Landed today, Earlier (collapsed
by default, day by day) — and the search box filters them by id, status or model. The line's
History section lists units by range (Today, 7 days, 30 days, All) with tiles for Planned, Built,
Inspected, Landed, and Rejected or withdrawn. For one unit, the inspector's History tab lists every
ledger event oldest first. Breadcrumbs and Back return you to where you came from.

## Keyboard shortcuts

| Keys | Action |
| --- | --- |
| `Ctrl+K` / `Cmd+K` | open or close the command palette |
| `Ctrl+N` / `Cmd+N` | new work — Home, with the composer focused |
| `Ctrl+Shift+P` / `Cmd+Shift+P` | the palette in Advanced mode: a raw `flywheel` command (`>`) |
| `Alt+Left` | back |
| `/` | focus the unit search |
| `Esc` | close the palette, then a menu, then the inspector (narrow windows), then back |
| `Up` / `Down` | move through a list (sidebar, history, menu, andon) |
| `Enter` | send the composer (`Shift+Enter` inserts a newline) |
| `Left` / `Right` | switch inspector tabs, with the tab bar focused |

In the palette, `Up`/`Down` move through the results and `Enter` runs the selection; type `>` first
to run a raw flywheel command.

## It reads and acts through the CLI

The window reads the ledger only through the flywheel CLI's `--json` output (`state`, `explain`,
`cost`, `config show`, `factory`) and acts only by running flywheel commands (`run`, `validate`,
`inspect`, `land`, `log`), so every action stays a ledger event and the window never disagrees with
the CLI. It never imports the flywheel internals and never writes the ledger itself; the one file it
reads directly is a worker's run stream (`.flywheel/runs/<task>.<attempt>.jsonl`), read-only, for
live turns. See [the design doc](design/desktop-app.md) for the reasoning.
