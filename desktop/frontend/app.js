// flywheel desktop: a conversation over the flywheel harness.
// Every value from the service is set with textContent (or built by md.js), never parsed as HTML.
// Service: wails.Call.ByName("main.App.<Method>", ...args). Without the Wails runtime the
// preview service in mock.js (window.FLYWHEEL_MOCK) stands in with the same shapes.
//
// Navigation is a stack of routes; every drilled view has breadcrumbs and Back (Alt+Left, Esc):
//   home | draft{id} | line{ws?, history?} | unit{id, attempt?, focus?, ws?} | diff{id, path?, ws?, attempt?}
(() => {
  "use strict";

  const UNITS_MS = 4000;   // Units + Factory refresh, never faster
  const TURNS_MS = 2000;   // worker turns, only while a unit is in flight and open
  const COST_MS = 20000;
  const PAGE = 40;         // Earlier and History rows per page
  const GROUPS = [["needs-you", "Needs you"], ["in-flight", "In flight"], ["in-review", "In review"], ["landed-today", "Landed today"], ["earlier", "Earlier"]];
  const WORKSHOPS = ["Intake", "Planning", "Design", "Test design", "Build", "QC", "Delivery"];
  const BUDGET = { Intake: 60, Planning: 60, Design: 120, "Test design": 120, Build: 300, QC: 120, Delivery: 120 };
  const STATIONS = { Intake: [], Planning: ["queue"], Design: [], "Test design": [], Build: ["build"], QC: ["measure", "inspect"], Delivery: ["land"] };
  const READONLY = new Set(["landed", "rejected", "withdrawn", "scrap"]);
  const RUNNING = new Set(["dispatched", "running", "started", "building"]);
  const IDEAS = ["Fix the failing CI job on Windows", "Why did claim-effort fail review?", "Add tests for the export flow", "Plan next week from open issues"];
  const RANGES = [["today", "Today", 1], ["7d", "7 days", 7], ["30d", "30 days", 30], ["all", "All", 0]];

  const S = {
    route: { view: "home" }, back: [],
    units: [], factory: null, cost: null, workers: [], worker: null,
    unitId: null, unit: null, unitErr: "",
    turns: {}, diffs: {}, evidence: {}, local: {}, drafts: [],
    tab: "brief", inspOpen: null, search: "",
    collapsed: new Set(["earlier"]), days: new Set(), earlierShown: PAGE,
    open: new Set(), selFile: null, range: "today", histFilter: "", histShown: PAGE,
    seen: {}, convoSig: "", mock: false, loaded: false,
  };

  // ------------------------------------------------------------------ DOM helpers
  const $ = (id) => document.getElementById(id);
  function h(tag, props, ...kids) {
    const e = document.createElement(tag);
    if (props) {
      for (const [k, v] of Object.entries(props)) {
        if (v === null || v === undefined || v === false) continue;
        if (k === "class") e.className = v;
        else if (k === "text") e.textContent = v;
        else if (k === "style") e.style.cssText = v;
        else if (k === "value") e.value = v;
        else if (k.startsWith("on") && typeof v === "function") e.addEventListener(k.slice(2), v);
        else e.setAttribute(k, v === true ? "" : String(v));
      }
    }
    for (const c of kids.flat(Infinity)) {
      if (c === null || c === undefined || c === false) continue;
      e.append(c.nodeType ? c : document.createTextNode(String(c)));
    }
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
    unit: '<circle cx="12" cy="12" r="8"/>', ws: '<path d="M3 12h4l3-7 4 14 3-7h4"/>', bolt: '<path d="M13 3 4 14h7l-1 7 9-11h-7z"/>', term: '<path d="m5 8 4 4-4 4M12 16h7"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>', inbox: '<path d="M3 13h5l1 3h6l1-3h5"/><path d="M5 5h14l2 8v6H3v-6z"/>',
  };
  function icon(name, size = 16, sw = 2) {
    const t = document.createElement("template");
    t.innerHTML = `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${sw}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name]}</svg>`;
    return t.content.firstChild;
  }
  const md = (text) => (window.fwMarkdown ? window.fwMarkdown(text) : h("p", null, text));

  // ------------------------------------------------------------------ formatting
  const toDate = (v) => (v === undefined || v === null || v === "" ? null : typeof v === "number" ? new Date(v < 1e12 ? v * 1000 : v) : new Date(v));
  const pad = (n) => String(n).padStart(2, "0");
  function hhmm(v) { const d = toDate(v); return d && !isNaN(d) ? pad(d.getHours()) + ":" + pad(d.getMinutes()) : ""; }
  function fullTime(v) { const d = toDate(v); return d && !isNaN(d) ? d.toLocaleString() : ""; }
  function agoSec(v) { const d = toDate(v); return d && !isNaN(d) ? Math.max(0, (Date.now() - d.getTime()) / 1000) : null; }
  function ago(sec) {
    if (sec === null || sec === undefined) return "";
    if (sec < 60) return "now";
    if (sec < 3600) return Math.floor(sec / 60) + "m";
    if (sec < 86400) return Math.floor(sec / 3600) + "h";
    return Math.floor(sec / 86400) + "d";
  }
  function dayKey(v) { const d = toDate(v); return d && !isNaN(d) ? d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()) : "undated"; }
  function dayLabel(v) {
    const d = toDate(v);
    if (!d || isNaN(d)) return "Undated";
    const k = dayKey(d), now = new Date();
    if (k === dayKey(now)) return "Today";
    if (k === dayKey(new Date(now - 86400000))) return "Yesterday";
    return d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short" }) + (d.getFullYear() !== now.getFullYear() ? " " + d.getFullYear() : "");
  }
  function mmss(sec) { sec = Math.max(0, Math.round(sec)); return Math.floor(sec / 60) + ":" + pad(sec % 60); }
  const money = (n) => "$" + (Number(n) || 0).toFixed(2);
  function shortModel(m) { return m ? String(m).split("/").pop().replace(/-(\d+)-(\d+)$/, " $1.$2").replace(/-/g, " ") : ""; }
  function kTokens(n) { n = Number(n) || 0; return n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? Math.round(n / 1e3) + "k" : String(n); }
  function gateLabel(cmd) {
    let s = String(cmd || "").trim();
    const m = s.match(/-run '([^']+)'/);
    if (s.startsWith("out=$(") && m) s = "test " + m[1];
    else if (s.startsWith("test -z") && s.includes("gofmt")) s = "gofmt";
    else if (s.startsWith("git diff --check")) s = "diff --check";
    return s.length > 30 ? s.slice(0, 28) + "…" : s;
  }
  const secs = (ms) => (ms >= 10000 ? Math.round(ms / 1000) + "s" : (ms / 1000).toFixed(1) + "s");
  const clip = (s, n) => (String(s).length > n ? String(s).slice(0, n - 1) + "…" : String(s));

  // ------------------------------------------------------------------ service
  function call(method, ...args) {
    if (S.mock) return window.FLYWHEEL_MOCK[method](...args);
    return window.wails.Call.ByName("main.App." + method, ...args);
  }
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
      icon("alert", 16), h("span", { class: "grow wrap", text }),
      h("button", { class: "iconbtn", type: "button", "aria-label": "Dismiss", onclick: () => b.remove() }, icon("x", 14)));
    b.dataset.text = text;
    box.append(b);
  }
  function toast(text, kind, action) {
    const t = h("div", { class: "toast" + (kind ? " " + kind : ""), role: "status" },
      icon(kind === "bad" ? "alert" : "check", 16, 2.5), h("span", { class: "grow wrap" }, text),
      action ? h("button", { class: "btn sm", type: "button", onclick: () => { t.remove(); action[1](); } }, action[0]) : null,
      h("button", { class: "iconbtn", type: "button", "aria-label": "Dismiss", onclick: () => t.remove() }, icon("x", 14)));
    $("toasts").append(t);
    setTimeout(() => t.classList.add("out"), 4200);
    setTimeout(() => t.remove(), 4600);
  }
  const errText = (e) => (e && (e.message || e.toString())) || "unknown error";
  async function safe(label, fn) { try { return await fn(); } catch (e) { banner(label + ": " + errText(e)); return undefined; } }
  function copy(text) {
    const done = () => toast("Copied to the clipboard");
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, () => banner("Copy failed: the clipboard is not available here"));
    else banner("Copy failed: the clipboard is not available here");
  }

  // ------------------------------------------------------------------ seen / new activity
  function loadSeen() { if (S.mock) { S.seen = {}; return; } try { S.seen = JSON.parse(localStorage.getItem("flywheel.seen") || "{}"); } catch (e) { S.seen = {}; } }
  function saveSeen() { if (S.mock) return; try { localStorage.setItem("flywheel.seen", JSON.stringify(S.seen)); } catch (e) { /* storage may be unavailable */ } }
  function baselineSeen() { let changed = false; for (const u of S.units) if (!(u.id in S.seen)) { S.seen[u.id] = u.updatedAt || ""; changed = true; } if (changed) saveSeen(); }
  const isNew = (u) => u && S.seen[u.id] !== undefined && (u.updatedAt || "") !== S.seen[u.id] && !(S.route.view === "unit" && S.route.id === u.id);
  function markSeen(id) { const u = unitById(id); if (u) { S.seen[id] = u.updatedAt || ""; saveSeen(); } }

  // ------------------------------------------------------------------ derived data
  const unitById = (id) => S.units.find((u) => u.id === id);
  const factoryUnit = (id) => ((S.factory && S.factory.units) || []).find((u) => u.task === id);
  const isRunning = (u) => !!u && u.group === "in-flight" && (RUNNING.has(u.status) || (factoryUnit(u.id) || {}).station === "build");
  const isReadOnly = (u, lu) => READONLY.has((u && u.status) || (lu && lu.status) || "");
  function markFor(u) {
    const s = u.status;
    if (u.group === "needs-you") return h("span", { class: "dot need", title: "needs you" });
    if (s === "failed" || s === "stalled" || s === "silent" || s === "rejected") return h("span", { class: "mark bad", title: s }, icon("x", 12, 3));
    if (s === "withdrawn" || s === "scrap") return h("span", { class: "mark gone", title: s }, icon("x", 12, 2.5));
    if (u.group === "in-flight") return isRunning(u) ? h("span", { class: "dot run", title: "running" }) : h("span", { class: "dot queued", title: "queued" });
    if (u.group === "in-review") return h("span", { class: "dot review", title: "needs correction" });
    if (s === "landed") return h("span", { class: "mark " + (u.group === "earlier" ? "gone" : "ok"), title: "landed" }, icon("check", 14, 3));
    return h("span", { class: "dot queued", title: s });
  }
  function stationOf(id) {
    const f = factoryUnit(id); if (f && f.station) return f.station;
    const u = unitById(id); if (!u) return "";
    if (u.status === "landed") return "landed";
    if (u.group === "in-flight") return isRunning(u) ? "build" : "queue";
    return "measure";
  }
  const workshopOfStation = (st) => ({ queue: "Planning", build: "Build", measure: "QC", inspect: "QC", land: "Delivery", landed: "Delivery" }[st] || "");
  function stationCounts() {
    const c = {}; const oldest = {};
    for (const u of (S.factory && S.factory.units) || []) {
      c[u.station] = (c[u.station] || 0) + 1;
      if (u.station !== "landed") oldest[u.station] = Math.max(oldest[u.station] || 0, u.last_age || 0);
    }
    const g = (k) => S.units.filter((u) => u.group === k).length;
    const n = (name) => STATIONS[name].reduce((a, s) => a + (c[s] || 0), 0);
    return {
      Intake: 0, Planning: n("Planning"), Design: 0, "Test design": 0, Build: n("Build"), QC: n("QC"), Delivery: n("Delivery"),
      landedToday: g("landed-today"), needs: g("needs-you"),
      oldest: { Planning: oldest.queue, Build: oldest.build, QC: Math.max(oldest.measure || 0, oldest.inspect || 0) || undefined, Delivery: oldest.land },
    };
  }
  const unitsIn = (ws) => ((S.factory && S.factory.units) || []).filter((u) => STATIONS[ws].includes(u.station));
  const takt = () => { const t = S.factory && S.factory.takt; return t && t.budget ? t : null; };
  const budget = (name) => ((S.factory && S.factory.budgets) || {})[name] || BUDGET[name];
  function leadName() { const l = S.factory && S.factory.staffing && S.factory.staffing.lead; return l && l !== "not registered" ? l : "claude"; }
  function workerLabel() { const line = ((S.factory && S.factory.lines) || []).find((l) => l.name === S.worker); return line && line.model ? shortModel(line.model) : S.worker || "default"; }
  const latestAttempt = (u) => (u && u.attempts && u.attempts.length ? u.attempts[u.attempts.length - 1] : "");
  const local = (id) => (S.local[id] = S.local[id] || { items: [], ui: {} });
  const selAttempt = () => (S.route.attempt && S.unit && (S.unit.attempts || []).includes(S.route.attempt) ? S.route.attempt : latestAttempt(S.unit));

  // the timeline split at each dispatch: segment 0 is the plan, then one segment per attempt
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
    return { e: f, steps: g(/steps=(\d+)/), cost: g(/cost=\$([\d.]+)/), rc: g(/rc=(\d+)/), wrote: g(/wrote (\d+) files?/) };
  }
  function gateResults(seg) {
    const res = {}; let owns = null;
    for (const e of seg.events) {
      if (e.kind === "validated") {
        const m = String(e.line).match(/^gate (\d+): (\w+)/);
        if (!m) continue;
        const ms = String(e.line).match(/in (\d+)ms/);
        const ev = String(e.line).match(/\(([^)]*evidence[^)]*)\)/);
        const r = res[m[1]] || (res[m[1]] = { runs: [] });
        Object.assign(r, { pass: m[2] === "pass", ms: ms ? +ms[1] : null, evidence: ev ? ev[1] : r.evidence, line: e.line, e });
        r.runs.push(e);
      } else if (e.kind === "owns_checked") owns = { ok: /owns check: ok/.test(e.line), e };
    }
    return { res, owns };
  }
  // merge "result" turns into their tool turn by id; keep the order the turns arrived in
  function mergedTurns(id, a) {
    const t = S.turns[id + "/" + a];
    if (!t) return [];
    const out = []; const byId = {};
    for (const turn of t.list) {
      if (turn.kind === "result") {
        const tool = byId[turn.id];
        if (tool) Object.assign(tool, { output: turn.output, isError: turn.isError, truncated: turn.truncated, millis: turn.millis !== undefined ? turn.millis : tool.millis });
        continue;
      }
      const c = { ...turn };
      if (c.kind === "tool" && c.id) byId[c.id] = c;
      out.push(c);
    }
    return out;
  }
  function fileStat(path) { const f = ((S.unit && S.unit.files) || []).find((x) => x.path === path); return f || null; }

  // ------------------------------------------------------------------ navigation
  function go(route, opts = {}) {
    if (!opts.replace) S.back.push(S.route);
    if (S.back.length > 100) S.back.shift();
    S.route = route;
    onRoute(opts);
  }
  function back() {
    const r = S.back.pop();
    if (!r) { if (S.route.view !== "home") { S.route = { view: "home" }; onRoute({}); } return; }
    S.route = r;
    onRoute({});
  }
  function onRoute(opts) {
    const r = S.route;
    if ((r.view === "unit" || r.view === "diff") && r.id !== S.unitId) { S.unitId = r.id; S.unit = null; S.unitErr = ""; S.selFile = r.path || null; loadUnit(); }
    if (r.view === "unit" || r.view === "diff") markSeen(r.id);
    if (r.view === "diff") loadDiff(r.id);
    if (r.focus) S.open.add(r.focus);
    S.convoSig = "";
    render();
    if (r.focus && !opts.noScroll) requestAnimationFrame(() => scrollToKey(r.focus));
    else if (r.view === "line" && (r.ws || r.history)) requestAnimationFrame(() => scrollToKey(r.history ? "history" : "ws:" + r.ws));
  }
  function scrollToKey(key) { const e = document.querySelector(`[data-key="${CSS.escape(key)}"]`); if (e) { e.scrollIntoView({ block: "center", behavior: reduced() ? "auto" : "smooth" }); e.focus({ preventScroll: true }); } }
  const reduced = () => window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const lineWs = () => (S.route.view === "line" ? S.route.ws : S.route.ws);
  function openUnit(id, extra) { go({ view: "unit", id, ws: lineWs(), ...(extra || {}) }); }
  function openDiff(id, path, extra) { go({ view: "diff", id, path, ws: S.route.ws, attempt: S.route.attempt, ...(extra || {}) }); }
  function openLine(extra) { go({ view: "line", ...(extra || {}) }); }
  function goHome(focus) { go({ view: "home" }); if (focus) setTimeout(() => { const t = document.querySelector(".home textarea"); if (t) t.focus(); }, 0); }

  // toggle an expandable item; in a unit view an opened tool turn becomes the deepest breadcrumb
  function toggle(key, label) {
    if (S.open.has(key)) { S.open.delete(key); if (S.route.focus === key) S.route = { ...S.route, focus: undefined, focusLabel: undefined }; }
    else { S.open.add(key); if (label && S.route.view === "unit") S.route = { ...S.route, focus: key, focusLabel: label }; }
    refreshView();
  }
  function refreshView() {
    const k = document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.key : null;
    const sc = document.querySelector(".view .scroller");
    const top = sc ? sc.scrollTop : 0;
    S.convoSig = "";
    render(true);
    const sc2 = document.querySelector(".view .scroller");
    if (sc2) sc2.scrollTop = top;
    if (k) { const e = document.querySelector(`[data-key="${CSS.escape(k)}"]`); if (e) e.focus({ preventScroll: true }); }
  }

  function render(keep) {
    drawSidebar();
    const view = $("view");
    const r = S.route;
    view.classList.toggle("enter", !keep);
    if (r.view === "home") fill(view, drawHome());
    else if (r.view === "line") fill(view, drawLine());
    else if (r.view === "draft") fill(view, drawDraft());
    else if (r.view === "unit") fill(view, drawUnit());
    else if (r.view === "diff") fill(view, drawDiff());
    drawInspector();
    if (!keep) requestAnimationFrame(() => view.classList.remove("enter"));
  }

  // breadcrumbs: every level clickable, plus Back
  function crumbs(list) {
    const ol = h("ol", { class: "crumbs-list" });
    list.forEach(([label, fn], i) => {
      const last = i === list.length - 1;
      ol.append(h("li", null,
        i ? h("span", { class: "sep", "aria-hidden": "true" }, icon("right", 12, 2)) : null,
        last || !fn ? h("span", { class: "crumb cur", "aria-current": last ? "page" : null, title: label }, clip(label, 48))
          : h("button", { class: "crumb", type: "button", title: label, onclick: fn }, clip(label, 48))));
    });
    return h("nav", { class: "crumbs", "aria-label": "Breadcrumb" },
      h("button", { class: "iconbtn backbtn", type: "button", "aria-label": "Back (Alt+Left)", title: "Back (Alt+Left)", onclick: back, disabled: !S.back.length && S.route.view === "home" }, icon("left", 16)),
      ol);
  }
  function unitCrumbs(r, tail) {
    const list = [];
    if (r.ws) { list.push(["The line", () => openLine()]); list.push([r.ws, () => openLine({ ws: r.ws })]); }
    else list.push(["Home", () => goHome()]);
    list.push([r.id, () => go({ view: "unit", id: r.id, ws: r.ws })]);
    const a = r.attempt || latestAttempt(S.unit);
    if (a) list.push([a, () => go({ view: "unit", id: r.id, ws: r.ws, attempt: a })]);
    return list.concat(tail || []);
  }

  // ------------------------------------------------------------------ sidebar
  function drawSidebar() {
    const q = S.search.trim().toLowerCase();
    const keep = (u) => !q || [u.id, u.status, u.model, u.worker, u.verdict].join(" ").toLowerCase().includes(q);
    const box = $("groups");
    const focusId = document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.id : null;
    box.replaceChildren();
    if (!S.loaded) { box.append(h("div", { class: "group" }, [1, 2, 3, 4].map(() => h("div", { class: "skel row-skel" })))); }
    if (S.drafts.length) {
      const g = h("div", { class: "group" }, h("div", { class: "ghead" }, "Drafts · " + S.drafts.length));
      for (const d of S.drafts) {
        const sel = S.route.view === "draft" && S.route.id === d.id;
        g.append(h("button", { class: "row navitem" + (sel ? " selected" : ""), type: "button", "data-id": "draft:" + d.id, onclick: () => go({ view: "draft", id: d.id }) },
          h("span", { class: "dot queued" }), h("span", { class: "grow", text: d.title }), h("span", { class: "age", text: "draft" })));
      }
      box.append(g);
    }
    for (const [key, name] of GROUPS) {
      let list = S.units.filter((u) => u.group === key && keep(u));
      if (!list.length) continue;
      if (key === "earlier") list = list.slice().sort((a, b) => String(b.updatedAt || "").localeCompare(String(a.updatedAt || "")));
      const open = !S.collapsed.has(key) || !!q;
      const g = h("div", { class: "group" },
        h("button", { class: "ghead" + (key === "needs-you" ? " hot" : ""), type: "button", "aria-expanded": String(open), onclick: () => { S.collapsed.has(key) ? S.collapsed.delete(key) : S.collapsed.add(key); drawSidebar(); } },
          icon("down", 12, 2.5), name + " · " + list.length));
      if (open) {
        if (key !== "earlier") for (const u of list) g.append(unitRow(u, key));
        else {
          const shown = q ? list : list.slice(0, S.earlierShown);
          let day = null;
          for (const u of shown) {
            const k = dayKey(u.updatedAt);
            if (k !== day) {
              day = k;
              const dOpen = !S.days.has(k);
              const count = list.filter((x) => dayKey(x.updatedAt) === k).length;
              g.append(h("button", { class: "dayhead", type: "button", "aria-expanded": String(dOpen), onclick: () => { S.days.has(k) ? S.days.delete(k) : S.days.add(k); drawSidebar(); } },
                icon("down", 11, 2.5), h("span", { class: "grow" }, dayLabel(u.updatedAt)), h("span", { class: "age" }, String(count))));
            }
            if (!S.days.has(k)) g.append(unitRow(u, key));
          }
          if (shown.length < list.length) {
            g.append(h("button", { class: "row more navitem", type: "button", onclick: () => { S.earlierShown += PAGE; drawSidebar(); } },
              h("span", { class: "grow" }, "Show " + Math.min(PAGE, list.length - shown.length) + " more"), h("span", { class: "age" }, (list.length - shown.length) + " older")));
          }
        }
      }
      box.append(g);
    }
    if (S.loaded && !box.children.length) {
      box.append(q ? h("div", { class: "gempty" }, "No unit matches ", h("b", null, S.search), ".", h("button", { class: "linkbtn", type: "button", onclick: () => { $("search").value = ""; S.search = ""; drawSidebar(); } }, "Clear the search"))
        : h("div", { class: "gempty" }, "No units yet. Describe work on Home and the lead will plan it."));
    }
    if (focusId) { const r = box.querySelector(`[data-id="${CSS.escape(focusId)}"]`); if (r) r.focus({ preventScroll: true }); }

    for (const [id, v] of [["nav-home", "home"], ["nav-line", "line"]]) {
      const on = S.route.view === v;
      $(id).classList.toggle("selected", on);
      if (on) $(id).setAttribute("aria-current", "page"); else $(id).removeAttribute("aria-current");
    }
    const t = takt(); const c = stationCounts();
    $("nav-line-badge").textContent = t ? "takt " + mmss(t.elapsed) : c.Build + c.QC ? c.Build + c.QC + " on the floor" : "";
    const gaps = S.factory && S.factory.toolroom ? S.factory.toolroom.gaps : 0;
    $("nav-tool-badge").textContent = gaps ? gaps + (gaps === 1 ? " gap" : " gaps") : "";

    // workshops panel: every row opens The line at that workshop
    const wr = (label, ws, n, cls) => h("button", { class: "wr" + (cls ? " " + cls : ""), type: "button", onclick: () => openLine({ ws }), title: "Open The line at " + ws },
      h("span", null, (cls === "on" ? "● " : "") + label), h("span", { class: cls === "need" ? "need" : "n" }, n));
    fill($("workshops"),
      h("button", { class: "wh", type: "button", onclick: () => openLine() }, "WORKSHOPS"),
      wr("Intake", "Intake", String(c.Intake)),
      wr("Planning", "Planning", String(c.Planning), c.Planning && !c.Build ? "on" : ""),
      wr("Design ∥ Test design", "Design", String(c.Design + c["Test design"])),
      wr("Build", "Build", String(c.Build), c.Build ? "on" : ""),
      c.needs ? wr("QC", "QC", c.needs + " needs you", "need") : wr("QC", "QC", String(c.QC)),
      wr("Delivery", "Delivery", c.landedToday + " today"));
    const dir = (S.factory && (S.factory.repo || S.factory.dir)) || "";
    const repo = !dir || dir === "." ? "this project" : dir;
    const branch = (S.factory && S.factory.branch) || "main";
    fill($("project-wrap"), menuButton(h("button", { class: "row project", type: "button", "aria-label": "Project " + repo + " on " + branch },
      h("span", { class: "grow" }, h("b", null, repo), " ", h("span", { class: "muted" }, "· " + branch)), icon("down", 14)), "up", () => [
      ["Repository: " + repo + " (status)", () => openPalette(">status")],
      ["Branch: " + branch + " (recover report)", () => openPalette(">recover")],
      ["Switching projects is not in this build yet", null],
    ]));
  }
  function unitRow(u, key) {
    const sel = (S.route.view === "unit" || S.route.view === "diff") && S.route.id === u.id;
    const age = u.group === "in-flight" && !isRunning(u) ? "queued" : key === "earlier" ? hhmm(u.updatedAt) : key === "landed-today" ? "" : ago(agoSec(u.updatedAt));
    return h("button", { class: "row navitem" + (sel ? " selected" : ""), type: "button", "data-id": u.id, "aria-current": sel ? "page" : null,
      title: u.id + " · " + u.status + (u.model ? " · " + shortModel(u.model) : "") + (u.updatedAt ? " · " + fullTime(u.updatedAt) : ""), onclick: () => openUnit(u.id) },
      markFor(u), h("span", { class: "grow", text: key === "needs-you" ? "Review " + u.id : u.id }),
      isNew(u) ? h("span", { class: "newdot", title: "new activity", "aria-label": "new activity" }) : null,
      h("span", { class: "age", text: age }));
  }

  // ------------------------------------------------------------------ menus
  let openMenu = null;
  function closeMenu() { if (openMenu) { const b = openMenu.previousSibling; openMenu.remove(); openMenu = null; if (b && b.setAttribute) b.setAttribute("aria-expanded", "false"); } }
  function menuButton(btn, dir, items) {
    const wrap = h("span", { class: "picker" }, btn);
    btn.setAttribute("aria-haspopup", "menu");
    btn.setAttribute("aria-expanded", "false");
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (openMenu && openMenu.parentNode === wrap) { closeMenu(); return; }
      closeMenu();
      const m = h("div", { class: "menu " + dir, role: "menu" });
      for (const [label, fn, checked] of items()) {
        if (!fn) { m.append(h("div", { class: "menu-note", text: label })); continue; }
        m.append(h("button", { class: "row navitem", type: "button", role: checked === undefined ? "menuitem" : "menuitemradio", "aria-checked": checked === undefined ? null : String(!!checked),
          onclick: (ev) => { ev.stopPropagation(); closeMenu(); fn(); } }, h("span", { class: "grow", text: label })));
      }
      wrap.append(m);
      openMenu = m;
      btn.setAttribute("aria-expanded", "true");
      const first = m.querySelector("button");
      if (first) first.focus();
    });
    return wrap;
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
      ["New work", () => goHome(true)], ["Open The line", () => openLine()], ["Search everything (Ctrl+K)", () => openPalette()], ["Run a raw flywheel command (Advanced)", () => openPalette(">")],
    ]));
    bar.append(menuButton(h("button", { class: "btn sm", type: "button", "aria-label": "Worker: " + workerLabel() }, "Worker: " + workerLabel(), icon("down", 14)), "up", () =>
      S.workers.map((w) => [w, () => { S.worker = w; refreshView(); }, w === S.worker])));
    if (opts.leadButton) bar.append(menuButton(h("button", { class: "btn sm", type: "button" }, "Lead: " + leadName(), icon("down", 14)), "up", () => [
      ["Lead: " + leadName(), () => {}, true], ["Change staffing.lead in .flywheel/config.json", null]]));
    else bar.append(h("span", { class: "hint" }, "Lead: " + leadName() + " · land asks you first"));
    bar.append(h("button", { class: "btn pri send", type: "button", "aria-label": "Send", title: "Send (Enter)", onclick: send }, icon("up", 18, 2.25)));
    return { box: h("div", { class: "composer" }, ta, bar), ta };
  }

  // ------------------------------------------------------------------ shared pieces
  // an input/output pane: mono, scrollable, copyable, red when it is an error
  function ioPane(label, text, opts = {}) {
    const s = text === undefined || text === null ? "" : typeof text === "string" ? text : JSON.stringify(text, null, 2);
    const empty = !s.trim();
    return h("div", { class: "io" + (opts.error ? " err" : "") },
      h("div", { class: "io-h" },
        h("span", { class: "io-l" }, label), opts.note ? h("span", { class: "muted" }, opts.note) : null,
        opts.error ? h("span", { class: "io-tag" }, "error") : null,
        h("span", { class: "grow" }),
        empty ? null : h("button", { class: "iconbtn sm", type: "button", "aria-label": "Copy " + label.toLowerCase(), title: "Copy", onclick: () => copy(s) }, icon("copy", 14))),
      empty ? h("div", { class: "io-empty" }, opts.emptyText || "Nothing recorded.") : h("pre", { class: "io-pre", tabindex: "0" }, s));
  }
  function skeleton(n = 3) { return h("div", { class: "skel-stack", "aria-label": "Loading", role: "status" }, Array.from({ length: n }, (_, i) => h("div", { class: "skel", style: "width:" + [92, 74, 58, 80, 66][i % 5] + "%" }))); }
  function empty(iconName, title, text, action) {
    return h("div", { class: "empty" }, h("span", { class: "empty-i" }, icon(iconName, 22, 1.75)), h("b", null, title), text ? h("span", { class: "muted" }, text) : null,
      action ? h("button", { class: "btn sm", type: "button", onclick: action[1] }, action[0]) : null);
  }
  // a timeline event as a clickable line that opens its raw event
  function evRow(e, label) {
    const key = "ev:" + S.unitId + ":" + e.i;
    const open = S.open.has(key);
    return h("div", { class: "evwrap" },
      h("button", { class: "ev", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key, e.kind), title: fullTime(e.ts) },
        h("span", { class: "ev-t" }, hhmm(e.ts)), h("span", { class: "ev-k" }, (label || e.kind).replace(/_/g, " ")),
        h("span", { class: "ev-l" }, String(e.line || "").startsWith((label || e.kind).replace(/_/g, " ")) ? String(e.line).slice((label || e.kind).length).trim() : e.line), icon(open ? "down" : "right", 12, 2.5)),
      open ? h("div", { class: "xd" }, ioPane("Raw event", { ts: e.ts, kind: e.kind, attempt: e.attempt, line: e.line, ...Object.fromEntries(Object.entries(e).filter(([k]) => !["ts", "kind", "attempt", "line", "i"].includes(k))) })) : null);
  }
  function resultCard(r, key) {
    const ok = r.code === 0;
    const out = String(r.output || "").trim();
    const argv = Array.isArray(r.argv) ? r.argv.join(" ") : "";
    const k = "res:" + (key || r.at || r.label);
    const open = !S.open.has(k + ":closed");
    return h("div", { class: "result" + (r.bare ? " bare" : "") },
      h("button", { class: "rh mono", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k + ":closed") },
        h("span", { class: ok ? "ok-text" : "bad-text" }, ok ? "✓" : "✕"), h("span", { class: "grow", title: argv }, argv || r.label || ""),
        h("span", { class: ok ? "ok-text" : "bad-text" }, "exit " + r.code), h("span", { class: "muted" }, r.millis !== undefined ? secs(r.millis) : ""), icon(open ? "down" : "right", 12, 2.5)),
      open ? h("div", { class: "xd" }, ioPane("Input", argv), ioPane("Output", out.length > 40000 ? out.slice(-40000) : out, { error: !ok, emptyText: "The command printed nothing." })) : null);
  }

  // ------------------------------------------------------------------ Home
  let homeDraft = "";
  function drawHome() {
    const c = stationCounts();
    const out = (S.factory && S.factory.output) || {};
    const comp = composer({ label: "Describe new work", placeholder: "e.g. Add a dark mode to settings that follows the OS", value: homeDraft, leadButton: true, onInput: (v) => (homeDraft = v), onSend: (t) => askNew(t) });
    const stat = (label, n, sub, hot, ws) => h("button", { class: "stat" + (hot ? " hot" : ""), type: "button", title: "Open The line at " + ws, onclick: () => openLine({ ws }) },
      h("div", { class: "l" }, label), h("div", { class: "v" }, S.factory ? String(n) : "–"), h("div", { class: "s" }, sub));
    const oldest = (k) => (c.oldest[k] ? "oldest " + ago(c.oldest[k]).replace("now", "<1m") : "none waiting");
    const lines = ((S.factory && S.factory.lines) || []).filter((l) => l.name !== "default").sort((a, b) => (b.busy || 0) - (a.busy || 0) || a.name.localeCompare(b.name));
    const fig = (label, value, fn, title) => h("button", { class: "fig", type: "button", onclick: fn, title }, label + " ", h("b", null, value));
    return h("div", { class: "home scroller" },
      h("div", { class: "hero" }, h("h1", null, "What should the factory build?"), h("p", null, "Describe the work. The lead plans units, you approve, workers build, flywheel measures.")),
      comp.box,
      h("div", { class: "chips" }, IDEAS.map((idea) => h("button", { class: "chip", type: "button", onclick: () => { comp.ta.value = idea; homeDraft = idea; comp.ta.focus(); } }, idea))),
      h("section", { class: "today", "aria-label": "Factory today" },
        h("div", { class: "today-h" }, h("h2", null, "FACTORY TODAY"), h("button", { class: "linkbtn", type: "button", onclick: () => { S.range = "7d"; openLine({ history: true }); } }, "See history", icon("right", 12, 2.5))),
        S.factory ? h("div", { class: "stats" },
          stat("Planning", c.Planning, oldest("Planning"), false, "Planning"),
          stat("Build", c.Build, oldest("Build"), c.Build > 0, "Build"),
          stat("QC", c.QC, c.needs ? c.needs + " needs you" : oldest("QC"), false, "QC"),
          stat("Delivered", c.landedToday, "today", false, "Delivery")) : h("div", { class: "stats" }, [1, 2, 3, 4].map(() => h("div", { class: "stat skel-card" }))),
        h("div", { class: "figs" },
          fig("First pass", out.first_pass_rate !== undefined ? Math.round(out.first_pass_rate * 100) + "%" : "–", () => openLine({ focus: "shop:Control room" }), "Open the control room"),
          fig("Rework", out.rework !== undefined ? out.rework.toFixed(2) : "–", () => openLine({ focus: "shop:Control room" }), "Open the control room"),
          fig(out.cost_today !== undefined ? "Cost today" : "Cost", money(out.cost_today !== undefined ? out.cost_today : out.cost), () => openLine({ focus: "shop:Control room" }), "Open the control room"),
          fig("Workers", lines.map((l) => l.name.replace(/^claude-/, "") + " " + (l.busy || 0) + "/" + l.max_parallel).join(" · ") || "–", () => openLine({ focus: "shop:Tool room" }), "Open the worker lines in the tool room"))));
  }

  // ------------------------------------------------------------------ drafts (Home → Ask)
  async function askNew(text) {
    const d = { id: "d" + Date.now(), title: clip(text, 44), items: [], ui: {} };
    S.drafts.unshift(d);
    homeDraft = "";
    go({ view: "draft", id: d.id });
    await ask(d, text);
  }
  async function ask(target, text, prefix) {
    const msg = { kind: "ask", text, sent: prefix ? prefix + text : text, at: Date.now(), pending: true, key: "ask" + Date.now() };
    target.items.push(msg);
    rerenderConvo(true);
    try { const r = await call("Ask", msg.sent); msg.raw = r; msg.reply = (r && r.text) || ""; msg.briefs = ((r && r.briefs) || []).map((b) => ({ ...b, state: "proposed" })); msg.replyAt = Date.now(); }
    catch (e) { msg.failed = errText(e); }
    msg.pending = false;
    rerenderConvo(true);
  }
  function drawDraft() {
    const d = S.drafts.find((x) => x.id === S.route.id);
    if (!d) return drawHome();
    const convo = h("div", { class: "convo scroller", id: "convo" });
    const comp = composer({ label: "Message the lead", placeholder: "Reply to the lead, or describe new work…", plus: true, onSend: (t) => ask(d, t) });
    fill(convo, h("div", { class: "col" }, d.items.map((it) => askItem(it, d))));
    S.convoSig = "";
    return h("div", { class: "pane" },
      crumbs([["Home", () => goHome()], ["Draft · " + d.title, null]]),
      h("header", { class: "chead" }, h("h1", null, d.title), h("span", { class: "meta" }, "Draft · the lead proposes units, you approve each one")),
      convo, h("div", { class: "composer-wrap" }, comp.box));
  }
  function askItem(it, owner) {
    if (it.kind === "result") return resultCard(it);
    const body = h("div", { class: "mbody" }, h("div", { class: "who" }, h("b", null, "Lead"), " ", h("span", { class: "t", title: fullTime(it.replyAt || it.at) }, "· " + hhmm(it.replyAt || it.at))));
    if (it.pending) body.append(h("span", { class: "typing", role: "status", "aria-label": "The lead is thinking" }, h("i"), h("i"), h("i")));
    else if (it.failed) body.append(h("div", { class: "inline-err" }, icon("alert", 14), "The lead did not answer: " + it.failed));
    else {
      if (it.reply) body.append(md(it.reply));
      if (it.briefs && it.briefs.length) {
        body.append(h("div", { class: "cards" + (it.briefs.length === 1 ? " one" : "") }, it.briefs.map((b) => briefCard(b, owner))));
        const done = it.briefs.filter((b) => b.approvedAt);
        const n = done.length, all = it.briefs.length;
        if (n) {
          const which = n < all ? n + " of " + all : all === 1 ? "it" : all === 2 ? "both" : "all " + all;
          const w = done.find((b) => b.worker);
          body.append(h("button", { class: "note linkish", type: "button", onclick: () => openUnit(done[0].id) }, "You approved " + which + " · " + hhmm(done[0].approvedAt) + (w ? " · dispatched to " + w.worker : "")));
        }
      }
    }
    if (!it.pending) {
      const k = "io:" + it.key;
      const open = S.open.has(k);
      body.append(h("button", { class: "ioswitch", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k) }, icon(open ? "down" : "right", 12, 2.5), "What went in and what came out"));
      if (open) body.append(h("div", { class: "xd" }, ioPane("Sent to the lead", it.sent), ioPane("Lead's answer", it.raw !== undefined ? it.raw : it.failed, { error: !!it.failed })));
    }
    return [h("div", { class: "bubble" }, it.text), h("div", { class: "msg" }, h("div", { class: "avatar lead", "aria-hidden": "true" }, "L"), body)];
  }
  function briefParse(body) {
    const head = {}; const gates = []; const lines = String(body || "").replace(/\r\n?/g, "\n").split("\n");
    let i = 0;
    for (; i < lines.length && lines[i].trim(); i++) {
      const m = lines[i].match(/^([a-z][\w-]*):\s*(.*)$/i);
      if (!m) break;
      if (m[1].toLowerCase() === "gate") gates.push(m[2]); else head[m[1].toLowerCase()] = m[2];
    }
    const owns = (head.owns || "").split(",").map((s) => s.trim().replace(/\s*\(new\)$/, "")).filter(Boolean);
    return { head, owns, gates, body: lines.slice(i).join("\n").trim() };
  }
  function briefCard(b, owner) {
    const p = briefParse(b.body);
    const st = { proposed: ["○ proposed", ""], approving: ["○ planning…", ""], planned: ["✓ planned", "good"], dispatching: ["● dispatching…", "live"], building: ["● building", "live"], waits: ["○ waits on " + (b.waits || "another unit"), ""] }[b.state] || [b.state, ""];
    const exists = !!unitById(b.id);
    const k = "brief:" + b.id + ":" + (b.title || "");
    const open = S.open.has(k);
    const card = h("div", { class: "ucard" },
      h("button", { class: "ucard-h", type: "button", "data-key": k, "aria-expanded": exists ? null : String(open),
        title: exists ? "Open " + b.id : "Show the brief", onclick: () => (exists && !(S.route.view === "unit" && S.route.id === b.id) ? openUnit(b.id) : exists ? showInspector("brief") : toggle(k)) },
        h("span", { class: "top" }, h("b", null, b.id), h("span", { class: "st " + st[1] }, st[0])),
        h("span", { class: "desc" }, b.title || p.head.title || ""),
        h("span", { class: "mono", title: p.owns.join(", ") }, "owns " + (p.owns.join(", ") || "–") + " · " + p.gates.length + " gates")));
    if (open && !exists && !b.editing) card.append(h("div", { class: "xd" }, ioPane("Brief", b.body || ""), b.result ? ioPane("Approve result", (b.result.argv || []).join(" ") + "\n\n" + (b.result.output || ""), { error: b.result.code !== 0 }) : null));
    if (b.editing) {
      const ta = h("textarea", { class: "body", "aria-label": "Brief for " + b.id, spellcheck: "false" });
      ta.value = b.body || "";
      ta.addEventListener("input", () => (b.body = ta.value));
      card.append(ta);
    }
    if (b.error) card.append(h("div", { class: "inline-err", role: "alert" }, icon("alert", 14), "Not planned: " + b.error));
    if (b.renaming && b.state === "proposed") {
      const inp = h("input", { class: "field mono", "aria-label": "Unit id for this brief", value: b.id, spellcheck: "false" });
      inp.addEventListener("input", () => { b.id = inp.value.trim().replace(/[^A-Za-z0-9._-]+/g, "-"); });
      card.append(h("label", { class: "note" }, "Rename the unit, then approve again"), inp);
    }
    const acts = h("div", { class: "cardacts" });
    if (b.state === "proposed") acts.append(
      h("button", { class: "btn pri sm", type: "button", onclick: () => approve(b, owner) }, "Approve"),
      h("button", { class: "btn sm", type: "button", "aria-expanded": String(!!b.editing), onclick: () => { b.editing = !b.editing; refreshView(); } }, b.editing ? "Done editing" : "Edit brief"));
    else if (b.state === "planned") acts.append(
      h("button", { class: "btn pri sm", type: "button", onclick: () => dispatch(b.id, S.worker, b, owner) }, "Dispatch to " + (S.worker || "default")),
      h("button", { class: "btn sm", type: "button", onclick: () => openUnit(b.id) }, "Open"));
    else if (b.state === "building") acts.append(h("button", { class: "btn sm", type: "button", onclick: () => openUnit(b.id) }, "Open the conversation"));
    if (acts.children.length && !(S.route.view === "unit" && b.id === S.route.id)) card.append(acts);
    return card;
  }
  async function approve(b, owner) {
    b.state = "approving"; b.editing = false; b.error = ""; refreshView();
    let r;
    try { r = await call("Approve", b.id, b.body || ""); } catch (e) { b.error = errText(e); }
    b.result = r;
    if (r) owner.items.push({ kind: "result", label: "Approve " + b.id, ...r, at: Date.now() });
    if (r && r.code === 0) {
      b.state = "planned"; b.approvedAt = Date.now(); b.renaming = false;
      local(b.id).origin = owner.items.find((i) => i.kind === "ask" && (i.briefs || []).includes(b));
      toast("Planned " + b.id, "", ["Open", () => openUnit(b.id)]);
      refresh();
    } else {
      if (r && !b.error) b.error = String(r.output || "").trim().split("\n").pop() || "exit " + r.code;
      b.state = "proposed"; b.renaming = true;
    }
    rerenderConvo(true);
  }
  async function dispatch(id, worker, b, owner) {
    if (b) { b.state = "dispatching"; refreshView(); }
    const r = await act("dispatch", id, worker || "", owner);
    if (b) { b.state = r && r.code === 0 ? "building" : "planned"; if (r && r.code === 0) b.worker = worker; rerenderConvo(true); }
  }

  // ------------------------------------------------------------------ actions
  const actionLabel = (a) => ({ dispatch: "Dispatched", validate: "Validated", accept: "Accepted", sendBack: "Sent back", land: "Landed", diff: "Diff" }[a] || a);
  async function act(action, id, arg, owner) {
    const r = await safe(action + " " + id, () => call("Act", action, id, arg || ""));
    if (r) (owner || local(id)).items.push({ kind: "result", label: action + " " + id, ...r, at: Date.now() });
    if (r && r.code !== 0) banner(action + " " + id + " exited " + r.code + (r.output ? ": " + String(r.output).trim().split("\n").pop() : ""));
    else if (r) toast(actionLabel(action) + " " + id, "", S.route.id === id ? null : ["Open", () => openUnit(id)]);
    await refresh();
    return r;
  }

  // ------------------------------------------------------------------ unit conversation
  async function loadUnit() {
    const id = S.unitId;
    if (!id) return;
    let u;
    try { u = await call("Unit", id); } catch (e) { if (S.unitId === id) { S.unitErr = errText(e); if (!S.unit) refreshView(); } return; }
    if (!u || S.unitId !== id) return;
    const changed = JSON.stringify(u) !== JSON.stringify(S.unit);
    S.unit = u; S.unitErr = "";
    const a = selAttempt();
    if (a) loadTurns(id, a);
    if (changed && (S.route.view === "unit" || S.route.view === "diff")) refreshView();
  }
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
        if ((r.turns.length || !was) && S.route.view === "unit" && S.unitId === id && selAttempt() === attempt) refreshConvoOnly();
      }
    } catch (e) { t.loaded = true; t.error = errText(e); refreshConvoOnly(); }
    finally { t.busy = false; }
  }
  // re-render the conversation without stealing focus from a field the owner is typing in
  function refreshConvoOnly() {
    const ae = document.activeElement;
    if (ae && /TEXTAREA|INPUT/.test(ae.tagName) && $("convo") && $("convo").contains(ae)) return;
    const convo = $("convo");
    if (!convo) return;
    const atBottom = convo.scrollHeight - convo.scrollTop - convo.clientHeight < 60;
    const top = convo.scrollTop;
    const k = ae && ae.dataset ? ae.dataset.key : null;
    fill(convo, h("div", { class: "col" }, unitItems()));
    convo.scrollTop = atBottom ? convo.scrollHeight : top;
    if (k) { const e = convo.querySelector(`[data-key="${CSS.escape(k)}"]`); if (e) e.focus({ preventScroll: true }); }
  }
  function rerenderConvo(stick) {
    if (S.route.view === "draft") {
      const convo = $("convo"); const d = S.drafts.find((x) => x.id === S.route.id);
      if (!convo || !d) return;
      fill(convo, h("div", { class: "col" }, d.items.map((it) => askItem(it, d))));
      if (stick) convo.scrollTop = convo.scrollHeight;
      drawSidebar();
    } else if (S.route.view === "unit") { refreshConvoOnly(); if (stick) { const c = $("convo"); if (c) c.scrollTop = c.scrollHeight; } }
  }

  function drawUnit() {
    const r = S.route; const id = r.id;
    const lu = unitById(id) || {}; const u = S.unit;
    const a = selAttempt();
    const focusTail = r.focusLabel ? [[r.focusLabel, null]] : [];
    const head = h("header", { class: "chead" },
      h("h1", { title: (u && u.title) || id }, id),
      h("span", { class: "meta" }, [u ? u.status : lu.status, shortModel(lu.model), money(u ? u.cost : lu.cost), u && u.title && u.title !== id ? u.title : ""].filter(Boolean).join(" · ")),
      u && (u.attempts || []).length > 1 ? h("div", { class: "seg", role: "group", "aria-label": "Attempt" }, u.attempts.map((x) =>
        h("button", { class: "seg-b", type: "button", "aria-pressed": String(x === a), title: "Show attempt " + x, onclick: () => { go({ ...r, attempt: x, focus: undefined, focusLabel: undefined }, { replace: true }); loadTurns(id, x); } }, x))) : null,
      h("span", { class: "acts" },
        h("button", { class: "btn", type: "button", "aria-pressed": String(inspVisible()), onclick: () => { S.inspOpen = !inspVisible(); refreshView(); } }, "Brief & files"),
        menuButton(h("button", { class: "btn", type: "button", "aria-label": "More actions", style: "padding:0 10px" }, icon("more", 16, 2.5)), "down", () => {
          const items = [];
          if (!isReadOnly(u, lu) && lu.group === "in-flight" && !isRunning(lu)) items.push(["Dispatch to " + (S.worker || "default"), () => act("dispatch", id, S.worker)]);
          if (!isReadOnly(u, lu)) items.push(["Validate (re-measure the gates)", () => act("validate", id, "")]);
          items.push(["View the changes", () => openDiff(id)]);
          items.push(["Open The line at " + (workshopOfStation(stationOf(id)) || "this unit"), () => openLine({ ws: workshopOfStation(stationOf(id)) || undefined })]);
          items.push(["Copy the unit id", () => copy(id)]);
          items.push(["Run a raw command (Advanced)", () => openPalette(">explain " + id)]);
          return items;
        })));
    const convo = h("div", { class: "convo scroller", id: "convo" }, h("div", { class: "col" }, unitItems()));
    const comp = composer({ label: "Message the lead", placeholder: "Reply to the lead, or describe new work…", plus: true,
      value: local(id).ui.composer || "", onInput: (v) => (local(id).ui.composer = v), onSend: (t) => ask(local(id), t, "About unit " + id + ": ") });
    setTimeout(() => { const c = $("convo"); if (c && !r.focus && !S.convoSig) { c.scrollTop = c.scrollHeight; S.convoSig = "x"; } }, 0);
    return h("div", { class: "pane" }, crumbs(unitCrumbs(r, focusTail)), head, stepper(id, u, lu), convo, h("div", { class: "composer-wrap" }, comp.box));
  }
  function stepper(id, u, lu) {
    const st = stationOf(id);
    const order = [["Intake", "Intake"], ["Planning", "Planning"], ["Design ∥ Test design", "Design"], ["Build", "Build"], ["QC", "QC"], ["Delivery", "Delivery"]];
    const nowName = st === "landed" || READONLY.has(lu.status) ? null : st === "queue" ? "Build" : workshopOfStation(st) || "QC";
    const dropped = ["rejected", "withdrawn", "scrap"].includes(lu.status);
    const nowIdx = dropped ? order.findIndex((o) => o[1] === "QC") : nowName ? order.findIndex((o) => o[1] === nowName) : order.length;
    const kids = [];
    order.forEach(([label, ws], i) => {
      if (i) kids.push(h("span", { class: "sep", "aria-hidden": "true" }, "›"));
      let text = label; let cls = "step-b";
      if (i < nowIdx) { text = "✓ " + label; cls += " done"; }
      else if (i === nowIdx && dropped) { text = "✕ " + label + " · " + lu.status; cls += " stopped"; }
      else if (i === nowIdx) {
        text = "● " + label; cls += " now";
        if (ws === "Build" && st === "queue") text += " · queued";
        else if (u) { const since = workshopStart(u, ws); if (since !== null) text += " " + mmss(Math.min(since, 5999)) + " / " + mmss(budget(ws)); }
      }
      kids.push(h("button", { class: cls, type: "button", title: "Open The line at " + ws, onclick: () => openLine({ ws }) }, text));
    });
    const tk = takt();
    if (tk) kids.push(h("button", { class: "step-b takt", type: "button", onclick: () => openLine(), title: "Open The line" }, "takt " + mmss(tk.elapsed) + " / " + mmss(tk.budget)));
    return h("nav", { class: "stepper", "aria-label": "Workshops for this unit" }, kids);
  }
  function workshopStart(u, name) {
    const tl = u.timeline || [];
    const kinds = name === "Build" ? ["dispatched"] : name === "QC" ? ["finished"] : name === "Delivery" ? ["inspected"] : [];
    for (let i = tl.length - 1; i >= 0; i--) if (kinds.includes(tl[i].kind)) return agoSec(tl[i].ts);
    return null;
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
    const ro = isReadOnly(u, lu);
    const segs = segments(u);
    const plan = segs[0];
    const planned = plan.events.find((e) => e.kind === "planned");
    if (!L.origin || planned) {
      const lead = h("div", { class: "mbody" },
        h("div", { class: "who" }, h("b", null, "Lead"), " ", h("span", { class: "t", title: planned ? fullTime(planned.ts) : "" }, planned ? "· " + hhmm(planned.ts) : "")),
        L.origin ? null : md("I planned **" + id + "**" + (u.title && u.title !== id ? ": " + u.title : "") + ". The brief is ready with " + (u.gates || []).length + " gates; flywheel measures each one, not the worker."),
        L.origin ? null : h("div", { class: "cards one" }, h("button", { class: "ucard ucard-h", type: "button", onclick: () => showInspector("brief"), title: "Show the brief" },
          h("span", { class: "top" }, h("b", null, id), unitStatusTag(u, lu)),
          h("span", { class: "desc" }, u.title && u.title !== id ? u.title : "Brief " + (u.brief || "")),
          h("span", { class: "mono", title: (u.owns || []).join(", ") }, "owns " + ((u.owns || []).join(", ") || "–") + " · " + (u.gates || []).length + " gates"))),
        h("div", { class: "evlist" }, planEvents(plan.events)));
      items.push(h("div", { class: "msg" }, h("div", { class: "avatar lead", "aria-hidden": "true" }, "L"), lead));
    }
    if (!ro && lu.group === "in-flight" && !isRunning(lu) && !(u.attempts || []).length) {
      items.push(h("div", { class: "panel verdict" },
        h("div", null, h("b", null, "Ready to dispatch."), " " + id + " is planned. A worker builds it in its own worktree."),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => act("dispatch", id, S.worker) }, "Dispatch to " + (S.worker || "default")),
          h("span", { class: "note" }, "Change the worker in the composer below."))));
    }
    const a = selAttempt();
    if (a) {
      if ((u.attempts || []).length > 1) items.push(h("div", { class: "attempt-note" }, "Attempt " + a + " of " + u.attempts.length + " · switch attempts in the header"));
      items.push(...attemptItems(u, lu, segFor(u, a), a === latestAttempt(u) && !ro));
    }
    if (a === latestAttempt(u)) for (const it of L.items) items.push(it.kind === "result" ? resultCard(it) : askItem(it, L));
    return items;
  }
  function planEvents(events) {
    const out = []; const probes = events.filter((e) => e.kind === "gate_probed");
    for (const e of events) {
      if (e.kind === "gate_probed") continue;
      out.push(evRow(e));
    }
    if (probes.length) {
      const k = "probes:" + S.unitId;
      const open = S.open.has(k);
      out.push(h("div", { class: "evwrap" }, h("button", { class: "ev", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k) },
        h("span", { class: "ev-t" }, hhmm(probes[0].ts)), h("span", { class: "ev-k" }, "gates probed"),
        h("span", { class: "ev-l" }, probes.length + " gates run on the base tree · " + probes.filter((p) => /fail/.test(p.line)).length + " fail there (red first)"), icon(open ? "down" : "right", 12, 2.5)),
        open ? h("div", { class: "xd evlist" }, probes.map((p) => evRow(p))) : null));
    }
    return out;
  }
  function unitStatusTag(u, lu) {
    if (u.status === "landed") return h("span", { class: "st good" }, "✓ landed");
    if (u.status === "rejected") return h("span", { class: "st bad" }, "✕ rejected");
    if (u.status === "withdrawn") return h("span", { class: "st" }, "– withdrawn");
    if (lu.group === "needs-you") return h("span", { class: "st live" }, "◆ needs you");
    if (isRunning(lu)) return h("span", { class: "st live" }, "● building");
    if (lu.group === "in-flight") return h("span", { class: "st" }, "○ queued");
    return h("span", { class: "st" }, "◐ " + (u.status || "in review"));
  }
  function attemptItems(u, lu, seg, actionable) {
    const id = u.task; const a = seg.attempt; const out = [];
    const fin = finishedOf(seg);
    const live = actionable && isRunning(lu) && !fin;
    let workerShown = false, gatesShown = false;
    const pre = [];
    const flushPre = () => { if (pre.length) { out.push(h("div", { class: "evlist side-ev" }, pre.splice(0))); } };
    for (const e of seg.events) {
      if (e.kind === "finished") {
        flushPre();
        out.push(workerMessage(u, lu, seg, fin, false));
        workerShown = true;
        out.push(h("div", { class: "evlist side-ev" }, evRow(e)));
      } else if (e.kind === "validated" || e.kind === "owns_checked") {
        if (!gatesShown) { flushPre(); out.push(gatesPanel(u, seg)); gatesShown = true; }
      } else if (e.kind === "inspected") { flushPre(); out.push(verdictMessage(e)); }
      else if (e.kind === "landed") { flushPre(); out.push(landedPanel(u, e)); }
      else if (e.kind === "withdrawn") { flushPre(); out.push(h("div", { class: "panel muted-panel" }, h("div", null, h("b", null, "Withdrawn."), " " + e.line.replace(/^withdrawn( by \S+)?:?\s*/, "")), h("div", { class: "evlist" }, evRow(e)))); }
      else pre.push(evRow(e));
    }
    flushPre();
    if (!workerShown) out.push(workerMessage(u, lu, seg, fin, live));
    if (actionable) out.push(...verdictItems(u, lu, seg));
    return out;
  }
  function verdictMessage(e) {
    const m = String(e.line).match(/^inspected (\w+)(?: by (\S+))?(?: \(([^)]*)\))?(?::\s*(.*))?$/) || [];
    const verdict = m[1] || "verdict"; const by = m[2] || "lead"; const note = m[4] || "";
    const cls = verdict === "pass" ? "good" : verdict === "rework" ? "warn" : "bad";
    return h("div", { class: "msg" }, h("div", { class: "avatar lead", "aria-hidden": "true" }, "L"),
      h("div", { class: "mbody tight" },
        h("div", { class: "who" }, h("b", null, by === "lead" ? "Lead" : by), " ", h("span", { class: "t" }, "· verdict · " + hhmm(e.ts))),
        h("div", { class: "verdict-line " + cls }, h("b", null, verdict === "pass" ? "✓ Passed" : verdict === "rework" ? "↺ Sent back for rework" : "✕ " + verdict.replace(/^./, (c) => c.toUpperCase())), note ? h("span", null, " · " + note) : null),
        h("div", { class: "evlist" }, evRow(e))));
  }
  function landedPanel(u, e) {
    return h("div", { class: "panel" }, h("div", { class: "done-line" }, "✓ Landed" + (u.commit ? " " + u.commit : "") + " · " + fullTime(e.ts)),
      h("div", { class: "acts-row" }, h("button", { class: "btn sm", type: "button", onclick: () => openDiff(u.task) }, icon("diff", 14), "View the changes")),
      h("div", { class: "evlist" }, evRow(e)));
  }
  function workerMessage(u, lu, seg, fin, live) {
    const id = u.task; const a = seg.attempt;
    const t = S.turns[id + "/" + a];
    if (!t) loadTurns(id, a);
    const list = mergedTurns(id, a);
    const steps = fin && fin.steps ? fin.steps : a === latestAttempt(u) && u.steps ? u.steps : "";
    const L = local(id);
    const body = h("div", { class: "mbody tight" },
      h("div", { class: "who" }, h("b", null, "Worker"), " ", h("span", { class: "t" }, ["", id, a, steps ? steps + " steps" : live ? "working" : "", fin && fin.cost ? "$" + fin.cost : ""].filter((x, i) => i === 0 || x).join(" · "))));
    const showAll = L.ui.more && L.ui.more[a];
    const MAX = 60;
    const start = !showAll && list.length > MAX ? list.length - MAX : 0;
    if (start) body.append(h("button", { class: "btn sm", type: "button", style: "align-self:flex-start", onclick: () => { L.ui.more = { ...(L.ui.more || {}), [a]: true }; refreshView(); } }, "Show " + start + " earlier turns"));
    let tools = null;
    for (let idx = start; idx < list.length; idx++) {
      const turn = list[idx];
      const key = "t:" + id + ":" + a + ":" + idx;
      if (turn.kind === "tool") {
        if (!tools) { tools = h("div", { class: "tools" }); body.append(tools); }
        tools.append(toolRow(turn, key, u));
        continue;
      }
      tools = null;
      if (turn.kind === "text") body.append(md(turn.text || ""));
      else if (turn.kind === "thinking") body.append(smallTurn(turn, key, "Thinking", "think"));
      else if (turn.kind === "step") body.append(smallTurn(turn, key, turn.text || "step", "step"));
      else if (turn.kind === "finish") body.append(smallTurn(turn, key, turn.text || "finished", "finish"));
      else body.append(smallTurn(turn, key, turn.kind, "step"));
    }
    if (!list.length) {
      if (!t || !t.loaded) body.append(skeleton(3));
      else if (t.error) body.append(h("div", { class: "inline-err" }, icon("alert", 14), "Could not read the turns: " + t.error, h("button", { class: "linkbtn", type: "button", onclick: () => { delete S.turns[id + "/" + a]; loadTurns(id, a); } }, "Try again")));
      else if (!live) body.append(h("p", { class: "muted" }, "No turns were recorded for this attempt."));
    }
    if (live) body.append(h("span", { class: "typing", role: "status", "aria-label": "The worker is working" }, h("i"), h("i"), h("i")));
    return h("div", { class: "msg" }, h("div", { class: "avatar worker", "aria-hidden": "true" }, "W"), body);
  }
  function smallTurn(turn, key, label, cls) {
    const open = S.open.has(key);
    return h("div", { class: "evwrap" },
      h("button", { class: "small-turn " + cls, type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key, cls === "think" ? "thinking" : clip(label, 30)) },
        cls === "finish" ? icon("check", 14, 2.5) : icon(open ? "down" : "right", 12, 2.5), h("span", { class: "grow" }, open || cls !== "think" ? label : label + " · " + clip(turn.text || "", 70))),
      open ? h("div", { class: "xd" }, cls === "think" ? md(turn.text || "") : null, ioPane("Raw turn", turn)) : null);
  }
  const toolKind = (t) => ({ bash: "run", shell: "run", exec: "run", write: "write", apply_patch: "edit", patch: "edit", multiedit: "edit", glob: "find", grep: "grep", read: "read", edit: "edit" }[String(t || "").toLowerCase()] || (t || "tool"));
  function toolRow(turn, key, u) {
    const k = toolKind(turn.tool);
    const open = S.open.has(key);
    const out = turn.output !== undefined ? String(turn.output) : String(turn.text || "");
    const first = String(turn.text || out).split("\n")[0];
    const stat = (k === "edit" || k === "write") ? fileStat(turn.detail) : null;
    let right;
    const pm = first.match(/^\+(\d+)\s*[−-](\d+)$/) || (stat ? [null, String(stat.added), String(stat.deleted || 0)] : null);
    if (turn.output === undefined && turn.kind === "tool" && turn.id && !turn.text) right = h("span", { class: "r muted" }, h("span", { class: "spin", "aria-hidden": "true" }), "running");
    else if (turn.isError) right = h("span", { class: "r bad-text" }, /^exit \d+/.test(first) ? first : "error");
    else if (pm && (k === "edit" || k === "write")) right = h("span", { class: "r" }, h("span", { class: "add" }, "+" + pm[1]), pm[2] && pm[2] !== "0" ? h("span", { class: "del" }, " −" + pm[2]) : null);
    else if (/^\+\d+$/.test(first)) right = h("span", { class: "r add" }, first);
    else if (/^exit 0\b/.test(first)) right = h("span", { class: "r ok-text" }, first);
    else if (/^exit \d+/.test(first)) right = h("span", { class: "r bad-text" }, first);
    else right = h("span", { class: "r" }, clip(first, 40));
    const row = h("button", { class: "trow mono" + (turn.isError ? " err" : ""), type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key, k + " " + clip(turn.detail || "", 40)), title: turn.detail || "" },
      h("span", { class: "k" }, k), h("span", { class: "d" }, turn.detail || ""), right, h("span", { class: "chev" }, icon(open ? "down" : "right", 12, 2.5)));
    if (!open) return row;
    const meta = [turn.millis !== undefined ? secs(turn.millis) : "", turn.startedAt ? "started " + hhmm(turn.startedAt) : "", turn.id ? "id " + turn.id : ""].filter(Boolean).join(" · ");
    const detail = h("div", { class: "xd tool-xd" },
      meta ? h("div", { class: "note" }, meta) : null,
      (k === "edit" || k === "write") ? h("div", { class: "filebar" }, icon("file", 14), h("span", { class: "mono grow" }, turn.detail),
        stat ? h("span", { class: "mono" }, h("span", { class: "add" }, "+" + stat.added), stat.deleted ? h("span", { class: "del" }, " −" + stat.deleted) : null) : null,
        h("button", { class: "btn sm", type: "button", onclick: () => openDiff(u.task, turn.detail) }, icon("diff", 14), "View diff")) : null,
      ioPane(k === "run" ? "Input · command" : "Input", turn.input !== undefined ? turn.input : turn.detail, { emptyText: "The service did not record the input." }),
      ioPane("Output", turn.output !== undefined ? out : turn.text, { error: !!turn.isError, note: turn.truncated ? "truncated" : "", emptyText: turn.output === undefined && !turn.text ? "Waiting for the result…" : "The tool returned nothing." }));
    return h("div", { class: "trow-wrap open" }, row, detail);
  }

  function gatesPanel(u, seg) {
    const gates = u.gates || [];
    const { res, owns } = gateResults(seg);
    const a = seg.attempt;
    const pills = gates.map((g, i) => {
      const r = res[String(i + 1)]; const key = "g:" + u.task + ":" + a + ":" + (i + 1);
      const cls = !r ? "" : r.pass ? "pass" : "fail";
      return h("button", { class: "pill " + cls, type: "button", "data-key": key, "aria-expanded": String(S.open.has(key)), title: g, onclick: () => toggle(key, "gate " + (i + 1)) },
        (!r ? "○ " : r.pass ? "✓ " : "✕ ") + gateLabel(g) + (r && r.ms !== null ? " " + secs(r.ms) : ""));
    });
    const okey = "g:" + u.task + ":" + a + ":owns";
    if (owns) pills.push(h("button", { class: "pill " + (owns.ok ? "pass" : "fail"), type: "button", "data-key": okey, "aria-expanded": String(S.open.has(okey)), onclick: () => toggle(okey, "owns check") }, (owns.ok ? "✓" : "✕") + " owns check"));
    const details = [];
    gates.forEach((g, i) => { const key = "g:" + u.task + ":" + a + ":" + (i + 1); if (S.open.has(key)) details.push(gateDetail(u, i, g, res[String(i + 1)])); });
    if (owns && S.open.has(okey)) details.push(h("div", { class: "gdetail" }, h("b", null, "Owns check"), h("span", { class: owns.ok ? "ok-text" : "bad-text" }, owns.e.line), ioPane("Raw event", owns.e)));
    return h("div", { class: "panel" },
      h("div", { class: "ph" }, h("b", null, "Gates"), h("span", { class: "muted" }, "measured by flywheel, not claimed by the worker"), a ? h("span", { class: "muted" }, "· " + a) : null),
      h("div", { class: "pills" }, pills), details);
  }
  function gateDetail(u, i, cmd, r) {
    const path = r && r.evidence;
    const ev = path ? S.evidence[path] : null;
    if (path && !ev) loadEvidence(u.task, path);
    return h("div", { class: "gdetail" },
      h("div", { class: "gd-h" }, h("b", null, "Gate " + (i + 1)), r ? h("span", { class: r.pass ? "ok-text" : "bad-text" }, r.pass ? "✓ pass" : "✕ fail") : h("span", { class: "muted" }, "not measured in this attempt"),
        r && r.ms !== null ? h("span", { class: "muted" }, "in " + secs(r.ms)) : null, r && r.runs.length > 1 ? h("span", { class: "muted" }, "· measured " + r.runs.length + " times") : null),
      ioPane("Input · command", cmd),
      path ? (ev && ev.state === "ok" ? ioPane("Output · gate log", ev.text, { error: r && !r.pass, note: path })
        : ev && ev.state === "err" ? h("div", { class: "inline-err" }, icon("alert", 14), "The gate log is not readable here: " + ev.text, h("span", { class: "mono muted" }, " " + path))
          : h("div", { class: "io" }, h("div", { class: "io-h" }, h("span", { class: "io-l" }, "Output · gate log"), h("span", { class: "muted" }, path)), skeleton(2)))
        : h("div", { class: "note" }, "No evidence log was recorded for this gate."),
      r ? h("div", { class: "evlist" }, r.runs.map((e) => evRow(e, "validated"))) : null);
  }
  async function loadEvidence(id, path) {
    if (S.evidence[path]) return;
    S.evidence[path] = { state: "loading" };
    try { const r = await call("Act", "evidence", id, path); S.evidence[path] = r && r.code === 0 ? { state: "ok", text: String(r.output || "") } : { state: "err", text: r ? "exit " + r.code + " " + String(r.output || "").trim() : "no result" }; }
    catch (e) { S.evidence[path] = { state: "err", text: errText(e) }; }
    refreshView();
  }

  function verdictItems(u, lu, seg) {
    const out = []; const id = u.task; const L = local(id);
    const tl = u.timeline || [];
    const lastFin = tl.map((e, i) => (e.kind === "finished" ? i : -1)).filter((i) => i >= 0).pop();
    const lastInsp = tl.map((e, i) => (e.kind === "inspected" ? i : -1)).filter((i) => i >= 0).pop();
    if (tl.some((e) => e.kind === "landed") || u.status === "landed") return out;
    const accepted = (lastInsp !== undefined && (lastFin === undefined || lastInsp > lastFin) && /^inspected pass/.test(tl[lastInsp].line)) || u.status === "passed";
    if (u.status === "blocked" || u.status === "lost" || lu.group === "in-review") {
      const why = lu.group === "in-review" ? id + " was sent back for rework. Dispatch it again when the brief or the note is right." : id + " is " + u.status + ". Dispatch it again, or re-measure what it left.";
      out.push(h("div", { class: "panel verdict" }, h("div", null, h("b", null, lu.group === "in-review" ? "Needs correction." : "Needs you."), " " + why),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => act("dispatch", id, S.worker) }, "Dispatch again to " + (S.worker || "default")),
          h("button", { class: "btn", type: "button", onclick: () => act("validate", id, "") }, "Validate"),
          h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff"))));
      return out;
    }
    const awaiting = !accepted && (lu.group === "needs-you" || (lastFin !== undefined && (lastInsp === undefined || lastInsp < lastFin) && !isRunning(lu)));
    if (awaiting) {
      const { res } = gateResults(seg);
      const total = (u.gates || []).length; const fails = Object.values(res).filter((r) => !r.pass).length; const runN = Object.keys(res).length;
      const line = fails ? id + " failed " + fails + " of " + total + " gates. Send it back with a note, or accept it if the failure is not the unit's."
        : runN < total ? id + " finished; " + (total - runN) + " of " + total + " gates are not measured yet. Validate to measure them." : id + " passed every gate. Accept it to make it ready to land.";
      const panel = h("div", { class: "panel verdict" }, h("div", null, h("b", null, "Ready for your verdict."), " " + line));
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
        h("button", { class: "btn pri", type: "button", onclick: () => act("accept", id, "") }, "Accept"),
        h("button", { class: "btn", type: "button", onclick: () => { L.ui.sendback = ""; refreshView(); } }, "Send back with a note"),
        h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff"),
        runN < total ? h("button", { class: "btn", type: "button", onclick: () => act("validate", id, "") }, "Validate") : null));
      out.push(panel);
    } else if (accepted) {
      const panel = h("div", { class: "panel verdict" });
      if (L.ui.confirmLand) panel.append(h("div", null, h("b", null, "Land " + id + "?"), " This merges it into the integration branch and records the landing in the ledger."),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: async () => { L.ui.confirmLand = false; await act("land", id, ""); } }, "Land now"),
          h("button", { class: "btn", type: "button", onclick: () => { L.ui.confirmLand = false; refreshView(); } }, "Cancel")));
      else panel.append(h("div", { class: "done-line" }, "✓ Accepted · land when you are ready"),
        h("div", { class: "acts-row" }, h("button", { class: "btn pri", type: "button", onclick: () => { L.ui.confirmLand = true; refreshView(); } }, "Land"),
          h("button", { class: "btn", type: "button", onclick: () => openDiff(id) }, "View diff")));
      out.push(panel);
    }
    return out;
  }

  // ------------------------------------------------------------------ diff viewer
  async function loadDiff(id) {
    const d = S.diffs[id];
    if (d && (d.state === "loading" || (d.state === "ok" && Date.now() - d.at < 30000))) return;
    S.diffs[id] = { state: "loading" };
    try {
      const r = await call("Act", "diff", id, "");
      S.diffs[id] = r && r.code === 0 ? { state: "ok", files: parseDiff(String(r.output || "")), at: Date.now() } : { state: "err", text: r ? "exit " + r.code + ": " + String(r.output || "").trim() : "no result" };
    } catch (e) { S.diffs[id] = { state: "err", text: errText(e) }; }
    if (S.route.view === "diff" && S.route.id === id) refreshView();
  }
  function parseDiff(text) {
    const files = []; let f = null; let oldN = 0, newN = 0;
    for (const line of text.replace(/\r\n?/g, "\n").split("\n")) {
      const g = line.match(/^diff --git a\/(.+?) b\/(.+)$/);
      if (g) { f = { path: g[2], from: g[1], hunks: [], added: 0, deleted: 0, meta: [] }; files.push(f); continue; }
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
    return files;
  }
  function drawDiff() {
    const r = S.route; const id = r.id; const d = S.diffs[id];
    const tail = [["Changes", r.path ? () => go({ ...r, path: undefined }, { replace: true }) : null]];
    if (r.path) tail.push([r.path.split("/").pop(), null]);
    const pane = h("div", { class: "pane" }, crumbs(unitCrumbs(r, tail)));
    const body = h("div", { class: "diffview scroller" });
    if (!d || d.state === "loading") body.append(h("div", { class: "diff-col" }, skeleton(6)));
    else if (d.state === "err") body.append(h("div", { class: "diff-col" }, empty("alert", "The changes are not readable here", d.text, ["Try again", () => { delete S.diffs[id]; loadDiff(id); refreshView(); }]),
      S.unit && (S.unit.files || []).length ? h("div", { class: "flist mono" }, S.unit.files.map((f) => h("div", null, h("span", null, f.path), h("span", null, h("span", { class: "add" }, "+" + f.added), f.deleted ? h("span", { class: "del" }, " −" + f.deleted) : null)))) : null));
    else if (!d.files.length) body.append(h("div", { class: "diff-col" }, empty("diff", "No changes", "The unit's patch is empty: nothing differs from its base.")));
    else {
      const add = d.files.reduce((n, f) => n + f.added, 0), del = d.files.reduce((n, f) => n + f.deleted, 0);
      const col = h("div", { class: "diff-col" },
        h("div", { class: "diff-sum" }, h("b", null, d.files.length + (d.files.length === 1 ? " file" : " files")), h("span", { class: "add mono" }, "+" + add), h("span", { class: "del mono" }, "−" + del),
          h("span", { class: "grow" }),
          h("button", { class: "btn sm", type: "button", onclick: () => { d.files.forEach((f) => S.open.delete("df:" + id + ":" + f.path + ":closed")); refreshView(); } }, "Expand all"),
          h("button", { class: "btn sm", type: "button", onclick: () => { d.files.forEach((f) => S.open.add("df:" + id + ":" + f.path + ":closed")); refreshView(); } }, "Collapse all")));
      for (const f of d.files) col.append(diffFile(id, f, r.path));
      body.append(col);
    }
    if (d && d.state === "ok" && r.path) requestAnimationFrame(() => scrollToKey("df:" + id + ":" + r.path));
    pane.append(h("header", { class: "chead" }, h("h1", null, "Changes · " + id), h("span", { class: "meta" }, "the unit's unified patch" + (r.attempt && r.attempt !== latestAttempt(S.unit) ? " (latest attempt; " + r.attempt + " is not stored separately)" : "")),
      h("span", { class: "acts" }, h("button", { class: "btn", type: "button", onclick: () => go({ view: "unit", id, ws: r.ws, attempt: r.attempt }) }, "Open the conversation"))), body);
    return pane;
  }
  function diffFile(id, f, target) {
    const key = "df:" + id + ":" + f.path;
    const open = !S.open.has(key + ":closed") && (!target || target === f.path || !S.open.has(key + ":auto"));
    const head = h("button", { class: "df-h", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key + ":closed") },
      icon(open ? "down" : "right", 14, 2.5), h("span", { class: "mono grow" }, f.path), f.meta.length ? h("span", { class: "muted small" }, f.meta[0]) : null,
      h("span", { class: "mono add" }, "+" + f.added), h("span", { class: "mono del" }, "−" + f.deleted));
    const sec = h("section", { class: "df" + (target === f.path ? " target" : ""), "aria-label": f.path }, head);
    if (open) {
      const table = h("table", { class: "dt" });
      for (const hk of f.hunks) {
        table.append(h("tr", { class: "hunk" }, h("td", { class: "ln" }), h("td", { class: "ln" }), h("td", { class: "code" }, hk.head)));
        for (const l of hk.lines) table.append(h("tr", { class: l.t }, h("td", { class: "ln" }, String(l.o)), h("td", { class: "ln" }, String(l.n)),
          h("td", { class: "code" }, h("span", { class: "sign", "aria-hidden": "true" }, l.t === "add" ? "+" : l.t === "del" ? "−" : " "), l.s)));
      }
      sec.append(h("div", { class: "df-body" }, f.hunks.length ? table : h("div", { class: "note", style: "padding:10px 14px" }, f.meta.join(" · ") || "No text changes.")));
    }
    return sec;
  }

  // ------------------------------------------------------------------ inspector
  function inspVisible() { if (S.route.view !== "unit") return false; return S.inspOpen === null ? window.innerWidth >= 1280 : S.inspOpen; }
  function showInspector(tab) { S.tab = tab; S.inspOpen = true; refreshView(); requestAnimationFrame(() => $("tab-" + tab).focus()); }
  function drawInspector() {
    const insp = $("insp"); const show = inspVisible();
    insp.hidden = !show;
    if (!show) return;
    for (const t of ["brief", "files", "cost", "history"]) { const b = $("tab-" + t); b.setAttribute("aria-selected", String(S.tab === t)); b.tabIndex = S.tab === t ? 0 : -1; }
    const body = $("insp-body"); const u = S.unit; const id = S.route.id;
    if (!u) { fill(body, S.unitErr ? empty("alert", "Could not read " + id, S.unitErr) : skeleton(6)); return; }
    const a = selAttempt(); const seg = segFor(u, a); const { res } = gateResults(seg);
    if (S.tab === "brief") {
      const p = briefParse(u.brief_text || "");
      const chips = Object.entries(p.head).filter(([k]) => k !== "owns");
      fill(body,
        h("div", { class: "insp-title" }, u.title || id),
        h("div", { class: "desc" }, [u.status, "planned by " + (u.planner || "lead"), (u.attempts || []).join(", ")].filter(Boolean).join(" · ")),
        chips.length ? h("div", { class: "ochips" }, chips.map(([k, v]) => h("span", { class: "hchip", title: k + ": " + v }, h("span", { class: "muted" }, k), " " + v))) : null,
        h("div", { class: "lbl" }, "OWNS"),
        h("div", { class: "ochips" }, (u.owns || []).map((path) => h("button", { class: "ochip mono", type: "button", title: "Show " + path + " in Files", onclick: () => { S.selFile = path; S.tab = "files"; refreshView(); } }, path))),
        h("div", { class: "lbl" }, "GATES · " + (a || "not run")),
        h("div", { class: "glist" }, (u.gates || []).map((g, i) => {
          const r = res[String(i + 1)]; const key = "ig:" + id + ":" + a + ":" + (i + 1); const open = S.open.has(key);
          return h("div", { class: "evwrap" }, h("button", { class: "grow-row mono", type: "button", "data-key": key, "aria-expanded": String(open), title: g, onclick: () => toggle(key) },
            h("span", { class: r ? (r.pass ? "ok-text" : "bad-text") : "muted" }, r ? (r.pass ? "✓" : "✕") : "○"), h("span", { class: "grow" }, g), r && r.ms !== null ? h("span", { class: "muted" }, secs(r.ms)) : null),
            open ? h("div", { class: "xd" }, gateDetail(u, i, g, r)) : null);
        })),
        u.brief_text ? h("div", { class: "lbl" }, "BRIEF") : null,
        u.brief_text ? (p.body ? md(p.body) : null) : h("div", { class: "desc" }, "The brief text appears here once the service reports brief_text. Path: ", h("span", { class: "mono" }, u.brief || "–")),
        u.brief_text ? (() => { const k = "ibrief:" + id; const open = S.open.has(k); return h("div", { class: "evwrap" }, h("button", { class: "ioswitch", type: "button", "data-key": k, "aria-expanded": String(open), onclick: () => toggle(k) }, icon(open ? "down" : "right", 12, 2.5), "The brief as the worker received it"), open ? h("div", { class: "xd" }, ioPane("Brief · " + (u.brief || ""), u.brief_text)) : null); })() : null,
        u.commit ? h("div", { class: "lbl" }, "COMMIT") : null,
        u.commit ? h("button", { class: "grow-row mono", type: "button", onclick: () => openDiff(id), title: "View the changes" }, h("span", { class: "grow" }, u.commit + (u.tree ? " · tree " + u.tree.slice(0, 8) : "")), icon("diff", 14)) : null);
    } else if (S.tab === "files") {
      const files = Array.isArray(u.files) && u.files.length ? u.files : (u.owns || []).map((path) => ({ path }));
      const turnsFor = (path) => { const list = mergedTurns(id, a); return list.map((t, i) => [t, i]).filter(([t]) => t.kind === "tool" && /edit|write/.test(toolKind(t.tool)) && t.detail === path); };
      fill(body,
        h("div", { class: "lbl" }, files.length + (files.length === 1 ? " FILE" : " FILES") + (u.files && u.files.length ? " CHANGED" : " OWNED")),
        h("div", { class: "flist", role: "list" }, files.map((f) => {
          const sel = S.selFile === f.path;
          const edits = turnsFor(f.path);
          return h("div", { role: "listitem", class: "evwrap" },
            h("button", { class: "frow mono" + (sel ? " sel" : ""), type: "button", "aria-pressed": String(sel), title: f.path, onclick: () => { S.selFile = sel ? null : f.path; refreshView(); } },
              h("span", { class: "grow" }, f.path), f.added !== undefined ? h("span", null, h("span", { class: "add" }, "+" + f.added), f.deleted ? h("span", { class: "del" }, " −" + f.deleted) : null) : h("span", { class: "muted" }, "owned")),
            sel ? h("div", { class: "xd" },
              h("div", { class: "kv" },
                h("div", null, h("span", null, "Lines"), h("span", null, f.added !== undefined ? "+" + f.added + " −" + (f.deleted || 0) : "not reported")),
                h("div", null, h("span", null, "Changed by"), h("span", null, f.attempt || (edits.length ? a + " (" + edits.length + (edits.length === 1 ? " edit)" : " edits)") : u.files && u.files.length ? latestAttempt(u) : "not changed yet")))),
              h("div", { class: "acts-row" },
                h("button", { class: "btn sm", type: "button", onclick: () => openDiff(id, f.path) }, icon("diff", 14), "View diff"),
                edits.length ? h("button", { class: "btn sm", type: "button", onclick: () => { const [t, i] = edits[edits.length - 1]; go({ view: "unit", id, ws: S.route.ws, attempt: a, focus: "t:" + id + ":" + a + ":" + i, focusLabel: toolKind(t.tool) + " " + clip(f.path, 40) }, { replace: true }); } }, "Show the edit")
                  : null)) : null);
        })));
    } else if (S.tab === "cost") {
      const c = ((S.cost && S.cost.tasks) || []).find((t) => t.id === id);
      const tk = (c && c.tokens) || {};
      const total = (tk.input || 0) + (tk.output || 0) + (tk.reasoning || 0) + (tk.cache_read || 0) + (tk.cache_write || 0);
      const cachePct = total ? Math.round(((tk.cache_read || 0) / ((tk.input || 0) + (tk.cache_read || 0) + (tk.cache_write || 0) || 1)) * 100) : 0;
      const per = (u.attempts || []).map((x) => {
        const sg = segFor(u, x); const fin = finishedOf(sg); const d0 = sg.events.find((e) => e.kind === "dispatched");
        const dur = d0 && fin ? (toDate(fin.e.ts) - toDate(d0.ts)) / 1000 : null;
        return { a: x, cost: fin && fin.cost, steps: fin && fin.steps, dur };
      });
      const durText = (d) => (d === null || d === undefined ? "–" : d >= 60 ? Math.floor(d / 60) + "m " + Math.round(d % 60) + "s" : Math.round(d) + "s");
      const totalDur = per.reduce((n, p) => n + (p.dur || 0), 0);
      const row = (k, v, detail) => {
        const key = "c:" + id + ":" + k; const open = S.open.has(key);
        return h("div", { class: "evwrap" }, h("button", { class: "kvrow", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key) },
          h("span", { class: "muted grow" }, k), h("span", null, v), icon(open ? "down" : "right", 12, 2.5)), open ? h("div", { class: "xd" }, detail) : null);
      };
      const perTable = (f) => h("div", { class: "kv" }, per.length ? per.map((p) => h("div", null, h("button", { class: "linkbtn", type: "button", onclick: () => go({ view: "unit", id, ws: S.route.ws, attempt: p.a }, { replace: true }) }, p.a), h("span", null, f(p)))) : h("div", null, h("span", null, "No attempts yet")));
      fill(body,
        row("Cost", money(c ? c.cost : u.cost), perTable((p) => (p.cost ? "$" + p.cost : "–"))),
        row("Tokens", total ? kTokens(total) + " (cache " + cachePct + "%)" : "–", h("div", { class: "kv" },
          ["input", "output", "reasoning", "cache_read", "cache_write"].map((k) => h("div", null, h("span", null, k.replace("_", " ")), h("span", null, kTokens(tk[k] || 0)))),
          h("div", null, h("span", null, "per attempt"), h("span", { class: "muted" }, "flywheel cost reports the unit's total")))),
        row("Steps", u.steps ? String(u.steps) : "–", perTable((p) => p.steps || "–")),
        row("Time", totalDur ? durText(totalDur) : "–", perTable((p) => durText(p.dur))));
    } else {
      const tl = u.timeline || [];
      fill(body, h("div", { class: "lbl" }, tl.length + " EVENTS · OLDEST FIRST"), h("div", { class: "evlist" }, tl.map((e, i) => evRow({ ...e, i }))));
    }
  }

  // ------------------------------------------------------------------ the line
  function drawLine() {
    const r = S.route; const f = S.factory;
    const c = stationCounts();
    const tk = takt(); const lines = (f && f.lines) || [];
    const busy = lines.reduce((n, l) => n + (l.busy || 0), 0), cap = lines.reduce((n, l) => n + (l.max_parallel || 0), 0);
    const andon = (f && f.andon) || [];
    const frac = tk ? Math.min(1, tk.elapsed / tk.budget) : 0;
    const ring = h("span", { role: "img", "aria-label": tk ? "Takt " + mmss(tk.elapsed) + " of " + mmss(tk.budget) + " used" : "No takt goal active" });
    ring.innerHTML = `<svg width="40" height="40" viewBox="0 0 40 40" aria-hidden="true"><circle class="ring-track" cx="20" cy="20" r="16" fill="none" stroke-width="5"/><circle class="ring-fill" cx="20" cy="20" r="16" fill="none" stroke-width="5" stroke-dasharray="${(frac * 100.5).toFixed(1)} 100.5" transform="rotate(-90 20 20)" stroke-linecap="round"/></svg>`;
    const crumbList = [["The line", r.ws || r.history ? () => openLine() : null]];
    if (r.ws) crumbList.push([r.ws, null]);
    if (r.history) crumbList.push(["History", null]);
    const header = h("header", { class: "lhead sticky" },
      h("div", { style: "display:flex;flex-direction:column;gap:2px" },
        h("div", { class: "crumb-text" }, "The line · " + (c.Planning + c.Build + c.QC + c.Delivery) + " units on the floor"),
        h("h1", null, r.ws ? r.ws : "Workshops on a 15-minute takt")),
      h("div", { class: "taktbox" }, ring,
        h("div", null, h("div", { class: "l" }, "Takt"), h("div", { class: "v" }, tk ? mmss(tk.elapsed) : "–", " ", h("small", null, "/ " + mmss(tk ? tk.budget : 900)))),
        h("div", { class: "sep" }),
        h("button", { class: "tb", type: "button", onclick: () => scrollToKey("andon"), title: "Show the andon list" }, h("div", { class: "l" }, "Andon"), h("div", { class: "v " + (andon.length ? "bad" : "ok") }, String(andon.length))),
        h("button", { class: "tb", type: "button", onclick: () => go({ view: "line", focus: "shop:Tool room" }, { replace: true }), title: "Show the worker lines" }, h("div", { class: "l" }, "WIP"), h("div", { class: "v" }, String(busy), " ", h("small", null, "/ " + cap)))),
      h("button", { class: "btn", type: "button", onclick: () => goHome() }, "Home"));
    if (!f) return h("div", { class: "pane" }, crumbs(crumbList), h("div", { class: "line scroller" }, header, h("div", { class: "path" }, [1, 2, 3, 4, 5, 6].map(() => h("div", { class: "ws skel-card tall" })))));

    const builders = lines.filter((l) => l.name !== "default").map((l) => l.name.replace(/^claude-/, "") + " ×" + l.max_parallel).join(" · ");
    const META = {
      Intake: ["steward drafts · lead decides", "fields · evidence · not a duplicate"],
      Planning: ["planner · lead", "criteria, each a command · fits WIP"],
      Design: ["designer + critic · owner", "contrast 4.5:1 · tour · critic"],
      "Test design": ["tester · lead", "tests red for the right reason"],
      Build: ["builders: " + (builders || "–") + " · inspector", "gates pass in the worker's tree"],
      QC: ["inspector, panel, auditor · lead", "gates, owns, review panel, visual QA"],
      Delivery: ["foreman · owner publishes", "CI green, deployed = landed, smoke"],
    };
    const card = (name, n) => {
      const [who, chk] = META[name];
      const here = unitsIn(name);
      const key = "ws:" + name;
      const open = S.open.has(key) || r.ws === name;
      const state = here.length ? "now" : "idle";
      const oldest = here.reduce((m, u) => Math.max(m, u.last_age || 0), 0);
      const b = budget(name);
      const fillPct = here.length ? Math.min(100, (oldest / b) * 100) : 0;
      const shown = open ? here : here.slice(0, 4);
      return h("div", { class: "ws" + (state === "now" ? " now" : "") + (r.ws === name ? " focus" : "") },
        h("button", { class: "ws-h", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => (r.ws === name ? go({ view: "line" }, { replace: true }) : toggle(key)) },
          h("span", { class: "wt" }, h("b", null, n + " " + name), h("span", { class: "tag" + (here.length ? " live" : "") }, here.length ? "● " + here.length + " now" : "–")),
          h("span", { class: "bar6" }, fillPct ? h("span", { style: "width:" + fillPct.toFixed(0) + "%" }) : null),
          h("span", { class: "mono" }, (here.length ? mmss(Math.min(oldest, 5999)) : "–") + " of " + mmss(b)),
          h("span", { class: "who" }, who),
          here.length ? null : h("span", { class: "chk muted" }, chk)),
        shown.length ? h("div", { class: "ulist" }, shown.map((u) => h("button", { class: "uchip", type: "button", onclick: () => openUnit(u.task, { ws: name }) }, u.task, " ", h("span", null, u.run_state || u.stage)))) : null,
        here.length > shown.length ? h("button", { class: "linkbtn", type: "button", onclick: () => toggle(key) }, "+" + (here.length - shown.length) + " more") : null,
        open && !here.length ? h("div", { class: "ws-empty" }, "No units in " + name + " right now.", h("button", { class: "linkbtn", type: "button", onclick: () => { S.range = "7d"; go({ view: "line", history: true }, { replace: true }); } }, "See history")) : null);
    };
    const path = h("div", { class: "path" }, card("Intake", 1), card("Planning", 2), h("div", { class: "stack" }, card("Design", 3), card("Test design", 4)), card("Build", 5), card("QC", 6), card("Delivery", 7));

    const out = f.output || {}; const off = f.offpath || {}; const gaps = f.toolroom ? f.toolroom.gaps : 0;
    const shop = (title, desc, status, detail) => {
      const key = "shop:" + title; const open = S.open.has(key);
      return h("div", { class: "ws" + (open ? " focus" : "") },
        h("button", { class: "ws-h", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key) },
          h("b", null, title), h("span", { class: "d" }, desc), h("span", { class: "s" + (status ? "" : " muted") }, status || "no signal yet")),
        open ? h("div", { class: "ws-detail" }, detail) : null);
    };
    const offEmpty = (what, cmd) => h("div", { class: "ws-empty" }, "flywheel reports no " + what + " for this project yet." + (cmd ? " It comes from " : ""), cmd ? h("span", { class: "mono" }, cmd) : null, cmd ? "." : null);
    const toolDetail = h("div", { class: "kv" },
      gaps ? h("div", null, h("span", null, "Gap"), h("span", null, f.toolroom.note || gaps + " open")) : null,
      lines.map((l) => h("div", null, h("button", { class: "linkbtn", type: "button", onclick: () => { S.worker = l.name; toast("New work goes to " + l.name); refreshView(); }, title: "Use this worker for new work" }, l.name), h("span", { class: "mono" }, l.adapter + " · " + shortModel(l.model) + " · " + (l.busy || 0) + "/" + l.max_parallel))));
    const ctlDetail = out.finished !== undefined ? h("div", { class: "kv" },
      h("div", null, h("span", null, "Finished"), h("span", null, String(out.finished))), h("div", null, h("span", null, "First pass"), h("span", null, Math.round((out.first_pass_rate || 0) * 100) + "%")),
      h("div", null, h("span", null, "Rework"), h("span", null, (out.rework || 0).toFixed(2))), h("div", null, h("span", null, "Tokens"), h("span", null, kTokens(out.tokens))),
      h("div", null, h("span", null, "Cost"), h("span", null, money(out.cost))), f.goal ? h("div", null, h("span", null, "Goal"), h("span", null, f.goal)) : null) : offEmpty("factory output");

    const sizes = f.sizes || {};
    const route = (n, d) => {
      const key = "route:" + n; const open = S.open.has(key);
      const on = Object.entries(sizes).filter(([, s]) => s === n.toLowerCase()).map(([id]) => id);
      return h("div", { class: "rcell" + (open ? " hl" : "") },
        h("button", { class: "rbtn", type: "button", "data-key": key, "aria-expanded": String(open), onclick: () => toggle(key) }, h("b", null, n), h("span", { class: "muted" }, d), h("span", { class: "small" }, on.length + (on.length === 1 ? " unit" : " units"))),
        open ? h("div", { class: "ulist" }, on.length ? on.map((id) => h("button", { class: "uchip", type: "button", onclick: () => openUnit(id) }, id)) : h("span", { class: "muted small" }, Object.keys(sizes).length ? "No unit on this route." : "No unit records its size yet.")) : null);
    };
    return h("div", { class: "pane" }, crumbs(crumbList), h("div", { class: "line scroller" }, header,
      h("section", { class: "sect", "aria-label": "Workshops on the takt path" }, h("h2", null, "ON THE TAKT PATH"), path),
      h("section", { class: "sect", "aria-label": "Andon", "data-key": "andon", tabindex: "-1" }, h("h2", null, "ANDON · " + andon.length),
        andon.length ? h("div", { class: "andon" }, andon.map((x) => h("button", { class: "row project navitem", type: "button", onclick: () => openUnit(x.task) }, h("span", { class: "dot fail" }), h("span", { class: "grow" }, x.task), h("span", { class: "age" }, x.state + " · " + ago(x.age)))))
          : h("div", { class: "ws-empty" }, "The andon is quiet: nothing is failed, stalled or lost.")),
      historySection(),
      h("div", { class: "two" },
        h("section", { class: "sect", "aria-label": "Off the takt path" }, h("h2", null, "OFF THE PATH · AFTER DELIVERY"),
          h("div", { class: "grid3" },
            shop("8 Operate", "SLA queries, error budget per release", off.operate, offEmpty("operations data", "flywheel deliver")),
            shop("9 Feedback", "signals and escapes → learnings", off.feedback, offEmpty("signals or learnings", "flywheel feedback")),
            shop("10 Marketing", "changelog, screenshots, drafts", off.marketing, offEmpty("marketing drafts")))),
        h("section", { class: "sect", "aria-label": "Shops" }, h("h2", null, "SHOPS"),
          h("div", { class: "grid2" },
            shop("Control room", "goals, capacity, policy, escalations", f.goal ? "goal: " + f.goal : out.finished !== undefined ? out.finished + " finished · first pass " + Math.round((out.first_pass_rate || 0) * 100) + "%" : "", ctlDetail),
            shop("Tool room", "skills, gate scripts, worker config", gaps ? gaps + (gaps === 1 ? " gap" : " gaps") + (f.toolroom.note ? ": " + f.toolroom.note : "") : lines.length + " worker lines", toolDetail)))),
      h("section", { class: "routes", "aria-label": "Routes by size" },
        h("h2", null, "ROUTES BY SIZE · picked when the lead plans the item"),
        h("div", { class: "rg" }, route("Patch", "Intake → Build → QC → Delivery"), route("Change", "+ Planning, Test design, Feedback"), route("Feature", "all ten; Design ∥ Test design"), route("Incident", "Operate → Feedback → Intake, expedited")))));
  }
  function historySection() {
    const days = (RANGES.find((x) => x[0] === S.range) || RANGES[0])[2];
    const since = days ? (() => { const d = new Date(); d.setHours(0, 0, 0, 0); return d.getTime() - (days - 1) * 86400000; })() : 0;
    const inRange = S.units.filter((u) => { const d = toDate(u.updatedAt); return !since || (d && d.getTime() >= since); })
      .sort((a, b) => String(b.updatedAt || "").localeCompare(String(a.updatedAt || "")));
    const TILES = [
      ["Planned", "planned", () => true], ["Built", "built", (u) => !!u.attempt],
      ["Inspected", "inspected", (u) => ["passed", "landed", "rejected", "needs-correction"].includes(u.status)],
      ["Landed", "landed", (u) => u.status === "landed"], ["Rejected or withdrawn", "dropped", (u) => ["rejected", "withdrawn", "scrap"].includes(u.status)],
    ];
    const filt = TILES.find((t) => t[1] === S.histFilter);
    const list = filt ? inRange.filter(filt[2]) : inRange;
    const shown = list.slice(0, S.histShown);
    let day = null;
    const rows = [];
    for (const u of shown) {
      const k = dayKey(u.updatedAt);
      if (k !== day) { day = k; rows.push(h("div", { class: "hday" }, dayLabel(u.updatedAt))); }
      rows.push(h("button", { class: "hrow navitem", type: "button", onclick: () => openUnit(u.id), title: fullTime(u.updatedAt) },
        markFor(u), h("span", { class: "grow mono-ish" }, u.id), h("span", { class: "muted" }, u.status), h("span", { class: "muted" }, u.attempt || "–"),
        h("span", { class: "muted" }, shortModel(u.model)), h("span", { class: "muted" }, money(u.cost)), h("span", { class: "muted" }, hhmm(u.updatedAt))));
    }
    return h("section", { class: "sect", "aria-label": "History", "data-key": "history", tabindex: "-1" },
      h("div", { class: "sect-h" }, h("h2", null, "HISTORY"),
        h("div", { class: "seg", role: "group", "aria-label": "Range" }, RANGES.map(([k, label]) => h("button", { class: "seg-b", type: "button", "aria-pressed": String(S.range === k), onclick: () => { S.range = k; S.histShown = PAGE; refreshView(); } }, label)))),
      h("div", { class: "htiles" }, TILES.map(([label, k, fn]) => h("button", { class: "stat small" + (S.histFilter === k ? " sel" : ""), type: "button", "aria-pressed": String(S.histFilter === k),
        onclick: () => { S.histFilter = S.histFilter === k ? "" : k; S.histShown = PAGE; refreshView(); } }, h("div", { class: "l" }, label), h("div", { class: "v" }, String(inRange.filter(fn).length))))),
      list.length ? h("div", { class: "hlist", role: "list" }, rows) : h("div", { class: "ws-empty" }, "No units " + (filt ? filt[0].toLowerCase() + " " : "") + "in this range."),
      shown.length < list.length ? h("button", { class: "btn sm", type: "button", style: "align-self:flex-start", onclick: () => { S.histShown += PAGE; refreshView(); } }, "Show " + Math.min(PAGE, list.length - shown.length) + " more of " + (list.length - shown.length)) : null);
  }

  // ------------------------------------------------------------------ command palette (Ctrl+K; ">" = Advanced raw command)
  let palSel = 0; let palItems = [];
  function openPalette(prefill) {
    $("palette").hidden = false;
    const inp = $("palette-input");
    inp.value = prefill || "";
    $("palette-out").replaceChildren();
    palSel = 0; drawPalette();
    inp.focus();
    inp.setSelectionRange(inp.value.length, inp.value.length);
  }
  function closePalette() { $("palette").hidden = true; }
  function paletteItems(q) {
    const items = [];
    const ql = q.toLowerCase();
    const m = (s) => !ql || String(s).toLowerCase().includes(ql);
    const ACT = [
      ["New work", "Ctrl+N", () => goHome(true)], ["Home", "", () => goHome()], ["The line", "", () => openLine()], ["History", "", () => { S.range = "7d"; openLine({ history: true }); }],
      ["Tool room", "", () => openLine({ focus: "shop:Tool room" })], ["Back", "Alt+←", back],
    ];
    if (S.route.view === "unit") {
      const id = S.route.id;
      ACT.push(["View the changes of " + id, "", () => openDiff(id)], ["Toggle Brief & files", "", () => { S.inspOpen = !inspVisible(); refreshView(); }], ["Validate " + id, "", () => act("validate", id, "")]);
    }
    ACT.push(["Run a raw flywheel command (Advanced)", ">", () => openPalette(">")]);
    for (const [label, hint, fn] of ACT) if (m(label)) items.push({ group: "Actions", icon: "bolt", label, hint, fn });
    for (const w of WORKSHOPS) if (m(w)) items.push({ group: "Workshops", icon: "ws", label: w, hint: unitsIn(w).length + " now", fn: () => openLine({ ws: w }) });
    const units = S.units.filter((u) => m(u.id) || (ql && m(u.status))).slice(0, ql ? 12 : 6);
    for (const u of units) items.push({ group: "Units", icon: "unit", label: u.id, hint: u.status + (u.updatedAt ? " · " + dayLabel(u.updatedAt) : ""), fn: () => openUnit(u.id) });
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
    const inp = $("palette-input"); const v = inp.value;
    const adv = v.startsWith(">");
    $("palette-adv").hidden = !adv;
    const list = $("palette-list");
    if (adv) {
      palItems = [];
      fill(list, h("div", { class: "pal-adv" }, "Runs ", h("span", { class: "mono" }, "flywheel " + (v.slice(1).trim() || "<command>")), " in the project, exactly as a terminal would. Press Enter to run. The buttons in a conversation cover the normal flow."));
      return;
    }
    palItems = paletteItems(v.trim());
    if (palSel >= palItems.length) palSel = Math.max(0, palItems.length - 1);
    const kids = []; let grp = null;
    palItems.forEach((it, i) => {
      if (it.group !== grp) { grp = it.group; kids.push(h("div", { class: "pal-g", role: "presentation" }, grp)); }
      kids.push(h("button", { class: "pal-i", type: "button", role: "option", id: "pal-" + i, "aria-selected": String(i === palSel), onmousemove: () => { if (palSel !== i) { palSel = i; drawPalette(); } }, onclick: () => runPaletteItem(i) },
        icon(it.icon, 15), h("span", { class: "grow" }, it.label), it.hint ? h("span", { class: "muted small" }, it.hint) : null));
    });
    fill(list, kids.length ? kids : h("div", { class: "pal-adv" }, "Nothing matches. Type > to run a raw flywheel command."));
    inp.setAttribute("aria-activedescendant", palItems.length ? "pal-" + palSel : "");
    const sel = $("pal-" + palSel); if (sel) sel.scrollIntoView({ block: "nearest" });
  }
  function runPaletteItem(i) { const it = palItems[i]; if (!it) return; if (it.label.startsWith("Run a raw")) { it.fn(); return; } closePalette(); it.fn(); }
  async function runRaw(cmd) {
    const out = $("palette-out");
    fill(out, h("div", { class: "pal-adv" }, h("span", { class: "spin" }), " Running flywheel " + cmd + " …"));
    const r = await safe("flywheel " + cmd, () => call("Run", cmd));
    fill(out, r ? resultCard({ ...r, bare: true, label: cmd }, "pal" + Date.now()) : h("div", { class: "pal-adv" }, "The command did not run; see the banner."));
    refresh();
  }

  // ------------------------------------------------------------------ refresh loops
  let refreshing = false;
  async function refresh() {
    if (refreshing) return;
    refreshing = true;
    try {
      const [units, factory] = await Promise.all([safe("Read units", () => call("Units")), safe("Read the factory", () => call("Factory"))]);
      if (Array.isArray(units)) { S.units = units; if (!S.loaded) { S.loaded = true; baselineSeen(); } }
      if (factory) S.factory = factory;
      drawSidebar();
      const busyUI = openMenu || ($("view").contains(document.activeElement) && /TEXTAREA|INPUT/.test(document.activeElement.tagName));
      if ((S.route.view === "home" || S.route.view === "line") && !busyUI) refreshView();
      if (S.route.view === "unit" || S.route.view === "diff") await loadUnit();
    } finally { refreshing = false; }
  }
  async function refreshCost() { const c = await safe("Read cost", () => call("Cost")); if (c) { S.cost = c; if (S.route.view === "unit" && S.tab === "cost") drawInspector(); } }
  function pollTurns() {
    if (document.hidden || S.route.view !== "unit" || !S.unit) return;
    const lu = unitById(S.route.id);
    if (!lu || lu.group !== "in-flight") return;
    const a = selAttempt();
    if (a === latestAttempt(S.unit)) loadTurns(S.route.id, a);
  }

  // ------------------------------------------------------------------ keyboard and wiring
  function listNav(e) {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const t = e.target;
    if (!t.classList || !(t.classList.contains("navitem") || t.classList.contains("hrow"))) return;
    const scope = t.closest(".side, .hlist, .menu, .andon") || document;
    const items = [...scope.querySelectorAll("button.navitem, button.hrow")].filter((b) => b.offsetParent !== null);
    const i = items.indexOf(t);
    const next = items[i + (e.key === "ArrowDown" ? 1 : -1)];
    if (next) { e.preventDefault(); next.focus(); }
  }
  function wire() {
    $("new-work").addEventListener("click", () => goHome(true));
    $("open-palette").addEventListener("click", () => openPalette());
    $("nav-home").addEventListener("click", () => goHome());
    $("nav-line").addEventListener("click", () => openLine());
    $("nav-toolroom").addEventListener("click", () => openLine({ focus: "shop:Tool room" }));
    $("search").addEventListener("input", (e) => { S.search = e.target.value; drawSidebar(); });
    $("search").addEventListener("keydown", (e) => {
      if (e.key === "Escape") { e.stopPropagation(); e.target.value = ""; S.search = ""; drawSidebar(); }
      if (e.key === "Enter" || e.key === "ArrowDown") { const r = $("groups").querySelector("button.row"); if (r) { e.preventDefault(); e.key === "Enter" ? r.click() : r.focus(); } }
    });
    for (const t of ["brief", "files", "cost", "history"]) $("tab-" + t).addEventListener("click", () => { S.tab = t; drawInspector(); });
    $("insp").querySelector(".tabs").addEventListener("keydown", (e) => {
      if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
      const tabs = ["brief", "files", "cost", "history"]; let i = tabs.indexOf(S.tab);
      i = (i + (e.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length; S.tab = tabs[i]; drawInspector(); $("tab-" + S.tab).focus();
    });
    $("insp-close").addEventListener("click", () => { S.inspOpen = false; refreshView(); });
    $("palette").addEventListener("click", (e) => { if (e.target === $("palette")) closePalette(); });
    $("palette-input").addEventListener("input", () => { palSel = 0; drawPalette(); });
    $("palette-input").addEventListener("keydown", (e) => {
      const v = e.target.value;
      if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); if (palItems.length) { palSel = (palSel + (e.key === "ArrowDown" ? 1 : palItems.length - 1)) % palItems.length; drawPalette(); } }
      else if (e.key === "Enter") { e.preventDefault(); if (v.startsWith(">")) { if (v.slice(1).trim()) runRaw(v.slice(1).trim()); } else runPaletteItem(palSel); }
    });
    document.addEventListener("click", () => closeMenu());
    document.addEventListener("keydown", listNav);
    document.addEventListener("keydown", (e) => {
      const mod = e.ctrlKey || e.metaKey; const k = e.key.toLowerCase();
      const typing = /TEXTAREA|INPUT|SELECT/.test(document.activeElement.tagName);
      if (mod && e.shiftKey && k === "p") { e.preventDefault(); openPalette(">"); return; }
      if (mod && !e.shiftKey && k === "k") { e.preventDefault(); $("palette").hidden ? openPalette() : closePalette(); return; }
      if (mod && !e.shiftKey && k === "n") { e.preventDefault(); goHome(true); return; }
      if (e.altKey && e.key === "ArrowLeft") { e.preventDefault(); back(); return; }
      if (!typing && e.key === "/") { e.preventDefault(); $("search").focus(); return; }
      if (e.key === "Escape") {
        if (!$("palette").hidden) { closePalette(); return; }
        if (openMenu) { closeMenu(); return; }
        if (inspVisible() && window.innerWidth < 1280) { S.inspOpen = false; refreshView(); return; }
        if (!typing && S.route.view !== "home") back();
      }
    });
    window.addEventListener("resize", () => { if (S.route.view === "unit") drawInspector(); });
  }

  async function start() {
    wire();
    await connect();
    loadSeen();
    const w = await safe("Read workers", () => call("Workers"));
    S.workers = Array.isArray(w) && w.length ? w : ["default"];
    S.worker = S.workers.includes("deepseek") ? "deepseek" : S.workers[0];
    if (S.mock) seedMockConversation();
    render();
    await refresh();
    refreshCost();
    // a preview deep link: #unit/<id>[/<attempt>], #line[/<ws>], #history, #diff/<id>[/<path>]
    if (location.hash.length > 1) {
      const [v, a, b] = location.hash.slice(1).split("/").map(decodeURIComponent);
      if (v === "unit" && a) go({ view: "unit", id: a, attempt: b }, { replace: true });
      else if (v === "line") go({ view: "line", ws: a }, { replace: true });
      else if (v === "history") { S.range = a || "7d"; go({ view: "line", history: true }, { replace: true }); }
      else if (v === "diff" && a) go({ view: "diff", id: a, path: location.hash.slice(1).split("/").slice(2).map(decodeURIComponent).join("/") || undefined }, { replace: true });
    } else render();
    setInterval(refresh, UNITS_MS);
    setInterval(pollTurns, TURNS_MS);
    setInterval(refreshCost, COST_MS);
  }

  // the sample conversation the design mockup shows, so the preview reads like the real flow
  function seedMockConversation() {
    const at = Date.now() - 260000;
    local("theme-tokens").origin = {
      kind: "ask", key: "seed", at, replyAt: at + 20000,
      text: "Add a dark mode to the settings screen. It should follow the OS by default, with a toggle to override.",
      sent: "Add a dark mode to the settings screen. It should follow the OS by default, with a toggle to override.",
      reply: "I split this into two units so the theme tokens land before the toggle uses them. Both briefs are ready; each has its own gates.",
      raw: { text: "I split this into two units…", briefs: [{ id: "theme-tokens" }, { id: "settings-toggle" }] },
      briefs: [
        { id: "theme-tokens", title: "Light and dark colour tokens, prefers-color-scheme.", body: "owns: web/theme.css\ngate: npm run build\ngate: npm run lint\ngate: npm test -- theme\ngate: contrast-check web/theme.css\ngate: owns", state: "building", worker: "deepseek", approvedAt: at + 60000 },
        { id: "settings-toggle", title: "System, Light, Dark control in Settings.", body: "owns: web/settings.tsx\ngate: npm run build\ngate: npm run lint\ngate: npm test -- settings\ngate: owns\n\nAdd a three-way control (System, Light, Dark) that sets data-theme and remembers the choice.", state: "waits", waits: "tokens", approvedAt: at + 60000 },
      ],
    };
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
