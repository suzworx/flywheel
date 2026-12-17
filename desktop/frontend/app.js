// flywheel desktop: polls the Go service for the shell's data and draws the panes.
// Every value from the ledger is set with textContent, never as HTML.

const POLL_MS = 2000;
const $ = (id) => document.getElementById(id);

const state = {
  pane: 3,            // focused pane, 1-5
  tool: "web",        // right column tab
  filter: "",
  skipped: new Set(), // needs skipped this session (n)
  history: [],
  histAt: -1,
  logSig: "",
  toolSig: "",
  data: null,
  running: false,
};

async function wailsReady() {
  for (let i = 0; i < 100 && !(window.wails && window.wails.Call); i++) {
    await new Promise((r) => setTimeout(r, 30));
  }
  if (!(window.wails && window.wails.Call)) throw new Error("the Wails runtime did not load; open this page from flywheel-desktop");
}
const call = (method, ...args) => window.wails.Call.ByName("main.App." + method, ...args);

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

function age(sec) {
  if (!sec || sec < 0) return "–";
  if (sec < 60) return sec + "s";
  if (sec < 3600) return Math.floor(sec / 60) + "m";
  if (sec < 86400) return Math.floor(sec / 3600) + "h";
  return Math.floor(sec / 86400) + "d";
}

// ---- header ----
function drawBar(s) {
  const d = s.Data;
  $("repo").textContent = d.Repo || s.Dir;
  const v = (d.Version || "").replace(/^v/, "").split("-")[0];
  $("version").textContent = v && v !== "dev" ? "v" + v : "";
  $("version").title = d.Version || "";
  $("working").textContent = "● " + d.Working + " working";
  $("landed").textContent = "✓ " + d.Landed + " landed today";
  $("cost").textContent = "$" + (d.Cost || 0).toFixed(2);
  const open = pendingNeeds(d);
  $("needs").textContent = open.length ? "needs you " + open.length : "all clear";
  $("needs").classList.toggle("hot", open.length > 0);
  $("needs").classList.toggle("dim", open.length === 0);
  $("fresh").textContent = "read " + new Date(s.At).toLocaleTimeString();
  $("fresh").className = "dim right";
  $("dir").textContent = s.Dir;
  $("dir").title = "flywheel binary: " + s.Bin;
}

// ---- [1] workshops, [2] units ----
function drawWorkshops(d) {
  const box = $("workshops");
  box.replaceChildren();
  for (const w of d.Workshops || []) {
    const r = el("div", "row" + (w.Units > 0 ? " busy" : ""));
    r.append(el("span", "name", (w.Units > 0 ? "● " : "· ") + w.Name));
    r.append(el("span", "dim", String(w.Units)));
    r.append(el("span", "dim", w.Name === "Delivery" ? "today" : age(w.Oldest)));
    box.append(r);
  }
}

function drawUnits(d) {
  const box = $("units");
  const units = d.Units || [];
  $("unit-count").textContent = units.length;
  box.replaceChildren();
  if (!units.length) {
    box.append(el("div", "empty", "no units in flight"));
    return;
  }
  for (const u of units) {
    const b = el("button", "unit");
    b.type = "button";
    b.title = `${u.Task} · ${u.Stage} · ${u.RunState || ""}${u.Workdir ? " · " + u.Workdir : ""}`;
    const r = el("div", "row");
    const live = u.Stage === "building";
    const mark = live ? "●" : u.Stage === "passed" ? "✓" : u.Stage === "rejected" || u.Stage === "blocked" ? "✕" : "·";
    r.append(el("span", live ? "accent" : u.Stage === "passed" ? "ok" : u.Stage === "blocked" ? "bad" : "dim", mark));
    r.append(el("span", "name", u.Task));
    const model = (u.Model || "").replace(/^claude-/, "").replace(/-\d.*$/, "");
    r.append(el("span", "dim", [model, u.RunState && u.RunState !== "done" ? u.RunState : u.Stage, age(u.LastAge)].filter(Boolean).join(" · ")));
    b.append(r);
    b.addEventListener("click", () => setFilter(u.Task));
    box.append(b);
  }
  const n = (d.Needs || []).length;
  $("andon").textContent = `andon ${n} · ${d.Working} building`;
}

