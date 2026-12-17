// flywheel desktop: a conversation over the flywheel harness.
// Every value from the service is set with textContent (or built by md.js), never parsed as HTML.
// Service: wails.Call.ByName("main.App.<Method>", ...args). Without the Wails runtime the
// preview service in mock.js (window.FLYWHEEL_MOCK) stands in with the same shapes.
//
// One source per fact: a unit's state comes from Units() (unitState), every clock reads S.now
// (one 1 s ticker), every stage time from stageSince(), landed-today from landedToday().
// Routes: home | draft | line | stage{ws} | history | unit{id, attempt?, focus?} | diff{id, path?}
(() => {
  "use strict";

  // ?fast (preview only) refreshes every 3 s to test the conversation under churn
  const UNITS_MS = /[?&]fast/.test(location.search) ? 3000 : 4000, TURNS_MS = 2000, COST_MS = 20000, PAGE = 40;
  const UPDATE_MS = 6 * 3600 * 1000; // check for a new version once after load, then every six hours
  const GROUPS = [["needs-you", "Needs you"], ["in-flight", "In flight"], ["in-review", "Sent back"], ["landed-today", "Landed today"], ["earlier", "Earlier"]];
  const STAGES = ["Intake", "Planning", "Design", "Test design", "Build", "QC", "Delivery"];
  const BUDGET = { Intake: 60, Planning: 60, Design: 120, "Test design": 120, Build: 300, QC: 120, Delivery: 120 };
  const STATIONS = { Intake: [], Planning: ["queue"], Design: [], "Test design": [], Build: ["build"], QC: ["measure", "inspect"], Delivery: ["land"] };
  const FLOOR = new Set(["queue", "build", "measure", "inspect", "land"]);
  const STAGE_INFO = {
    Intake: ["Requests are checked and accepted", "steward drafts · lead decides · fields, evidence, not a duplicate"],
    Planning: ["The lead writes the brief and its checks", "planner · lead · criteria, each a command · fits WIP"],
    Design: ["Screens are designed and critiqued", "designer + critic · owner · contrast 4.5:1, tour, critic"],
    "Test design": ["Tests are written to fail first", "tester · lead · tests red for the right reason"],
    Build: ["A worker builds the unit in its own tree", "builders · inspector · gates pass in the worker's tree"],
    QC: ["flywheel measures the checks; you judge", "inspector, panel, auditor · lead · gates, owns, review panel, visual QA"],
    Delivery: ["Accepted units are merged", "foreman · owner publishes · CI green, deployed = landed, smoke"],
  };
  const DROPPED = new Set(["rejected", "withdrawn", "scrap"]);
  const READONLY = new Set(["landed", "rejected", "withdrawn", "scrap"]);
  const RUNNING = new Set(["dispatched", "running", "started", "building"]);
  const STOPPED = new Set(["failed", "silent", "stalled", "start-failed", "blocked", "lost"]);
  const RANGES = [["today", "Today", 1], ["7d", "7 days", 7], ["30d", "30 days", 30], ["all", "All", 0]];
  const GLOSSARY = [
    ["Cycle", "takt", "The time budget for one unit to move through the line."],
    ["Stage", "workshop", "One step of the line: Intake, Planning, Build, QC, Delivery…"],
    ["Stopped", "andon", "Units that failed, stalled, went silent or ran over their stage budget."],
    ["In progress", "WIP", "Units between Planning and Delivery right now."],
    ["Attempt 1, Fix 1", "r1, c1", "Each dispatch of a unit to a worker; a fix is a correction run."],
    ["Sent back", "needs-correction", "You returned the unit to its worker with a note."],
    ["Checks", "gates", "Commands flywheel runs to measure the work, not the worker's claim."],
  ];

  const S = {
    now: Date.now(), route: { view: "home" }, back: [],
    units: [], factory: null, factoryAt: 0, taktStart: 0, cost: null, workers: [], worker: null, unitWorker: {},
    unitId: null, unit: null, unitErr: "", peeks: {},
    turns: {}, diffs: {}, evidence: {}, local: {}, drafts: [],
    tab: "brief", inspOpen: null, collapsed: new Set(["earlier"]), days: new Set(), earlierShown: PAGE,
    open: new Set(), selFile: null, hist: { range: "7d", outcome: "", q: "", shown: PAGE }, diffMode: "unified",
    project: null, seen: {}, mock: false, loaded: false, gloss: false, pillSeen: new Set(), pillPrimed: new Set(),
    update: null, updateNotesOpen: false,
  };

  // ------------------------------------------------------------------ DOM helpers
  const $ = (id) => document.getElementById(id);
  function h(tag, props, ...kids) {
    const e = document.createElement(tag);
    if (props) for (const [k, v] of Object.entries(props)) {
      if (v === null || v === undefined || v === false) continue;
      if (k === "class") e.className = v;
      else if (k === "text") e.textContent = v;
      else if (k === "style") e.style.cssText = v;
      else if (k === "value") e.value = v;
      else if (k.startsWith("on") && typeof v === "function") e.addEventListener(k.slice(2), v);
      else e.setAttribute(k, v === true ? "" : String(v));
    }
    for (const c of kids.flat(Infinity)) if (c !== null && c !== undefined && c !== false) e.append(c.nodeType ? c : document.createTextNode(String(c)));
    return e;
  }
  function fill(el, ...kids) { el.replaceChildren(...kids.flat(Infinity).filter((k) => k !== null && k !== undefined && k !== false).map((k) => (k.nodeType ? k : document.createTextNode(String(k))))); return el; }
  const ICONS = {
    plus: '<path d="M12 5v14M5 12h14"/>', up: '<path d="M12 19V5M5 12l7-7 7 7"/>', down: '<path d="m6 9 6 6 6-6"/>',
    right: '<path d="m9 6 6 6-6 6"/>', left: '<path d="m15 6-6 6 6 6"/>',
    more: '<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>', x: '<path d="M6 6l12 12M18 6 6 18"/>',
    alert: '<path d="M12 8v5M12 16.5v.5"/><circle cx="12" cy="12" r="9"/>', copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h8"/>',
    file: '<path d="M14 3H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8z"/><path d="M14 3v5h5"/>', diff: '<path d="M6 3v12M3 6h6M15 21V9M12 18h6"/>',
    unit: '<circle cx="12" cy="12" r="8"/>', ws: '<path d="M3 12h4l3-7 4 14 3-7h4"/>', bolt: '<path d="M13 3 4 14h7l-1 7 9-11h-7z"/>',
    panel: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M15 4v16"/>', help: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1 .9-1 1.7M12 16.5v.5"/>',
    stop: '<rect x="7" y="7" width="10" height="10" rx="1.5"/>', clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    inbox: '<path d="M3 13h5l1 3h6l1-3h5"/><path d="M5 5h14l2 8v6H3v-6z"/>',
  };
  function icon(name, size = 16, sw = 2) {
    const t = document.createElement("template");
    t.innerHTML = `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${sw}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name]}</svg>`;
    return t.content.firstChild;
  }
  const md = (text) => (window.fwMarkdown ? window.fwMarkdown(text) : h("p", null, text));

  // ------------------------------------------------------------------ formatting (all clocks read S.now)
  const toMs = (v) => { if (v === undefined || v === null || v === "") return NaN; if (typeof v === "number") return v < 1e12 ? v * 1000 : v; return Date.parse(v); };
  const pad = (n) => String(n).padStart(2, "0");
  function hhmm(v) { const t = toMs(v); if (isNaN(t)) return ""; const d = new Date(t); return pad(d.getHours()) + ":" + pad(d.getMinutes()); }
  function fullTime(v) { const t = toMs(v); return isNaN(t) ? "" : new Date(t).toLocaleString(); }
  const agoSec = (v) => { const t = toMs(v); return isNaN(t) ? null : Math.max(0, (S.now - t) / 1000); };
  function ago(sec) { if (sec === null || sec === undefined) return ""; if (sec < 60) return "now"; if (sec < 3600) return Math.floor(sec / 60) + "m"; if (sec < 86400) return Math.floor(sec / 3600) + "h"; return Math.floor(sec / 86400) + "d"; }
  const dayKey = (v) => { const t = toMs(v); if (isNaN(t)) return "undated"; const d = new Date(t); return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()); };
  function dayLabel(v) {
    const t = toMs(v); if (isNaN(t)) return "Undated";
    const k = dayKey(t), now = new Date(S.now);
    if (k === dayKey(S.now)) return "Today";
    if (k === dayKey(S.now - 86400000)) return "Yesterday";
    const d = new Date(t);
    return d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short" }) + (d.getFullYear() !== now.getFullYear() ? " " + d.getFullYear() : "");
  }
  const midnight = () => { const d = new Date(S.now); d.setHours(0, 0, 0, 0); return d.getTime(); };
  function mmss(sec) { sec = Math.max(0, Math.round(sec)); return sec >= 3600 ? Math.floor(sec / 3600) + ":" + pad(Math.floor((sec % 3600) / 60)) + ":" + pad(sec % 60) : Math.floor(sec / 60) + ":" + pad(sec % 60); }
  const money = (n) => "$" + (Number(n) || 0).toFixed(2);
  const money4 = (n) => "$" + (Number(n) || 0).toFixed(4);
  function shortModel(m) {
    if (!m) return "";
    const s = String(m).split("/").pop().replace(/-(\d+)-(\d+)$/, " $1.$2").replace(/-/g, " ");
    return s.replace(/\b(claude|haiku|opus|sonnet|deepseek|pro|gpt|qwen|kimi|glm)\b/gi, (w) => (w.toLowerCase() === "deepseek" ? "DeepSeek" : w.toLowerCase() === "gpt" ? "GPT" : w[0].toUpperCase() + w.slice(1))).replace(/\bv(\d)/, "V$1");
  }
  function kTokens(n) { n = Number(n) || 0; return n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? Math.round(n / 1e3) + "k" : String(n); }
  const secs = (ms) => (ms >= 10000 ? Math.round(ms / 1000) + "s" : (ms / 1000).toFixed(1) + "s");
  const clip = (s, n) => (String(s).length > n ? String(s).slice(0, n - 1) + "…" : String(s));
  const titleOf = (u) => (u && (u.title || u.task || u.id)) || "";
  function attLabel(a) { const m = String(a || "").match(/^([rc])(\d+)$/); return m ? (m[1] === "r" ? "Attempt " : "Fix ") + m[2] : String(a || ""); }
  // a check command as a short name; the command itself goes in the tooltip
  function gateName(cmd) {
    const s = String(cmd || "").trim();
    const os = s.match(/^GOOS=(\w+)/); const osName = os ? { linux: "Linux", darwin: "macOS", windows: "Windows" }[os[1]] || os[1] : "";
    const run = s.match(/-run '?([\w|]+)'?/);
    if (/go vet/.test(s)) return osName ? "Vet · " + osName : "Vet";
    if (/go build/.test(s)) return osName ? "Build · " + osName : "Build";
    if (/go test/.test(s) || s.startsWith("out=$(")) return run ? "Tests · " + run[1] : "Unit tests";
    if (/gofmt/.test(s)) return "Format";
    if (s.startsWith("git diff --check")) return "Whitespace";
    let m = s.match(/^npm (?:run )?(\w+)(?: -- (\S+))?/);
    if (m) return m[1] === "test" ? "Tests" + (m[2] ? " · " + m[2] : "") : m[1][0].toUpperCase() + m[1].slice(1);
    m = s.match(/^([\w-]+)/);
    return m ? clip(m[1].replace(/-check$/, "").replace(/^./, (c) => c.toUpperCase()), 22) : clip(s, 22);
  }
  const plural = (n, one, many) => n + " " + (n === 1 ? one : many || one + "s");

  // live values: the 1 s ticker rewrites every element that carries data-since / data-takt
  function live(sinceMs, fmt, budget) {
    const e = h("span", { class: "live", "data-since": String(sinceMs), "data-fmt": fmt || "mmss" });
    if (budget) e.dataset.budget = String(budget);
    paintLive(e);
    return e;
  }
  function paintLive(e) {
    const sec = (S.now - +e.dataset.since) / 1000; const b = +e.dataset.budget || 0; const f = e.dataset.fmt;
    if (f === "ago") e.textContent = ago(sec).replace("now", "<1m");
    else if (f === "late") { const late = b && sec > b; e.textContent = late ? "+" + mmss(sec - b) + " late" : mmss(sec) + " of " + mmss(b); e.classList.toggle("late", !!late); }
    else e.textContent = mmss(sec);
  }
  const taktLive = () => h("span", { class: "live", "data-takt": "1" }, taktText());
  function taktText() { const t = takt(); return t ? mmss((S.now - S.taktStart) / 1000) : "–"; }
  function tick() {
    S.now = Date.now();
    document.querySelectorAll("[data-since]").forEach(paintLive);
    document.querySelectorAll("[data-takt]").forEach((e) => (e.textContent = taktText()));
  }

  // ------------------------------------------------------------------ service
  function call(method, ...args) { return S.mock ? window.FLYWHEEL_MOCK[method](...args) : window.wails.Call.ByName("main.App." + method, ...args); }
  async function connect() {
    if (location.protocol !== "file:") for (let i = 0; i < 80 && !(window.wails && window.wails.Call); i++) await new Promise((r) => setTimeout(r, 30));
    S.mock = !(window.wails && window.wails.Call);
    if (S.mock && !/[?&]shot/.test(location.search)) banner("Preview data: the Wails runtime is not loaded, so this window shows sample units.", "info");
  }

  // ------------------------------------------------------------------ banners and toasts (never alert())
  function banner(text, kind) {
    const box = $("banners");
    for (const b of box.children) if (b.dataset.text === text) return;
    const b = h("div", { class: "banner" + (kind === "info" ? " info" : ""), role: kind === "info" ? "status" : "alert" },
      icon("alert", 16), h("span", { class: "grow wrap", text }), h("button", { class: "iconbtn", type: "button", "aria-label": "Dismiss", onclick: () => b.remove() }, icon("x", 14)));
    b.dataset.text = text;
    box.append(b);
  }
  function toast(text, kind, action, opts = {}) {
    const t = h("div", { class: "toast" + (kind ? " " + kind : ""), role: "status" },
      opts.spin ? h("span", { class: "spin", "aria-hidden": "true" }) : icon(kind === "bad" ? "alert" : "check", 16, 2.5), h("span", { class: "grow wrap" }, text),
      action ? h("button", { class: "btn sm", type: "button", onclick: () => { if (!opts.keepOnAction) t.remove(); action[1](); } }, action[0]) : null,
      h("button", { class: "iconbtn", type: "button", "aria-label": "Dismiss", onclick: () => t.remove() }, icon("x", 14)));
    $("toasts").append(t);
    if (!opts.sticky) { setTimeout(() => t.classList.add("out"), 4600); setTimeout(() => t.remove(), 5000); }
    return t;
  }
  const errText = (e) => (e && (e.message || e.toString())) || "unknown error";
  async function safe(label, fn) { try { return await fn(); } catch (e) { banner(label + ": " + errText(e)); return undefined; } }
  function copy(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(() => toast("Copied to the clipboard"), () => banner("Copy failed: the clipboard is not available here"));
    else banner("Copy failed: the clipboard is not available here");
  }

  // ------------------------------------------------------------------ seen / new activity
  const seenKey = () => "flywheel.seen:" + ((S.project && S.project.dir) || "");
  function loadSeen() { if (S.mock) { S.seen = {}; return; } try { S.seen = JSON.parse(localStorage.getItem(seenKey()) || "{}"); } catch (e) { S.seen = {}; } }
  function saveSeen() { if (S.mock) return; try { localStorage.setItem(seenKey(), JSON.stringify(S.seen)); } catch (e) { /* storage may be unavailable */ } }
  function baselineSeen() { let c = false; for (const u of S.units) if (!(u.id in S.seen)) { S.seen[u.id] = u.updatedAt || ""; c = true; } if (c) saveSeen(); }
  const isNew = (u) => u && S.seen[u.id] !== undefined && (u.updatedAt || "") !== S.seen[u.id] && !(S.route.id === u.id && /unit|diff/.test(S.route.view));
  function markSeen(id) { const u = unitById(id); if (u) { S.seen[id] = u.updatedAt || ""; saveSeen(); } }

  // ------------------------------------------------------------------ selectors (one source each)
  const unitById = (id) => S.units.find((u) => u.id === id);
  const factoryUnit = (id) => ((S.factory && S.factory.units) || []).find((u) => u.task === id);
  const isRunning = (u) => !!u && RUNNING.has(u.status);
  const isLanded = (u) => u && u.status === "landed";
  const landedToday = () => S.units.filter((u) => isLanded(u) && toMs(u.updatedAt) >= midnight());
  function groupOf(u) {
    const s = u.status;
    if (s === "landed") return toMs(u.updatedAt) >= midnight() ? "landed-today" : "earlier";
    if (DROPPED.has(s)) return "earlier";
    if (u.group === "earlier") return "earlier";
    if (RUNNING.has(s) || s === "planned") return "in-flight";
    if (s === "needs-correction") return "in-review";
    if (STOPPED.has(s) || s === "finished" || s === "passed") return "needs-you";
    return u.group || "earlier";
  }
  // the label and tone of a unit everywhere (sidebar, cards, headers): Units() only
  function unitState(u) {
    const s = (u && u.status) || "";
    const map = {
      planned: ["Queued", "queued"], dispatched: ["Building", "run"], started: ["Building", "run"], running: ["Building", "run"], building: ["Building", "run"],
      finished: ["Needs your verdict", "need"], passed: ["Ready to land", "need"], "needs-correction": ["Sent back", "review"],
      "start-failed": ["Did not start", "bad"], silent: ["Went silent", "bad"], stalled: ["Stalled", "bad"], failed: ["Failed", "bad"], blocked: ["Blocked", "bad"], lost: ["Lost", "bad"],
      landed: ["Landed", "ok"], rejected: ["Rejected", "gone"], withdrawn: ["Withdrawn", "gone"], scrap: ["Scrapped", "gone"],
    };
    const [label, tone] = map[s] || [s ? s[0].toUpperCase() + s.slice(1) : "Unknown", "queued"];
    return { label, tone };
  }
  function markFor(u) {
    const { tone, label } = unitState(u);
    if (tone === "need") return h("span", { class: "dot need", title: label });
    if (tone === "bad" || u.status === "rejected") return h("span", { class: "mark bad", title: label }, icon("x", 12, 3));
    if (tone === "gone") return h("span", { class: "mark gone", title: label }, icon("x", 12, 2.5));
    if (tone === "ok") return h("span", { class: "mark " + (groupOf(u) === "earlier" ? "gone" : "ok"), title: label }, icon("check", 14, 3));
    return h("span", { class: "dot " + tone, title: label });
  }
  function stationOf(id) {
    const f = factoryUnit(id); if (f && f.station) return f.station;
    const u = unitById(id); if (!u) return "";
    if (u.status === "landed") return "landed";
    if (u.status === "planned") return "queue";
    if (isRunning(u)) return "build";
    return "measure";
  }
  const stageOfStation = (st) => ({ queue: "Planning", build: "Build", measure: "QC", inspect: "QC", land: "Delivery", landed: "Delivery" }[st] || "");
  const budget = (name) => ((S.factory && S.factory.budgets) || {})[name] || BUDGET[name];
  // when the unit entered its current stage, from one place: the factory row, then the ledger
  function stageSince(id) {
    const f = factoryUnit(id);
    if (f && f.last_age !== undefined && f.last_age !== null) return S.factoryAt - f.last_age * 1000;
    if (S.unit && S.unit.task === id && (S.unit.timeline || []).length) return toMs(S.unit.timeline[S.unit.timeline.length - 1].ts);
    const u = unitById(id); return u ? toMs(u.updatedAt) : S.now;
  }
  const elapsedIn = (id) => (S.now - stageSince(id)) / 1000;
  const floorUnits = () => ((S.factory && S.factory.units) || []).filter((u) => FLOOR.has(u.station));
  const unitsIn = (ws) => ((S.factory && S.factory.units) || []).filter((u) => STATIONS[ws].includes(u.station));
  const isLate = (f) => { const ws = stageOfStation(f.station); return FLOOR.has(f.station) && ws && elapsedIn(f.task) > budget(ws); };
  function stoppedList() {
    const out = []; const seen = new Set();
    for (const a of (S.factory && S.factory.andon) || []) { seen.add(a.task); out.push({ id: a.task, why: unitState({ status: a.state }).label, since: S.now - (a.age || 0) * 1000 }); }
    for (const f of floorUnits()) if (!seen.has(f.task) && isLate(f)) out.push({ id: f.task, why: "Over " + stageOfStation(f.station) + " budget", since: stageSince(f.task), budget: budget(stageOfStation(f.station)) });
    return out;
  }
  function stageCounts() { const c = {}; for (const s of STAGES) c[s] = unitsIn(s).length; return c; }
  const takt = () => { const t = S.factory && S.factory.takt; return t && t.budget ? t : null; };
  const repoName = () => { if (S.project && S.project.name) return S.project.name; const f = S.factory || {}; const r = f.repo || (f.dir && f.dir !== "." ? f.dir : ""); return r || "this project"; };
  // a project is open and has a ledger: only then does the window call any other service method
  const projectReady = () => !!(S.project && S.project.dir && S.project.hasLedger !== false);
  function leadName() { const l = S.factory && S.factory.staffing && S.factory.staffing.lead; return l && l !== "not registered" ? l : "claude"; }
  const lineFor = (w) => ((S.factory && S.factory.lines) || []).find((l) => l.name === w);
  const workerLabel = (w) => { const l = lineFor(w); return l && l.model ? shortModel(l.model) : w || "default"; };
  const latestAttempt = (u) => (u && u.attempts && u.attempts.length ? u.attempts[u.attempts.length - 1] : "");
  const local = (id) => (S.local[id] = S.local[id] || { items: [], ui: {} });
  const selAttempt = () => (S.route.attempt && S.unit && (S.unit.attempts || []).includes(S.route.attempt) ? S.route.attempt : latestAttempt(S.unit));
  const workerFor = (id) => S.unitWorker[id] || (unitById(id) || {}).worker || S.worker;

  // the ledger split at each dispatch: segment 0 is the plan, then one per attempt
  function segments(u) {
    const segs = [{ attempt: null, events: [] }];
    (u.timeline || []).forEach((e, i) => {
      const ev = { ...e, i };
      if (e.kind === "dispatched") segs.push({ attempt: e.attempt || "r" + segs.length, events: [ev] });
      else if (e.attempt && segs[segs.length - 1].attempt !== e.attempt) {
        let s = segs.find((x) => x.attempt === e.attempt);
        if (!s) { s = { attempt: e.attempt, events: [] }; segs.push(s); }
        s.events.push(ev);
      } else segs[segs.length - 1].events.push(ev);
    });
    return segs;
  }
  const segFor = (u, a) => segments(u).find((s) => s.attempt === a) || { attempt: a, events: [] };
  function finishedOf(seg) {
    const f = seg.events.filter((e) => e.kind === "finished").pop();
    if (!f) return null;
    const g = (re) => (String(f.line).match(re) || [])[1];
    return { e: f, steps: g(/steps=(\d+)/), cost: g(/cost=\$([\d.]+)/), rc: g(/rc=(-?\d+)/), reason: g(/reason=([\w-]+)/) || "", wrote: g(/wrote (\d+) files?/), note: f.note || "" };
  }
  // a signal's name in plain words; the ledger records the machine name, the window explains it
  function signalWords(name) {
    return { "no-plan": "skipped the plan step", "off-course": "worked outside its files", "permission-denied": "tried a command the policy blocks", "no-writes": "changed no files" }[name] || name;
  }
  // the unit's untriaged signals, from its timeline's signal events; the note is the finished
  // event's, when that attempt recorded one
  function signalsOf(u) {
    const out = [], noted = new Set();
    for (const e of (u && u.timeline) || []) {
      if (e.kind !== "signal") continue;
      const name = String(e.line || "").replace(/^signal\s+/, "").split(/\s+on\s+/)[0].trim();
      if (!name) continue;
      // the note belongs to the attempt, not to one signal: show it once, on its first signal
      const fin = noted.has(e.attempt) ? null : finishedOf(segFor(u, e.attempt));
      noted.add(e.attempt);
      out.push({ attempt: e.attempt, name, words: signalWords(name), note: fin ? fin.note : "" });
    }
    return out;
  }
  // the untriaged signal list from a land refusal (T9): "task X has 2 untriaged signal(s)
  // (r1 permission-denied, r1 no-plan)" → [{attempt, name}]. The panel reads this, not the
  // timeline, so it shows exactly the signals the CLI refused on.
  function triageSignals(text) {
    const m = String(text || "").match(/\(([rc]\d+ [\w-]+(?:, [rc]\d+ [\w-]+)*)\)/);
    if (!m) return [];
    return m[1].split(/,\s*/).map((s) => {
      const [attempt, name] = s.split(/\s+/);
      return { attempt, name };
    });
  }
  function startFailure(fin) {
    if (!fin) return null;
    const r = fin.reason;
    if (r === "start-failed" || r === "silent" || r === "stalled" || r === "failed") return r;
    if (fin.rc !== undefined && +fin.rc !== 0 && (+fin.steps || 0) === 0) return "start-failed";
    return null;
  }
  function gateResults(seg) {
    const res = {}; let owns = null; let summary = null;
    for (const e of seg.events) {
      if (e.kind === "validated") {
        const m = String(e.line).match(/^gate (\d+): (\w+)/);
        if (!m) { summary = { pass: !/\bfail/i.test(e.line), e }; continue; }
        const ms = String(e.line).match(/in (\d+)ms/); const ev = String(e.line).match(/\(([^)]*evidence[^)]*)\)/);
        const r = res[m[1]] || (res[m[1]] = { runs: [] });
        Object.assign(r, { pass: m[2] === "pass", ms: ms ? +ms[1] : null, evidence: ev ? ev[1] : r.evidence, line: e.line, e });
        r.runs.push(e);
      } else if (e.kind === "owns_checked") owns = { ok: /owns check: ok/.test(e.line), e };
    }
    return { res, owns, summary };
  }
  // "6 of 6 checks passed": the same count everywhere (unit, Home card, stage row); the owns check counts as one
  function checkSummary(u, seg) {
    const { res, owns } = gateResults(seg);
    const total = (u.gates || []).length + (owns ? 1 : 0);
    const measured = Object.keys(res).length + (owns ? 1 : 0);
    const passed = Object.values(res).filter((r) => r.pass).length + (owns && owns.ok ? 1 : 0);
    const ms = Object.values(res).reduce((n, r) => n + (r.ms || 0), 0);
    if (!measured) return { text: "", passed, measured, total, ms };
    return { text: measured < total ? measured + " of " + total + " checks measured" : passed + " of " + total + " checks passed", passed, measured, total, ms };
  }
  // the verdict is offered only when the latest attempt finished cleanly and every check is measured
  // what failed in the latest measurement of this attempt: gate N, the owns check, or a failing validate row
  function checkFailures(u, seg) {
    const { res, owns, summary } = gateResults(seg); const out = [];
    (u.gates || []).forEach((g, i) => { const r = res[String(i + 1)]; if (r && !r.pass) out.push({ label: "Check " + (i + 1) + " · " + gateName(g), detail: g, e: r.e }); });
    if (owns && !owns.ok) out.push({ label: "Owns: files outside the brief", detail: String(owns.e.line).replace(/^owns check:\s*(fail(ed)?[:;]?\s*)?(files outside the brief:?\s*)?/i, ""), e: owns.e });
    const lastIdx = Math.max(-1, ...seg.events.filter((e) => e.kind === "validated" || e.kind === "owns_checked").map((e) => e.i));
    if (summary && !summary.pass && !out.length && summary.e.i === lastIdx) out.push({ label: "Validate failed", detail: summary.e.line, e: summary.e });
    return out;
  }
  function verdictReady(u, seg) {
    const fin = finishedOf(seg);
    if (!fin || startFailure(fin)) return false;
    if ((fin.reason && fin.reason !== "stop") || (fin.rc !== undefined && +fin.rc !== 0)) return false;
    const { res } = gateResults(seg);
    return Object.keys(res).length >= (u.gates || []).length && !checkFailures(u, seg).length;
  }
  // one item that fails to draw never blanks the rest: it becomes a small row with its raw data
  function guard(label, raw, fn) {
    try { return fn(); } catch (e) {
      console.error("flywheel: could not show " + label, e, raw);
      let json = ""; try { json = JSON.stringify(raw, null, 2); } catch (x) { json = String(raw); }
      return h("div", { class: "inline-err itemerr" }, icon("alert", 14), h("span", { class: "grow" }, "Could not show this item (" + label + "): " + errText(e)),
        h("details", null, h("summary", null, "Raw"), h("pre", { class: "note-raw" }, clip(json, 4000))));
    }
  }
  const guardAll = (label, raw, fn) => { const r = guard(label, raw, fn); return Array.isArray(r) ? r : [r]; };
  // OpenCode ends every step with a finish reason ("tool-calls", "stop", "length"): noise between tool rows
  const reasonOnly = (t) => (t.kind === "step" || t.kind === "finish") && /^(tool[-_ ]?calls|stop|length|end[-_ ]turn|unknown|other)?$/i.test(String(t.text || "").trim());
  function mergedTurns(id, a) {
    const t = S.turns[id + "/" + a]; if (!t) return [];
    const out = []; const byId = {};
    for (const turn of t.list) {
      if (turn.kind === "result") { const tool = byId[turn.id]; if (tool) Object.assign(tool, { output: turn.output, isError: turn.isError, truncated: turn.truncated, millis: turn.millis !== undefined ? turn.millis : tool.millis }); continue; }
      const c = { ...turn }; if (c.kind === "tool" && c.id) byId[c.id] = c; out.push(c);
    }
    return out;
  }
  const fileStat = (path) => ((S.unit && S.unit.files) || []).find((x) => x.path === path) || null;

  // Unit() for a few units on screen (Home "Needs you", a stage view); never for every unit
  function peek(id) {
    if (S.unit && S.unit.task === id) return S.unit;
    const p = S.peeks[id];
    if (!p || (!p.busy && S.now - p.at > 15000)) {
      S.peeks[id] = { ...(p || {}), busy: true, at: S.now };
      call("Unit", id).then((u) => { S.peeks[id] = { u, at: Date.now() }; if (/home|stage/.test(S.route.view)) refreshView(); }, () => { S.peeks[id] = { ...(S.peeks[id] || {}), busy: false, at: Date.now() }; });
    }
    return p && p.u;
  }

  // ------------------------------------------------------------------ navigation
  function go(route, opts = {}) { if (!opts.replace) { S.back.push(S.route); if (S.back.length > 100) S.back.shift(); } S.route = route; onRoute(opts); }
  function back() { const r = S.back.pop(); S.route = r || { view: "home" }; onRoute({}); }
  function onRoute(opts) {
    const r = S.route;
    if ((r.view === "unit" || r.view === "draft") && !r.focus) S.pinNext = true;
    if ((r.view === "unit" || r.view === "diff") && r.id !== S.unitId) { S.unitId = r.id; S.unit = null; S.unitErr = ""; S.selFile = r.path || null; loadUnit(); }
    else if (r.view === "unit" && S.viewing !== r.id) {
      // opened again from elsewhere: nothing cached may stand in for the ledger
      for (const k of Object.keys(S.turns)) if (k.startsWith(r.id + "/") && !S.turns[k].busy) delete S.turns[k];
      loadUnit();
    }
    S.viewing = r.view === "unit" || r.view === "diff" ? r.id : null;
    if (r.view === "unit" || r.view === "diff") markSeen(r.id);
    if (r.view === "diff") loadDiff(r.id);
    if (r.focus) S.open.add(r.focus);
    render();
    if (r.focus && !opts.noScroll) requestAnimationFrame(() => scrollToKey(r.focus));
  }
  function scrollToKey(key) { const e = document.querySelector(`[data-key="${CSS.escape(key)}"]`); if (e) { e.scrollIntoView({ block: "center", behavior: reduced() ? "auto" : "smooth" }); e.focus({ preventScroll: true }); } }
  const reduced = () => window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const openUnit = (id, extra) => go({ view: "unit", id, ws: S.route.view === "stage" || (S.route.view === "unit" && S.route.id === id) ? S.route.ws : undefined, ...(extra || {}) });
  const openDiff = (id, path, extra) => go({ view: "diff", id, path, ws: S.route.ws, attempt: S.route.attempt, ...(extra || {}) });
  const openLine = (extra) => go({ view: "line", ...(extra || {}) });
  const openStage = (ws) => go({ view: "stage", ws });
  const openHistory = (extra) => { Object.assign(S.hist, { shown: PAGE }, extra || {}); go({ view: "history" }); };
  function goHome(focus) { go({ view: "home" }); if (focus) setTimeout(() => { const t = document.querySelector(".home textarea"); if (t) t.focus(); }, 0); }

  function toggle(key, label) {
    if (S.open.has(key)) { S.open.delete(key); if (S.route.focus === key) S.route = { ...S.route, focus: undefined, focusLabel: undefined }; }
    else { S.open.add(key); if (label && S.route.view === "unit") S.route = { ...S.route, focus: key, focusLabel: label }; }
    refreshView();
  }
  function refreshView() {
    const ae = document.activeElement; const k = ae && ae.dataset ? ae.dataset.key : null;
    const sc = document.querySelector("#view .scroller:not(#convo)"); const top = sc ? sc.scrollTop : 0;
    render(true);
    const sc2 = document.querySelector("#view .scroller:not(#convo)"); if (sc2) sc2.scrollTop = top;
    if (k) { const e = document.querySelector(`[data-key="${CSS.escape(k)}"]`); if (e) e.focus({ preventScroll: true }); }
  }
  function render(keep) {
    drawSidebar();
    const view = $("view"); const r = S.route;
    view.classList.toggle("enter", !keep);
    const cs = keep && !S.pinNext ? convoState() : null;
    const draw = !projectReady() ? drawWelcome : { home: drawHome, line: drawLine, stage: drawStage, history: drawHistory, draft: drawDraft, unit: drawUnit, diff: drawDiff }[r.view] || drawHome;
    try { fill(view, draw()); } catch (e) {
      console.error("flywheel: could not draw " + r.view, e);
      fill(view, h("div", { class: "pane" }, h("div", { class: "convo scroller" }, guard(r.view + " view", r, () => { throw e; }))));
    }
    if (S.pinNext && $("convo")) { S.pinNext = false; restoreConvo({ pinned: true }); } else if (cs) restoreConvo(cs);
    drawInspector();
    document.title = S.project && S.project.dir ? repoName() + " — flywheel" : "flywheel";
    if (!keep) requestAnimationFrame(() => view.classList.remove("enter"));
  }
  function crumbs(list) {
    const ol = h("ol", { class: "crumbs-list" });
    list.forEach(([label, fn], i) => {
      const last = i === list.length - 1;
      ol.append(h("li", null, i ? h("span", { class: "sep", "aria-hidden": "true" }, "/") : null,
        last || !fn ? h("span", { class: "crumb cur", "aria-current": last ? "page" : null, title: label }, clip(label, 56))
          : h("button", { class: "crumb", type: "button", title: label, onclick: fn }, clip(label, 56))));
    });
    return h("nav", { class: "crumbs", "aria-label": "Breadcrumb (Alt+Left goes back)" }, ol);
  }
  function unitCrumbs(r, tail) {
    const list = r.ws ? [["The line", () => openLine()], [r.ws, () => openStage(r.ws)]] : [["Home", () => goHome()]];
    list.push([titleOf(S.unit) || titleOf(unitById(r.id)) || r.id, () => go({ view: "unit", id: r.id, ws: r.ws })]);
    const a = r.attempt || latestAttempt(S.unit);
    if (a) list.push([attLabel(a), () => go({ view: "unit", id: r.id, ws: r.ws, attempt: a })]);
    return list.concat(tail || []);
  }

  // ------------------------------------------------------------------ updates
  // one UpdateStatus() after the project loads, then every six hours; the notice sits above the
  // project menu and stays quiet — no modal, no red, no nagging.
  async function updateStatus() {
    const info = await safe("Update status", () => call("UpdateStatus"));
    if (info) { S.update = info; drawSidebar(); }
  }
  async function checkForUpdate() {
    const info = await safe("Check for updates", () => call("CheckForUpdate"));
    if (!info) return;
    S.update = info;
    if (info.available) drawSidebar();
    else toast("You're up to date" + (info.current ? " · version " + info.current : ""));
  }
  async function downloadUpdate() {
    S.update = { ...S.update, state: "downloading" }; drawSidebar();
    const info = await safe("Download the update", () => call("DownloadUpdate"));
    if (info) { S.update = info; drawSidebar(); }
  }
  async function restartToUpdate() { await safe("Restart to update", () => call("RestartToUpdate")); }
  async function setUpdateChecks(on) {
    const info = await safe("Update checks", () => call("SetUpdateChecks", on));
    if (info) { S.update = info; drawSidebar(); }
  }
  function updateButton(u) {
    if (u.state === "downloading") return h("button", { class: "btn sm pri", type: "button", disabled: true }, "Downloading…");
    if (u.state === "ready") return h("button", { class: "btn sm pri", type: "button", onclick: () => restartToUpdate() }, u.manual ? "Open the installer" : "Restart to update");
    return h("button", { class: "btn sm pri", type: "button", onclick: () => downloadUpdate() }, "Download");
  }
  function updateMenu() {
    const u = S.update;
    const items = [["Updates", null]];
    if (u && u.state === "dev") { items.push(["Development build: updates are off", null]); return items; }
    items.push(["Version " + (u && u.current ? u.current : "…"), null]);
    items.push(["Check for updates", () => checkForUpdate()]);
    items.push(["Check daily", () => setUpdateChecks(u ? !u.checks : true), !!(u && u.checks)]);
    return items;
  }
  function updateNotice() {
    const u = S.update;
    if (!u || !u.available || u.state === "dev") return null;
    const box = h("div", { class: "upnotice" });
    const line = h("div", { class: "upnotice-line" });
    if (u.state === "error") {
      line.append(h("span", { class: "grow ell", title: String(u.error || "") }, u.error || "The update failed"));
      line.append(h("button", { class: "btn sm pri", type: "button", onclick: () => checkForUpdate() }, "Try again"));
    } else {
      // the version on its own line, the actions under it: the sidebar is too narrow for both
      box.append(h("div", { class: "upnotice-line" }, h("span", { class: "grow ell", title: "Version " + u.latest + " is available" }, "Version " + u.latest + " is available")));
      line.classList.add("upnotice-acts");
      if (u.notes) line.append(h("button", { class: "linkbtn", type: "button", "aria-expanded": String(S.updateNotesOpen), onclick: () => { S.updateNotesOpen = !S.updateNotesOpen; drawSidebar(); } }, "What's new"));
      line.append(updateButton(u));
    }
    box.append(line);
    if (S.updateNotesOpen && u.notes) box.append(h("div", { class: "upnotes" }, md(u.notes)));
    return box;
  }

  // ------------------------------------------------------------------ sidebar
  function drawSidebar() {
    const box = $("groups");
    const ae = document.activeElement; const focusId = ae && ae.dataset ? ae.dataset.id : null;
    box.replaceChildren();
    if (!S.loaded) box.append(h("div", { class: "group" }, [1, 2, 3, 4, 5].map(() => h("div", { class: "skel row-skel" }))));
    if (S.drafts.length) {
      const g = h("div", { class: "group" }, h("div", { class: "ghead static" }, h("span", { class: "grow" }, "Drafts"), h("span", { class: "count" }, String(S.drafts.length))));
      for (const d of S.drafts) {
        const sel = S.route.view === "draft" && S.route.id === d.id;
        g.append(h("button", { class: "row navitem" + (sel ? " selected" : ""), type: "button", "data-id": "draft:" + d.id, title: d.title, onclick: () => go({ view: "draft", id: d.id }) },
          h("span", { class: "dot queued" }), h("span", { class: "grow ell", text: d.title }), h("span", { class: "age", text: "draft" })));
      }
      box.append(g);
    }
    for (const [key, name] of GROUPS) {
      let list = S.units.filter((u) => groupOf(u) === key);
      if (!list.length) continue;
      list = list.slice().sort((a, b) => String(b.updatedAt || "").localeCompare(String(a.updatedAt || "")));
      const open = !S.collapsed.has(key);
      const g = h("div", { class: "group" },
        h("button", { class: "ghead" + (key === "needs-you" ? " hot" : ""), type: "button", "aria-expanded": String(open), onclick: () => { S.collapsed.has(key) ? S.collapsed.delete(key) : S.collapsed.add(key); drawSidebar(); } },
          icon("down", 12, 2.5), h("span", { class: "grow" }, name), h("span", { class: "count" }, String(list.length))));
      if (open) {
        if (key !== "earlier") for (const u of list) g.append(unitRow(u, key));
        else {
          const shown = list.slice(0, S.earlierShown);
          let day = null;
          for (const u of shown) {
            const k = dayKey(u.updatedAt);
            if (k !== day) {
              day = k;
              const dOpen = !S.days.has(k);
              g.append(h("button", { class: "dayhead", type: "button", "aria-expanded": String(dOpen), onclick: () => { S.days.has(k) ? S.days.delete(k) : S.days.add(k); drawSidebar(); } },
                icon("down", 11, 2.5), h("span", { class: "grow" }, dayLabel(u.updatedAt)), h("span", { class: "age" }, String(list.filter((x) => dayKey(x.updatedAt) === k).length))));
            }
            if (!S.days.has(k)) g.append(unitRow(u, key));
          }
          if (shown.length < list.length) g.append(h("button", { class: "row more navitem", type: "button", onclick: () => { S.earlierShown += PAGE; drawSidebar(); } },
            h("span", { class: "grow" }, "Show " + Math.min(PAGE, list.length - shown.length) + " more"), h("span", { class: "age" }, (list.length - shown.length) + " older")));
          g.append(h("button", { class: "row more navitem", type: "button", onclick: () => openHistory({ range: "all" }) }, h("span", { class: "grow" }, "Open History"), icon("right", 12, 2.5)));
        }
      }
      box.append(g);
    }
    if (!projectReady()) box.replaceChildren(h("div", { class: "gempty" }, S.project && S.project.dir ? "This project has no ledger yet." : "Open a project to see its units."));
    else if (S.loaded && !box.children.length) box.append(h("div", { class: "gempty" }, "No units yet. Describe work on Home and the lead will plan it."));
    if (focusId) { const r = box.querySelector(`[data-id="${CSS.escape(focusId)}"]`); if (r) r.focus({ preventScroll: true }); }
    for (const [id, v] of [["nav-home", "home"], ["nav-line", "line"], ["nav-history", "history"]]) {
      const on = S.route.view === v || (v === "line" && S.route.view === "stage");
      $(id).classList.toggle("selected", on);
      if (on) $(id).setAttribute("aria-current", "page"); else $(id).removeAttribute("aria-current");
    }
    const t = takt();
    fill($("nav-line-badge"), t ? ["Cycle ", taktLive()] : "");
    $("nav-line-badge").title = t ? "Cycle (takt) time of the current goal" : "";
    const gaps = S.factory && S.factory.toolroom ? S.factory.toolroom.gaps : 0;
    $("nav-tool-badge").textContent = gaps ? plural(gaps, "gap") : "";
    const branch = (S.factory && S.factory.branch) || "";
    $("new-work").disabled = !projectReady();
    const hasDir = S.project && S.project.dir;
    const pname = hasDir ? repoName() : "No project open";
    const pbranch = (S.project && S.project.branch) || branch;
    fill($("project-wrap"), updateNotice(), menuButton(h("button", { class: "row project", type: "button", "aria-label": "Project: " + pname + (pbranch ? " on " + pbranch : "") },
      h("span", { class: "grow ell" }, h("b", null, pname), pbranch && hasDir ? h("span", { class: "muted" }, " · " + pbranch) : null), icon("down", 14)), "up", () => {
      const items = [["Open project…", openProject]];
      const recent = recentOthers();
      if (recent.length) { items.push(["Switch to a recent project", null]); for (const d of recent) items.push([baseName(d) + "  ·  " + d, () => switchProject(d)]); }
      items.push(...updateMenu());
      if (projectReady()) items.push(["Repository status", () => openPalette(">status")], ["Recover report for " + (pbranch || "this branch"), () => openPalette(">recover")]);
      return items;
    }));
  }
  function unitRow(u, key) {
    const sel = /unit|diff/.test(S.route.view) && S.route.id === u.id;
    const st = unitState(u);
    const right = isLanded(u) || key === "earlier" ? h("span", { class: "age" }, hhmm(u.updatedAt)) : h("span", { class: "age" }, live(toMs(u.updatedAt), "ago"));
    return h("button", { class: "row navitem" + (sel ? " selected" : ""), type: "button", "data-id": u.id, "aria-current": sel ? "page" : null,
      title: titleOf(u) + "\n" + u.id + " · " + st.label + (u.model ? " · " + shortModel(u.model) : "") + (u.updatedAt ? " · " + fullTime(u.updatedAt) : ""), onclick: () => openUnit(u.id) },
      markFor(u), h("span", { class: "grow ell" }, titleOf(u)), isNew(u) ? h("span", { class: "newdot", title: "New activity", "aria-label": "new activity" }) : null, right);
  }

  // ------------------------------------------------------------------ menus
  let openMenu = null;
  function closeMenu() { if (openMenu) { const b = openMenu.previousSibling; openMenu.remove(); openMenu = null; if (b && b.setAttribute) b.setAttribute("aria-expanded", "false"); } }
  function menuButton(btn, dir, items) {
    const wrap = h("span", { class: "picker" }, btn);
    btn.setAttribute("aria-haspopup", "menu"); btn.setAttribute("aria-expanded", "false");
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (openMenu && openMenu.parentNode === wrap) { closeMenu(); return; }
      closeMenu();
      const m = h("div", { class: "menu " + dir, role: "menu" });
      for (const [label, fn, checked] of items()) {
        if (!fn) { m.append(h("div", { class: "menu-note", text: label })); continue; }
        m.append(h("button", { class: "row navitem", type: "button", role: checked === undefined ? "menuitem" : "menuitemradio", "aria-checked": checked === undefined ? null : String(!!checked),
          onclick: (ev) => { ev.stopPropagation(); closeMenu(); fn(); } }, checked ? icon("check", 14, 2.5) : null, h("span", { class: "grow", text: label })));
      }
      wrap.append(m); openMenu = m; btn.setAttribute("aria-expanded", "true");
      const first = m.querySelector("button"); if (first) first.focus();
    });
    return wrap;
  }
  function workerPicker(get, set, cls) {
    return menuButton(h("button", { class: "btn " + (cls || "sm"), type: "button", "aria-label": "Worker: " + workerLabel(get()) }, "Worker: " + workerLabel(get()), icon("down", 14)), "up",
      () => S.workers.map((w) => [workerLabel(w) + (w !== workerLabel(w) ? " (" + w + ")" : ""), () => { set(w); refreshView(); }, w === get()]));
  }

  // ------------------------------------------------------------------ composer
  function composer(opts) {
    const ta = h("textarea", { "aria-label": opts.label, placeholder: opts.placeholder, rows: 2 });
    if (opts.value) ta.value = opts.value;
    const grow = () => { ta.style.height = "auto"; ta.style.height = Math.min(220, ta.scrollHeight) + "px"; };
    ta.addEventListener("input", () => { grow(); if (opts.onInput) opts.onInput(ta.value); });
    const send = () => { const v = ta.value.trim(); if (!v) { ta.focus(); return; } ta.value = ""; grow(); if (opts.onInput) opts.onInput(""); opts.onSend(v); };
    ta.addEventListener("keydown", (e) => { if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(); } });
    const bar = h("div", { class: "bar" });
    if (opts.plus) bar.append(menuButton(h("button", { class: "btn sm plus", type: "button", "aria-label": "More options" }, icon("plus", 16)), "up", () => [
      ["New work", () => goHome(true)], ["Open The line", () => openLine()], ["Search everything (Ctrl+K)", () => openPalette()], ["Run a raw flywheel command (Advanced)", () => openPalette(">")]]));
    bar.append(workerPicker(opts.getWorker || (() => S.worker), opts.setWorker || ((w) => (S.worker = w))));
    if (opts.leadButton) bar.append(menuButton(h("button", { class: "btn sm", type: "button" }, "Lead: " + leadName(), icon("down", 14)), "up", () => [["Lead: " + leadName(), () => {}, true], ["Change staffing.lead in .flywheel/config.json", null]]));
    bar.append(h("span", { class: "hint" }, opts.hint || ""));
    bar.append(h("button", { class: "btn pri send", type: "button", "aria-label": "Send", title: "Send (Enter)", onclick: send }, icon("up", 18, 2.25)));
    return { box: h("div", { class: "composer" }, ta, bar), ta };
  }

  // ------------------------------------------------------------------ shared pieces
  function ioPane(label, text, opts = {}) {
    const s = text === undefined || text === null ? "" : typeof text === "string" ? text : JSON.stringify(text, null, 2);
    const emptyP = !s.trim();
    return h("div", { class: "io" + (opts.error ? " err" : "") },
      h("div", { class: "io-h" }, h("span", { class: "io-l" }, label), opts.note ? h("span", { class: "muted ell" }, opts.note) : null, opts.error ? h("span", { class: "io-tag" }, "error") : null,
        h("span", { class: "grow" }), emptyP ? null : h("button", { class: "iconbtn sm", type: "button", "aria-label": "Copy " + label.toLowerCase(), title: "Copy", onclick: () => copy(s) }, icon("copy", 14))),
      emptyP ? h("div", { class: "io-empty" }, opts.emptyText || "Nothing recorded.") : h("pre", { class: "io-pre", tabindex: "0" }, s));
  }
  const skeleton = (n = 3) => h("div", { class: "skel-stack", "aria-label": "Loading", role: "status" }, Array.from({ length: n }, (_, i) => h("div", { class: "skel", style: "width:" + [92, 74, 58, 80, 66][i % 5] + "%" })));
  function empty(iconName, title, text, action) {
    return h("div", { class: "empty" }, h("span", { class: "empty-i" }, icon(iconName, 22, 1.75)), h("b", null, title), text ? h("span", { class: "muted" }, text) : null,
      action ? h("button", { class: "btn sm", type: "button", onclick: action[1] }, action[0]) : null);
  }
  const rawEvent = (e) => ({ ts: e.ts, kind: e.kind, attempt: e.attempt, line: e.line, ...Object.fromEntries(Object.entries(e).filter(([k]) => !["ts", "kind", "attempt", "line", "i"].includes(k))) });
  function evRow(e) {
    const key = "ev:" + S.unitId + ":" + e.i; const open = S.open.has(key);
    return h("div", { class: "evwrap" },
      h("button", { class: "ev", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key), title: fullTime(e.ts) },
        h("span", { class: "ev-t" }, hhmm(e.ts)), h("span", { class: "ev-l" }, e.line), icon(open ? "down" : "right", 12, 2.5)),
      open ? h("div", { class: "xd" }, ioPane("Raw event", rawEvent(e))) : null);
  }
  // one plain line per phase; the chevron reveals the raw ledger rows
  function sysLine(key, text, events, opts = {}) {
    const open = S.open.has(key);
    return h("div", { class: "sys" + (opts.tone ? " " + opts.tone : "") },
      h("button", { class: "sys-b", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key, opts.crumb), title: open ? "Hide the ledger rows" : "Show the ledger rows" },
        opts.icon ? icon(opts.icon, 14, 2.5) : h("span", { class: "sys-dot", "aria-hidden": "true" }),
        h("span", { class: "grow" }, text), events && events.length ? h("span", { class: "sys-t" }, hhmm(events[events.length - 1].ts)) : null, icon(open ? "down" : "right", 12, 2.5)),
      open ? h("div", { class: "xd evlist" }, (events || []).map(evRow), opts.extra || null) : null);
  }
  function resultCard(r, key) {
    const ok = r.code === 0; const out = String(r.output || "").trim(); const argv = Array.isArray(r.argv) ? r.argv.join(" ") : "";
    const k = "res:" + (key || r.at || r.label); const open = !S.open.has(k + ":closed");
    return h("div", { class: "result" + (r.bare ? " bare" : "") },
      h("button", { class: "rh mono", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k + ":closed") },
        h("span", { class: ok ? "ok-text" : "bad-text" }, ok ? "✓" : "✕"), h("span", { class: "grow ell", title: argv }, argv || r.label || ""),
        h("span", { class: ok ? "ok-text" : "bad-text" }, "exit " + r.code), h("span", { class: "muted" }, r.millis !== undefined ? secs(r.millis) : ""), icon(open ? "down" : "right", 12, 2.5)),
      open ? h("div", { class: "xd" }, ioPane("Input", argv), ioPane("Output", out.length > 40000 ? out.slice(-40000) : out, { error: !ok, emptyText: "The command printed nothing." })) : null);
  }
  function statusPill(u) { const s = unitState(u); return h("span", { class: "spill " + s.tone }, s.label); }

  // ------------------------------------------------------------------ Home
  let homeDraft = "";
  function liveIdeas() {
    const ideas = [];
    const stopped = S.units.filter((u) => STOPPED.has(u.status) && groupOf(u) === "needs-you");
    for (const u of stopped.slice(0, 2)) ideas.push("Why did " + titleOf(u) + " stop?");
    const needs = S.units.filter((u) => u.status === "finished");
    if (needs.length > 1) ideas.push("Which of the " + needs.length + " finished units should I review first?");
    else if (needs.length === 1) ideas.push("Summarise what " + titleOf(needs[0]) + " changed");
    const back = S.units.filter((u) => u.status === "needs-correction");
    if (back.length) ideas.push("Help me write the fix note for " + titleOf(back[0]));
    if (landedToday().length) ideas.push("Summarise what landed today");
    if (stoppedList().length > stopped.length) ideas.push("Which units are over their stage budget, and why?");
    return ideas.slice(0, 4);
  }
  function drawHome() {
    const c = stageCounts();
    const out = (S.factory && S.factory.output) || {};
    const comp = composer({ label: "Describe new work", placeholder: "Describe the work, e.g. add a dark mode to settings that follows the OS", value: homeDraft, leadButton: true, onInput: (v) => (homeDraft = v), onSend: (t) => askNew(t) });
    const ideas = S.loaded ? liveIdeas() : [];
    const oldest = (ws) => { const here = unitsIn(ws); if (!here.length) return "none waiting"; const since = Math.min(...here.map((f) => stageSince(f.task))); return ["oldest ", live(since, "ago")]; };
    const lt = landedToday();
    const spark = sparkline(7);
    const tile = (label, n, sub, ws, extra) => h("button", { class: "stat", type: "button", title: "Open the " + ws + " stage", onclick: () => openStage(ws) },
      h("div", { class: "l" }, label), h("div", { class: "v num" }, S.factory ? String(n) : "–"), h("div", { class: "s" }, sub), extra || null);
    const lines = ((S.factory && S.factory.lines) || []).filter((l) => l.name !== "default");
    const fpPass = out.finished ? Math.round((out.first_pass_rate || 0) * out.finished) : 0;
    const fig = (text, fn, title) => h("button", { class: "fig", type: "button", onclick: fn, title }, text);
    const needUnits = S.units.filter((u) => groupOf(u) === "needs-you").slice(0, 4);
    const recent = S.units.filter(isLanded).sort((a, b) => String(b.updatedAt).localeCompare(String(a.updatedAt))).slice(0, 5);
    return h("div", { class: "home scroller" },
      h("div", { class: "hero" }, h("h1", null, "What should the factory build?"), h("p", null, "Describe the work. The lead plans units, you approve, workers build, flywheel measures.")),
      comp.box,
      ideas.length ? h("div", { class: "chips" }, ideas.map((idea) => h("button", { class: "chip", type: "button", onclick: () => { comp.ta.value = idea; homeDraft = idea; comp.ta.focus(); } }, idea))) : null,
      S.loaded && !S.units.length ? h("ol", { class: "firstrun" },
        h("li", null, h("b", null, "1 Describe"), h("span", null, "Say what you want built, in plain words.")),
        h("li", null, h("b", null, "2 Approve"), h("span", null, "The lead proposes units with checks; you approve each.")),
        h("li", null, h("b", null, "3 Judge"), h("span", null, "Workers build, flywheel measures, you accept and land.")),
        h("button", { class: "btn sm", type: "button", onclick: () => { comp.ta.value = "Add a dark mode to settings that follows the OS"; comp.ta.focus(); } }, "Try a sample request")) : null,
      h("section", { class: "today", "aria-label": "Factory today" },
        h("div", { class: "sect-h" }, h("h2", null, "Factory today"), h("button", { class: "linkbtn", type: "button", onclick: () => openHistory({ range: "7d" }) }, "See history", icon("right", 12, 2.5))),
        S.factory ? h("div", { class: "stats" },
          tile("Planning", c.Planning, oldest("Planning"), "Planning"),
          tile("Build", c.Build, oldest("Build"), "Build"),
          tile("QC", c.QC, oldest("QC"), "QC"),
          tile("Delivered", lt.length, "today", "Delivery", spark)) : h("div", { class: "stats" }, [1, 2, 3, 4].map(() => h("div", { class: "stat skel-card" }))),
        h("div", { class: "figs" },
          fig(["First-pass yield ", h("b", { class: "num" }, out.finished ? Math.round((out.first_pass_rate || 0) * 100) + "%" : "–"), out.finished ? " (" + fpPass + " of " + out.finished + ")" : ""], () => openLine({ focus: "shop:Control room" }), "Units that passed on their first attempt"),
          fig([h("b", { class: "num" }, out.rework !== undefined ? out.rework.toFixed(2) : "–"), " reworks per unit"], () => openLine({ focus: "shop:Control room" }), "Average number of send-backs per finished unit"),
          fig([h("b", { class: "num" }, money(out.cost_today !== undefined ? out.cost_today : out.cost)), out.cost_today !== undefined ? " spent today" : " spent"], () => openLine({ focus: "shop:Control room" }), "Worker cost from flywheel cost"),
          fig(["Workers busy: ", lines.map((l) => workerLabel(l.name).replace(/ V\d.*| \d\.\d/, "") + " " + (l.busy || 0) + " of " + l.max_parallel).join(", ") || "–"], () => openLine({ focus: "shop:Tool room" }), "Open the worker lines"))),
      needUnits.length ? h("section", { class: "today", "aria-label": "Needs you" }, h("div", { class: "sect-h" }, h("h2", null, "Needs you"), h("span", { class: "count" }, String(S.units.filter((u) => groupOf(u) === "needs-you").length))),
        h("div", { class: "ncards" }, needUnits.map(needCard))) : null,
      recent.length ? h("section", { class: "today", "aria-label": "Recently landed" }, h("div", { class: "sect-h" }, h("h2", null, "Recently landed"), h("button", { class: "linkbtn", type: "button", onclick: () => openHistory({ outcome: "landed", range: "7d" }) }, "All landed", icon("right", 12, 2.5))),
        h("div", { class: "hlist" }, recent.map((u) => h("button", { class: "hrow compact navitem", type: "button", onclick: () => openUnit(u.id), title: u.id },
          markFor(u), h("span", { class: "ell" }, titleOf(u)), h("span", { class: "muted ell" }, u.id), h("span", { class: "muted num" }, money(u.cost)), h("span", { class: "muted num" }, dayKey(u.updatedAt) === dayKey(S.now) ? hhmm(u.updatedAt) : dayLabel(u.updatedAt)))))) : null);
  }
  function sparkline(days) {
    const counts = Array.from({ length: days }, (_, i) => { const end = midnight() - (days - 2 - i) * 86400000, start = end - 86400000; return S.units.filter((u) => isLanded(u) && toMs(u.updatedAt) >= start && toMs(u.updatedAt) < end).length; });
    const max = Math.max(1, ...counts), w = 64, hgt = 24;
    const pts = counts.map((n, i) => (i * (w / (days - 1))).toFixed(1) + "," + (hgt - 2 - (n / max) * (hgt - 4)).toFixed(1)).join(" ");
    const e = h("span", { class: "spark", role: "img", "aria-label": "Landed per day, last " + days + " days: " + counts.join(", ") });
    e.innerHTML = `<svg width="${w}" height="${hgt}" viewBox="0 0 ${w} ${hgt}" aria-hidden="true"><polyline points="${pts}" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round"/></svg>`;
    return e;
  }
  function needCard(lu) {
    const u = peek(lu.id); const st = unitState(lu);
    let ready = false, fin = null, sum = "";
    if (u) { const seg = segFor(u, latestAttempt(u)); fin = finishedOf(seg); ready = verdictReady(u, seg) && lu.status === "finished"; sum = checkSummary(u, seg).text; }
    const fail = startFailure(fin);
    const checksFailed = u && checkFailures(u, segFor(u, latestAttempt(u))).length;
    return h("div", { class: "ncard" + (st.tone === "bad" ? " bad" : "") },
      h("button", { class: "ncard-h", type: "button", onclick: () => openUnit(lu.id), title: lu.id },
        h("span", { class: "top" }, markFor(lu), h("b", { class: "ell" }, titleOf(lu))),
        h("span", { class: "muted" }, [fail ? failureTitle(fail) : checksFailed ? "Checks failed" : st.label, sum, money(lu.cost)].filter(Boolean).join(" · "))),
      h("div", { class: "acts-row" },
        ready ? h("button", { class: "btn pri sm", type: "button", onclick: () => act("accept", lu.id, "") }, "Accept") : null,
        fail || st.tone === "bad" ? h("button", { class: "btn sm", type: "button", onclick: () => act("dispatch", lu.id, workerFor(lu.id)) }, "Dispatch again") : null,
        h("button", { class: "btn sm", type: "button", onclick: () => openDiff(lu.id) }, "View diff"),
        h("button", { class: "btn sm ghost", type: "button", onclick: () => openUnit(lu.id) }, "Open")));
  }

  // ------------------------------------------------------------------ drafts (Home → Ask)
  async function askNew(text) {
    const d = { id: "d" + Date.now(), title: clip(text, 44), items: [], ui: {} };
    S.drafts.unshift(d); homeDraft = "";
    go({ view: "draft", id: d.id });
    await ask(d, text);
  }
  async function ask(target, text, prefix) {
    const msg = { kind: "ask", text, sent: prefix ? prefix + text : text, at: Date.now(), pending: true, key: "ask" + Date.now() };
    target.items.push(msg); rerenderConvo(true);
    try { const r = await call("Ask", msg.sent); msg.raw = r; msg.reply = (r && r.text) || ""; msg.briefs = ((r && r.briefs) || []).map((b) => ({ ...b, state: "proposed" })); msg.replyAt = Date.now(); }
    catch (e) { msg.failed = errText(e); }
    msg.pending = false; rerenderConvo(true);
  }
  function drawDraft() {
    const d = S.drafts.find((x) => x.id === S.route.id);
    if (!d) return drawHome();
    const comp = composer({ label: "Message the lead", placeholder: "Reply to the lead, or describe more work…", plus: true, hint: "The lead answers; nothing lands without your OK.", onSend: (t) => ask(d, t) });
    return h("div", { class: "pane" }, crumbs([["Home", () => goHome()], ["Draft · " + d.title, null]]),
      h("header", { class: "chead" }, h("div", { class: "ttl" }, h("h1", null, d.title), h("div", { class: "meta" }, "Draft · the lead proposes units, you approve each one"))),
      convoBox(h("div", { class: "col" }, d.items.map((it) => askItem(it, d)))), h("div", { class: "composer-wrap" }, comp.box));
  }
  function convoBox(col) {
    const c = h("div", { class: "convo scroller", id: "convo" }, col);
    const jump = h("button", { class: "jump", id: "jump", type: "button", hidden: true, onclick: () => toBottom() }, icon("down", 14, 2.5), "Jump to latest");
    c.addEventListener("scroll", () => { c.classList.toggle("scrolled", c.scrollTop > 4); updateJump(); }, { passive: true });
    return h("div", { class: "convo-wrap" }, c, jump);
  }
  // the conversation's scroll: pinned (within 40px of the end) stays pinned; otherwise the row at the top stays put
  let convoPinned = true;
  const distEnd = (c) => c.scrollHeight - c.scrollTop - c.clientHeight;
  function convoState() {
    const c = $("convo"); if (!c) return null;
    const pinned = distEnd(c) <= 40; convoPinned = pinned;
    let anchor = null;
    if (!pinned) {
      const top = c.getBoundingClientRect().top;
      for (const el of c.querySelectorAll("[data-key]")) { const r = el.getBoundingClientRect(); if (r.height && r.bottom > top) { anchor = { key: el.dataset.key, off: r.top - top }; break; } }
    }
    return { pinned, top: c.scrollTop, anchor };
  }
  function restoreConvo(st) {
    const c = $("convo"); if (!c || !st) return;
    let set = -1;
    const apply = () => {
      if (set >= 0 && Math.abs(c.scrollTop - set) > 1) return; // the owner scrolled meanwhile
      if (st.pinned) c.scrollTop = c.scrollHeight;
      else {
        c.scrollTop = st.top;
        const el = st.anchor && c.querySelector(`[data-key="${CSS.escape(st.anchor.key)}"]`);
        if (el) { const d = el.getBoundingClientRect().top - c.getBoundingClientRect().top - st.anchor.off; if (Math.abs(d) > 1) c.scrollTop += d; }
      }
      set = c.scrollTop; convoPinned = distEnd(c) <= 40; updateJump();
    };
    apply(); requestAnimationFrame(apply);
  }
  function updateJump() { const c = $("convo"), j = $("jump"); if (c && j) j.hidden = distEnd(c) <= c.clientHeight; }
  function askItem(it, owner) {
    if (it.kind === "result") return resultCard(it);
    if (it.kind === "started") return sysLine("st:" + it.at, "Started on " + workerLabel(it.worker) + " · following the unit", [], { icon: "bolt" });
    const body = h("div", { class: "mbody" }, h("div", { class: "who" }, h("b", null, "Lead"), " ", h("span", { class: "t", title: fullTime(it.replyAt || it.at) }, "· " + hhmm(it.replyAt || it.at))));
    if (it.pending) body.append(h("span", { class: "typing", role: "status", "aria-label": "The lead is thinking" }, h("i"), h("i"), h("i")));
    else if (it.failed) body.append(h("div", { class: "inline-err" }, icon("alert", 14), "The lead did not answer: " + it.failed));
    else {
      if (it.reply) body.append(md(it.reply));
      if (it.briefs && it.briefs.length) {
        body.append(h("div", { class: "cards" + (it.briefs.length === 1 ? " one" : "") }, it.briefs.map((b) => briefCard(b, owner))));
        const done = it.briefs.filter((b) => b.approvedAt);
        if (done.length) {
          const n = done.length, all = it.briefs.length;
          const which = n < all ? n + " of " + all : all === 1 ? "it" : all === 2 ? "both" : "all " + all;
          body.append(h("button", { class: "note linkish", type: "button", onclick: () => openUnit(done[0].id) }, "You approved " + which + " · " + hhmm(done[0].approvedAt)));
        }
      }
    }
    if (!it.pending) {
      const k = "io:" + it.key; const open = S.open.has(k);
      body.append(h("button", { class: "ioswitch", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k) }, icon(open ? "down" : "right", 12, 2.5), "What went in and what came out"));
      if (open) body.append(h("div", { class: "xd" }, ioPane("Sent to the lead", it.sent), ioPane("Lead's answer", it.raw !== undefined ? it.raw : it.failed, { error: !!it.failed })));
    }
    return [h("div", { class: "bubble" }, it.text), h("div", { class: "msg" }, h("div", { class: "avatar lead", "aria-hidden": "true" }, "L"), body)];
  }
  function briefParse(body) {
    const head = {}; const gates = []; const lines = String(body || "").replace(/\r\n?/g, "\n").split("\n");
    let i = 0;
    for (; i < lines.length && lines[i].trim(); i++) { const m = lines[i].match(/^([a-z][\w-]*):\s*(.*)$/i); if (!m) break; if (m[1].toLowerCase() === "gate") gates.push(m[2]); else head[m[1].toLowerCase()] = m[2]; }
    const owns = (head.owns || "").split(",").map((s) => s.trim().replace(/\s*\(new\)$/, "")).filter(Boolean);
    return { head, owns, gates, body: lines.slice(i).join("\n").trim() };
  }
  // a plan card's status follows Units() once the unit exists; before that it is the draft's own state
  function briefCard(b, owner) {
    const p = briefParse(b.body);
    const lu = unitById(b.id);
    let st;
    if (lu && b.state !== "approving") { const s = unitState(lu); st = [s.label, s.tone]; }
    else st = { proposed: ["Proposed", "queued"], approving: ["Planning…", "queued"], planned: ["Planned", "ok"], dispatching: ["Starting…", "run"], waits: ["Waits on " + (b.waits || "another unit"), "queued"] }[b.state] || [b.state, "queued"];
    const k = "brief:" + b.id + ":" + (b.title || ""); const open = S.open.has(k);
    const card = h("div", { class: "ucard" },
      h("button", { class: "ucard-h", type: "button", "data-key": k, "aria-expanded": lu ? null : String(open), title: lu ? "Open " + b.id : "Show the brief",
        onclick: () => (lu && !(S.route.view === "unit" && S.route.id === b.id) ? openUnit(b.id) : lu ? showInspector("brief") : toggle(k)) },
        h("span", { class: "top" }, h("b", { class: "ell" }, b.title || p.head.title || b.id), h("span", { class: "spill " + st[1] }, st[0])),
        h("span", { class: "mono muted ell", title: p.owns.join(", ") }, b.id + " · " + plural(p.gates.length, "check"))));
    if (open && !lu && !b.editing) card.append(h("div", { class: "xd" }, ioPane("Brief", b.body || ""), b.result ? ioPane("Approve result", (b.result.argv || []).join(" ") + "\n\n" + (b.result.output || ""), { error: b.result.code !== 0 }) : null));
    if (b.editing) { const ta = h("textarea", { class: "body", "aria-label": "Brief for " + b.id, spellcheck: "false" }); ta.value = b.body || ""; ta.addEventListener("input", () => (b.body = ta.value)); card.append(ta); }
    if (b.error) card.append(h("div", { class: "inline-err", role: "alert" }, icon("alert", 14), "Not planned: " + b.error));
    if (b.renaming && b.state === "proposed") {
      const inp = h("input", { class: "field mono", "aria-label": "Unit id for this brief", value: b.id, spellcheck: "false" });
      inp.addEventListener("input", () => { b.id = inp.value.trim().replace(/[^A-Za-z0-9._-]+/g, "-"); });
      card.append(h("label", { class: "note" }, "Rename the unit, then approve again"), inp);
    }
    const acts = h("div", { class: "cardacts" });
    if (!lu && b.state === "proposed") acts.append(h("button", { class: "btn pri sm", type: "button", onclick: () => approve(b, owner) }, "Approve"),
      h("button", { class: "btn sm", type: "button", "aria-expanded": String(!!b.editing), onclick: () => { b.editing = !b.editing; refreshView(); } }, b.editing ? "Done editing" : "Edit brief"));
    else if (lu && lu.status === "planned") acts.append(h("button", { class: "btn pri sm", type: "button", onclick: () => dispatch(b.id, workerFor(b.id), b) }, "Dispatch to " + workerLabel(workerFor(b.id))),
      h("button", { class: "btn sm", type: "button", onclick: () => openUnit(b.id) }, "Open"));
    else if (lu) acts.append(h("button", { class: "btn sm", type: "button", onclick: () => openUnit(b.id) }, "Open the conversation"));
    if (acts.children.length && !(S.route.view === "unit" && b.id === S.route.id)) card.append(acts);
    return card;
  }
  async function approve(b, owner) {
    b.state = "approving"; b.editing = false; b.error = ""; refreshView();
    let r;
    try { r = await call("Approve", b.id, b.body || ""); } catch (e) { b.error = errText(e); }
    b.result = r;
    if (r && r.code === 0) {
      b.state = "planned"; b.approvedAt = Date.now(); b.renaming = false;
      local(b.id).origin = owner.items.find((i) => i.kind === "ask" && (i.briefs || []).includes(b));
      toast("Planned " + (b.title || b.id), "", ["Open", () => openUnit(b.id)]);
      await refresh();
    } else { if (r && !b.error) b.error = String(r.output || "").trim().split("\n").pop() || "exit " + r.code; b.state = "proposed"; b.renaming = true; }
    rerenderConvo(true);
  }
  async function dispatch(id, worker, b) { if (b) { b.state = "dispatching"; refreshView(); } await act("dispatch", id, worker || ""); if (b) { b.state = "planned"; rerenderConvo(true); } }

  // ------------------------------------------------------------------ actions
  async function act(action, id, arg, owner) {
    const label = titleOf(unitById(id)) || id;
    const r = await safe(action + " " + id, () => call("Act", action, id, arg || ""));
    const L = owner || local(id);
    const triage = action === "land" && r && r.code !== 0 && /T9/.test(String(r.output || "")) && /untriaged/.test(String(r.output || ""));
    if (r && action === "dispatch") {
      // a background start: no exit code to show; the unit's real state follows from Units()
      if (r.code === 0) { L.items.push({ kind: "started", worker: arg, at: Date.now() }); toast("Started " + label + " on " + workerLabel(arg), "", S.route.id === id ? null : ["Open", () => openUnit(id)]); }
      else { L.items.push({ kind: "result", label: action + " " + id, ...r, at: Date.now() }); banner("Dispatch " + id + " did not start: " + (String(r.output || "").trim().split("\n").pop() || "exit " + r.code)); }
    } else if (r && action === "triage") {
      // the triage form removes the signal and toasts on success; a failure is just a banner
      if (r.code !== 0) banner("Recording the learning failed: " + String(r.output || "").trim().split("\n").pop());
    } else if (r && !triage) {
      L.items.push({ kind: "result", label: action + " " + id, ...r, at: Date.now() });
      if (r.code !== 0) banner(action + " " + id + " exited " + r.code + (r.output ? ": " + String(r.output).trim().split("\n").pop() : ""));
      else if (action === "land") toast(landedText(id), "", S.route.id === id ? null : ["Open", () => openUnit(id)]);
      else if (action === "accept") { L.ui.justAccepted = Date.now(); toast("Accepted " + label + " · land when you are ready"); }
      else toast({ validate: "Measured the checks of ", sendBack: "Sent back ", accept: "Accepted " }[action] + label);
    } else if (triage) {
      // land refused on untriaged signals (T9): list them and ask for a learning or a reason
      L.ui.landTriage = triageSignals(String(r.output || ""));
      refreshView();
    }
    // the service drops its cache on writes: read the new state now, not at the next poll
    await refresh();
    if (/unit|diff/.test(S.route.view) && S.route.id === id) await loadUnit();
    return r;
  }
  function landedText(id) {
    const u = S.unit && S.unit.task === id ? S.unit : null;
    if (!u) return "Landed " + (titleOf(unitById(id)) || id);
    const p = (u.timeline || []).find((e) => e.kind === "planned"); const n = (u.attempts || []).length;
    const dur = p ? (S.now - toMs(p.ts)) / 1000 : null;
    const durText = dur === null ? "" : dur < 3600 ? Math.round(dur / 60) + "m" : (dur / 3600).toFixed(1) + "h";
    return "Landed " + titleOf(u) + (durText ? " in " + durText : "") + " · " + money(u.cost) + " · " + (n <= 1 ? "first try" : n + " attempts");
  }

  // ------------------------------------------------------------------ unit conversation
  // a cheap signature: the ledger rows and the figures the page shows; updated_at when the service sends it
  function unitSig(u) {
    if (!u) return "";
    const tl = u.timeline || [];
    return JSON.stringify([u.updated_at || "", u.status, tl.length, tl.length ? tl[tl.length - 1] : null, (u.attempts || []).length, u.cost, u.steps, u.commit, u.tree, (u.files || []).length, (u.brief_text || "").length]);
  }
  async function loadUnit() {
    const id = S.unitId; if (!id) return;
    let u;
    try { u = await call("Unit", id); } catch (e) {
      if (S.unitId !== id) return;
      const was = S.unitErr; S.unitErr = errText(e);
      console.error("flywheel: Unit(" + id + ")", e);
      if (!S.unit || was !== S.unitErr) refreshView(); // a stale page says so instead of looking current
      return;
    }
    if (!u || S.unitId !== id) return;
    const changed = unitSig(u) !== unitSig(S.unit) || !!S.unitErr;
    S.unit = u; S.unitErr = "";
    const a = selAttempt(); if (a) loadTurns(id, a);
    if (changed && /unit|diff/.test(S.route.view)) refreshView();
  }
  function toBottom() { if ($("convo")) { restoreConvo({ pinned: true }); convoPinned = true; } }
  async function loadTurns(id, attempt) {
    const key = id + "/" + attempt;
    const t = (S.turns[key] = S.turns[key] || { list: [], offset: 0, loaded: false, busy: false });
    if (t.busy) return;
    t.busy = true;
    try {
      const r = await call("Turns", id, attempt, t.offset);
      if (r && Array.isArray(r.turns)) {
        if (r.turns.length) t.list.push(...r.turns);
        if (r.offset !== undefined) t.offset = r.offset;
        const was = t.loaded; t.loaded = true; t.error = "";
        if (r.turns.length || !was) { if (S.route.view === "unit" && S.unitId === id && selAttempt() === attempt) refreshConvoOnly(); else if (S.route.view === "stage") refreshView(); }
      }
    } catch (e) { t.loaded = true; t.error = errText(e); refreshConvoOnly(); }
    finally { t.busy = false; }
  }
  function refreshConvoOnly() {
    const ae = document.activeElement; const convo = $("convo");
    if (!convo || S.route.view !== "unit") return;
    if (ae && /TEXTAREA|INPUT/.test(ae.tagName) && convo.contains(ae)) return;
    const st = convoState();
    const k = ae && ae.dataset ? ae.dataset.key : null;
    fill(convo, h("div", { class: "col" }, guardAll("conversation", { unit: S.route.id }, () => unitItems())));
    restoreConvo(st);
    if (k) { const e = convo.querySelector(`[data-key="${CSS.escape(k)}"]`); if (e) e.focus({ preventScroll: true }); }
  }
  function rerenderConvo(stick) {
    if (S.route.view === "draft") {
      const convo = $("convo"); const d = S.drafts.find((x) => x.id === S.route.id);
      if (!convo || !d) return;
      const st = convoState();
      fill(convo, h("div", { class: "col" }, d.items.map((it) => askItem(it, d))));
      restoreConvo(stick ? { pinned: true } : st);
      drawSidebar();
    } else if (S.route.view === "unit") { refreshConvoOnly(); if (stick) toBottom(); }
  }
  function drawUnit() {
    const r = S.route; const id = r.id; const lu = unitById(id) || {}; const u = S.unit;
    const a = selAttempt(); const st = unitState(u ? { status: lu.status || u.status } : lu);
    const title = titleOf(u) || titleOf(lu) || id;
    const head = h("header", { class: "chead" },
      h("div", { class: "ttl" }, h("h1", { title }, title),
        h("div", { class: "meta" }, h("span", { class: "mono" }, id), " · ", h("span", { class: "st-" + st.tone }, st.label), lu.model ? " · " + shortModel(lu.model) : "", " · ", h("span", { class: "num" }, money(u ? u.cost : lu.cost)))),
      u && (u.attempts || []).length > 1 ? h("div", { class: "seg", role: "group", "aria-label": "Attempt" }, u.attempts.map((x) =>
        h("button", { class: "seg-b", type: "button", "aria-pressed": String(x === a), title: x, onclick: () => { go({ ...r, attempt: x, focus: undefined, focusLabel: undefined }, { replace: true }); loadTurns(id, x); } }, attLabel(x)))) : null,
      h("span", { class: "acts" },
        h("button", { class: "iconbtn lg", type: "button", "aria-pressed": String(inspVisible()), "aria-label": "Brief and files panel", title: "Brief and files", onclick: () => { S.inspOpen = !inspVisible(); refreshView(); } }, icon("panel", 18)),
        menuButton(h("button", { class: "iconbtn lg", type: "button", "aria-label": "More actions", title: "More actions" }, icon("more", 18, 2.5)), "down", () => {
          const items = [];
          if (!READONLY.has(lu.status)) items.push(["Measure the checks again", () => act("validate", id, "")]);
          items.push(["View the changes", () => openDiff(id)]);
          const ws = stageOfStation(stationOf(id)); if (ws) items.push(["Open the " + ws + " stage", () => openStage(ws)]);
          items.push(["Copy the unit id", () => copy(id)], ["Run a raw command (Advanced)", () => openPalette(">explain " + id)]);
          return items;
        })));
    const comp = composer({ label: "Message the lead", placeholder: "Reply to the lead about " + title + "…", plus: true, hint: "The lead answers; nothing lands without your OK.",
      getWorker: () => workerFor(id), setWorker: (w) => (S.unitWorker[id] = w),
      value: local(id).ui.composer || "", onInput: (v) => (local(id).ui.composer = v), onSend: (t) => ask(local(id), t, "About unit " + id + ": ") });
    return h("div", { class: "pane" }, crumbs(unitCrumbs(r, r.focusLabel ? [[r.focusLabel, null]] : [])), head, stepper(id, u, lu), convoBox(h("div", { class: "col" }, guardAll("conversation", { unit: id }, () => unitItems()))), h("div", { class: "composer-wrap" }, comp.box));
  }
  function stepper(id, u, lu) {
    const st = stationOf(id);
    const order = [["Intake", "Intake"], ["Planning", "Planning"], ["Design ∥ Test design", "Design"], ["Build", "Build"], ["QC", "QC"], ["Delivery", "Delivery"]];
    const dropped = DROPPED.has(lu.status);
    const nowName = st === "landed" || READONLY.has(lu.status) ? null : st === "queue" ? "Build" : stageOfStation(st) || "QC";
    const nowIdx = dropped ? order.findIndex((o) => o[1] === "QC") : nowName ? order.findIndex((o) => o[1] === nowName) : order.length;
    const kids = [];
    order.forEach(([label, ws], i) => {
      if (i) kids.push(h("span", { class: "sep", "aria-hidden": "true" }, "›"));
      let text = [label]; let cls = "step-b";
      if (i < nowIdx) { text = ["✓ " + label]; cls += " done"; }
      else if (i === nowIdx && dropped) { text = ["✕ " + label + " · " + unitState(lu).label]; cls += " stopped"; }
      else if (i === nowIdx) {
        cls += " now"; text = ["● " + label];
        if (ws === "Build" && st === "queue") text.push(" · queued");
        else { const late = elapsedIn(id) > budget(ws); if (late) cls += " late"; text.push(" ", live(stageSince(id), "late", budget(ws))); }
      }
      kids.push(h("button", { class: cls, type: "button", title: "Open the " + ws + " stage", onclick: () => openStage(ws) }, text));
    });
    const tk = takt();
    if (tk) kids.push(h("button", { class: "step-b takt", type: "button", onclick: () => openLine(), title: "Cycle (takt): time used of the goal's budget" }, "Cycle ", taktLive(), " of " + mmss(tk.budget)));
    return h("nav", { class: "stepper", "aria-label": "Stages for this unit" }, kids);
  }
  function unitItems() {
    const id = S.route.id; const u = S.unit; const lu = unitById(id) || {}; const L = local(id);
    const items = [];
    if (L.origin) items.push(askItem(L.origin, L));
    if (!u) {
      if (S.unitErr) items.push(empty("alert", "Could not read " + id, S.unitErr, ["Try again", () => loadUnit()]));
      else items.push(h("div", { class: "msg" }, h("div", { class: "avatar lead skel-avatar" }), h("div", { class: "mbody" }, skeleton(4))));
      return items;
    }
    const ro = READONLY.has(lu.status || u.status);
    const segs = segments(u); const plan = segs[0];
    if (S.unitErr) items.push(h("div", { class: "inline-err" }, icon("alert", 14), h("span", { class: "grow" }, "This page may be out of date: could not read " + id + " again: " + S.unitErr),
      h("button", { class: "linkbtn", type: "button", onclick: () => loadUnit() }, "Try again")));
    const probes = plan.events.filter((e) => e.kind === "gate_probed");
    if (!L.origin) items.push(h("div", { class: "msg" }, h("div", { class: "avatar lead", "aria-hidden": "true" }, "L"),
      h("div", { class: "mbody" }, h("div", { class: "who" }, h("b", null, "Lead"), " ", h("span", { class: "t" }, plan.events[0] ? "· " + hhmm(plan.events[0].ts) : "")),
        md("I planned **" + titleOf(u) + "**. The brief names the files it owns and " + plural((u.gates || []).length, "check") + " that flywheel measures, not the worker."),
        h("div", { class: "cards one" }, h("button", { class: "ucard ucard-h", type: "button", onclick: () => showInspector("brief"), title: "Show the brief" },
          h("span", { class: "top" }, h("b", { class: "ell" }, titleOf(u)), statusPill(lu.status ? lu : u)),
          h("span", { class: "mono muted ell", title: (u.owns || []).join(", ") }, id + " · " + plural((u.owns || []).length, "file") + " · " + plural((u.gates || []).length, "check")))))));
    items.push(sysLine("plan:" + id, "Planned by " + (u.planner || "lead") + (probes.length ? " · " + plural(probes.length, "check") + " tried on the base tree" + (probes.some((p) => /fail/.test(p.line)) ? ", " + probes.filter((p) => /fail/.test(p.line)).length + " fail there first" : "") : ""), plan.events));
    if (!ro && lu.status === "planned" && !(u.attempts || []).length) items.push(dispatchPanel(id, "Ready to build.", titleOf(u) + " is planned. A worker builds it in its own tree.", false));
    const a = selAttempt();
    if (a) items.push(...guardAll("attempt " + a, segFor(u, a), () => attemptItems(u, lu, segFor(u, a), a === latestAttempt(u) && !ro)));
    if (a === latestAttempt(u)) for (const it of L.items) items.push(guard(it.kind || "item", it, () => askItem(it, L)));
    return items;
  }
  function dispatchPanel(id, head, text, bad, note) {
    return h("div", { class: "panel verdict" + (bad ? " bad" : "") },
      h("div", null, h("b", null, head), " " + text),
      note ? h("pre", { class: "note-raw" }, note) : null,
      h("div", { class: "acts-row" },
        h("button", { class: "btn pri", type: "button", onclick: () => act("dispatch", id, workerFor(id)) }, (bad ? "Dispatch again to " : "Dispatch to ") + workerLabel(workerFor(id))),
        workerPicker(() => workerFor(id), (w) => (S.unitWorker[id] = w), ""),
        bad ? h("button", { class: "btn", type: "button", onclick: () => { local(id).ui.composer = "Why did " + titleOf(S.unit || unitById(id)) + " stop, and what should I change before dispatching again?"; refreshView(); const t = document.querySelector(".composer textarea"); if (t) t.focus(); } }, "Ask the lead") : null));
  }
  const failureTitle = (kind) => ({ "start-failed": "The worker did not start", silent: "The worker went silent", stalled: "The worker stalled" }[kind] || "The worker stopped");
  function attemptItems(u, lu, seg, actionable) {
    const id = u.task; const a = seg.attempt; const out = [];
    const fin = finishedOf(seg); const fail = startFailure(fin);
    const live0 = actionable && isRunning(lu) && !fin;
    const disp = seg.events.filter((e) => ["dispatched", "started", "worker_plan", "dispatch_refused", "report"].includes(e.kind));
    const dm = disp[0] && String(disp[0].line).match(/to (\S+) (\S+)/);
    out.push(sysLine("disp:" + id + ":" + a, attLabel(a) + " sent to " + (dm ? shortModel(dm[2]) : "a worker") + (disp.some((e) => e.kind === "started") ? " · session started" : ""), disp, { crumb: attLabel(a) }));
    if (!fail) out.push(guard("worker turns " + a, { attempt: a }, () => workerMessage(u, lu, seg, fin, live0)));
    if (fin) out.push(guard("finish " + a, fin.e, () => {
      const raw = seg.events.filter((e) => e.kind === "finished");
      const out = [];
      const finTurn = mergedTurns(id, a).filter((t) => t.kind === "finish" && !reasonOnly(t)).slice(-1);
      if (fail) out.push(h("div", { class: "panel verdict bad" }, h("div", null, h("b", null, failureTitle(fail) + ".")),
        h("pre", { class: "note-raw" }, fin.note || fin.e.line),
        actionable ? h("div", { class: "acts-row" },
          h("button", { class: "btn pri", type: "button", onclick: () => act("dispatch", id, workerFor(id)) }, "Dispatch again to " + workerLabel(workerFor(id))),
          workerPicker(() => workerFor(id), (w) => (S.unitWorker[id] = w), ""),
          h("button", { class: "btn", type: "button", onclick: () => { local(id).ui.composer = "Why did " + titleOf(u) + " fail to start, and what should I change before dispatching again?"; refreshView(); const t = document.querySelector(".composer textarea"); if (t) t.focus(); } }, "Ask the lead")) : null,
        sysLine("fin:" + id + ":" + a, "Ledger row", raw)));
      else out.push(sysLine("fin:" + id + ":" + a, "Finished · " + [fin.steps ? plural(+fin.steps, "step") : "", fin.cost ? money(fin.cost) : "", fin.wrote !== undefined ? "wrote " + plural(+fin.wrote, "file") : ""].filter(Boolean).join(" · "), raw,
        { icon: "check", tone: fin.rc && +fin.rc !== 0 ? "bad" : "", extra: finTurn.length ? ioPane("Worker's own finish report", finTurn.map((t) => t.text).join("\n")) : null }));
      return out[0];
    }));
    let gatesShown = false;
    for (const e of seg.events) {
      if ((e.kind === "validated" || e.kind === "owns_checked") && !gatesShown) { out.push(guard("checks " + a, e, () => gatesPanel(u, seg))); gatesShown = true; }
      else if (e.kind === "inspected") out.push(guard("verdict", e, () => verdictMessage(e)));
      else if (e.kind === "landed") out.push(guard("landed", e, () => landedPanel(u, e)));
      else if (e.kind === "withdrawn") out.push(sysLine("wd:" + e.i, "Withdrawn · " + String(e.line).replace(/^withdrawn( by \S+)?:?\s*/, ""), [e], { icon: "x" }));
    }
    if (actionable && !fail) out.push(...guardAll("verdict panel", { attempt: a }, () => verdictItems(u, lu, seg)));
    return out;
  }
  function verdictMessage(e) {
    const m = String(e.line).match(/^inspected (\w+)(?: by (\S+))?(?: \(([^)]*)\))?(?::\s*(.*))?$/) || [];
    const verdict = m[1] || "verdict"; const by = m[2] || "lead"; const note = m[4] || "";
    const cls = verdict === "pass" ? "good" : verdict === "rework" ? "warn" : "bad";
    const key = "vd:" + S.unitId + ":" + e.i; const open = S.open.has(key);
    return h("div", { class: "msg" }, h("div", { class: "avatar lead", "aria-hidden": "true" }, "L"),
      h("div", { class: "mbody tight" },
        h("div", { class: "who" }, h("b", null, by === "lead" ? "Lead" : by), " ", h("span", { class: "t" }, "· verdict · " + hhmm(e.ts))),
        h("div", { class: "verdict-line " + cls }, h("b", null, verdict === "pass" ? "✓ Accepted" : verdict === "rework" ? "↺ Sent back" : "✕ " + verdict[0].toUpperCase() + verdict.slice(1)), note ? h("span", null, " · " + note) : null,
          h("button", { class: "iconbtn sm", type: "button", "data-key": key, "aria-expanded": String(open), "aria-label": "Show the ledger row", onclick: () => toggle(key) }, icon(open ? "down" : "right", 12, 2.5))),
        open ? h("div", { class: "xd" }, ioPane("Raw event", rawEvent(e))) : null));
  }
  function landedPanel(u, e) {
    return h("div", { class: "panel" }, h("div", { class: "done-line" }, "✓ Landed" + (u.commit ? " as " + u.commit : "") + " · " + fullTime(e.ts)),
      h("div", { class: "acts-row" }, h("button", { class: "btn sm", type: "button", onclick: () => openDiff(u.task) }, icon("diff", 14), "View the changes")),
      sysLine("ld:" + e.i, "Ledger row", [e]));
  }
  function workerMessage(u, lu, seg, fin, live0) {
    const id = u.task; const a = seg.attempt;
    const t = S.turns[id + "/" + a]; if (!t) loadTurns(id, a);
    const list = mergedTurns(id, a).filter((x) => x.kind !== "finish" && !reasonOnly(x));
    const L = local(id);
    const body = h("div", { class: "mbody tight" }, h("div", { class: "who" }, h("b", null, "Worker"), " ", h("span", { class: "t" }, "· " + attLabel(a) + (live0 ? " · working" : ""))));
    const showAll = L.ui.more && L.ui.more[a]; const MAX = 60;
    const want = list.length > MAX ? list.length - MAX : 0; const prev = (L.ui.win || {})[a];
    const start = showAll ? 0 : convoPinned || prev === undefined ? want : Math.min(prev, want);
    L.ui.win = { ...(L.ui.win || {}), [a]: start };
    if (start) body.append(h("button", { class: "btn sm", type: "button", style: "align-self:flex-start", onclick: () => { L.ui.more = { ...(L.ui.more || {}), [a]: true }; refreshView(); } }, "Show " + start + " earlier turns"));
    let tools = null; let lastIdx = -1;
    list.forEach((turn, idx) => { if (turn.kind === "tool") lastIdx = idx; });
    for (let idx = start; idx < list.length; idx++) {
      const turn = list[idx]; const key = "t:" + id + ":" + a + ":" + idx;
      if (turn.kind === "tool") { if (!tools) { tools = h("div", { class: "tools" }); body.append(tools); } tools.append(guard("tool turn", turn, () => toolRow(turn, key, u))); continue; }
      tools = null;
      body.append(guard(turn.kind + " turn", turn, () => turn.kind === "text" ? md(turn.text || "") : turn.kind === "thinking" ? smallTurn(turn, key, "Thinking", "think") : smallTurn(turn, key, turn.text || turn.kind, "step")));
    }
    if (!list.length) {
      if (!t || !t.loaded) body.append(skeleton(3));
      else if (t.error) body.append(h("div", { class: "inline-err" }, icon("alert", 14), "Could not read the turns: " + t.error, h("button", { class: "linkbtn", type: "button", onclick: () => { delete S.turns[id + "/" + a]; loadTurns(id, a); } }, "Try again")));
      else if (!live0) body.append(h("p", { class: "muted" }, "No turns were recorded for this attempt."));
    }
    if (live0) {
      const lt = lastIdx >= 0 ? list[lastIdx] : null;
      const running = lt && lt.output === undefined && lt.id && !lt.text;
      body.append(h("div", { class: "streaming", role: "status" }, h("span", { class: "spin", "aria-hidden": "true" }),
        running ? ["Running ", h("span", { class: "mono" }, clip(lt.detail || lt.tool, 60)), " · ", live(toMs(lt.startedAt) || S.now, "mmss")] : ["Working · ", live(stageSince(id), "mmss"), " in Build"]));
    }
    return h("div", { class: "msg" }, h("div", { class: "avatar worker", "aria-hidden": "true" }, "W"), body);
  }
  function smallTurn(turn, key, label, cls) {
    const open = S.open.has(key);
    return h("div", { class: "evwrap" },
      h("button", { class: "small-turn " + cls, type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key, cls === "think" ? "Thinking" : clip(label, 30)) },
        icon(open ? "down" : "right", 12, 2.5), h("span", { class: "grow ell" }, open || cls !== "think" ? label : label + " · " + clip(turn.text || "", 80))),
      open ? h("div", { class: "xd" }, cls === "think" ? md(turn.text || "") : null, ioPane("Raw turn", turn)) : null);
  }
  const toolKind = (t) => ({ bash: "run", shell: "run", exec: "run", write: "write", apply_patch: "edit", patch: "edit", multiedit: "edit", glob: "find", grep: "grep", read: "read", edit: "edit" }[String(t || "").toLowerCase()] || (t || "tool"));
  function toolRow(turn, key, u) {
    const k = toolKind(turn.tool); const open = S.open.has(key);
    const out = turn.output !== undefined ? String(turn.output) : String(turn.text || "");
    const first = String(turn.text || out).split("\n")[0];
    const stat = k === "edit" || k === "write" ? fileStat(turn.detail) : null;
    const pm = first.match(/^\+(\d+)\s*[−-](\d+)$/) || (stat ? [null, String(stat.added), String(stat.deleted || 0)] : null);
    let right;
    if (turn.output === undefined && turn.id && !turn.text) right = h("span", { class: "r muted" }, h("span", { class: "spin", "aria-hidden": "true" }), "running");
    else if (turn.isError) right = h("span", { class: "r bad-text" }, /^exit \d+/.test(first) ? first : "error");
    else if (pm && (k === "edit" || k === "write")) right = h("span", { class: "r num" }, h("span", { class: "add" }, "+" + pm[1]), pm[2] && pm[2] !== "0" ? h("span", { class: "del" }, " −" + pm[2]) : null);
    else if (/^\+\d+$/.test(first)) right = h("span", { class: "r add" }, first);
    else if (/^exit 0\b/.test(first)) right = h("span", { class: "r ok-text" }, first);
    else if (/^exit \d+/.test(first)) right = h("span", { class: "r bad-text" }, first);
    else right = h("span", { class: "r ell" }, clip(first, 40));
    const row = h("button", { class: "trow mono" + (turn.isError ? " err" : ""), type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key, k + " " + clip(turn.detail || "", 40)), title: turn.detail || "" },
      h("span", { class: "k" }, k), h("span", { class: "d" }, turn.detail || ""), right, h("span", { class: "chev" }, icon(open ? "down" : "right", 12, 2.5)));
    if (!open) return row;
    const meta = [turn.millis !== undefined ? secs(turn.millis) : "", turn.startedAt ? "started " + hhmm(turn.startedAt) : "", turn.id ? "id " + turn.id : ""].filter(Boolean).join(" · ");
    return h("div", { class: "trow-wrap open" }, row, h("div", { class: "xd tool-xd" },
      meta ? h("div", { class: "note" }, meta) : null,
      k === "edit" || k === "write" ? h("div", { class: "filebar" }, icon("file", 14), h("span", { class: "mono grow ell" }, turn.detail),
        stat ? h("span", { class: "mono num" }, h("span", { class: "add" }, "+" + stat.added), stat.deleted ? h("span", { class: "del" }, " −" + stat.deleted) : null) : null,
        h("button", { class: "btn sm", type: "button", onclick: () => openDiff(u.task, turn.detail) }, icon("diff", 14), "View diff")) : null,
      ioPane(k === "run" ? "Input · command" : "Input", turn.input !== undefined ? turn.input : turn.detail, { emptyText: "The service did not record the input." }),
      ioPane("Output", turn.output !== undefined ? out : turn.text, { error: !!turn.isError, note: turn.truncated ? "truncated" : "", emptyText: turn.output === undefined && !turn.text ? "Waiting for the result…" : "The tool returned nothing." })));
  }
  function gatesPanel(u, seg) {
    const gates = u.gates || []; const { res, owns } = gateResults(seg); const a = seg.attempt;
    const primed = S.pillPrimed.has(u.task + ":" + a);
    const pill = (key, label, tip, r, isOwns) => {
      const cls = !r ? "" : r.pass || r.ok ? "pass" : "fail"; const pk = key + ":" + cls;
      const pop = cls && !S.pillSeen.has(pk) && primed; S.pillSeen.add(pk);
      return h("button", { class: "pill " + cls + (pop ? " pop" : ""), type: "button", "data-key": key, "aria-expanded": String(S.open.has(key)), title: tip, onclick: () => toggle(key, label) },
        (!r ? "○ " : r.pass || r.ok ? "✓ " : "✕ ") + label + (r && r.ms !== null && r.ms !== undefined && !isOwns ? " " + secs(r.ms) : ""));
    };
    const pills = gates.map((g, i) => pill("g:" + u.task + ":" + a + ":" + (i + 1), gateName(g), g, res[String(i + 1)]));
    const okey = "g:" + u.task + ":" + a + ":owns";
    if (owns) pills.push(pill(okey, "Owns check", "Only the files the brief owns changed", owns, true));
    S.pillPrimed.add(u.task + ":" + a);
    const { total, passed, measured, ms, text: summary0 } = checkSummary(u, seg);
    const details = [];
    gates.forEach((g, i) => { const key = "g:" + u.task + ":" + a + ":" + (i + 1); if (S.open.has(key)) details.push(gateDetail(u, i, g, res[String(i + 1)])); });
    if (owns && S.open.has(okey)) details.push(h("div", { class: "gdetail" }, h("b", null, "Owns check"), h("span", { class: owns.ok ? "ok-text" : "bad-text" }, owns.e.line), ioPane("Raw event", rawEvent(owns.e))));
    const summary = summary0 || "No checks measured yet";
    return h("div", { class: "panel" },
      h("div", { class: "ph" }, h("b", { class: passed === total ? "ok-text" : measured === total ? "bad-text" : "" }, summary), ms ? h("span", { class: "muted num" }, "· " + secs(ms)) : null,
        h("span", { class: "muted", title: "flywheel runs every check itself; the worker's claim is not evidence" }, "· measured by flywheel")),
      h("div", { class: "pills" }, pills), details,
      sysLine("gr:" + u.task + ":" + a, "Ledger rows", seg.events.filter((e) => e.kind === "validated" || e.kind === "owns_checked")));
  }
  function gateDetail(u, i, cmd, r) {
    const path = r && r.evidence; const ev = path ? S.evidence[path] : null;
    if (path && !ev) loadEvidence(u.task, path);
    return h("div", { class: "gdetail" },
      h("div", { class: "gd-h" }, h("b", null, gateName(cmd)), r ? h("span", { class: r.pass ? "ok-text" : "bad-text" }, r.pass ? "✓ passed" : "✕ failed") : h("span", { class: "muted" }, "not measured in this attempt"),
        r && r.ms !== null ? h("span", { class: "muted num" }, "in " + secs(r.ms)) : null, r && r.runs.length > 1 ? h("span", { class: "muted" }, "· measured " + r.runs.length + " times") : null),
      ioPane("Input · command", cmd),
      path ? (ev && ev.state === "ok" ? ioPane("Output · check log", ev.text, { error: r && !r.pass, note: path })
        : ev && ev.state === "err" ? h("div", { class: "inline-err" }, icon("alert", 14), "The check log is not readable here: " + ev.text, h("span", { class: "mono muted" }, " " + path))
          : h("div", { class: "io" }, h("div", { class: "io-h" }, h("span", { class: "io-l" }, "Output · check log"), h("span", { class: "muted" }, path)), skeleton(2)))
        : h("div", { class: "note" }, "No log was recorded for this check."),
      r ? h("div", { class: "evlist" }, r.runs.map(evRow)) : null);
  }
  async function loadEvidence(id, path) {
    if (S.evidence[path]) return;
    S.evidence[path] = { state: "loading" };
    try { const r = await call("Act", "evidence", id, path); S.evidence[path] = r && r.code === 0 ? { state: "ok", text: String(r.output || "") } : { state: "err", text: r ? "exit " + r.code + " " + String(r.output || "").trim() : "no result" }; }
    catch (e) { S.evidence[path] = { state: "err", text: errText(e) }; }
    refreshView();
  }
  // which verdict the owner can give now; Accept and Land only after a clean finish with every check measured
  function verdictState(u, lu, seg) {
    const tl = u.timeline || [];
    if (tl.some((e) => e.kind === "landed") || u.status === "landed" || READONLY.has(lu.status)) return { kind: "none" };
    const fin = finishedOf(seg);
    if (startFailure(fin)) return { kind: "failed" };
    if (lu.status === "needs-correction") return { kind: "sentback" };
    if (STOPPED.has(lu.status)) return { kind: "stopped" };
    if (isRunning(lu) || !fin) return { kind: "none" };
    const lastFin = tl.map((e, i) => (e.kind === "finished" ? i : -1)).filter((i) => i >= 0).pop();
    const lastInsp = tl.map((e, i) => (e.kind === "inspected" ? i : -1)).filter((i) => i >= 0).pop();
    const ready = verdictReady(u, seg);
    if (checkFailures(u, seg).length) return { kind: "checksFailed" };
    const accepted = (lastInsp !== undefined && lastInsp > lastFin && /^inspected pass/.test(tl[lastInsp].line)) || lu.status === "passed";
    if (accepted) return { kind: ready ? "land" : "unmeasured", accepted: true };
    return { kind: ready ? "verdict" : "unmeasured" };
  }
  // Land refused on untriaged signals (T9): list each signal from the refusal text, record a
  // learning for each, and land only with a written reason (which the ledger records). Once
  // every signal is triaged, Land needs no reason.
  function landTriagePanel(u) {
    const id = u.task; const L = local(id);
    const noteFor = {};
    for (const s of signalsOf(u)) noteFor[s.attempt + " " + s.name] = s.note;
    const sigs = L.ui.landTriage || [];
    const panel = h("div", { class: "panel verdict" });
    if (sigs.length) {
      panel.append(
        h("div", null, h("b", null, "Land waits on untriaged signals."), " " + plural(sigs.length, "signal") + " the worker left untriaged. Record a learning for each, or land with a written reason."),
        h("ul", { class: "faillist" }, sigs.map((s) => {
          const note = noteFor[s.attempt + " " + s.name] || "";
          return h("li", { class: "sigrow" },
            h("div", { class: "sighead" },
              h("span", { class: "grow" }, h("b", null, attLabel(s.attempt)), " · " + signalWords(s.name), note ? h("span", { class: "muted" }, " — " + note) : null),
              h("button", { class: "linkbtn", type: "button", onclick: () => { s.open = !s.open; refreshView(); } }, s.open ? "Hide the form" : "Record a learning")),
            s.open ? triageForm(u, L, s, note) : null);
        })),
        landReasonBox(id, L, !sigs.some((s) => s.open)));
    } else {
      panel.append(
        h("div", null, h("b", null, "Every signal is triaged."), " Land now."),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => act("land", id) }, "Land")));
    }
    return panel;
  }
  // the reason textarea and "Land with this reason", shown while any signal remains
  function landReasonBox(id, L, focus) {
    const ta = h("textarea", { class: "field", "aria-label": "Why is it safe to land?", placeholder: "Why is it safe to land?" });
    ta.addEventListener("keydown", (e) => { if (e.key === "Escape") { e.stopPropagation(); L.ui.landTriage = null; refreshView(); } });
    const box = h("div", { class: "sendback" }, ta, h("div", { class: "acts-row" },
      h("button", { class: "btn pri", type: "button", onclick: async () => {
        const reason = (ta.value || "").trim();
        if (!reason) { ta.focus(); ta.setAttribute("aria-invalid", "true"); return; }
        L.ui.landTriage = null;
        await act("land", id, reason);
      } }, "Land with this reason"),
      h("button", { class: "linkbtn", type: "button", onclick: () => { L.ui.landTriage = null; refreshView(); } }, "Cancel")));
    if (focus) setTimeout(() => ta.focus(), 0);
    return box;
  }
  // the inline form under one signal: a learning recorded with flywheel feedback add
  function triageForm(u, L, s, note) {
    const id = u.task;
    const field = (label, input) => h("label", { class: "tfield" }, h("span", { class: "tfield-l" }, label), input);
    const title = h("input", { class: "field", type: "text", value: signalWords(s.name), "aria-label": "Title" });
    const observed = h("textarea", { class: "field", rows: "2", value: note || attLabel(s.attempt) + " " + signalWords(s.name) + ".", "aria-label": "What happened" });
    const ask = h("textarea", { class: "field", rows: "2", "aria-label": "What should change", placeholder: "The corrective action (required)" });
    const sev = h("select", { class: "field", "aria-label": "Severity" },
      h("option", { value: "P2" }, "P2"), h("option", { value: "P1" }, "P1"), h("option", { value: "P0" }, "P0"));
    sev.value = "P2";
    const scope = h("select", { class: "field", "aria-label": "Where the learning goes" },
      h("option", { value: "project" }, "Keep it in this project"), h("option", { value: "flywheel" }, "Send to flywheel upstream"));
    const record = async () => {
      // every field feedback add requires: mark and focus the first empty one
      const empty = [title, observed, ask].find((x) => !x.value.trim());
      if (empty) { empty.setAttribute("aria-invalid", "true"); empty.focus(); return; }
      const a = ask.value.trim();
      const r = await act("triage", id, JSON.stringify({ signal: s.name, severity: sev.value, title: title.value.trim(), observed: observed.value.trim(), ask: a, scope: scope.value, evidence: "" }));
      if (r && r.code === 0) {
        L.ui.landTriage = (L.ui.landTriage || []).filter((x) => x !== s);
        toast("Learning recorded");
        refreshView();
      }
    };
    setTimeout(() => ask.focus(), 0);
    return h("div", { class: "tform" },
      field("Title", title), field("What happened", observed), field("What should change (required)", ask),
      field("Severity", sev), field("Where the learning goes", scope),
      h("div", { class: "acts-row" },
        h("button", { class: "btn pri sm", type: "button", onclick: record }, "Record"),
        h("button", { class: "linkbtn", type: "button", onclick: () => { s.open = false; refreshView(); } }, "Cancel")));
  }
  function verdictItems(u, lu, seg) {
    const id = u.task; const L = local(id); const v = verdictState(u, lu, seg);
    if (v.kind === "none" || v.kind === "failed") return [];
    if (v.kind === "sentback") return [h("div", { class: "panel verdict" }, h("div", null, h("b", null, "Sent back."), " The worker resumes with your note when you send it."),
      h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => act("dispatch", id, workerFor(id)) }, "Send the note to " + workerLabel(workerFor(id))),
        workerPicker(() => workerFor(id), (w) => (S.unitWorker[id] = w), ""), h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff")))];
    if (v.kind === "checksFailed") {
      const fails = checkFailures(u, seg);
      const panel = h("div", { class: "panel verdict bad" }, h("div", null, h("b", null, "Checks failed."), " The latest measurement of " + attLabel(seg.attempt) + " did not pass, so Accept and Land wait."),
        h("ul", { class: "faillist" }, fails.map((f) => h("li", null, h("b", null, f.label), f.detail ? h("span", { class: "mono muted" }, " " + f.detail) : null))));
      if (L.ui.sendback !== undefined) panel.append(verdictPanel(u, seg, false).querySelector(".sendback"));
      else panel.append(h("div", { class: "acts-row" },
        h("button", { class: "btn pri", type: "button", onclick: () => act("validate", id, "") }, "Measure again"),
        h("button", { class: "btn", type: "button", onclick: () => { L.ui.sendback = ""; refreshView(); } }, "Send back with a note"),
        h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff")));
      return [panel];
    }
    if (v.kind === "stopped") return [dispatchPanel(id, unitState(lu).label + ".", titleOf(u) + " needs a new attempt.", true)];
    if (v.kind === "unmeasured") return [h("div", { class: "panel verdict" }, h("div", null, h("b", null, "Checks not measured yet."), " Measure them before you judge; Accept and Land wait for the result."),
      h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => act("validate", id, "") }, "Measure the checks"), h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff")))];
    if (v.kind === "land") {
      if (L.ui.landTriage) return [landTriagePanel(u)];
      const panel = h("div", { class: "panel verdict" + (L.ui.justAccepted && Date.now() - L.ui.justAccepted < 1500 ? " accepted-anim" : "") });
      if (L.ui.confirmLand) panel.append(h("div", null, h("b", null, "Land " + titleOf(u) + "?"), " This merges it and records the landing in the ledger."),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: async () => { L.ui.confirmLand = false; await act("land", id, ""); } }, "Land now"),
          h("button", { class: "btn", type: "button", onclick: () => { L.ui.confirmLand = false; refreshView(); } }, "Cancel")));
      else panel.append(h("div", { class: "done-line" }, "✓ Accepted · land when you are ready"),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => { L.ui.confirmLand = true; refreshView(); } }, "Land"), h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff")));
      return [panel];
    }
    return [verdictPanel(u, seg, false)];
  }
  // Accept / Send back with a note; used in the conversation and as the diff page's sticky bar
  function verdictPanel(u, seg, bar) {
    const id = u.task; const L = local(id);
    const { res } = gateResults(seg);
    const total = (u.gates || []).length; const fails = Object.values(res).filter((r) => !r.pass).length;
    const text = fails ? "failed " + fails + " of " + plural(total, "check") + ". Send it back with a note, or accept it if the failure is not the unit's." : "passed every check. Accept it to make it ready to land.";
    const panel = h("div", { class: bar ? "vbar" : "panel verdict" }, h("div", { class: "grow" }, h("b", null, bar ? "Your verdict:" : "Ready for your verdict."), " " + titleOf(u) + " " + text));
    if (L.ui.sendback !== undefined) {
      const ta = h("textarea", { class: "field", "aria-label": "Note for the worker", placeholder: "What should the worker change? (required)" });
      ta.value = L.ui.sendback;
      ta.addEventListener("input", () => (L.ui.sendback = ta.value));
      ta.addEventListener("keydown", (e) => { if (e.key === "Escape") { e.stopPropagation(); L.ui.sendback = undefined; refreshView(); } });
      panel.append(h("div", { class: "sendback" }, ta, h("div", { class: "acts-row" },
        h("button", { class: "btn pri", type: "button", onclick: async () => { const note = (L.ui.sendback || "").trim(); if (!note) { ta.focus(); ta.setAttribute("aria-invalid", "true"); return; } L.ui.sendback = undefined; await act("sendBack", id, note); } }, "Send back"),
        h("button", { class: "btn", type: "button", onclick: () => { L.ui.sendback = undefined; refreshView(); } }, "Cancel"))));
      setTimeout(() => ta.focus(), 0);
    } else panel.append(h("div", { class: "acts-row" },
      h("button", { class: "btn " + (fails ? "" : "pri"), type: "button", onclick: () => act("accept", id, "") }, "Accept"),
      h("button", { class: "btn " + (fails ? "pri" : ""), type: "button", onclick: () => { L.ui.sendback = ""; refreshView(); } }, "Send back with a note"),
      bar ? null : h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff")));
    return panel;
  }

  // ------------------------------------------------------------------ diff viewer
  async function loadDiff(id) {
    const d = S.diffs[id];
    if (d && (d.state === "loading" || (d.state === "ok" && Date.now() - d.at < 30000))) return;
    S.diffs[id] = { state: "loading" };
    try { const r = await call("Act", "diff", id, ""); S.diffs[id] = r && r.code === 0 ? { state: "ok", files: parseDiff(String(r.output || "")), at: Date.now() } : { state: "err", text: r ? "exit " + r.code + ": " + String(r.output || "").trim() : "no result" }; }
    catch (e) { S.diffs[id] = { state: "err", text: errText(e) }; }
    if (S.route.view === "diff" && S.route.id === id) refreshView();
  }
  function parseDiff(text) {
    const files = []; let f = null; let oldN = 0, newN = 0;
    for (const line of text.replace(/\r\n?/g, "\n").split("\n")) {
      const g = line.match(/^diff --git a\/(.+?) b\/(.+)$/);
      if (g) { f = { path: g[2], hunks: [], added: 0, deleted: 0, meta: [] }; files.push(f); continue; }
      if (!f) { if (line.startsWith("--- ") || line.startsWith("+++ ")) { f = { path: line.replace(/^[-+]{3} (a\/|b\/)?/, ""), hunks: [], added: 0, deleted: 0, meta: [] }; files.push(f); } else continue; }
      const hm = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@(.*)$/);
      if (hm) { oldN = +hm[1]; newN = +hm[2]; f.hunks.push({ head: line, lines: [] }); continue; }
      if (!f.hunks.length) { if (/^(new|deleted) file|^rename|^similarity|^Binary/.test(line)) f.meta.push(line); if (line.startsWith("+++ ") && !line.includes("/dev/null")) f.path = line.replace(/^\+\+\+ (b\/)?/, ""); continue; }
      const hk = f.hunks[f.hunks.length - 1];
      if (line.startsWith("+")) { hk.lines.push({ t: "add", o: "", n: newN++, s: line.slice(1) }); f.added++; }
      else if (line.startsWith("-")) { hk.lines.push({ t: "del", o: oldN++, n: "", s: line.slice(1) }); f.deleted++; }
      else if (line.startsWith("\\")) hk.lines.push({ t: "meta", o: "", n: "", s: line });
      else if (line !== "" || hk.lines.length) hk.lines.push({ t: "ctx", o: oldN++, n: newN++, s: line.slice(1) });
    }
    for (const file of files) for (const hk of file.hunks) pairWords(hk.lines);
    return files;
  }
  // word-level marks: pair each run of removed lines with the added run after it
  function pairWords(lines) {
    for (let i = 0; i < lines.length;) {
      if (lines[i].t !== "del") { i++; continue; }
      let j = i; while (j < lines.length && lines[j].t === "del") j++;
      let k = j; while (k < lines.length && lines[k].t === "add") k++;
      const n = Math.min(j - i, k - j);
      for (let p = 0; p < n; p++) { const a = lines[i + p], b = lines[j + p]; const w = wordDiff(a.s, b.s); if (w) { a.w = w.a; b.w = w.b; a.pair = b; b.pair = a; } }
      i = k;
    }
  }
  function wordDiff(x, y) {
    const tx = x.match(/\w+|\s+|[^\w\s]/g) || [], ty = y.match(/\w+|\s+|[^\w\s]/g) || [];
    let p = 0; while (p < tx.length && p < ty.length && tx[p] === ty[p]) p++;
    let s = 0; while (s < tx.length - p && s < ty.length - p && tx[tx.length - 1 - s] === ty[ty.length - 1 - s]) s++;
    const cut = (t) => [t.slice(0, p).join(""), t.slice(p, t.length - s).join(""), t.slice(t.length - s).join("")];
    const a = cut(tx), b = cut(ty);
    if (!a[1] && !b[1]) return null;
    if (a[1].length > x.length * 0.7 && b[1].length > y.length * 0.7) return null; // whole-line change: no word marks
    return { a, b };
  }
  const codeCell = (l) => h("td", { class: "code" }, h("span", { class: "sign", "aria-hidden": "true" }, l.t === "add" ? "+" : l.t === "del" ? "−" : " "),
    l.w ? [l.w[0], h("mark", { class: l.t === "add" ? "wadd" : "wdel" }, l.w[1]), l.w[2]] : l.s);
  function drawDiff() {
    const r = S.route; const id = r.id; const d = S.diffs[id];
    const tail = [["Changes", r.path ? () => go({ ...r, path: undefined }, { replace: true }) : null]];
    if (r.path) tail.push([r.path.split("/").pop(), null]);
    const pane = h("div", { class: "pane" }, crumbs(unitCrumbs(r, tail)));
    const add = d && d.files ? d.files.reduce((n, f) => n + f.added, 0) : 0, del = d && d.files ? d.files.reduce((n, f) => n + f.deleted, 0) : 0;
    pane.append(h("header", { class: "chead" },
      h("div", { class: "ttl" }, h("h1", null, "Changes · " + (titleOf(S.unit) || titleOf(unitById(id)) || id)),
        h("div", { class: "meta" }, d && d.files ? [plural(d.files.length, "file") + " changed · ", h("span", { class: "add num" }, "+" + add), " ", h("span", { class: "del num" }, "−" + del)] : "the unit's unified patch",
          r.attempt && S.unit && r.attempt !== latestAttempt(S.unit) ? " · latest attempt (" + attLabel(r.attempt) + " is not stored separately)" : "")),
      h("div", { class: "seg", role: "group", "aria-label": "Diff layout" }, [["unified", "Unified"], ["split", "Split"]].map(([k, label]) =>
        h("button", { class: "seg-b", type: "button", "aria-pressed": String(S.diffMode === k), onclick: () => { S.diffMode = k; refreshView(); } }, label))),
      h("span", { class: "acts" }, h("button", { class: "btn", type: "button", onclick: () => go({ view: "unit", id, ws: r.ws, attempt: r.attempt }) }, "Open the conversation"))));
    const body = h("div", { class: "diffview scroller" });
    if (!d || d.state === "loading") body.append(h("div", { class: "diff-col" }, skeleton(6)));
    else if (d.state === "err") body.append(h("div", { class: "diff-col" }, empty("alert", "The changes are not readable here", d.text, ["Try again", () => { delete S.diffs[id]; loadDiff(id); refreshView(); }])));
    else if (!d.files.length) body.append(h("div", { class: "diff-col" }, empty("diff", "No changes", "The unit's patch is empty: nothing differs from its base.")));
    else {
      const col = h("div", { class: "diff-col" },
        h("div", { class: "diff-sum" }, h("span", { class: "grow" }),
          h("button", { class: "btn sm", type: "button", onclick: () => { d.files.forEach((f) => S.open.delete("df:" + id + ":" + f.path + ":closed")); refreshView(); } }, "Expand all"),
          h("button", { class: "btn sm", type: "button", onclick: () => { d.files.forEach((f) => S.open.add("df:" + id + ":" + f.path + ":closed")); refreshView(); } }, "Collapse all")));
      for (const f of d.files) col.append(diffFile(id, f, r.path));
      body.append(d.files.length > 1 ? h("div", { class: "diff-grid" },
        h("nav", { class: "dfl", "aria-label": "Changed files" }, h("div", { class: "lbl" }, plural(d.files.length, "file")), d.files.map((f) =>
          h("button", { class: "dfl-i" + (r.path === f.path ? " sel" : ""), type: "button", title: f.path, onclick: () => { S.open.delete("df:" + id + ":" + f.path + ":closed"); go({ ...r, path: f.path }, { replace: true }); } },
            h("span", { class: "grow ell" }, h("span", null, f.path.split("/").pop()), h("span", { class: "muted" }, " " + f.path.split("/").slice(0, -1).join("/"))),
            h("span", { class: "add num" }, "+" + f.added), h("span", { class: "del num" }, "−" + f.deleted)))), col) : col);
    }
    if (d && d.state === "ok" && r.path) requestAnimationFrame(() => scrollToKey("df:" + id + ":" + r.path));
    pane.append(body);
    const u = S.unit; const lu = unitById(id) || {};
    if (u && u.task === id) { const seg = segFor(u, latestAttempt(u)); if (verdictState(u, lu, seg).kind === "verdict") pane.append(verdictPanel(u, seg, true)); }
    return pane;
  }
  function diffFile(id, f, target) {
    const key = "df:" + id + ":" + f.path; const open = !S.open.has(key + ":closed");
    const head = h("button", { class: "df-h", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key + ":closed") },
      icon(open ? "down" : "right", 14, 2.5), h("span", { class: "mono grow ell" }, f.path), f.meta.length ? h("span", { class: "muted small" }, f.meta[0].replace(/ mode \d+/, "")) : null,
      h("span", { class: "mono add num" }, "+" + f.added), h("span", { class: "mono del num" }, "−" + f.deleted));
    const sec = h("section", { class: "df" + (target === f.path ? " target" : ""), "aria-label": f.path }, head);
    if (!open) return sec;
    if (!f.hunks.length) { sec.append(h("div", { class: "note", style: "padding:10px 14px" }, f.meta.join(" · ") || "No text changes.")); return sec; }
    const table = h("table", { class: "dt" + (S.diffMode === "split" ? " split" : "") });
    for (const hk of f.hunks) {
      if (S.diffMode === "split") {
        table.append(h("tr", { class: "hunk" }, h("td", { class: "ln" }), h("td", { class: "code", colspan: "3" }, hk.head)));
        const L = hk.lines; let i = 0;
        while (i < L.length) {
          const l = L[i];
          if (l.t === "ctx" || l.t === "meta") { table.append(h("tr", { class: l.t }, h("td", { class: "ln" }, String(l.o)), codeCell(l), h("td", { class: "ln" }, String(l.n)), codeCell(l))); i++; continue; }
          let j = i; while (j < L.length && L[j].t === "del") j++;
          let k = j; while (k < L.length && L[k].t === "add") k++;
          const dels = L.slice(i, j), adds = L.slice(j, k);
          for (let p = 0; p < Math.max(dels.length, adds.length); p++) {
            const a = dels[p], b = adds[p];
            table.append(h("tr", null, h("td", { class: "ln" + (a ? " del" : "") }, a ? String(a.o) : ""), a ? h("td", { class: "code del" }, [...codeCell(a).childNodes]) : h("td", { class: "code nil" }),
              h("td", { class: "ln" + (b ? " add" : "") }, b ? String(b.n) : ""), b ? h("td", { class: "code add" }, [...codeCell(b).childNodes]) : h("td", { class: "code nil" })));
          }
          i = Math.max(k, i + 1);
        }
      } else {
        table.append(h("tr", { class: "hunk" }, h("td", { class: "ln" }), h("td", { class: "ln" }), h("td", { class: "code" }, hk.head)));
        for (const l of hk.lines) table.append(h("tr", { class: l.t }, h("td", { class: "ln" }, String(l.o)), h("td", { class: "ln" }, String(l.n)), codeCell(l)));
      }
    }
    sec.append(h("div", { class: "df-body" }, table));
    return sec;
  }

  // ------------------------------------------------------------------ inspector
  function inspVisible() { if (S.route.view !== "unit") return false; return S.inspOpen === null ? window.innerWidth >= 1280 : S.inspOpen; }
  function showInspector(tab) { S.tab = tab; S.inspOpen = true; refreshView(); requestAnimationFrame(() => $("tab-" + tab).focus()); }
  const pathChip = (path, onclick) => h("button", { class: "ochip", type: "button", title: path, onclick },
    h("span", { class: "mono" }, path.split("/").pop()), path.includes("/") ? h("span", { class: "muted mono dir" }, path.split("/").slice(0, -1).join("/")) : null);
  function drawInspector() {
    const insp = $("insp"); const show = inspVisible();
    insp.hidden = !show; if (!show) return;
    for (const t of ["brief", "files", "cost", "history"]) { const b = $("tab-" + t); b.setAttribute("aria-selected", String(S.tab === t)); b.tabIndex = S.tab === t ? 0 : -1; }
    const body = $("insp-body"); const u = S.unit; const id = S.route.id;
    if (!u) { fill(body, S.unitErr ? empty("alert", "Could not read " + id, S.unitErr) : skeleton(6)); return; }
    const a = selAttempt(); const seg = segFor(u, a); const { res } = gateResults(seg);
    if (S.tab === "brief") {
      const p = briefParse(u.brief_text || "");
      const kv = [["Type", p.head.kind], ["Depends on", p.head.needs && p.head.needs !== "none" ? p.head.needs : "nothing"], ["Stage", stageOfStation(stationOf(id)) || "–"],
        ["Status", unitState(unitById(id) || u).label], ["Planned by", u.planner || "lead"], ["Attempts", (u.attempts || []).map(attLabel).join(", ") || "none yet"]].filter(([, v]) => v);
      fill(body,
        h("div", { class: "insp-title" }, titleOf(u)), h("div", { class: "mono muted" }, id),
        h("dl", { class: "dl2" }, kv.map(([k, v]) => [h("dt", null, k), h("dd", null, v)])),
        h("div", { class: "lbl" }, "Owns"),
        h("div", { class: "ochips" }, (u.owns || []).map((path) => pathChip(path, () => { S.selFile = path; S.tab = "files"; refreshView(); }))),
        h("div", { class: "lbl" }, "Checks" + (a ? " · " + attLabel(a) : "")),
        h("div", { class: "glist" }, (u.gates || []).map((g, i) => {
          const r = res[String(i + 1)]; const key = "ig:" + id + ":" + a + ":" + (i + 1); const open = S.open.has(key);
          return h("div", { class: "evwrap" }, h("button", { class: "grow-row", type: "button", "data-key": key, "aria-expanded": String(open), title: g, onclick: () => toggle(key) },
            h("span", { class: r ? (r.pass ? "ok-text" : "bad-text") : "muted" }, r ? (r.pass ? "✓" : "✕") : "○"), h("span", { class: "grow" }, gateName(g)), r && r.ms !== null ? h("span", { class: "muted num" }, secs(r.ms)) : null),
            open ? h("div", { class: "xd" }, gateDetail(u, i, g, r)) : null);
        })),
        h("div", { class: "lbl" }, "Brief"),
        u.brief_text ? (p.body ? md(p.body) : h("div", { class: "muted" }, "The brief has no body text.")) : h("div", { class: "muted" }, "The brief text appears here once the service reports brief_text. Path: ", h("span", { class: "mono" }, u.brief || "–")),
        u.brief_text ? (() => { const k = "ibrief:" + id; const open = S.open.has(k); return h("div", { class: "evwrap" }, h("button", { class: "ioswitch", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k) }, icon(open ? "down" : "right", 12, 2.5), "The brief as the worker received it"), open ? h("div", { class: "xd" }, ioPane(u.brief || "Brief", u.brief_text)) : null); })() : null,
        u.commit ? h("div", { class: "lbl" }, "Commit") : null,
        u.commit ? h("button", { class: "grow-row mono", type: "button", onclick: () => openDiff(id), title: "View the changes" }, h("span", { class: "grow" }, u.commit + (u.tree ? " · tree " + u.tree.slice(0, 8) : "")), icon("diff", 14)) : null);
    } else if (S.tab === "files") {
      const files = Array.isArray(u.files) && u.files.length ? u.files : (u.owns || []).map((path) => ({ path }));
      const editsOf = (path) => mergedTurns(id, a).map((t, i) => [t, i]).filter(([t]) => t.kind === "tool" && /edit|write/.test(toolKind(t.tool)) && t.detail === path);
      fill(body, h("div", { class: "lbl" }, plural(files.length, "file") + (u.files && u.files.length ? " changed" : " owned")),
        h("div", { class: "flist", role: "list" }, files.map((f) => {
          const sel = S.selFile === f.path; const edits = editsOf(f.path);
          return h("div", { role: "listitem", class: "evwrap" },
            h("button", { class: "frow" + (sel ? " sel" : ""), type: "button", "aria-pressed": String(sel), title: f.path, onclick: () => { S.selFile = sel ? null : f.path; refreshView(); } },
              h("span", { class: "grow ell" }, h("span", { class: "mono" }, f.path.split("/").pop()), h("span", { class: "muted mono dir" }, " " + f.path.split("/").slice(0, -1).join("/"))),
              f.added !== undefined ? h("span", { class: "num mono" }, h("span", { class: "add" }, "+" + f.added), f.deleted ? h("span", { class: "del" }, " −" + f.deleted) : null) : h("span", { class: "muted" }, "owned")),
            sel ? h("div", { class: "xd" },
              h("dl", { class: "dl2" }, h("dt", null, "Lines"), h("dd", null, f.added !== undefined ? "+" + f.added + " −" + (f.deleted || 0) : "not reported"),
                h("dt", null, "Changed by"), h("dd", null, f.attempt ? attLabel(f.attempt) : edits.length ? attLabel(a) + " (" + plural(edits.length, "edit") + ")" : u.files && u.files.length ? attLabel(latestAttempt(u)) : "not changed yet")),
              h("div", { class: "acts-row" }, h("button", { class: "btn sm", type: "button", onclick: () => openDiff(id, f.path) }, icon("diff", 14), "View diff"),
                edits.length ? h("button", { class: "btn sm", type: "button", onclick: () => { const [t, i] = edits[edits.length - 1]; go({ view: "unit", id, ws: S.route.ws, attempt: a, focus: "t:" + id + ":" + a + ":" + i, focusLabel: toolKind(t.tool) + " " + clip(f.path, 40) }, { replace: true }); } }, "Show the edit") : null)) : null);
        })));
    } else if (S.tab === "cost") {
      const c = ((S.cost && S.cost.tasks) || []).find((t) => t.id === id); const tk = (c && c.tokens) || {};
      const total = (tk.input || 0) + (tk.output || 0) + (tk.reasoning || 0) + (tk.cache_read || 0) + (tk.cache_write || 0);
      const cachePct = total ? Math.round(((tk.cache_read || 0) / ((tk.input || 0) + (tk.cache_read || 0) + (tk.cache_write || 0) || 1)) * 100) : 0;
      const per = (u.attempts || []).map((x) => { const sg = segFor(u, x); const fin = finishedOf(sg); const d0 = sg.events.find((e) => e.kind === "dispatched"); return { a: x, cost: fin && fin.cost, steps: fin && fin.steps, dur: d0 && fin ? (toMs(fin.e.ts) - toMs(d0.ts)) / 1000 : null }; });
      const durText = (d) => (d === null || d === undefined ? "–" : d >= 60 ? Math.floor(d / 60) + "m " + Math.round(d % 60) + "s" : Math.round(d) + "s");
      const totalDur = per.reduce((n, p) => n + (p.dur || 0), 0);
      const row = (k, v, detail) => { const key = "c:" + id + ":" + k; const open = S.open.has(key); return h("div", { class: "evwrap" }, h("button", { class: "kvrow", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key) }, h("span", { class: "muted grow" }, k), h("span", { class: "num" }, v), icon(open ? "down" : "right", 12, 2.5)), open ? h("div", { class: "xd" }, detail) : null); };
      const perList = (f) => h("dl", { class: "dl2" }, per.length ? per.map((p) => [h("dt", null, h("button", { class: "linkbtn", type: "button", onclick: () => go({ view: "unit", id, ws: S.route.ws, attempt: p.a }, { replace: true }) }, attLabel(p.a))), h("dd", { class: "num" }, f(p))]) : [h("dt", null, "No attempts yet"), h("dd")]);
      fill(body,
        row("Cost", money4(c ? c.cost : u.cost), perList((p) => (p.cost ? money4(p.cost) : "–"))),
        row("Tokens", total ? kTokens(total) + " (" + cachePct + "% cached)" : "–", h("dl", { class: "dl2" }, ["input", "output", "reasoning", "cache_read", "cache_write"].map((k) => [h("dt", null, k.replace("_", " ")), h("dd", { class: "num" }, kTokens(tk[k] || 0))]), h("dt", null, "Per attempt"), h("dd", { class: "muted" }, "flywheel cost reports the unit's total"))),
        row("Steps", u.steps ? String(u.steps) : "–", perList((p) => p.steps || "–")),
        row("Time", totalDur ? durText(totalDur) : "–", perList((p) => durText(p.dur))));
    } else {
      const tl = u.timeline || [];
      fill(body, h("div", { class: "lbl" }, plural(tl.length, "event") + " · oldest first"), h("div", { class: "evlist" }, tl.map((e, i) => evRow({ ...e, i }))));
    }
  }

  // ------------------------------------------------------------------ the line
  function glossary() {
    const btn = h("button", { class: "linkbtn", type: "button", "aria-expanded": String(S.gloss), onclick: (e) => { e.stopPropagation(); S.gloss = !S.gloss; refreshView(); } }, icon("help", 14), "What do these mean?");
    return h("span", { class: "gloss-wrap" }, btn, S.gloss ? h("div", { class: "gloss", role: "dialog", "aria-label": "Terms on this page", onclick: (e) => e.stopPropagation() },
      h("dl", null, GLOSSARY.map(([t, lean, d]) => [h("dt", null, t, " ", h("span", { class: "muted mono" }, lean)), h("dd", null, d)]))) : null);
  }
  function lineHeader(title, sub) {
    const tk = takt(); const frac = tk ? Math.min(1, (S.now - S.taktStart) / 1000 / tk.budget) : 0;
    const ring = h("span", { role: "img", "aria-label": tk ? "Cycle " + taktText() + " of " + mmss(tk.budget) + " used" : "No cycle goal active" });
    ring.innerHTML = `<svg width="36" height="36" viewBox="0 0 40 40" aria-hidden="true"><circle class="ring-track" cx="20" cy="20" r="16" fill="none" stroke-width="5"/><circle class="ring-fill${frac >= 1 ? " late" : ""}" cx="20" cy="20" r="16" fill="none" stroke-width="5" stroke-dasharray="${(frac * 100.5).toFixed(1)} 100.5" transform="rotate(-90 20 20)" stroke-linecap="round"/></svg>`;
    const stopped = stoppedList(); const wip = floorUnits().length;
    return h("header", { class: "lhead sticky" },
      h("div", { class: "ttl" }, h("h1", null, title), h("div", { class: "meta" }, sub, " ", glossary())),
      h("div", { class: "taktbox" }, ring,
        h("div", { title: "Cycle (takt): time used of the goal's budget" }, h("div", { class: "l" }, "Cycle"), h("div", { class: "v num" }, tk ? taktLive() : "–", " ", h("small", null, "of " + mmss(tk ? tk.budget : 900)))),
        h("div", { class: "sep" }),
        h("button", { class: "tb", type: "button", onclick: () => { if (S.route.view !== "line") openLine(); requestAnimationFrame(() => scrollToKey("stopped")); }, title: "Stopped (andon): failed, stalled, silent or over budget" }, h("div", { class: "l" }, "Stopped"), h("div", { class: "v num " + (stopped.length ? "bad" : "ok") }, String(stopped.length))),
        h("button", { class: "tb", type: "button", onclick: () => openLine({ focus: "shop:Tool room" }), title: "In progress (WIP): units between Planning and Delivery" }, h("div", { class: "l" }, "In progress"), h("div", { class: "v num" }, String(wip)))));
  }
  function stageCard(name, n) {
    const here = unitsIn(name); const b = budget(name);
    const oldestSince = here.length ? Math.min(...here.map((f) => stageSince(f.task))) : null;
    const el = oldestSince !== null ? (S.now - oldestSince) / 1000 : 0;
    const late = here.length && el > b; const sel = S.route.ws === name;
    const lt = name === "Delivery" ? landedToday().length : 0;
    const [plain, role] = STAGE_INFO[name];
    return h("div", { class: "ws" + (late ? " late" : "") + (sel ? " sel" : "") },
      h("button", { class: "ws-h", type: "button", title: plain + " · " + role, onclick: () => openStage(name) },
        h("span", { class: "wt" }, h("b", null, n + " " + name), h("span", { class: "count" + (here.length ? " on" : "") }, String(here.length))),
        h("span", { class: "bar6" }, here.length ? h("span", { style: "--p:" + Math.min(1, el / b).toFixed(3) }) : null),
        h("span", { class: "ws-t num" }, here.length ? live(oldestSince, "late", b) : "budget " + mmss(b)),
        lt ? h("span", { class: "ws-t" }, lt + " landed today") : null),
      here.length ? h("div", { class: "ulist" }, here.slice(0, 3).map((f) => h("button", { class: "uchip", type: "button", title: f.task, onclick: () => openUnit(f.task, { ws: name }) }, h("span", { class: "ell" }, titleOf(unitById(f.task)) || f.task))),
        here.length > 3 ? h("button", { class: "linkbtn small", type: "button", onclick: () => openStage(name) }, "+" + (here.length - 3) + " more") : null) : null);
  }
  function drawLine() {
    const f = S.factory; const tk = takt();
    const crumbList = [["The line", null]];
    const sub = tk ? ["Cycle ", taktLive(), " of " + mmss(tk.budget)] : "No cycle goal is active";
    if (!f) return h("div", { class: "pane" }, crumbs(crumbList), h("div", { class: "line scroller" }, lineHeader("The line", sub), h("div", { class: "path" }, [1, 2, 3, 4, 5, 6].map(() => h("div", { class: "ws skel-card" })))));
    const lines = f.lines || []; const out = f.output || {}; const off = f.offpath || {}; const gaps = f.toolroom ? f.toolroom.gaps : 0;
    const path = h("div", { class: "path" }, stageCard("Intake", 1), stageCard("Planning", 2), h("div", { class: "stack" }, stageCard("Design", 3), stageCard("Test design", 4)), stageCard("Build", 5), stageCard("QC", 6), stageCard("Delivery", 7));
    const shop = (title, desc, status, detail) => {
      const key = "shop:" + title; const open = S.open.has(key);
      return h("div", { class: "ws shop" + (open ? " sel" : "") },
        h("button", { class: "ws-h", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key) },
          h("span", { class: "wt" }, h("b", null, title), icon(open ? "down" : "right", 12, 2.5)), h("span", { class: "d" }, desc), h("span", { class: "s" + (status ? "" : " muted") }, status || "no signal yet")),
        open ? h("div", { class: "ws-detail" }, detail) : null);
    };
    const offEmpty = (what, cmd) => h("div", { class: "ws-empty" }, "flywheel reports no " + what + " for this project yet." + (cmd ? " It comes from " : ""), cmd ? h("span", { class: "mono" }, cmd) : null);
    const toolDetail = h("dl", { class: "dl2" }, gaps ? [h("dt", null, "Gap"), h("dd", null, f.toolroom.note || gaps + " open")] : null,
      lines.map((l) => [h("dt", null, h("button", { class: "linkbtn", type: "button", onclick: () => { S.worker = l.name; toast("New work goes to " + workerLabel(l.name)); refreshView(); }, title: "Use this worker for new work" }, workerLabel(l.name))),
        h("dd", { class: "num" }, l.adapter + " · " + (l.busy || 0) + " of " + l.max_parallel + " busy")]));
    const ctlDetail = out.finished !== undefined ? h("dl", { class: "dl2" },
      h("dt", null, "Finished"), h("dd", { class: "num" }, String(out.finished)), h("dt", null, "First-pass yield"), h("dd", { class: "num" }, Math.round((out.first_pass_rate || 0) * 100) + "%"),
      h("dt", null, "Reworks per unit"), h("dd", { class: "num" }, (out.rework || 0).toFixed(2)), h("dt", null, "Tokens"), h("dd", { class: "num" }, kTokens(out.tokens)),
      h("dt", null, "Spent"), h("dd", { class: "num" }, money(out.cost)), f.goal ? [h("dt", null, "Goal"), h("dd", null, f.goal)] : null) : offEmpty("factory output");
    const sizes = f.sizes || {};
    const route = (n, d) => {
      const key = "route:" + n; const open = S.open.has(key);
      const on = Object.entries(sizes).filter(([, s]) => s === n.toLowerCase()).map(([id]) => id);
      return h("div", { class: "rcell" + (open ? " hl" : "") },
        h("button", { class: "rbtn", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key) }, h("b", null, n + " "), h("span", { class: "count" }, String(on.length)), h("span", { class: "muted" }, d)),
        open ? h("div", { class: "ulist" }, on.length ? on.map((id) => h("button", { class: "uchip", type: "button", onclick: () => openUnit(id) }, titleOf(unitById(id)) || id)) : h("span", { class: "muted small" }, Object.keys(sizes).length ? "No unit on this route." : "No unit records its size yet.")) : null);
    };
    const stopped = stoppedList();
    return h("div", { class: "pane" }, crumbs(crumbList), h("div", { class: "line scroller" }, lineHeader("The line", sub),
      h("section", { class: "sect", "aria-label": "Stages" }, h("div", { class: "sect-h" }, h("h2", { title: "Workshops on the takt path" }, "Stages"), h("button", { class: "linkbtn", type: "button", onclick: () => openHistory({ range: "7d" }) }, "See history", icon("right", 12, 2.5))), path),
      h("section", { class: "sect", "aria-label": "Stopped", "data-key": "stopped", tabindex: "-1" }, h("div", { class: "sect-h" }, h("h2", { title: "Andon" }, "Stopped ", h("span", { class: "count" + (stopped.length ? " bad" : "") }, String(stopped.length)))),
        stopped.length ? h("div", { class: "andon" }, stopped.map((x) => h("button", { class: "row navitem", type: "button", onclick: () => openUnit(x.id), title: x.id },
          h("span", { class: "dot fail" }), h("span", { class: "grow ell" }, titleOf(unitById(x.id)) || x.id), h("span", { class: "age bad-text" }, x.why), h("span", { class: "age num" }, x.budget ? live(x.since, "late", x.budget) : live(x.since, "ago")))))
          : h("div", { class: "ws-empty" }, "Nothing is stopped: no unit failed, stalled, went silent or ran over its stage budget.")),
      h("div", { class: "two" },
        h("section", { class: "sect", "aria-label": "After delivery" }, h("h2", null, "After delivery"),
          h("div", { class: "grid3" }, shop("8 Operate", "SLA queries, error budget per release", off.operate, offEmpty("operations data", "flywheel deliver")),
            shop("9 Feedback", "signals and escapes → learnings", off.feedback, offEmpty("signals or learnings", "flywheel feedback")), shop("10 Marketing", "changelog, screenshots, drafts", off.marketing, offEmpty("marketing drafts")))),
        h("section", { class: "sect", "aria-label": "Shops" }, h("h2", null, "Shops"),
          h("div", { class: "grid2" }, shop("Control room", "goals, capacity, policy, escalations", f.goal ? "goal: " + f.goal : out.finished !== undefined ? out.finished + " finished · first-pass yield " + Math.round((out.first_pass_rate || 0) * 100) + "%" : "", ctlDetail),
            shop("Tool room", "skills, check scripts, worker config", gaps ? plural(gaps, "gap") + (f.toolroom.note ? ": " + f.toolroom.note : "") : plural(lines.length, "worker line"), toolDetail)))),
      h("section", { class: "routes", "aria-label": "Routes by size" }, h("h2", null, "Routes by size"), h("div", { class: "muted small" }, "picked when the lead plans the unit"),
        h("div", { class: "rg" }, route("Patch", "Intake → Build → QC → Delivery"), route("Change", "+ Planning, Test design, Feedback"), route("Feature", "all ten; Design ∥ Test design"), route("Incident", "Operate → Feedback → Intake, expedited")))));
  }
  function drawStage() {
    const ws = S.route.ws; const here = unitsIn(ws); const b = budget(ws); const [plain, role] = STAGE_INFO[ws] || ["", ""];
    const tk = takt();
    const rows = here.slice().sort((x, y) => stageSince(x.task) - stageSince(y.task)).map((f) => {
      const lu = unitById(f.task) || { id: f.task, status: f.stage };
      const pu = peek(f.task);
      let gates = "not measured yet"; let lastTool = "";
      if (pu) {
        const a = latestAttempt(pu); const seg = segFor(pu, a); const cs = checkSummary(pu, seg);
        if (cs.text) gates = cs.text;
        const fin = finishedOf(seg); if (startFailure(fin)) gates = failureTitle(startFailure(fin));
        if (a && isRunning(lu)) { if (!S.turns[f.task + "/" + a]) loadTurns(f.task, a); const tl = mergedTurns(f.task, a).filter((t) => t.kind === "tool").pop(); if (tl) lastTool = toolKind(tl.tool) + " " + (tl.detail || ""); }
      }
      return h("button", { class: "srow navitem", type: "button", onclick: () => openUnit(f.task, { ws }), title: f.task },
        h("span", { class: "ell" }, markFor(lu), " ", h("b", null, titleOf(lu) || f.task), h("span", { class: "muted mono" }, "  " + f.task)),
        h("span", { class: "num" }, live(stageSince(f.task), "late", b)),
        h("span", { class: "muted ell" }, shortModel(f.model) || "–"),
        h("span", { class: "mono muted ell", title: lastTool }, lastTool || "–"),
        h("span", { class: "muted ell" }, gates));
    });
    return h("div", { class: "pane" }, crumbs([["The line", () => openLine()], [ws, null]]),
      h("div", { class: "line scroller" }, lineHeader(ws, [plain + " · budget " + mmss(b) + (tk ? " · cycle " : ""), tk ? taktLive() : null]),
        h("div", { class: "stage-strip", role: "group", "aria-label": "Stages" }, STAGES.map((s) => h("button", { class: "seg-b" + (s === ws ? " on" : ""), type: "button", "aria-pressed": String(s === ws), onclick: () => go({ view: "stage", ws: s }, { replace: true }) }, s, " ", h("span", { class: "count" }, String(unitsIn(s).length))))),
        h("section", { class: "sect", "aria-label": "Units in " + ws },
          h("div", { class: "sect-h" }, h("h2", null, "In " + ws + " now ", h("span", { class: "count" }, String(here.length))), h("span", { class: "muted small", title: role }, role)),
          here.length ? h("div", { class: "stable" },
            h("div", { class: "shead", "aria-hidden": "true" }, h("span", null, "Unit"), h("span", null, "Time in stage"), h("span", null, "Worker"), h("span", null, "Last tool call"), h("span", null, "Checks")), rows)
            : empty("inbox", "Nothing in " + ws + " right now", ws === "Delivery" ? landedToday().length + " landed today." : "Units appear here while they are in this stage.", ["See history", () => openHistory({ range: "7d" })]))));
  }

  // ------------------------------------------------------------------ history
  const OUTCOMES = [["", "All"], ["landed", "Landed"], ["open", "Open"], ["sentback", "Sent back"], ["dropped", "Rejected or withdrawn"]];
  const outcomeMatch = (u, o) => !o || (o === "landed" ? isLanded(u) : o === "dropped" ? DROPPED.has(u.status) : o === "sentback" ? u.status === "needs-correction" : o === "open" ? !isLanded(u) && !DROPPED.has(u.status) : true);
  function drawHistory() {
    const H = S.hist;
    const days = (RANGES.find((x) => x[0] === H.range) || RANGES[1])[2];
    const since = days ? midnight() - (days - 1) * 86400000 : 0;
    const q = H.q.trim().toLowerCase();
    const inRange = S.units.filter((u) => !since || toMs(u.updatedAt) >= since).sort((a, b) => String(b.updatedAt || "").localeCompare(String(a.updatedAt || "")));
    const list = inRange.filter((u) => outcomeMatch(u, H.outcome) && (!q || [u.id, u.title, u.status, u.model].join(" ").toLowerCase().includes(q)));
    const shown = list.slice(0, H.shown);
    const rows = []; let day = null;
    for (const u of shown) {
      const k = dayKey(u.updatedAt);
      if (k !== day) { day = k; rows.push(h("div", { class: "hday" }, dayLabel(u.updatedAt), h("span", { class: "muted" }, " · " + new Date(toMs(u.updatedAt)).toLocaleDateString()))); }
      const n = u.attempt ? +(String(u.attempt).match(/\d+/) || [1])[0] + (String(u.attempt).startsWith("c") ? 1 : 0) : 0;
      rows.push(h("button", { class: "hrow navitem", type: "button", onclick: () => openUnit(u.id), title: u.id + " · " + fullTime(u.updatedAt) },
        h("span", { class: "ell" }, h("b", null, titleOf(u)), h("span", { class: "muted mono" }, "  " + u.id)), statusPill(u),
        h("span", { class: "num" }, n ? String(n) : "–"), h("span", { class: "muted ell" }, shortModel(u.model) || "–"), h("span", { class: "num" }, money(u.cost)), h("span", { class: "muted num" }, hhmm(u.updatedAt))));
    }
    const qin = h("input", { class: "field hsearch", type: "search", placeholder: "Search titles, ids, models", "aria-label": "Search history", value: H.q });
    qin.addEventListener("input", () => { H.q = qin.value; H.shown = PAGE; const pos = qin.selectionStart; refreshView(); const n = document.querySelector(".hsearch"); if (n) { n.focus(); n.setSelectionRange(pos, pos); } });
    const landed = inRange.filter(isLanded).length, dropped = inRange.filter((u) => DROPPED.has(u.status)).length;
    return h("div", { class: "pane" }, crumbs([["History", null]]),
      h("div", { class: "line scroller hist" },
        h("header", { class: "lhead" }, h("div", { class: "ttl" }, h("h1", null, "History"),
          h("div", { class: "meta num" }, plural(inRange.length, "unit") + " · " + landed + " landed · " + dropped + " rejected or withdrawn"))),
        h("div", { class: "hbar" },
          h("div", { class: "seg", role: "group", "aria-label": "Range" }, RANGES.map(([k, label]) => h("button", { class: "seg-b", type: "button", "aria-pressed": String(H.range === k), onclick: () => { H.range = k; H.shown = PAGE; refreshView(); } }, label))),
          h("div", { class: "seg", role: "group", "aria-label": "Outcome" }, OUTCOMES.map(([k, label]) => h("button", { class: "seg-b", type: "button", "aria-pressed": String(H.outcome === k), onclick: () => { H.outcome = k; H.shown = PAGE; refreshView(); } }, label))),
          qin),
        list.length ? h("div", { class: "hlist", role: "list" },
          h("div", { class: "hhead", "aria-hidden": "true" }, h("span", null, "Unit"), h("span", null, "Outcome"), h("span", null, "Attempts"), h("span", null, "Model"), h("span", null, "Cost"), h("span", null, "Updated")), rows)
          : empty("clock", "No units match", "Try a longer range or clear the filters.", ["Clear filters", () => { Object.assign(H, { outcome: "", q: "", range: "all", shown: PAGE }); refreshView(); }]),
        shown.length < list.length ? h("button", { class: "btn sm", type: "button", style: "align-self:flex-start", onclick: () => { H.shown += PAGE; refreshView(); } }, "Show " + Math.min(PAGE, list.length - shown.length) + " more of " + (list.length - shown.length)) : null));
  }

  // ------------------------------------------------------------------ command palette (Ctrl+K; ">" = Advanced raw command)
  let palSel = 0; let palItems = [];
  function openPalette(prefill) {
    $("palette").hidden = false; const inp = $("palette-input");
    inp.value = prefill || ""; $("palette-out").replaceChildren(); $("palette-list").hidden = false;
    palSel = 0; drawPalette(); inp.focus(); inp.setSelectionRange(inp.value.length, inp.value.length);
  }
  function closePalette() { $("palette").hidden = true; }
  function paletteItems(q) {
    const items = []; const ql = q.toLowerCase(); const m = (s) => !ql || String(s).toLowerCase().includes(ql);
    const ACT = [["New work", "Ctrl+N", () => goHome(true)], ["Home", "", () => goHome()], ["The line", "", () => openLine()], ["History", "", () => openHistory()], ["Tool room", "", () => openLine({ focus: "shop:Tool room" })], ["Back", "Alt+←", back]];
    if (S.route.view === "unit") { const id = S.route.id; ACT.push(["View the changes", "", () => openDiff(id)], ["Toggle the brief and files panel", "", () => { S.inspOpen = !inspVisible(); refreshView(); }], ["Measure the checks again", "", () => act("validate", id, "")]); }
    ACT.push(["Run a raw flywheel command (Advanced)", ">", () => openPalette(">")]);
    for (const [label, hint, fn] of ACT) if (m(label)) items.push({ group: "Actions", icon: "bolt", label, hint, fn });
    for (const w of STAGES) if (m(w)) items.push({ group: "Stages", icon: "ws", label: w, hint: unitsIn(w).length + " now", fn: () => openStage(w) });
    const units = S.units.filter((u) => m(u.id) || m(u.title || "") || (ql && m(unitState(u).label))).slice(0, ql ? 12 : 6);
    for (const u of units) items.push({ group: "Units", icon: "unit", label: titleOf(u), hint: u.id + " · " + unitState(u).label, fn: () => openUnit(u.id) });
    if (ql) {
      const files = [];
      const add = (path, id) => { if (m(path) && !files.some((x) => x.path === path && x.id === id)) files.push({ path, id }); };
      if (S.unit) for (const f of S.unit.files || []) add(f.path, S.unit.task);
      for (const u of S.units) for (const p of u.owns || []) add(p, u.id);
      for (const f of files.slice(0, 8)) items.push({ group: "Files", icon: "file", label: f.path, hint: f.id, fn: () => openDiff(f.id, f.path) });
    }
    return items;
  }
  function drawPalette() {
    const inp = $("palette-input"); const v = inp.value; const adv = v.startsWith(">");
    $("palette-adv").hidden = !adv;
    const list = $("palette-list");
    if (adv) { palItems = []; fill(list, h("div", { class: "pal-adv" }, "Runs ", h("span", { class: "mono" }, "flywheel " + (v.slice(1).trim() || "<command>")), " in the project, exactly as a terminal would. Enter runs it in the background; a toast follows it and can stop it.")); return; }
    palItems = paletteItems(v.trim());
    if (palSel >= palItems.length) palSel = Math.max(0, palItems.length - 1);
    const kids = []; let grp = null;
    palItems.forEach((it, i) => {
      if (it.group !== grp) { grp = it.group; kids.push(h("div", { class: "pal-g", role: "presentation" }, grp)); }
      kids.push(h("button", { class: "pal-i", type: "button", role: "option", id: "pal-" + i, "aria-selected": String(i === palSel), onmousemove: () => { if (palSel !== i) { palSel = i; drawPalette(); } }, onclick: () => runPaletteItem(i) },
        icon(it.icon, 15), h("span", { class: "grow ell" }, it.label), it.hint ? h("span", { class: "muted small ell" }, it.hint) : null));
    });
    fill(list, kids.length ? kids : h("div", { class: "pal-adv" }, "Nothing matches. Type > to run a raw flywheel command."));
    inp.setAttribute("aria-activedescendant", palItems.length ? "pal-" + palSel : "");
    const sel = $("pal-" + palSel); if (sel) sel.scrollIntoView({ block: "nearest" });
  }
  function runPaletteItem(i) { const it = palItems[i]; if (!it) return; if (it.label.startsWith("Run a raw")) { it.fn(); return; } closePalette(); it.fn(); }
  // a raw command can run for minutes: close the palette, follow it in a toast that can stop it
  async function runRaw(cmd) {
    closePalette();
    const t0 = Date.now();
    const tst = toast(["Running ", h("span", { class: "mono" }, "flywheel " + clip(cmd, 48)), " · ", live(t0, "mmss")], "", ["Stop", async () => { await safe("Stop flywheel " + cmd, () => call("Stop")); }], { sticky: true, spin: true, keepOnAction: true });
    const r = await safe("flywheel " + cmd, () => call("Run", cmd));
    tst.remove();
    if (r) toast("flywheel " + clip(cmd, 40) + " · exit " + r.code + " · " + secs(r.millis !== undefined ? r.millis : Date.now() - t0), r.code === 0 ? "" : "bad", ["Show output", () => showOutput(cmd, r)], { sticky: r.code !== 0 });
    refresh();
  }
  function showOutput(cmd, r) {
    openPalette(">" + cmd);
    $("palette-list").hidden = true;
    fill($("palette-out"), resultCard({ ...r, bare: true, label: cmd }, "pal" + Date.now()));
  }

  // ------------------------------------------------------------------ refresh loops
  let refreshing = null; let refreshAgain = false;
  async function refresh() {
    if (refreshing) { refreshAgain = true; return refreshing; }
    refreshing = refreshOnce().finally(() => { refreshing = null; if (refreshAgain) { refreshAgain = false; refresh(); } });
    return refreshing;
  }
  async function refreshOnce() {
    if (!projectReady()) return;
    try {
      const [units, factory] = await Promise.all([safe("Read units", () => call("Units")), safe("Read the factory", () => call("Factory"))]);
      if (Array.isArray(units)) { S.units = units; if (!S.loaded) { S.loaded = true; baselineSeen(); } }
      if (factory) {
        S.factory = factory; S.factoryAt = toMs(factory.refreshed) || Date.now();
        if (factory.takt && factory.takt.budget) S.taktStart = S.factoryAt - factory.takt.elapsed * 1000;
      }
      S.now = Date.now();
      drawSidebar();
      const busyUI = openMenu || S.gloss || ($("view").contains(document.activeElement) && /TEXTAREA|INPUT/.test(document.activeElement.tagName));
      if (/home|line|stage|history|draft/.test(S.route.view) && !busyUI) refreshView();
      if (/unit|diff/.test(S.route.view)) await loadUnit();
    } catch (e) { banner("Refresh: " + errText(e)); }
  }
  async function refreshCost() { if (!projectReady()) return; const c = await safe("Read cost", () => call("Cost")); if (c) { S.cost = c; if (S.route.view === "unit" && S.tab === "cost") drawInspector(); } }
  function pollTurns() {
    if (!projectReady()) return;
    if (document.hidden || S.route.view !== "unit" || !S.unit) return;
    const lu = unitById(S.route.id); if (!lu || groupOf(lu) !== "in-flight") return;
    const a = selAttempt(); if (a === latestAttempt(S.unit)) loadTurns(S.route.id, a);
  }

  // ------------------------------------------------------------------ keyboard and wiring
  function listNav(e) {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const t = e.target;
    if (!t.classList || !(t.classList.contains("navitem"))) return;
    const scope = t.closest(".side, .hlist, .menu, .andon, .stable, .ncards") || document;
    const items = [...scope.querySelectorAll("button.navitem")].filter((b) => b.offsetParent !== null);
    const next = items[items.indexOf(t) + (e.key === "ArrowDown" ? 1 : -1)];
    if (next) { e.preventDefault(); next.focus(); }
  }
  function wire() {
    $("new-work").addEventListener("click", () => goHome(true));
    $("search").addEventListener("click", () => openPalette());
    $("nav-home").addEventListener("click", () => goHome());
    $("nav-line").addEventListener("click", () => openLine());
    $("nav-history").addEventListener("click", () => openHistory());
    $("nav-toolroom").addEventListener("click", () => openLine({ focus: "shop:Tool room" }));
    for (const t of ["brief", "files", "cost", "history"]) $("tab-" + t).addEventListener("click", () => { S.tab = t; drawInspector(); });
    $("insp").querySelector(".tabs").addEventListener("keydown", (e) => {
      if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
      const tabs = ["brief", "files", "cost", "history"]; let i = tabs.indexOf(S.tab);
      i = (i + (e.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length; S.tab = tabs[i]; drawInspector(); $("tab-" + S.tab).focus();
    });
    $("insp-close").addEventListener("click", () => { S.inspOpen = false; refreshView(); });
    $("palette").addEventListener("click", (e) => { if (e.target === $("palette")) closePalette(); });
    $("palette-input").addEventListener("input", () => { palSel = 0; $("palette-list").hidden = false; $("palette-out").replaceChildren(); drawPalette(); });
    $("palette-input").addEventListener("keydown", (e) => {
      const v = e.target.value;
      if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); if (palItems.length) { palSel = (palSel + (e.key === "ArrowDown" ? 1 : palItems.length - 1)) % palItems.length; drawPalette(); } }
      else if (e.key === "Enter") { e.preventDefault(); if (v.startsWith(">")) { if (v.slice(1).trim()) runRaw(v.slice(1).trim()); } else runPaletteItem(palSel); }
    });
    document.addEventListener("click", () => { closeMenu(); if (S.gloss) { S.gloss = false; refreshView(); } });
    document.addEventListener("keydown", listNav);
    document.addEventListener("keydown", (e) => {
      const mod = e.ctrlKey || e.metaKey; const k = e.key.toLowerCase();
      const typing = /TEXTAREA|INPUT|SELECT/.test(document.activeElement.tagName);
      if (mod && e.shiftKey && k === "p") { e.preventDefault(); openPalette(">"); return; }
      if (mod && !e.shiftKey && k === "k") { e.preventDefault(); $("palette").hidden ? openPalette() : closePalette(); return; }
      if (mod && !e.shiftKey && k === "n") { e.preventDefault(); goHome(true); return; }
      if (e.altKey && e.key === "ArrowLeft") { e.preventDefault(); back(); return; }
      if (!typing && e.key === "/") { e.preventDefault(); openPalette(); return; }
      if (!typing && (e.key === "End" || e.key === "Home") && $("convo") && $("palette").hidden) {
        e.preventDefault(); const c = $("convo");
        if (e.key === "End") toBottom(); else { c.scrollTop = 0; convoPinned = false; updateJump(); }
        return;
      }
      if (e.key === "Escape") {
        if (!$("palette").hidden) { closePalette(); return; }
        if (openMenu) { closeMenu(); return; }
        if (S.gloss) { S.gloss = false; refreshView(); return; }
        if (inspVisible() && window.innerWidth < 1280) { S.inspOpen = false; refreshView(); return; }
        if (!typing && S.route.view !== "home") back();
      }
    });
    window.addEventListener("resize", () => { if (S.route.view === "unit") drawInspector(); });
  }

  async function start() {
    wire();
    await connect();
    let p = null;
    try { p = await call("Project"); } catch (e) { p = null; }
    // a service without Project() runs inside one project already
    S.project = p && typeof p === "object" ? p : { dir: ".", name: "", branch: "", hasLedger: true, recent: [] };
    setInterval(tick, 1000);
    setInterval(refresh, UNITS_MS);
    setInterval(pollTurns, TURNS_MS);
    setInterval(refreshCost, COST_MS);
    await boot(true);
    updateStatus();
    setInterval(updateStatus, UPDATE_MS);
  }
  // load everything for the open project; called at start and after every switch
  async function boot(first) {
    loadSeen();
    if (!projectReady()) { render(); return; }
    const w = await safe("Read workers", () => call("Workers"));
    S.workers = Array.isArray(w) && w.length ? w : ["default"];
    S.worker = S.workers.includes("deepseek") ? "deepseek" : S.workers[0];
    if (S.mock && first) seedMockConversation();
    render();
    await refresh();
    refreshCost();
    if (!first) { render(); return; }
    // a preview deep link: #unit/<id>[/<attempt>], #line, #stage/<ws>, #history[/<range>], #diff/<id>[/<path>]
    if (location.hash.length > 1) {
      const parts = location.hash.slice(1).split("/").map(decodeURIComponent); const [v, a, b] = parts;
      if (v === "unit" && a) go({ view: "unit", id: a, attempt: b }, { replace: true });
      else if (v === "line") go({ view: "line" }, { replace: true });
      else if (v === "stage" && a) go({ view: "stage", ws: a }, { replace: true });
      else if (v === "history") { S.hist.range = a || "7d"; go({ view: "history" }, { replace: true }); }
      else if (v === "diff" && a) go({ view: "diff", id: a, path: parts.slice(2).join("/") || undefined }, { replace: true });
    } else render();
  }

  // ------------------------------------------------------------------ projects
  const baseName = (d) => String(d || "").replace(/[\\/]+$/, "").split(/[\\/]/).pop() || d;
  const recentOthers = () => ((S.project && S.project.recent) || []).filter((d) => d && d !== (S.project && S.project.dir));
  async function openProject() { const p = await safe("Open a project", () => call("OpenProject")); if (p) applyProject(p); }
  async function switchProject(dir) { const p = await safe("Switch to " + dir, () => call("SwitchProject", dir)); if (p) applyProject(p); }
  function applyProject(p) {
    const changed = !S.project || p.dir !== S.project.dir || p.hasLedger !== S.project.hasLedger;
    S.project = p;
    if (!changed) { render(); return; }
    // a different project: forget every view of the old one, then read the new one
    Object.assign(S, {
      route: { view: "home" }, back: [], units: [], factory: null, factoryAt: 0, taktStart: 0, cost: null, unitWorker: {},
      unitId: null, unit: null, unitErr: "", peeks: {}, turns: {}, diffs: {}, evidence: {}, local: {}, drafts: [],
      tab: "brief", inspOpen: null, days: new Set(), earlierShown: PAGE, open: new Set(), selFile: null,
      hist: { range: "7d", outcome: "", q: "", shown: PAGE }, loaded: false, gloss: false, pillSeen: new Set(), pillPrimed: new Set(),
    });
    homeDraft = "";
    closePalette(); closeMenu();
    $("banners").replaceChildren();
    if (projectReady()) toast("Opened " + repoName());
    boot(false);
  }
  function drawWelcome() {
    const p = S.project || {}; const noLedger = !!p.dir && p.hasLedger === false;
    const mark = h("span", { class: "wmark", "aria-hidden": "true" });
    mark.innerHTML = '<svg width="56" height="56" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="none" stroke="var(--accent)" stroke-width="2.2"/><circle cx="12" cy="12" r="3.5" fill="var(--accent)"/></svg>';
    const cmd = h("button", { class: "cmdchip", type: "button", title: "Copy the command", "aria-label": "Copy the command flywheel init", onclick: () => copy("flywheel init") }, h("span", { class: "mono" }, "flywheel init"), icon("copy", 13));
    const recent = recentOthers();
    return h("div", { class: "welcome scroller" }, h("div", { class: "wcard" }, mark,
      h("h1", null, noLedger ? (p.name || baseName(p.dir)) + " has no .flywheel ledger yet" : "Open a project"),
      noLedger ? h("p", { class: "wnote" }, "Run ", cmd, " in ", h("span", { class: "mono" }, p.dir), " to create the ledger, then open it again.")
        : h("p", { class: "muted" }, "flywheel builds inside your repository: the lead plans units, workers build them, flywheel measures."),
      h("div", { class: "acts-row center" },
        h("button", { class: "btn pri lgbtn", type: "button", onclick: openProject }, noLedger ? "Open another project" : "Open a project"),
        noLedger ? h("button", { class: "btn lgbtn", type: "button", onclick: () => switchProject(p.dir) }, "Check again") : null),
      recent.length ? h("section", { class: "wrecent", "aria-label": "Recent projects" }, h("div", { class: "lbl" }, "Recent projects"),
        h("div", { class: "hlist" }, recent.map((d) => h("button", { class: "wrow navitem", type: "button", title: d, onclick: () => switchProject(d) },
          icon("file", 15), h("b", { class: "ell" }, baseName(d)), h("span", { class: "muted mono ell" }, d), icon("right", 12, 2.5))))) : null,
      h("p", { class: "wfoot muted" }, "A project is a git repository with a .flywheel ledger. New to flywheel? Run ", noLedger ? h("span", { class: "mono" }, "flywheel init") : cmd, " in your repository first.")));
  }

  // the sample conversation the design mockup shows, so the preview reads like the real flow
  function seedMockConversation() {
    const at = Date.now() - 260000;
    local("theme-tokens").origin = {
      kind: "ask", key: "seed", at, replyAt: at + 20000,
      text: "Add a dark mode to the settings screen. It should follow the OS by default, with a toggle to override.",
      sent: "Add a dark mode to the settings screen. It should follow the OS by default, with a toggle to override.",
      reply: "I split this into two units so the theme tokens land before the toggle uses them. Both briefs are ready; each has its own checks.",
      raw: { text: "I split this into two units…", briefs: [{ id: "theme-tokens" }, { id: "settings-toggle" }] },
      briefs: [
        { id: "theme-tokens", title: "Light and dark colour tokens", body: "owns: web/theme.css\ngate: npm run build\ngate: npm run lint\ngate: npm test -- theme\ngate: contrast-check web/theme.css", state: "planned", approvedAt: at + 60000 },
        { id: "settings-toggle", title: "System, Light, Dark control in Settings", body: "owns: web/settings.tsx\ngate: npm run build\ngate: npm run lint\ngate: npm test -- settings\n\nAdd a three-way control (System, Light, Dark) that sets data-theme and remembers the choice.", state: "waits", waits: "the colour tokens", approvedAt: at + 60000 },
      ],
    };
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
