// flywheel bridge: the service worker. It lends the tab the user clicks (and takes the loan
// back on the next click) and answers flywheel's requests for that tab only.

const HOST = "com.suzworx.flywheel";

// The lent tabs, tabId -> {id, title, url}, mirrored to session storage so a restarted worker
// keeps them. The native port is open while at least one tab is lent.
const lent = new Map();
let port = null;

const loaded = chrome.storage.session.get("lent").then(({ lent: saved = [] }) => {
  for (const tab of saved) lent.set(tab.id, tab);
  syncPort();
});

function syncPort() {
  if (lent.size > 0 && !port) {
    const p = chrome.runtime.connectNative(HOST);
    port = p;
    p.onMessage.addListener((req) => answer(p, req));
    p.onDisconnect.addListener(() => {
      if (port === p) port = null;
    });
  } else if (lent.size === 0 && port) {
    port.disconnect();
    port = null;
  }
}

// changed saves the loan, tells the host the new list and opens or closes the port.
async function changed() {
  await chrome.storage.session.set({ lent: [...lent.values()] });
  if (port) port.postMessage({ type: "status", tabs: [...lent.values()] });
  syncPort();
}

function setBadge(tabId, on) {
  return chrome.action.setBadgeText({ tabId, text: on ? "ON" : "" }).catch(() => {});
}

async function unlend(tabId) {
  if (!lent.delete(tabId)) return;
  await setBadge(tabId, false);
  await changed();
}

chrome.action.onClicked.addListener(async (tab) => {
  await loaded;
  if (lent.has(tab.id)) return unlend(tab.id);
  lent.set(tab.id, { id: tab.id, title: tab.title ?? "", url: tab.url ?? "" });
  await setBadge(tab.id, true);
  await changed();
});

// The activeTab grant covers one page: navigating away or closing the tab ends the loan.
chrome.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.url) loaded.then(() => unlend(tabId));
});

chrome.tabs.onRemoved.addListener((tabId) => {
  loaded.then(() => unlend(tabId));
});

// answer runs one request from the host on the port it came in on.
async function answer(p, req) {
  const reply = (body) => p.postMessage({ id: req.id, ...body });
  await loaded;
  if (lent.size !== 1) return reply({ ok: false, error: "lend exactly one tab" });
  const [tabId] = lent.keys();
  try {
    reply(await run(tabId, req.verb, req.args ?? []));
  } catch (err) {
    reply({ ok: false, error: String(err) });
  }
}

async function run(tabId, verb, args) {
  if (verb === "screenshot") return capture(tabId);
  if (!["snapshot", "click", "type"].includes(verb)) {
    return { ok: false, error: `${verb} is not available on a lent tab` };
  }
  // page.js only defines window.__flywheel; the verb and its arguments are plain data.
  await chrome.scripting.executeScript({ target: { tabId }, files: ["page.js"] });
  const [injected] = await chrome.scripting.executeScript({
    target: { tabId },
    func: (verb, args) => window.__flywheel(verb, args),
    args: [verb, args],
  });
  return injected?.result ?? { ok: false, error: "the page gave no answer" };
}

// capture takes a PNG of the lent tab, which must be the visible tab of its window.
async function capture(tabId) {
  const tab = await chrome.tabs.get(tabId);
  if (!tab.active) return { ok: false, error: "the lent tab must be the visible tab of its window" };
  const dataUrl = await chrome.tabs.captureVisibleTab(tab.windowId, { format: "png" });
  return { ok: true, data: dataUrl.slice(dataUrl.indexOf(",") + 1), output: "captured" };
}

loaded.catch((err) => console.error("flywheel bridge: restore lent tabs:", err));