// ---- needs you ----
function pendingNeeds(d) {
  return (d.Needs || []).filter((a) => !state.skipped.has(a.Task));
}
function drawNeed(d) {
  const open = pendingNeeds(d);
  $("needbar").hidden = open.length === 0;
  if (open.length) {
    const a = open[0];
    $("needtext").textContent = `needs you · ${a.Task} · ${a.State} · ${age(a.Age)}` + (open.length > 1 ? ` (+${open.length - 1} more)` : "");
  }
}
function answer(key) {
  if (!state.data) return;
  const open = pendingNeeds(state.data.Data);
  if (!open.length) return flash("nothing needs you");
  const a = open[0];
  if (key === "y") runCommand("recover --apply");
  if (key === "n") { state.skipped.add(a.Task); render(); flash("skipped " + a.Task); }
  if (key === "o") setFilter(a.Task);
}

// ---- [3] log ----
function lineNode(text, filter) {
  const div = el("div", "line");
  const m = /^(\d\d:\d\d:\d\d)(\s.*)$/.exec(text);
  let rest = text;
  if (m) { div.append(el("span", "t", m[1])); rest = m[2]; }
  if (/\b(fail(ed)?|reject(ed)?|stalled|silent|error)\b/i.test(rest)) div.classList.add("fail");
  else if (/\b(pass|landed|ok)\b/.test(rest)) div.classList.add("pass");
  if (filter) {
    const i = rest.toLowerCase().indexOf(filter.toLowerCase());
    if (i >= 0) {
      div.append(document.createTextNode(rest.slice(0, i)), el("mark", "", rest.slice(i, i + filter.length)), document.createTextNode(rest.slice(i + filter.length)));
      return div;
    }
  }
  div.append(document.createTextNode(rest));
  return div;
}

function drawLines(box, lines, filter, sigKey, emptyText) {
  const shown = filter ? lines.filter((l) => l.toLowerCase().includes(filter.toLowerCase())) : lines;
  const sig = filter + "\u0000" + shown.length + "\u0000" + (shown[shown.length - 1] || "");
  if (state[sigKey] === sig) return;
  state[sigKey] = sig;
  const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
  box.replaceChildren();
  if (!shown.length) box.append(el("div", "empty", emptyText));
  for (const l of shown) box.append(lineNode(l, filter));
  if (atBottom || box.dataset.first !== "no") { box.scrollTop = box.scrollHeight; box.dataset.first = "no"; }
}

function drawLog(d) {
  $("log-scope").textContent = state.filter ? "filter: " + state.filter : "every event";
  drawLines($("log"), d.Log || [], state.filter, "logSig", state.filter ? "no events match" : "the ledger is empty");
}

// ---- [4] browser, [5] desktop ----
function drawTool(d) {
  const web = state.tool === "web";
  $("tab-web").setAttribute("aria-selected", String(web));
  $("tab-desk").setAttribute("aria-selected", String(!web));
  const lines = (web ? d.Browser : d.Desktop) || [];
  drawLines($("tool"), lines, "", "toolSig" + state.tool, web
    ? "no browser actions yet · flywheel browser open <url> --task <id>"
    : "no desktop actions yet · flywheel desktop windows --task <id>");
  $("tool-hint").textContent = web
    ? "each browser step is a ledger event of a unit with tools: browser"
    : "each click, key and screenshot is a ledger event";
}

// ---- focus ----
function focusPane(n) {
  state.pane = n;
  document.querySelectorAll(".focused").forEach((e) => e.classList.remove("focused"));
  if (n === 4 || n === 5) {
    state.tool = n === 4 ? "web" : "desk";
    state.toolSig = "";
    document.querySelector(".side").classList.add("focused");
    if (state.data) drawTool(state.data.Data);
    $(n === 4 ? "tab-web" : "tab-desk").focus();
    return;
  }
  const title = $("p" + n);
  title.classList.add("focused");
  title.focus();
  if (n === 3) $("log").focus();
}

function setFilter(text) {
  state.filter = text;
  $("filter").value = text;
  $("filter-row").hidden = !text;
  state.logSig = "";
  if (state.data) drawLog(state.data.Data);
}

