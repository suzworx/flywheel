// flywheel desktop: the preview service. Used only when the Wails runtime is missing (the
// page opened from a file or a static server). It returns the same shapes as main.App so the
// whole window can be walked in any browser: live units, a week and a half of history with
// several attempts, worker turns with markdown, run output, multi-file diffs and gate logs.
(function () {
  "use strict";

  const T0 = Date.now();
  const DAY = 86400;
  const iso = (secAgo) => new Date(T0 - secAgo * 1000).toISOString();
  const clone = (v) => JSON.parse(JSON.stringify(v));
  const delay = (v, ms = 120) => new Promise((r) => setTimeout(() => r(clone(v)), ms));
  const fail = (msg, ms = 200) => new Promise((_, rej) => setTimeout(() => rej(new Error(msg)), ms));
  function rng(seed) { return () => { seed |= 0; seed = (seed + 0x6d2b79f5) | 0; let t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; }; }
  const rand = rng(20261216);
  const pick = (a) => a[Math.floor(rand() * a.length)];

  const LINES = [
    { name: "default", adapter: "claude", model: "claude-opus-5-5", max_parallel: 4, busy: 0 },
    { name: "claude-haiku", adapter: "claude", model: "claude-haiku-5-5", max_parallel: 4, busy: 0 },
    { name: "deepseek", adapter: "opencode", model: "opencode-go/deepseek-v4-pro", max_parallel: 2, busy: 1 },
  ];
  const GO_GATES = ["go build ./...", "go vet ./...", "go test -count=1 ./internal/flywheel", "GOOS=linux go vet ./...", "GOOS=darwin go vet ./..."];
  const WEB_GATES = ["npm run build", "npm run lint", "npm test -- theme", "contrast-check web/theme.css"];

  // ---------------------------------------------------------------- units
  // phase: planned | building | finished | rework | failed | landed | rejected | withdrawn
  const units = [];
  function add(u) {
    const d = {
      model: "claude-haiku-5-5", worker: "claude-haiku", gates: GO_GATES, attempts: [], verdict: "", cost: 0,
      title: "", notes: {}, triaged: [], ...u,
    };
    d.files = d.files || d.owns.map((p) => ({ path: p, added: 4 + Math.floor(rand() * 60), deleted: Math.floor(rand() * 12) }));
    units.push(d);
    return d;
  }

  add({ id: "claim-effort", title: "Pass --effort to the claude adapter", phase: "finished", attempts: ["r1"], owns: ["internal/flywheel/adapter_claude.go", "internal/flywheel/adapter_claude_test.go"],
    files: [{ path: "internal/flywheel/adapter_claude.go", added: 18, deleted: 4 }, { path: "internal/flywheel/adapter_claude_test.go", added: 46, deleted: 0 }],
    cost: 0.0204, ago: 240, gates: ["go build ./...", "go vet ./...", "go test -count=1 -run Effort ./internal/flywheel", "GOOS=linux go vet ./...", "GOOS=darwin go vet ./..."] });
  add({ id: "theme-tokens", title: "Light and dark colour tokens", phase: "building", attempts: ["r1"], model: "opencode-go/deepseek-v4-pro", worker: "deepseek",
    owns: ["web/theme.css", "web/theme.test.ts"], files: [{ path: "web/theme.css", added: 42, deleted: 3 }, { path: "web/theme.test.ts", added: 31, deleted: 0 }],
    cost: 0.31, ago: 8, gates: WEB_GATES });
  add({ id: "export-pdf", title: "Export report as PDF", phase: "planned", owns: ["web/export.ts", "web/export.test.ts"], files: [], ago: 130, gates: ["npm run build", "npm test -- export"], model: "", worker: "" });
  add({ id: "opencode-v2-argv", title: "OpenCode 2.x argv", phase: "rework", attempts: ["r1", "r2"], owns: ["internal/flywheel/adapter.go", "internal/flywheel/adapter_opencode_v2_test.go"],
    cost: 0.0852, ago: 560, notes: { r2: "keep the v1 argv for opencode 1.x; branch on the version probe" } });
  add({ id: "land-cleanup-warn", title: "land --merge cleanup exit", phase: "landed", attempts: ["r1"], owns: ["internal/flywheel/landqueue.go", "internal/flywheel/landqueue_cleanup_test.go", "cmd/flywheel/land_cmd.go"], cost: 0.0313, ago: 5400, commit: "9325bc2" });
  add({ id: "duplicate-warn", title: "Duplicate-work warning", phase: "landed", attempts: ["r1"], owns: ["internal/flywheel/plan.go"], cost: 0.0451, ago: 8600, commit: "468f4bc" });
  add({ id: "plan-branch-warn", title: "fw/<id> branch warning", phase: "landed", attempts: ["r1", "r2"], owns: ["cmd/flywheel/plan_cmd.go"], cost: 0.0188, ago: 9100, commit: "62e5c8b", notes: { r1: "the warning must name the branch, not the task" } });
  add({ id: "owns-drift", title: "Record the lead session in state", phase: "finished", attempts: ["r1"], owns: ["internal/flywheel/lead.go"], ownsFail: true, cost: 0.0261, ago: 400 });
  // a long OpenCode attempt: 200 tool rows, each step ending with the finish reason "tool-calls"; grows while open
  add({ id: "long-guide", title: "Desktop user guide", phase: "building", attempts: ["r1", "r2", "r3"], model: "opencode-go/deepseek-v4-pro", worker: "deepseek", owns: ["docs/desktop-guide.md"], cost: 0.4120, ago: 900 });
  add({ id: "desktop-service", title: "desktop service methods", phase: "failed", attempts: ["r1"], model: "opencode-go/deepseek-v4-pro", worker: "deepseek", owns: ["desktop/app.go"], cost: 0, ago: 2313 });

  // a week and a half of history
  const AREAS = [
    ["adapter", "internal/flywheel/adapter_%s.go"], ["land", "internal/flywheel/land%s.go"], ["lint", "internal/flywheel/lint_%s.go"],
    ["clock", "internal/flywheel/clock_%s.go"], ["deliver", "internal/flywheel/deliver_%s.go"], ["browser", "internal/flywheel/browser_%s.go"],
    ["fleet", "internal/flywheel/fleet_%s.go"], ["ci", ".github/workflows/%s.yml"], ["docs", "docs/%s.md"],
  ];
  const WORDS = ["retry", "probe", "queue", "notes", "budget", "watch", "argv", "lock", "cache", "report", "signal", "merge", "flags", "json", "trace"];
  const seen = new Set(units.map((u) => u.id));
  for (let i = 0; i < 64; i++) {
    const [area, pat] = pick(AREAS);
    let w = pick(WORDS);
    let id = area + "-" + w;
    for (let n = 2; seen.has(id); n++) id = area + "-" + w + "-" + n;
    seen.add(id);
    const daysAgo = 1 + Math.floor(i / 6.5) + rand() * 0.6;
    const r = rand();
    const phase = r < 0.74 ? "landed" : r < 0.86 ? "rejected" : "withdrawn";
    const nAtt = rand() < 0.3 ? 2 : rand() < 0.08 ? 3 : 1;
    const attempts = ["r1", "r2", "r3"].slice(0, nAtt);
    if (rand() < 0.15) attempts[attempts.length - 1] = "c1";
    const ds = rand() < 0.25;
    const notes = {};
    for (let k = 1; k < attempts.length; k++) notes[attempts[k]] = pick(["the test must fail on the base tree first", "keep the old flag as an alias", "wrap the error with the file name", "gofmt the new file", "the owns list misses the test file"]);
    add({
      id, title: (area + " " + w).replace(/^./, (c) => c.toUpperCase()) + " " + pick(["fix", "warning", "flag", "check", "refactor", "docs"]),
      phase, attempts, owns: [pat.replace("%s", w), pat.replace("%s", w).replace(/(\.\w+)$/, "_test$1")].filter((p, k) => k === 0 || area !== "docs"),
      model: ds ? "opencode-go/deepseek-v4-pro" : "claude-haiku-5-5", worker: ds ? "deepseek" : "claude-haiku",
      cost: +(0.01 + rand() * 0.2).toFixed(4), ago: Math.round(daysAgo * DAY), commit: phase === "landed" ? Math.floor(rand() * 0xfffffff).toString(16).padStart(7, "0") : undefined,
      notes, rejectNote: pick(["out of scope for this goal", "duplicates fleet-watch", "the design changed; re-plan"]),
    });
  }

  function statusOf(u) {
    if (u.phase === "passed") return "passed";
    return { planned: "planned", building: "running", finished: "finished", rework: "needs-correction", failed: "failed", landed: "landed", rejected: "rejected", withdrawn: "withdrawn" }[u.phase];
  }
  function groupOf(u) {
    const s = statusOf(u);
    if (s === "passed") return "needs-you";
    if (["finished", "blocked", "lost", "failed"].includes(s)) return u.ago < DAY ? "needs-you" : "earlier";
    if (["planned", "dispatched", "running"].includes(s)) return "in-flight";
    if (s === "needs-correction") return "in-review";
    if (s === "landed" && u.ago < 12 * 3600) return "landed-today";
    return "earlier";
  }
  const lastAttempt = (u) => u.attempts[u.attempts.length - 1] || "";
  const listUnit = (u) => ({ id: u.id, title: u.title, status: statusOf(u), attempt: lastAttempt(u), model: u.model, verdict: u.verdict, worker: u.worker, owns: u.owns, cost: u.cost, updatedAt: iso(u.ago), group: groupOf(u) });
  // the claim-effort unit ships two untriaged signals; a learning triages one of them
  function untriagedSignals(u) {
    if (u.id !== "claim-effort") return [];
    return ["permission-denied", "no-plan"].filter((s) => !(u.triaged || []).includes(s));
  }

  // ---------------------------------------------------------------- explain
  function explain(u) {
    const ev = [];
    let t = 0;
    const push = (dt, kind, line, attempt) => { t += dt; const e = { ts: t, kind, line }; if (attempt) e.attempt = attempt; ev.push(e); };
    push(0, "planned", "planned brief .flywheel/briefs/" + u.id + ".txt by lead");
    u.gates.slice(0, 3).forEach((g, i) => push(i ? 0 : 60, "gate_probed", "gate " + (i + 1) + " probed on the base tree: pass"));
    const durs = [729, 1292, 8400, 1200, 30710, 21905, 768, 736, 1513];
    u.attempts.forEach((a, k) => {
      const last = k === u.attempts.length - 1;
      push(30, "dispatched", "dispatched " + a + " to " + (u.model.startsWith("opencode") ? "opencode " : "claude ") + u.model, a);
      push(3, "started", "started session " + (0x2f15d909 + k * 977).toString(16) + "-bd16-4712", a);
      push(4, "worker_plan", "worker plan recorded (.flywheel/runs/" + u.id + "." + a + ".plan.md)", a);
      if (last && (u.phase === "building")) return;
      const steps = 14 + ((u.id.length * 7 + k * 5) % 30);
      const cost = (u.cost / u.attempts.length).toFixed(4);
      if (last && u.phase === "failed") { push(2, "finished", "finished " + a + " rc=1 reason=start-failed steps=0 cost=$0.0000 wrote 0 files", a); ev[ev.length - 1].note = 'start opencode: exec: "opencode": executable file not found in %PATH%'; return; }
      push(170, "finished", "finished " + a + " rc=0 reason=stop steps=" + steps + " cost=$" + cost + " wrote " + u.files.length + " files", a);
      if (u.id === "claim-effort" && last) {
        ev[ev.length - 1].note = "permission denied: Bash: deny (git push)";
        push(4, "signal", "signal permission-denied on " + a, a);
        push(2, "signal", "signal no-plan on " + a, a);
      }
      const failGate = !last ? 2 : -1;
      u.gates.forEach((g, i) => push(i ? 1 : 15, "validated", "gate " + (i + 1) + ": " + (i === failGate ? "fail rc=1" : "pass") + " in " + durs[i % 9] + "ms tree e69b48" + k + " (.flywheel/evidence/" + u.id + "/" + a + "/gate-" + (i + 1) + ".log)", a));
      push(2, "owns_checked", last && u.ownsFail ? "owns check: fail: files outside the brief: internal/flywheel/state.go" : "owns check: ok", a);
      if (!last) push(40, "inspected", "inspected rework by lead: " + (u.notes[u.attempts[k + 1]] || "see the gate log"), undefined);
    });
    if (u.phase === "rework") push(300, "inspected", "inspected rework by lead: " + (u.notes.r2 || "see the gate log"));
    if (u.phase === "landed" || u.phase === "passed") push(30, "inspected", "inspected pass by lead (inspector)");
    if (u.phase === "landed") push(280, "landed", "landed " + u.commit + " tree f39890ef");
    if (u.phase === "rejected") push(60, "inspected", "inspected fail by lead: " + u.rejectNote);
    if (u.phase === "withdrawn") push(90, "withdrawn", "withdrawn by lead: " + u.rejectNote);
    // anchor the story so its last event is the unit's updatedAt
    const end = T0 - u.ago * 1000;
    const timeline = ev.map((e) => ({ ...e, ts: new Date(end - (t - e.ts) * 1000).toISOString() }));
    const done = !["building", "planned"].includes(u.phase);
    return {
      task: u.id, title: u.title, status: statusOf(u), brief: ".flywheel/briefs/" + u.id + ".txt", brief_text: briefText(u),
      owns: u.owns, gates: u.gates, planner: "lead", attempts: u.attempts.slice(),
      steps: u.phase === "building" ? 22 : done ? 14 + ((u.id.length * 7 + (u.attempts.length - 1) * 5) % 30) : 0,
      cost: u.cost, commit: u.commit, tree: u.commit ? "f39890ef5f1fd1a214c39b2f8718f56370ce26b5" : undefined,
      files: done || u.phase === "building" ? u.files : [], timeline,
    };
  }
  function briefText(u) {
    return "title: " + (u.title || u.id) + "\nowns: " + u.owns.join(", ") + "\nneeds: none\nkind: " + (u.phase === "landed" ? "fix" : "feature") + "\nworkshop: build\n" +
      u.gates.map((g) => "gate: " + g).join("\n") +
      "\n\n## Goal\n" + (u.title || u.id) + ". Keep the change inside the owned files.\n\n## Acceptance\n- every gate above passes in the worker's tree\n- `go vet` and gofmt are clean\n- the test fails on the base tree first (**red first**)\n\n## Notes\nRead AGENTS.md first. At most one write per response.";
  }

  // ---------------------------------------------------------------- turns
  const SCRIPTS = {
    "theme-tokens/r1": [
      { kind: "text", text: "The app reads colours from `web/theme.css`. I am adding a dark palette under a media query and a `data-theme` override, then running the gates." },
      { kind: "tool", tool: "read", detail: "web/theme.css", text: "118 lines" },
      { kind: "tool", tool: "read", detail: "web/settings.tsx", text: "204 lines" },
      { kind: "tool", tool: "edit", detail: "web/theme.css", text: "+42 −3" },
      { kind: "tool", tool: "bash", detail: "npm test -- theme", text: "exit 0\n\n> web@1.4.0 test\n> vitest run theme\n\n ✓ theme.test.ts (6 tests) 41ms\n\n Test Files  1 passed (1)\n      Tests  6 passed (6)" },
      { kind: "text", text: "Tokens are in. Adding a test that checks every dark token pair against **4.5:1**:\n\n| Pair | Light | Dark |\n|---|---|---|\n| text / bg | 15.8 | 16.1 |\n| muted / bg | 5.9 | 7.6 |\n| accent / bg | 4.6 | 9.8 |" },
      { kind: "tool", tool: "write", detail: "web/theme.test.ts", text: "+31" },
      { kind: "tool", tool: "bash", detail: "npm run lint", text: "exit 0" },
      { kind: "tool", tool: "bash", detail: "contrast-check web/theme.css", text: "exit 0\nall 14 pairs pass 4.5:1" },
    ],
    "claim-effort/r1": [
      { kind: "text", text: "Reading the claude adapter to see where the effort flag is built." },
      { kind: "tool", tool: "read", detail: "internal/flywheel/adapter_claude.go", text: "312 lines" },
      { kind: "tool", tool: "grep", detail: "effort ./internal/flywheel", text: "adapter_claude.go:88: // effort is not passed yet\nconfig.go:141: Effort string `json:\"effort\"`" },
      { kind: "tool", tool: "edit", detail: "internal/flywheel/adapter_claude.go", text: "+18 −4" },
      { kind: "tool", tool: "write", detail: "internal/flywheel/adapter_claude_test.go", text: "+46" },
      { kind: "tool", tool: "bash", detail: "go test -count=1 -run Effort ./internal/flywheel", text: "exit 0\n=== RUN   TestClaudeArgvEffort\n--- PASS: TestClaudeArgvEffort (0.00s)\n=== RUN   TestClaudeArgvNoEffort\n--- PASS: TestClaudeArgvNoEffort (0.00s)\nPASS\nok  \tgithub.com/suzworx/flywheel/internal/flywheel\t0.412s" },
      { kind: "step", text: "step 18 · tokens 41k" },
      { kind: "text", text: "## Done\nThe adapter now passes `--effort` from the worker config.\n\n- **adapter_claude.go**: reads `Effort` and appends `--effort <v>`\n- **adapter_claude_test.go**: pins the argv with and without effort\n\n| Gate | Command | Exit |\n|---|---|---|\n| 1 | `go build ./...` | 0 |\n| 3 | `go test -run Effort` | 0 |\n\nAll five gates pass locally." },
      { kind: "finish", text: "finished r1 · 24 steps · $0.0204 · wrote 2 files" },
    ],
  };
  function longTurns() {
    const out = [{ kind: "text", text: "Writing the guide section by section; checking every command it names." }];
    const tools = ["read", "grep", "bash", "edit", "read", "bash"];
    for (let i = 0; i < 200; i++) {
      const tool = tools[i % tools.length];
      out.push({ kind: "tool", tool, detail: tool === "bash" ? "flywheel help " + ["run", "validate", "inspect", "land", "verify"][i % 5] : "docs/desktop-guide.md", text: tool === "bash" ? "exit 0\nusage: flywheel …" : tool === "edit" ? "+" + (3 + (i % 9)) + " −1" : (40 + i) + " lines" });
      out.push({ kind: "step", text: "tool-calls" });
      if (i % 40 === 39) out.push({ kind: "text", text: "Section " + ((i + 1) / 40) + " done; moving on." });
    }
    return out;
  }
  function turnsFor(id, a) {
    if (id === "long-guide") return longTurns();
    if (SCRIPTS[id + "/" + a]) return SCRIPTS[id + "/" + a];
    const u = units.find((x) => x.id === id) || { owns: [], files: [], notes: {}, cost: 0, attempts: [a] };
    const k = u.attempts.indexOf(a);
    const note = u.notes[a];
    const turns = [{ kind: "text", text: note ? "Sent back with a note: *" + note + "*. Fixing that first." : "Reading **AGENTS.md** and the owned files first." }];
    for (const f of u.files) {
      turns.push({ kind: "tool", tool: "read", detail: f.path, text: (80 + f.path.length * 3) + " lines" });
      turns.push({ kind: "tool", tool: "edit", detail: f.path, text: "+" + f.added + (f.deleted ? " −" + f.deleted : "") });
    }
    const failed = k >= 0 && k < u.attempts.length - 1;
    turns.push({ kind: "tool", tool: "bash", detail: "go build ./... && go test -count=1 ./internal/flywheel", text: failed ? "exit 1\n--- FAIL: TestEdge (0.00s)\n    edge_test.go:31: got 2 warnings, want 1\nFAIL" : "exit 0\nok  \tgithub.com/suzworx/flywheel/internal/flywheel\t3.904s" });
    turns.push({ kind: "text", text: failed ? "One test still fails:\n\n```\n--- FAIL: TestEdge (0.00s)\n    edge_test.go:31: got 2 warnings, want 1\n```\nI am stopping here so the lead can judge." : "The change is in and every gate passes in my worktree:\n\n1. build and vet are clean\n2. the new test fails on the base tree and passes here" });
    turns.push({ kind: "finish", text: "finished " + a + " · " + (14 + k * 5) + " steps · $" + (u.cost / Math.max(1, u.attempts.length)).toFixed(4) });
    return turns;
  }

  // The service's turn shape: tool turns carry id, input (pretty JSON), output, isError, millis.
  function shape(id, a, turns) {
    const out = [{ kind: "thinking", text: "The brief owns " + ((units.find((x) => x.id === id) || {}).owns || []).length + " files. Read them, change the smallest thing, then run the gates in order." }];
    turns.forEach((t, i) => {
      if (t.kind !== "tool") { out.push(t); return; }
      const tool = t.tool;
      const input = tool === "bash" ? { command: t.detail, description: "run " + t.detail.split(" ")[0] } :
        tool === "edit" ? { file_path: t.detail, old_string: "  --bg: white;\n  --text: #222;", new_string: "  --bg: #fff;\n  --text: #1f2328;\n  --muted: #59636e;" } :
        tool === "write" ? { file_path: t.detail, content: "// " + t.detail + "\n..." } :
        tool === "grep" ? { pattern: t.detail.split(" ")[0], path: t.detail.split(" ")[1] || "." } : { file_path: t.detail };
      const text = String(t.text || "");
      const isError = /^exit [1-9]/.test(text);
      const output = tool === "edit" || tool === "write" ? "The file " + t.detail + " has been " + (tool === "write" ? "created" : "updated") + " (" + text + ")." :
        tool === "read" ? Array.from({ length: 6 }, (_, n) => String(n + 1).padStart(4) + "  " + (n ? "  line " + (n + 1) : ":root {")).join("\n") + "\n… (" + text + ")" : text;
      out.push({ kind: "tool", id: "tu_" + id.length + "_" + a + "_" + i, tool, detail: t.detail, text: text.split("\n")[0], input: JSON.stringify(input, null, 2), output, isError, millis: 40 + ((i * 397) % 4000), startedAt: iso(300 - i * 9) });
    });
    return out;
  }
  // For the live unit, each tool call arrives first and its result in a later page.
  function livePages(turns) {
    const evs = [];
    for (const t of turns) {
      if (t.kind === "tool") { evs.push({ ...t, output: undefined, isError: undefined }); evs.push({ kind: "result", id: t.id, output: t.output, isError: t.isError }); }
      else evs.push(t);
    }
    return evs;
  }

  // ---------------------------------------------------------------- diffs and gate logs
  const PATCHES = {
    "theme-tokens": "diff --git a/web/theme.css b/web/theme.css\nindex 3f1a2c0..8b0d9e4 100644\n--- a/web/theme.css\n+++ b/web/theme.css\n@@ -1,12 +1,24 @@\n :root {\n-  --bg: white;\n-  --text: #222;\n-  --accent: orange;\n+  --bg: #fff;\n+  --text: #1f2328;\n+  --muted: #59636e;\n+  --accent: #c98a00;\n+  --line: #e3e5e8;\n+  color-scheme: light;\n+}\n+\n+@media (prefers-color-scheme: dark) {\n+  :root:not([data-theme=\"light\"]) {\n+    --bg: #0d1117;\n+    --text: #e6edf3;\n+    --muted: #9aa4b2;\n+    --accent: #f0b429;\n+    --line: #21262d;\n+    color-scheme: dark;\n+  }\n }\n \n body {\n   background: var(--bg);\n   color: var(--text);\n@@ -40,6 +52,12 @@ a {\n   color: var(--accent);\n }\n \n+:root[data-theme=\"dark\"] {\n+  --bg: #0d1117;\n+  --text: #e6edf3;\n+  --accent: #f0b429;\n+}\n+\n .card {\n   border: 1px solid var(--line);\n }\ndiff --git a/web/theme.test.ts b/web/theme.test.ts\nnew file mode 100644\nindex 0000000..c4e21aa\n--- /dev/null\n+++ b/web/theme.test.ts\n@@ -0,0 +1,14 @@\n+import { describe, it, expect } from \"vitest\";\n+import { tokens, contrast } from \"./theme\";\n+\n+describe(\"theme tokens\", () => {\n+  for (const mode of [\"light\", \"dark\"] as const) {\n+    it(`${mode} text pairs pass 4.5:1`, () => {\n+      const t = tokens(mode);\n+      expect(contrast(t.text, t.bg)).toBeGreaterThanOrEqual(4.5);\n+      expect(contrast(t.muted, t.bg)).toBeGreaterThanOrEqual(4.5);\n+    });\n+  }\n+});\n+\n+// accent is checked against bg only: it is never body text\n",
    "claim-effort": "diff --git a/internal/flywheel/adapter_claude.go b/internal/flywheel/adapter_claude.go\nindex 9a7c1e2..d03f6b1 100644\n--- a/internal/flywheel/adapter_claude.go\n+++ b/internal/flywheel/adapter_claude.go\n@@ -84,10 +84,16 @@ func (c claudeAdapter) Argv(w Worker, prompt string) []string {\n \targv := []string{\"claude\", \"-p\", prompt, \"--output-format\", \"stream-json\"}\n \tif w.Model != \"\" {\n \t\targv = append(argv, \"--model\", w.Model)\n \t}\n-\t// effort is not passed yet\n-\treturn argv\n+\tif w.Effort != \"\" {\n+\t\tswitch w.Effort {\n+\t\tcase \"low\", \"medium\", \"high\", \"max\":\n+\t\t\targv = append(argv, \"--effort\", w.Effort)\n+\t\tdefault:\n+\t\t\treturn nil\n+\t\t}\n+\t}\n+\treturn argv\n }\n \n func (c claudeAdapter) Parse(line []byte) (Turn, bool) {\ndiff --git a/internal/flywheel/adapter_claude_test.go b/internal/flywheel/adapter_claude_test.go\nindex 5b2e0a1..77c9f30 100644\n--- a/internal/flywheel/adapter_claude_test.go\n+++ b/internal/flywheel/adapter_claude_test.go\n@@ -120,3 +120,25 @@ func TestClaudeArgvModel(t *testing.T) {\n \t\tt.Fatalf(\"argv = %v\", got)\n \t}\n }\n+\n+func TestClaudeArgvEffort(t *testing.T) {\n+\tt.Parallel()\n+\tgot := claudeAdapter{}.Argv(Worker{Model: \"claude-haiku-5-5\", Effort: \"high\"}, \"p\")\n+\twant := []string{\"claude\", \"-p\", \"p\", \"--output-format\", \"stream-json\", \"--model\", \"claude-haiku-5-5\", \"--effort\", \"high\"}\n+\tif !reflect.DeepEqual(got, want) {\n+\t\tt.Fatalf(\"argv = %v, want %v\", got, want)\n+\t}\n+}\n+\n+func TestClaudeArgvNoEffort(t *testing.T) {\n+\tt.Parallel()\n+\tgot := claudeAdapter{}.Argv(Worker{Model: \"m\"}, \"p\")\n+\tfor _, a := range got {\n+\t\tif a == \"--effort\" {\n+\t\t\tt.Fatalf(\"argv = %v has --effort\", got)\n+\t\t}\n+\t}\n+}\n",
  };
  function patchFor(u) {
    if (PATCHES[u.id]) return PATCHES[u.id];
    return u.files.map((f) => {
      const minus = Array.from({ length: Math.min(f.deleted, 6) }, (_, i) => "-\told line " + (i + 1));
      const plus = Array.from({ length: Math.min(f.added, 10) }, (_, i) => "+\t" + (i === 0 ? "// " + u.title : "new line " + i));
      return "diff --git a/" + f.path + " b/" + f.path + "\n--- a/" + f.path + "\n+++ b/" + f.path + "\n@@ -10," + (3 + minus.length) + " +10," + (3 + plus.length) + " @@\n \tcontext above\n" + minus.join("\n") + (minus.length ? "\n" : "") + plus.join("\n") + "\n \tcontext below\n \t}\n";
    }).join("");
  }
  function gateLog(path) {
    const m = String(path).match(/evidence\/([^/]+)\/([^/]+)\/gate-(\d+)\.log/);
    const u = m && units.find((x) => x.id === m[1]);
    if (!u) return null;
    const g = u.gates[+m[3] - 1] || "";
    const failed = u.attempts.indexOf(m[2]) < u.attempts.length - 1 && +m[3] === 3;
    return "$ " + g + "\n" + (failed ? "--- FAIL: TestEdge (0.00s)\n    edge_test.go:31: got 2 warnings, want 1\nFAIL\nexit status 1" : g.startsWith("go test") ? "ok  \tgithub.com/suzworx/flywheel/internal/flywheel\t8.412s" : g.startsWith("npm") ? "> web@1.4.0 " + g.split(" ").slice(2).join(" ") + "\ndone in 1.2s" : "") + "\n[flywheel] exit " + (failed ? 1 : 0) + " · tree e69b4813";
  }

  // ---------------------------------------------------------------- service
  let stopped = false;
  let reveal = 4; // theme-tokens turns grow while it is open
  const result = (argv, output, code = 0) => delay({ argv, output, code, millis: 80 + Math.round(rand() * 900) }, 450);

  // projects: ?noproject starts with none open; demo-app is a repository without a ledger
  const PROJECTS = { "~/code/flywheel": { name: "suzworx/flywheel", branch: "main", hasLedger: true }, "~/code/demo-app": { name: "demo-app", branch: "main", hasLedger: false } };
  const q = location.search;
  let project = /[?&]noproject/.test(q) ? { dir: "", name: "", branch: "", hasLedger: false }
    : /[?&]noledger/.test(q) ? { dir: "~/code/demo-app", ...PROJECTS["~/code/demo-app"] } : { dir: "~/code/flywheel", ...PROJECTS["~/code/flywheel"] };
  const projectInfo = () => ({ ...project, recent: Object.keys(PROJECTS) });
  // ?repro (preview only): real Unit()/Turns() dumps in repro/unit.json and repro/turns-<attempt>.json, served for that unit
  const REPRO = { unit: null, turns: {}, live: /[?&]live/.test(location.search), livePolls: 0, liveStart: 0 };
  // &live: the unit starts at its previous attempt; dispatching (or 8 s) adds the last attempt's ledger rows step by step
  function reproUnit() {
    const u = REPRO.unit; if (!REPRO.live) return u;
    const last = u.attempts.slice(-1)[0]; const cut = u.timeline.findIndex((e) => e.kind === "dispatched" && e.attempt === last);
    if (!REPRO.liveStart) return { ...u, attempts: u.attempts.slice(0, -1), status: "rework", timeline: u.timeline.slice(0, cut) };
    const rows = Math.min(u.timeline.length, cut + 1 + Math.floor((Date.now() - REPRO.liveStart) / 3000));
    const done = rows >= u.timeline.length;
    return { ...u, status: done ? u.status : "building", timeline: u.timeline.slice(0, rows) };
  }
  if (/[?&]repro/.test(location.search)) {
    REPRO.ready = fetch("repro/unit.json").then((r) => (r.ok ? r.json() : null)).then(async (u) => {
      if (!u) return;
      for (const a of u.attempts || []) { const r = await fetch("repro/turns-" + a + ".json"); if (r.ok) REPRO.turns[a] = await r.json(); }
      REPRO.unit = u;
    }).catch(() => {});
  }
  // ---------------------------------------------------------------- updates
  // UpdateStatus/CheckForUpdate/DownloadUpdate/SetUpdateChecks return UpdateInfo:
  // {current, latest, available, state, checks, lastCheck, notes, url, asset, error, manual}.
  // state is dev | idle | available | downloading | ready | error; manual is true on macOS.
  const update = { current: "0.88.1", latest: "0.89.0", available: true, state: "available", checks: true, lastCheck: iso(3600), notes: "", url: "https://github.com/suzworx/flywheel/releases/tag/v0.89.0", asset: "flywheel-desktop-0.89.0", error: "", manual: false };
  update.notes = "What's new in **0.89.0**:\n\n- the window now checks for updates and installs them with one click\n- updates are verified by sha256 before they run";
  const UPDATES = {
    UpdateStatus: () => delay({ ...update }, 60),
    CheckForUpdate: () => { Object.assign(update, { state: "available", lastCheck: new Date().toISOString() }); return delay({ ...update }, 400); },
    DownloadUpdate: () => new Promise((res) => { update.state = "downloading"; setTimeout(() => { update.state = "ready"; res(clone({ ...update })); }, 1500); }),
    SetUpdateChecks: (on) => { update.checks = !!on; return delay({ ...update }, 120); },
    RestartToUpdate: () => undefined,
  };

  window.FLYWHEEL_MOCK = {
    Units: () => delay(units.map(listUnit).concat(REPRO.unit ? [((ru) => ({ id: ru.task, title: ru.title, status: ru.status, attempt: ru.attempts.slice(-1)[0], model: "opencode-go/deepseek-v4-pro", worker: "deepseek", owns: ru.owns, cost: ru.cost, updatedAt: iso(60),
      group: { building: "in-flight", rework: "in-review" }[ru.status] || "needs-you" }))(reproUnit())] : [])),
    Unit: (id) => {
      if (REPRO.ready && !REPRO.done) return REPRO.ready.then(() => { REPRO.done = true; return window.FLYWHEEL_MOCK.Unit(id); });
      if (REPRO.unit && id === REPRO.unit.task) return delay(reproUnit()); const u = units.find((x) => x.id === id); return u ? delay(explain(u)) : fail("explain " + id + ": no such task"); },
    Factory: () => delay({
      dir: ".", repo: "suzworx/flywheel", branch: "main", refreshed: new Date().toISOString(), lines: LINES, staffing: { lead: "claude" },
      units: units.filter((u) => u.ago < 12 * 3600 || !["landed", "rejected", "withdrawn"].includes(u.phase)).map((u) => ({
        task: u.id, stage: statusOf(u), attempt: lastAttempt(u), model: u.model, steps: 20, last_age: u.ago + Math.round((Date.now() - T0) / 1000),
        run_state: u.phase === "building" ? "running" : u.phase === "planned" ? "queued" : u.phase === "failed" ? "failed" : "done",
        station: { planned: "queue", building: "build", finished: "inspect", rework: "measure", failed: "measure", landed: "landed", passed: "land" }[u.phase] || "scrap",
      })).concat(REPRO.unit ? [((ru) => ({ task: ru.task, stage: ru.status, attempt: ru.attempts.slice(-1)[0], session: "ses_repro", model: "opencode-go/deepseek-v4-pro", steps: ru.steps || 0, last_age: 40,
        run_state: ru.status === "building" ? "running" : "done", station: ru.status === "building" ? "build" : ru.status === "rework" ? "measure" : "inspect" }))(reproUnit())] : []),
      andon: units.filter((u) => u.phase === "failed").map((u) => ({ task: u.id, state: "failed", age: u.ago + Math.round((Date.now() - T0) / 1000) })),
      output: { landed_today: 3, finished: 67, first_pass_rate: 0.66, has_reviews: true, rework: 0.25, tokens: 1668978, cost: 2.07 },
      takt: { elapsed: 682 + Math.round((Date.now() - T0) / 1000), budget: 900 },
      toolroom: { gaps: 1, note: "OpenCode 2.x argv · fixing" },
      sizes: { "theme-tokens": "feature", "export-pdf": "change", "claim-effort": "patch", "opencode-v2-argv": "patch", "land-cleanup-warn": "patch" },
    }),
    Cost: () => delay({ tasks: units.map((u) => ({ id: u.id, tokens: { input: 40, output: 9800, reasoning: 14000, cache_read: Math.round(u.cost * 1.2e6) + 360000, cache_write: 48000 }, cost: u.cost })), models: [], total: { cost: 2.07 } }),
    Workers: () => delay(["deepseek", "claude-haiku", "default"]),
    Turns: (id, a, offset) => {
      if (REPRO.unit && id === REPRO.unit.task) {
        const pg = REPRO.turns[a] || { turns: [], offset: 0 };
        if (!REPRO.live || a !== REPRO.unit.attempts.slice(-1)[0]) return delay(offset ? { turns: [], offset: pg.offset } : pg);
        // &live: the last attempt's turns arrive a few at a time, as a running worker writes them
        const all = pg.turns; const from = Math.min(offset || 0, all.length); const upto = Math.min(all.length, from + 5);
        REPRO.livePolls++; return delay({ turns: all.slice(from, upto), offset: upto });
      }
      const fu = units.find((x) => x.id === id);
      if (fu && fu.phase === "failed" && a === lastAttempt(fu)) return delay({ turns: [], offset: 0 });
      let all = shape(id, a, turnsFor(id, a));
      if (id === "theme-tokens") all = livePages(all);
      if (id === "long-guide" && a === "r3") { const upto = Math.min(all.length, (offset || 0) ? offset + 2 : all.length - 160); return delay({ turns: all.slice(offset, upto), offset: upto }); }
      let upto = all.length;
      if (id === "theme-tokens") { upto = Math.min(all.length, reveal); if (offset >= reveal) reveal++; }
      return delay({ turns: all.slice(offset, upto), offset: upto });
    },
    Ask: (text) => {
      const dark = /dark/i.test(text);
      const slug = text.toLowerCase().replace(/[^a-z0-9]+/g, "-").split("-").filter(Boolean).slice(0, 3).join("-") || "new-work";
      const briefs = dark ? [
        { id: "dark-tokens", title: "Light and dark colour tokens, prefers-color-scheme.", body: "title: Light and dark colour tokens\nowns: web/theme.css, web/theme.test.ts (new)\nneeds: none\nkind: feature\ngate: npm run build\ngate: npm run lint\ngate: npm test -- theme\ngate: contrast-check web/theme.css\n\nAdd light and dark colour tokens; the OS setting picks one unless data-theme overrides it." },
        { id: "settings-toggle", title: "System, Light, Dark control in Settings.", body: "title: Settings theme toggle\nowns: web/settings.tsx\nneeds: dark-tokens\nkind: feature\ngate: npm run build\ngate: npm run lint\ngate: npm test -- settings\ngate: contrast-check web/settings.css\n\nAdd a three-way control (System, Light, Dark) that sets data-theme and remembers the choice." },
      ] : [
        { id: slug, title: text.length > 70 ? text.slice(0, 68) + "…" : text, body: "owns: internal/flywheel/" + slug.split("-")[0] + ".go\nneeds: none\nkind: fix\ngate: go build ./...\ngate: go vet ./...\ngate: go test -count=1 ./internal/flywheel\n\n" + text },
      ];
      const why = /^why|\?$/i.test(text.trim());
      const reply = dark ? "I split this into two units so the theme tokens land before the toggle uses them. Both briefs are ready; each has its own gates."
        : why ? "**claim-effort** finished with every gate green; it is waiting on *your* verdict, not failing.\n\n- its worker added `--effort` to the claude adapter argv\n- a test pins the argv with and without it\n\nOpen it from **Needs you** to accept or send it back."
        : "Here is one unit for it. The brief names the files it owns and the commands that prove it works.";
      return delay({ text: reply, briefs: why ? [] : briefs }, 1100);
    },
    Approve: (id, body) => {
      if (units.find((u) => u.id === id)) return fail("approve " + id + ": .flywheel/briefs/" + id + ".txt exists; rename the unit", 450);
      const owns = (String(body).match(/^owns:\s*(.+)$/m) || [, ""])[1].split(",").map((s) => s.trim().replace(/\s*\(new\)$/, "")).filter(Boolean);
      const gates = (String(body).match(/^gate:\s*(.+)$/gm) || []).map((l) => l.replace(/^gate:\s*/, ""));
      const title = (String(body).match(/^title:\s*(.+)$/m) || [, ""])[1];
      units.unshift({ id, title, phase: "planned", attempts: [], model: "", worker: "", owns, files: [], gates, cost: 0, ago: -Math.round((Date.now() - T0) / 1000), notes: {}, verdict: "" });
      return result(["flywheel", "log", "--task", id, "--kind", "planned", "--brief", ".flywheel/briefs/" + id + ".txt"], "planned " + id + " (" + gates.length + " gates)");
    },
    Act: (action, id, arg) => {
      const u = units.find((x) => x.id === id);
      if (REPRO.unit && id === REPRO.unit.task) {
        if (action === "dispatch" && REPRO.live) { REPRO.liveStart = Date.now(); return result(["flywheel", "run", id, "--worker", arg, "--background"], "started"); }
        if (action === "diff") return result(["flywheel", "explain", id, "--diff"], "");
        return result(["flywheel", action, id], action + " " + id + ": ok");
      }
      if (!u) return fail(action + " " + id + ": no such task");
      if (action === "diff") return result(["flywheel", "explain", id, "--diff"], patchFor(u));
      if (action === "evidence") { const log = gateLog(arg); return log === null ? fail("evidence " + arg + ": not found") : result(["flywheel", "evidence", id, arg], log); }
      if (action === "validate" && u.ownsFail) return result(["flywheel", "validate", id], u.gates.map((g, i) => "gate " + (i + 1) + ": pass  " + g).join("\n") + "\nowns check: fail: files outside the brief: internal/flywheel/state.go", 5);
      if (action === "validate") return result(["flywheel", "validate", id], u.gates.map((g, i) => "gate " + (i + 1) + ": pass  " + g).join("\n") + "\nowns check: ok");
      u.ago = -Math.round((Date.now() - T0) / 1000);
      if (action === "dispatch") {
        const line = LINES.find((l) => l.name === arg) || LINES[2];
        const next = u.attempts.length ? "r" + (u.attempts.length + 1) : "r1";
        Object.assign(u, { phase: "building", model: line.model, worker: line.name });
        u.attempts.push(next);
        if (!u.files.length) u.files = u.owns.map((p) => ({ path: p, added: 12, deleted: 1 }));
        return result(["flywheel", "run", id, "--worker", arg || "default", "--worktree"], "started");
      }
      if (action === "accept") { Object.assign(u, { phase: "passed", verdict: "pass" }); return result(["flywheel", "inspect", id, "--verdict", "pass", "--session", "desktop"], "inspected pass"); }
      if (action === "sendBack") {
        if (!arg) return fail("inspect " + id + ": a rework verdict needs a note");
        Object.assign(u, { phase: "rework", verdict: "rework" });
        u.notes.r2 = arg;
        return result(["flywheel", "inspect", id, "--verdict", "rework", "--note", arg, "--session", "desktop"], "inspected rework: " + arg);
      }
      if (action === "triage") {
        let p;
        try { p = JSON.parse(arg || "{}"); } catch (e) { return fail("triage " + id + ": the JSON did not parse"); }
        if (!p.signal || !p.title || !p.observed || !p.ask) return fail("triage " + id + ": signal, title, observed and ask are required");
        (u.triaged = u.triaged || []).push(p.signal);
        u.learningN = (u.learningN || 0) + 1;
        return result(["flywheel", "feedback", "add", "--task", id, "--severity", p.severity || "P2", "--title", p.title, "--observed", p.observed, "--evidence", p.evidence || ".flywheel/events.jsonl", "--ask", p.ask, "--signals", p.signal, "--scope", p.scope || "project"], "L-0" + (6 + u.learningN) + " recorded: " + p.title);
      }
      if (action === "land") {
        const untriaged = untriagedSignals(u);
        if (untriaged.length && !arg) {
          const list = untriaged.map((s) => "r1 " + s).join(", ");
          return result(["flywheel", "land", id, "--merge"], "flywheel land: T9: task " + id + " has " + untriaged.length + " untriaged signal(s) (" + list + "); triage them with flywheel feedback add --task " + id + " ... --signals <signal>, or land with --allow-untriaged <reason>", 6);
        }
        Object.assign(u, { phase: "landed", commit: "a41c9e0" });
        const argv = ["flywheel", "land", id, "--merge"]; if (arg) argv.push("--allow-untriaged", arg);
        return result(argv, "landed a41c9e0 tree 7d1f02aa");
      }
      return fail("unknown action " + action);
    },
    Stop: () => { stopped = true; return delay({ argv: ["stop"], output: "stopped", code: 0, millis: 5 }); },
    Project: () => delay(projectInfo(), 60),
    OpenProject: () => { project = { dir: "~/code/flywheel", ...PROJECTS["~/code/flywheel"] }; return delay(projectInfo(), 300); },
    SwitchProject: (dir) => { if (!PROJECTS[dir]) return fail("switch " + dir + ": not a git repository"); project = { dir, ...PROJECTS[dir] }; return delay(projectInfo(), 200); },
    Run: (command) => /^(validate|test|deliver|verify)/.test(command) ? new Promise((res) => { stopped = false; let n = 0; const t = setInterval(() => { n++; if (stopped || n > 60) { clearInterval(t); res({ argv: ["flywheel", ...command.split(/\s+/)], output: stopped ? "stopped by the owner" : "verify: 1312 events, chain intact", code: stopped ? 130 : 0, millis: n * 100 }); } }, 100); }) : result(["flywheel", ...command.split(/\s+/)], command.startsWith("status") ? "units " + units.length + " · in flight 2 · needs you 1 · landed today 3" : "ok"),
    ...UPDATES,
  };
  // with no project (or no ledger) every other method errors, as the service does
  for (const k of Object.keys(window.FLYWHEEL_MOCK)) {
    if (["Project", "OpenProject", "SwitchProject", "UpdateStatus", "CheckForUpdate", "DownloadUpdate", "SetUpdateChecks", "RestartToUpdate"].includes(k)) continue;
    const fn = window.FLYWHEEL_MOCK[k];
    window.FLYWHEEL_MOCK[k] = (...a) => (project.dir && project.hasLedger ? fn(...a) : fail("no project open"));
  }
})();
