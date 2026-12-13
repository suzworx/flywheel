/* design-tour: black-box design gauges for a clickable prototype.
   Visits every role x tab x segment x chat x sheet, in each language and theme, and checks:
   console errors, horizontal overflow, text under 16px, targets under 44px, WCAG contrast,
   copy lint (em dash, filler words, sentences over 25 words). No server: the full report
   (counts, issues, screen transcript) is kept on window.__tourReport for the browser tool to
   read, and window.__tour resolves to the counts. Product facts live in CFG only. */
window.__tour = (async () => {
  const CFG = {
    roles: ['seeker', 'giver'], tabs: ['home', 'chats', 'jobs', 'you'], langs: ['en', 'es'], themes: ['light', 'dark'],
    minFont: 16, minTarget: 44,
    banned: ['delve', 'seamless', 'effortless', 'unlock', 'elevate', 'robust', 'leverage', 'empower', 'journey',
      'feel free', "i'm here", 'let me know', 'absolutely', 'great question', 'happy to help', 'simply',
      'pivotal', 'testament', 'serves as', 'boasts', "here's the thing", 'the result?', 'learn more', 'submit', 'competitive pay',
      'sin problema', 'con gusto', 'no dudes'],
    ...(window.__tourCfg || {}),
  };
  const out = { at: new Date().toISOString(), viewport: [innerWidth, innerHeight], errors: [], issues: {}, screens: {}, counts: {} };
  const onErr = e => out.errors.push(String(e.message || e.reason || e));
  addEventListener('error', onErr); addEventListener('unhandledrejection', onErr);
  const q = s => document.querySelector(s), qa = s => [...document.querySelectorAll(s)];
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const click = async el => { if (typeof el === 'string') el = q(el); if (!el) return false; el.click(); await sleep(30); return true; };
  const visible = el => { const r = el.getBoundingClientRect(); const cs = getComputedStyle(el); return r.width > 0 && r.height > 0 && cs.visibility !== 'hidden' && cs.display !== 'none' && el.closest('.hide') === null; };
  const issue = (k, where, what) => { const key = k + '|' + what; (out.issues[key] ||= { k, what, where: [] }).where.length < 4 && out.issues[key].where.push(where); };
  const rgb = s => { const m = s.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1 }; };
  const lum = c => { const f = v => { v /= 255; return v <= .03928 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4; }; return .2126 * f(c.r) + .7152 * f(c.g) + .0722 * f(c.b); };
  const bgOf = el => { for (let e = el; e; e = e.parentElement) { const c = rgb(getComputedStyle(e).backgroundColor); if (c && c.a > .5) return c; } return rgb(getComputedStyle(document.body).backgroundColor) || { r: 255, g: 255, b: 255 }; };
  const label = el => (el.getAttribute('aria-label') || el.textContent || el.className || el.tagName).trim().replace(/\s+/g, ' ').slice(0, 50);

  function check(where) {
    if (document.documentElement.scrollWidth > innerWidth + 1) issue('overflow', where, 'page wider than viewport');
    const root = qa('#app, #layer, #demo');
    for (const r of root) for (const el of r.querySelectorAll('*')) {
      if (!visible(el)) continue;
      const own = [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim());
      const cs = getComputedStyle(el);
      if (own) {
        const fs = parseFloat(cs.fontSize);
        if (fs < CFG.minFont - .1) issue('font<16', where, `${fs}px "${label(el)}"`);
        const fg = rgb(cs.color), bg = bgOf(el);
        if (fg && bg) {
          const L1 = lum(fg), L2 = lum(bg), ratio = (Math.max(L1, L2) + .05) / (Math.min(L1, L2) + .05);
          const large = fs >= 24 || (fs >= 18.66 && +cs.fontWeight >= 700);
          if (ratio < (large ? 3 : 4.5)) issue('contrast', where, `${ratio.toFixed(2)} "${label(el)}"`);
        }
      }
      if (el.matches('button, a[href], input, textarea, select, [role=switch]') && !el.closest('.tx, .trs')) {
        const b = el.getBoundingClientRect();
        if (Math.min(b.height, b.width) < CFG.minTarget - .5 && !el.matches('input[type=search]')) issue('target<44', where, `${Math.round(b.width)}x${Math.round(b.height)} "${label(el)}"`);
      }
    }
    const text = root.map(r => r.innerText).join('\n');
    out.screens[where] = text.replace(/\n{2,}/g, '\n').trim();
    const low = text.toLowerCase();
    if (text.includes('—')) issue('copy', where, 'em dash');
    for (const w of CFG.banned) if (new RegExp(`(^|[^\\p{L}])${w.trim()}($|[^\\p{L}])`, 'iu').test(low)) issue('copy', where, `filler "${w.trim()}"`);
    for (const s of text.split(/(?<=[.?!])\s+|\n/)) { const n = s.split(/\s+/).filter(Boolean).length; if (n > 25) issue('long-sentence', where, `${n} words: "${s.slice(0, 60)}…"`); }
  }

  const setLang = async l => { await click('.topgear, nav .gear'); await click(`[data-a=lang][data-l=${l}]`); await click('.ib[data-a=closeset]'); };
  const setTheme = async t => { const dark = document.documentElement.dataset.theme === 'dark' || (!document.documentElement.dataset.theme && matchMedia('(prefers-color-scheme: dark)').matches); if ((t === 'dark') !== dark) { await click('.topgear, nav .gear'); await click('[data-a=dark]'); await click('.ib[data-a=closeset]'); } };
  const back = async () => { const b = q('#pane [data-a=back]'); if (b && visible(b)) await click(b); const c = q('[data-a=closeproof]'); if (c && visible(c)) await click(c); };

  for (const lang of CFG.langs) for (const theme of CFG.themes) {
    await setLang(lang); await setTheme(theme);
    const full = lang === 'en' && theme === 'light';
    for (const role of CFG.roles) {
      await click('#r-' + role);
      for (const tab of CFG.tabs) {
        await back(); await click('#tab-' + tab);
        const W = `${lang}/${theme}/${role}/${tab}`;
        check(W);
        if (tab === 'jobs') for (const seg of qa('[data-a=jseg]').map(b => b.dataset.v)) {
          await click(`[data-a=jseg][data-v=${seg}]`); check(`${W}/${seg}`);
          if (q('.fbtn')) { await click('.fbtn'); check(`${W}/${seg}/filters`); await click('.ib[data-a=fclose]'); }
          if (full) for (const it of qa('#side .item').slice(0, 3)) { const id = it.dataset.j || it.dataset.p; await click(it); check(`${W}/${seg}/open-${id}`); await back(); await click('#tab-jobs'); await click(`[data-a=jseg][data-v=${seg}]`); }
        }
        if (tab === 'chats' && full) for (const id of qa('[data-chat]').map(b => b.dataset.chat)) {
          await click(`[data-chat="${id}"]`); check(`${W}/${id}`); await back(); await click('#tab-chats');
        }
      }
      if (full) { await click('.topgear, nav .gear'); check(`${lang}/${theme}/${role}/settings`); await click('.ib[data-a=closeset]'); }
    }
  }
  await setLang('en'); await setTheme('light'); await click('#r-' + CFG.roles[0]); await click('#tab-' + CFG.tabs[0]);
  for (const v of Object.values(out.issues)) out.counts[v.k] = (out.counts[v.k] || 0) + 1;
  out.counts.errors = out.errors.length; out.counts.screens = Object.keys(out.screens).length;
  removeEventListener('error', onErr); removeEventListener('unhandledrejection', onErr);
  window.__tourReport = out;
  return out.counts;
})();