// ---- command line ----
function flash(msg) {
  $("cmd").placeholder = msg;
  clearTimeout(flash.t);
  flash.t = setTimeout(() => { $("cmd").placeholder = "a flywheel command, e.g. status · factory --once · verify"; }, 4000);
}

async function runCommand(text) {
  text = text.trim();
  if (!text) return;
  if (state.running) return flash("a command is still running");
  state.history.push(text);
  state.histAt = state.history.length;
  state.running = true;
  $("output").hidden = false;
  $("stop").hidden = false;
  $("out-title").textContent = "flywheel " + text.replace(/^(flywheel|fw)\s+/, "") + " · running…";
  $("out").textContent = "";
  try {
    const r = await call("Run", text);
    $("out-title").textContent = `${r.Argv.join(" ")} · exit ${r.Code} · ${(r.Millis / 1000).toFixed(1)}s`;
    $("out-title").className = r.Code === 0 ? "ok" : "bad";
    $("out").textContent = r.Output || "(no output)";
  } catch (e) {
    $("out-title").textContent = "flywheel " + text;
    $("out-title").className = "bad";
    $("out").textContent = (e && e.message) || String(e);
  } finally {
    state.running = false;
    $("stop").hidden = true;
    poll();
  }
}

// ---- loop ----
function render() {
  const s = state.data;
  if (!s) return;
  drawBar(s);
  drawWorkshops(s.Data);
  drawUnits(s.Data);
  drawNeed(s.Data);
  drawLog(s.Data);
  drawTool(s.Data);
}

async function poll() {
  try {
    state.data = await call("Snapshot");
    render();
  } catch (e) {
    $("fresh").textContent = "ledger read failed: " + ((e && e.message) || e);
    $("fresh").className = "bad right";
  }
}

function typing(e) {
  const t = e.target;
  return t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA");
}

function wire() {
  $("cmd-form").addEventListener("submit", (e) => {
    e.preventDefault();
    const v = $("cmd").value;
    $("cmd").value = "";
    runCommand(v);
  });
  $("cmd").addEventListener("keydown", (e) => {
    if (e.key === "ArrowUp" && state.history.length) {
      state.histAt = Math.max(0, state.histAt - 1);
      $("cmd").value = state.history[state.histAt];
      e.preventDefault();
    } else if (e.key === "ArrowDown" && state.history.length) {
      state.histAt = Math.min(state.history.length, state.histAt + 1);
      $("cmd").value = state.history[state.histAt] || "";
      e.preventDefault();
    } else if (e.key === "Escape") {
      $("cmd").value = "";
      $("cmd").blur();
      focusPane(state.pane);
    }
  });
  $("filter").addEventListener("input", () => {
    state.filter = $("filter").value;
    state.logSig = "";
    if (state.data) drawLog(state.data.Data);
  });
  $("filter").addEventListener("keydown", (e) => {
    if (e.key === "Escape") { setFilter(""); focusPane(3); }
    if (e.key === "Enter") focusPane(3);
  });
  $("tab-web").addEventListener("click", () => focusPane(4));
  $("tab-desk").addEventListener("click", () => focusPane(5));
  $("close-out").addEventListener("click", () => { $("output").hidden = true; });
  $("stop").addEventListener("click", () => call("Stop"));
  document.querySelectorAll("[data-answer]").forEach((b) => b.addEventListener("click", () => answer(b.dataset.answer)));

  document.addEventListener("keydown", (e) => {
    if (typing(e) || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key >= "1" && e.key <= "5") { focusPane(Number(e.key)); e.preventDefault(); }
    else if (e.key === ":") { $("cmd").focus(); e.preventDefault(); }
    else if (e.key === "/") { $("filter-row").hidden = false; $("filter").focus(); e.preventDefault(); }
    else if (e.key === "y" || e.key === "n" || e.key === "o") { answer(e.key); e.preventDefault(); }
    else if (e.key === "Escape") {
      if (!$("output").hidden) $("output").hidden = true;
      else setFilter("");
    }
  });
}

(async function main() {
  wire();
  focusPane(3);
  try {
    await wailsReady();
  } catch (e) {
    $("fresh").textContent = e.message;
    $("fresh").className = "bad right";
    return;
  }
  await poll();
  setInterval(poll, POLL_MS);
})();
