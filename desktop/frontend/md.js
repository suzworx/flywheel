// flywheel desktop: a small, safe markdown renderer for worker turns and lead replies.
// It builds DOM nodes only; text from the service is never parsed as HTML.
// Supports paragraphs, **bold**, *italic*, `code`, fenced code blocks, "- " and "1. " lists,
// pipe tables, #..###### headings (as bold lines), > quotes, --- rules, and links shown as text.
(function () {
  "use strict";

  function el(tag, cls) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    return e;
  }

  const INLINE = new RegExp([
    "(`+)([^`]+?)\\1",                                   // 1,2 code
    "\\*\\*([^*]+?)\\*\\*",                              // 3 bold
    "(?<![\\w])__([^_]+?)__(?![\\w])",                   // 4 bold
    "(?<![\\w*])\\*([^*\\s](?:[^*]*?[^*\\s])?)\\*(?![\\w*])", // 5 italic
    "(?<![\\w])_([^_\\s](?:[^_]*?[^_\\s])?)_(?![\\w])",  // 6 italic
    "\\[([^\\]]+)\\]\\(([^)\\s]+)\\)",                   // 7,8 link (text only)
  ].join("|"), "g");

  function inline(text) {
    const out = [];
    const re = new RegExp(INLINE.source, "g");
    let last = 0;
    let m;
    while ((m = re.exec(text))) {
      if (m.index > last) out.push(document.createTextNode(text.slice(last, m.index)));
      let node;
      if (m[2] !== undefined) {
        node = el("code", "md-code");
        node.textContent = m[2];
      } else if (m[3] !== undefined || m[4] !== undefined) {
        node = el("strong");
        node.append(...inline(m[3] !== undefined ? m[3] : m[4]));
      } else if (m[5] !== undefined || m[6] !== undefined) {
        node = el("em");
        node.append(...inline(m[5] !== undefined ? m[5] : m[6]));
      } else {
        node = el("span", "md-link");
        node.title = m[8];
        node.textContent = m[7];
      }
      out.push(node);
      last = re.lastIndex;
    }
    if (last < text.length) out.push(document.createTextNode(text.slice(last)));
    return out;
  }

  const isFence = (l) => /^\s*(```|~~~)/.test(l);
  const isHeading = (l) => /^\s{0,3}#{1,6}\s+/.test(l);
  const isList = (l) => /^\s*([-*+]|\d+[.)])\s+/.test(l);
  const isQuote = (l) => /^\s{0,3}>/.test(l);
  const isRule = (l) => /^\s{0,3}([-*_])(\s*\1){2,}\s*$/.test(l);
  const isTableRow = (l) => /^\s*\|.*\|\s*$/.test(l);
  const isTableSep = (l) => /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(l);

  function cells(line) {
    let s = line.trim();
    if (s.startsWith("|")) s = s.slice(1);
    if (s.endsWith("|")) s = s.slice(0, -1);
    return s.split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, "|"));
  }

  function render(src) {
    const frag = document.createDocumentFragment();
    const lines = String(src || "").replace(/\r\n?/g, "\n").split("\n");
    let i = 0;
    while (i < lines.length) {
      const l = lines[i];
      if (!l.trim()) { i++; continue; }
      if (isFence(l)) {
        const fence = l.trim().slice(0, 3);
        const buf = [];
        i++;
        while (i < lines.length && !lines[i].trim().startsWith(fence)) buf.push(lines[i++]);
        i++;
        const pre = el("pre", "md-pre");
        const code = el("code");
        code.textContent = buf.join("\n");
        pre.append(code);
        frag.append(pre);
        continue;
      }
      if (isHeading(l)) {
        const d = el("div", "md-h");
        d.append(...inline(l.replace(/^\s*#{1,6}\s+/, "").replace(/\s+#+\s*$/, "")));
        frag.append(d);
        i++;
        continue;
      }
      if (isRule(l)) { frag.append(el("hr", "md-hr")); i++; continue; }
      if (isTableRow(l) && i + 1 < lines.length && isTableSep(lines[i + 1])) {
        const wrap = el("div", "md-table");
        const table = el("table");
        const thead = el("thead");
        const tr = el("tr");
        for (const c of cells(l)) { const th = el("th"); th.append(...inline(c)); tr.append(th); }
        thead.append(tr);
        table.append(thead);
        const tbody = el("tbody");
        i += 2;
        while (i < lines.length && isTableRow(lines[i])) {
          const row = el("tr");
          for (const c of cells(lines[i])) { const td = el("td"); td.append(...inline(c)); row.append(td); }
          tbody.append(row);
          i++;
        }
        table.append(tbody);
        wrap.append(table);
        frag.append(wrap);
        continue;
      }
      if (isList(l)) {
        const ordered = /^\s*\d+[.)]\s+/.test(l);
        const list = el(ordered ? "ol" : "ul", "md-list");
        let li = null;
        while (i < lines.length && lines[i].trim()) {
          const cur = lines[i];
          if (isList(cur)) {
            li = el("li");
            li.append(...inline(cur.replace(/^\s*([-*+]|\d+[.)])\s+/, "")));
            list.append(li);
          } else if (/^\s{2,}\S/.test(cur) && li) {
            li.append(" ", ...inline(cur.trim()));
          } else break;
          i++;
        }
        frag.append(list);
        continue;
      }
      if (isQuote(l)) {
        const q = el("div", "md-quote");
        const buf = [];
        while (i < lines.length && isQuote(lines[i])) buf.push(lines[i++].replace(/^\s{0,3}>\s?/, ""));
        q.append(...inline(buf.join(" ")));
        frag.append(q);
        continue;
      }
      const p = el("p", "md-p");
      let first = true;
      while (i < lines.length && lines[i].trim() && !isFence(lines[i]) && !isHeading(lines[i]) && !isList(lines[i]) &&
        !isQuote(lines[i]) && !isRule(lines[i]) && !(isTableRow(lines[i]) && i + 1 < lines.length && isTableSep(lines[i + 1]))) {
        if (!first) p.append(el("br"));
        p.append(...inline(lines[i].trim()));
        first = false;
        i++;
      }
      frag.append(p);
    }
    const box = el("div", "md");
    box.append(frag);
    return box;
  }

  window.fwMarkdown = render;
})();
