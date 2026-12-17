# flywheel desktop

A desktop window over a flywheel factory: the harness as a conversational agent-app instead of a
terminal. A sidebar of units, a main pane where each unit reads like a conversation (the lead's
plan, each worker's turns, the checks, the verdict), and a composer at the bottom to plan, dispatch,
judge and land work. You describe work in plain words; the app's lead proposes units, and you
approve, dispatch and land them with buttons. `flywheel shell` covers the terminal.

It is built with Wails v3 as its own Go module under `desktop/`, so the CLI stays standard library
only. The binary is `flywheel-desktop`.

![flywheel desktop: the sidebar of units, a unit as a conversation with its checks, the verdict panel, and the brief in the inspector](assets/desktop-unit.png)

**Try it without installing:** the [preview](desktop-preview/) is the same window in your browser.
With no Wails runtime it serves sample units, history, turns and diffs, so every view and button can
be walked; nothing it does touches a real project. The screenshots on this page come from that
preview (`bash scripts/desktop-shots.sh`), and `bash scripts/desktop-preview.sh` keeps the copy in
step with `desktop/frontend` (CI checks it).

## Download

Every push that touches `desktop/` builds the window on Windows, macOS and Linux in the
[desktop workflow](https://github.com/suzworx/flywheel/actions/workflows/desktop.yml). Each run keeps
these artifacts (signed-in GitHub users can download them from the run page):

| Artifact | What it holds |
| --- | --- |
| `flywheel-desktop-windows-amd64` | `flywheel-desktop.exe` and `flywheel.exe` |
| `flywheel-desktop-macos-arm64` | `flywheel-desktop` and `flywheel` for Apple Silicon |
| `flywheel-desktop-macos-dmg` | `flywheel-desktop-VERSION-macos-universal.dmg` and its `.sha256`: `flywheel.app` for Apple Silicon and Intel |
| `flywheel-desktop-linux-amd64` | `flywheel-desktop` and `flywheel` (needs GTK4 and WebKitGTK 6.0) |

The dmg is ad-hoc signed, not notarised: open the dmg, drag `flywheel.app` to Applications, then
right-click it and choose **Open** the first time. Each release also carries the desktop downloads
for Windows, macOS and Linux, so the window can fetch the right one for its platform.

## Updates

The window checks for a new version once a day, and shows a quiet notice at the bottom of the
sidebar when one is out: **Download**, then **Restart to update** (or **Open the installer** on
macOS). The daily check can be turned off in the **Updates** section of the project menu, which also
shows the current version and a **Check for updates** button.

Updates are unsigned; the download is verified by sha256 from the release's `desktop-checksums.txt`
before it runs. On Windows and Linux the app restarts into the new version; on macOS it opens the
dmg for a drag install. Development builds never update.

## Install and run

The app builds from `desktop/`. It needs Go (the module targets Go 1.27) and the Wails v3
dependency, which `go build` fetches. Wails uses the operating system's webview, so each OS has its
own prerequisite. The flywheel CLI is built alongside it; the app finds it next to
`flywheel-desktop`, else on PATH, and `--flywheel` (or `FLYWHEEL_BIN`) sets it explicitly.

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

The webview is WKWebView. Wails needs cgo, so install the Xcode command line tools first. Build and
run the same way, with `-s -w` as the linker flags and no `.exe`:

```sh
mkdir -p dist
cd desktop
CGO_ENABLED=1 go build -tags production -ldflags "-s -w" -o ../dist/flywheel-desktop .
cd ..
go build -o dist/flywheel ./cmd/flywheel
./dist/flywheel-desktop [DIR]
```

To ship it, `scripts/package-macos.sh VERSION OUTDIR` builds `flywheel.app` (a universal arm64 +
x86_64 bundle with the flywheel CLI beside the window binary) and a
`flywheel-desktop-VERSION-macos-universal.dmg`. The app is ad-hoc signed, not notarised, so the
first launch needs right-click > Open.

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

`DIR` is an optional project directory (or `--dir`); without it the window opens the last project
you had open. On macOS and Linux, a window launched from Finder, the Start menu or a `.desktop`
file (rather than a terminal) reads the login shell's PATH first, so `flywheel`, `git`, `opencode`,
`claude` and the other agent CLIs installed by Homebrew, Go or npm are found.

## Open a project

![Open a project: the button, recent projects, and the flywheel init hint](assets/desktop-open.png)

With no project open the window shows **Open a project**: a button that opens the system folder
picker, your recent projects, and the hint that a project is a git repository with a `.flywheel`
ledger (run `flywheel init` there to create one). Opening a project remembers it as the last
project, so the app returns to it next launch. If a project has no `.flywheel` ledger yet, the
window tells you and offers to re-check or open another.

## The views

### Home

The starting point. A composer asks "What should the factory build?"; you describe the work, the
lead answers with one or more proposed units as cards, and you approve each one to plan it, then
dispatch it. Below sit **Factory today** (Planning, Build, QC and Delivered, each opening its
stage), a row of figures (first-pass yield, reworks per unit, spend, workers busy), **Needs you**
cards for the units awaiting your judgment, and **Recently landed**.

![Home: the composer, Factory today, the figures and Needs you](assets/desktop-home.png)

### A unit conversation

Selecting a unit opens its timeline as a conversation. The lead's message carries the brief card —
id, the files it owns, the number of checks — then each attempt's turns stream in: the worker's
words, thinking and tool calls, ending in the checks (measured by flywheel, not claimed by the
worker), the verdict and the landing. Attempts are labelled **Attempt 1**, then **Fix 1**, **Fix 2**
for corrections. A stepper across the top shows the unit's position through the stages, with the
cycle clock when a goal is active.

When a worker finishes, the unit waits for your verdict: **Accept**, or **Send back with a note**.
A send-back saves your note, and the next dispatch resumes the worker with it. If a check failed,
Accept and Land are blocked and the window names the failing check; you can measure again or send
back. A worker that never started shows its error and a **Dispatch again** button. Land asks for
confirmation first. When signals are untriaged, the window lists them and lands only with a
written reason; the ledger records that reason. Each signal can instead be triaged by recording a
learning (flywheel feedback add), kept in the project or sent upstream, and once every signal is
triaged, Land needs no reason. A worker picker sits in the composer, next to a box to message the
lead about the unit.

### The line

The floor at a glance. The stages — Intake, Planning, Design ∥ Test design, Build, QC, Delivery —
run on a 15-minute cycle, each a card with its count, oldest wait, budget and the units in it.
Opening a stage shows its **Stage view**: the units in it now, each with time in stage, worker, last
tool call and checks. Above the path sit the cycle clock, the **Stopped** count (units that failed,
stalled, went silent or ran over their stage budget) and **In progress**. Below: the Stopped list,
the after-delivery shops (Operate, Feedback, Marketing), the shops (Control room, Tool room), and
the routes by size (Patch, Change, Feature, Incident). A "What do these mean?" link explains the
terms.

![The line: stages with counts and budgets, the cycle clock, and the Stopped list](assets/desktop-line.png)

## Drilling in

Each tool call in a conversation is a row; clicking it opens the tool's full input and output in
monospace panes, copyable, and file edits show their +/− line counts with a "View diff" button.
"View the changes" on a unit (its menu, its commit, or the landing) opens the diff viewer: a file
list, the patch with changed words marked, Unified or Split layout, and the verdict bar at the
bottom. Checks expand to their command and evidence log; a timeline event expands to its raw ledger
line.

![The diff viewer: the file list, the unified patch, and the verdict bar](assets/desktop-diff.png)

## History

History is its own view in the sidebar. It lists every unit by day, filtered by range (Today, 7
days, 30 days, All) and outcome (All, Landed, Open, Sent back, Rejected or withdrawn), with a
search over titles, ids and models. Each row shows the unit, its outcome, attempt count, model, cost
and last update. The sidebar itself groups units — Needs you, In flight, Sent back, Landed today,
and Earlier (collapsed, day by day). For one unit, the inspector's History tab lists every ledger
event oldest first. Breadcrumbs and Back return you to where you came from.

![History: units by day, filtered by range and outcome, with attempts, model, cost and last update](assets/desktop-history.png)

## Keyboard shortcuts

| Keys | Action |
| --- | --- |
| `Ctrl+K` / `Cmd+K` | open or close the command palette |
| `Ctrl+N` / `Cmd+N` | new work — Home, with the composer focused |
| `Ctrl+Shift+P` / `Cmd+Shift+P` | the palette in Advanced mode: a raw `flywheel` command (`>`) |
| `Alt+Left` | back |
| `/` | open the command palette |
| `Home` / `End` | scroll the conversation to the top / latest |
| `Esc` | close the palette, then a menu, then the glossary, then the inspector (narrow windows), then back |
| `Up` / `Down` | move through a list (sidebar, history, menu, stages, Needs you) |
| `Enter` | send the composer (`Shift+Enter` inserts a newline) |
| `Left` / `Right` | switch inspector tabs, with the tab bar focused |

In the palette, `Up`/`Down` move through the results and `Enter` runs the selection; type `>` first
to run a raw flywheel command. The Search button in the sidebar opens the same palette.

## It reads and acts through the CLI

The window reads the ledger only through the flywheel CLI's `--json` output (`state`, `explain`,
`cost`, `config show`, `factory`) and acts only by running flywheel commands (`run`, `validate`,
`inspect`, `land`, `log`), so every action stays a ledger event and the window never disagrees with
the CLI. It never imports the flywheel internals and never writes the ledger itself; the one ledger
file it reads directly is a worker's run stream (`.flywheel/runs/<task>.<attempt>.jsonl`), read-only,
for live turns. See [the design doc](design/desktop-app.md) for the reasoning.
