// flywheel bridge: the content script. It is injected into a lent tab only, and defines
// window.__flywheel(verb, args). Page text is data: nothing here evaluates a string from the page
// or from a request.

(() => {
  const SELECTOR = "a, button, input, textarea, select, [role], h1, h2, h3, h4, h5, h6, [aria-label]";
  const IMPLICIT = { a: "link", button: "button", select: "combobox", textarea: "textbox", h1: "heading", h2: "heading", h3: "heading", h4: "heading", h5: "heading", h6: "heading" };

  function visible(el) {
    const style = getComputedStyle(el);
    const box = el.getBoundingClientRect();
    return box.width > 0 && box.height > 0 && style.visibility !== "hidden" && style.display !== "none";
  }

  function roleOf(el) {
    if (el.getAttribute("role")) return el.getAttribute("role");
    const tag = el.tagName.toLowerCase();
    if (tag === "input") {
      const type = (el.getAttribute("type") || "text").toLowerCase();
      return type === "checkbox" || type === "radio" ? type : "textbox";
    }
    return IMPLICIT[tag] || tag;
  }

  function nameOf(el) {
    const label = el.getAttribute("aria-label");
    if (label) return label.trim().slice(0, 80);
    if (el.labels && el.labels.length > 0) {
      return Array.from(el.labels).map((l) => l.innerText.trim()).join(" ").slice(0, 80);
    }
    return (el.innerText || "").trim().slice(0, 80);
  }

  // refsOf lists every element that carries a data-flywheel-ref, with its ref.
  function refsOf() {
    return Array.from(document.querySelectorAll("[data-flywheel-ref]"));
  }

  function find(ref) {
    return refsOf().find((el) => el.getAttribute("data-flywheel-ref") === ref) || null;
  }

  // snapshot gives each visible listed element a ref (keeping an existing one) and returns one
  // line per element, indented by how many listed elements enclose it.
  function snapshot() {
    let next = 1;
    for (const el of refsOf()) {
      const n = Number(el.getAttribute("data-flywheel-ref").replace(/^e/, ""));
      if (n >= next) next = n + 1;
    }
    const lines = [];
    const open = [];
    for (const el of document.body.querySelectorAll(SELECTOR)) {
      if (!visible(el)) continue;
      while (open.length > 0 && !open[open.length - 1].contains(el)) open.pop();
      if (!el.hasAttribute("data-flywheel-ref")) el.setAttribute("data-flywheel-ref", `e${next++}`);
      const ref = el.getAttribute("data-flywheel-ref");
      lines.push(`${"  ".repeat(open.length)}- ${roleOf(el)} "${nameOf(el)}" [ref=${ref}]`);
      open.push(el);
    }
    return { ok: true, output: lines.join("\n") };
  }

  function click(ref) {
    const el = find(ref);
    if (!el) return { ok: false, error: `no element ${ref}; run snapshot` };
    el.scrollIntoView({ block: "center" });
    el.click();
    return { ok: true, output: `clicked ${ref}` };
  }

  // refused reports whether el is a field flywheel must never type into.
  function refused(el) {
    if ((el.getAttribute("type") || "").toLowerCase() === "password") return true;
    const tokens = (el.getAttribute("autocomplete") || "").toLowerCase().split(/\s+/);
    return tokens.some((t) => t.includes("password") || t === "one-time-code" || t.startsWith("cc-"));
  }

  function type(ref, text) {
    const el = find(ref);
    if (!el) return { ok: false, error: `no element ${ref}; run snapshot` };
    if (refused(el)) return { ok: false, error: "refused: a password or payment field; flywheel never types secrets" };
    const descriptor = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), "value");
    if (!descriptor || !descriptor.set) return { ok: false, error: `${ref} is not a text field` };
    el.focus();
    // The native setter, so frameworks that track the value notice the change.
    descriptor.set.call(el, text);
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
    return { ok: true, output: `typed ${text.length} characters into ${ref}` };
  }

  window.__flywheel = (verb, args) => {
    try {
      if (verb === "snapshot") return snapshot();
      if (verb === "click") return click(args[0]);
      if (verb === "type") return type(args[0], args.slice(1).join(" "));
      return { ok: false, error: `unknown verb ${verb}` };
    } catch (err) {
      return { ok: false, error: String(err) };
    }
  };
})();
