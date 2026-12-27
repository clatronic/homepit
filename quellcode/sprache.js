// The language of the pages, all of them load this first. The texts in the pages are German, they are also the keys of WORDS,
// which the program hands in together with LANG. What has no translation stays German. Everything hangs on window, because the
// displays of the aircraft run in the same page and must stay free to use the same short names.
'use strict';
const put = (text, values) => text.replace(/\{(\d)\}/g, (_, i) => values[i]);
const T = (parts, ...values) => {
  const key = parts.reduce((all, part, i) => `${all}{${i - 1}}${part}`), at = key.search(/\S/), core = key.trim();
  return ' '.repeat(Math.max(at, 0)) + put(WORDS[core] ?? core, values) + (/\s$/.test(key) ? ' ' : '');
};
// What the program on the PC says, there are names and numbers in it.
const forms = Object.keys(WORDS).filter((k) => k.includes('{0}') && k.replace(/\{\d\}/g, '').length > 11)
  .map((k) => [new RegExp(`^${k.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\d\}/g, '(.+?)')}$`), k, [...k.matchAll(/\{(\d)\}/g)].map((m) => m[1])]);
// What stands in for {0} may be a text of its own, with a file name before it or a point behind.
const part = (p) => {
  const [, file, core, dot] = p.match(/^([\w.]+: )?(.*?)(\.?)$/s);
  return /^[a-zäöü]/.test(core) && WORDS[core] !== undefined ? (file || '') + WORDS[core] + dot : p;
};
const one = (s) => {
  if (WORDS[s] !== undefined) return WORDS[s];
  for (const [form, key, order] of forms) {
    const m = s.match(form);
    if (m) return put(WORDS[key], order.reduce((v, n, i) => { v[n] = part(m[i + 1]); return v; }, []));
  }
};
const said = (s) => (!s ? s : one(s) ?? s.split(/(?<=[.!?]) (?=[A-ZÄÖÜ„])/).map((p) => one(p) ?? p).join(' '));
// The texts that stand in the HTML. A paragraph is one text, also with something bold or a link inside.
function words(root) {
  const swap = (s) => { const k = s.trim().replace(/\s+/g, ' '); return WORDS[k] === undefined ? s : s.match(/^\s*/)[0] + WORDS[k] + s.match(/\s*$/)[0]; };
  for (const e of [root, ...root.querySelectorAll('*')]) {
    for (const a of ['aria-label', 'placeholder', 'data-wait', 'data-ask']) if (e.hasAttribute(a)) e.setAttribute(a, swap(e.getAttribute(a)));
    if (/^(script|style)$/i.test(e.tagName) || (e !== root && !root.contains(e))) continue;
    if (e.hasAttribute('data-said')) { e.textContent = said(e.textContent); continue; }
    if (e.tagName === 'P' && e.querySelector(':scope > a, :scope > code')) {
      const whole = swap(e.innerHTML);
      if (whole !== e.innerHTML) { e.innerHTML = whole; continue; }
    }
    for (const n of e.childNodes) if (n.nodeType === 3 && n.data.trim()) n.data = swap(n.data);
  }
}
// Numbers the way the language writes them, after a point as after a comma.
const point = LANG === 'en' || LANG === 'zh' || LANG === 'ja';
const decimal = (s) => (point ? String(s) : String(s).replace('.', ','));
const grouped = (n) => String(n).replace(/\B(?=(\d{3})+$)/g, point ? ',' : /fr|ru/.test(LANG) ? '\u00a0' : '.');
const LOCALE = { de: 'de-DE', en: 'en-GB', fr: 'fr-FR', es: 'es-ES', pt: 'pt-BR', it: 'it-IT', ru: 'ru-RU', zh: 'zh-CN', ja: 'ja-JP' }[LANG];
// The PC says something every three seconds. When it falls silent, the browser may take minutes to notice. Then this ends the
// connection the way the browser would. A tablet that slept gets the time to catch up first.
function watchLink(ws) {
  let last = Date.now();
  let looked = last;
  ws.addEventListener('message', () => { last = Date.now(); });
  const timer = setInterval(() => {
    const now = Date.now();
    if (now - looked > 6000) last = now;
    looked = now;
    if (ws.readyState > 1) { clearInterval(timer); return; }
    if (now - last < 8000) return;
    clearInterval(timer);
    const lost = ws.onclose;
    ws.onclose = ws.onmessage = ws.onopen = null;
    ws.close();
    if (lost) lost();
  }, 3000);
}
Object.assign(window, { LANG, LOCALE, T, said, words, decimal, grouped, watchLink });
document.documentElement.lang = LANG === 'zh' ? 'zh-Hans' : LANG;
const FONTS = { zh: '"Microsoft YaHei UI", "PingFang SC", "Noto Sans SC"', ja: '"Yu Gothic UI", "Hiragino Sans", "Noto Sans JP"' }[LANG];
if (document.body) {
  if (FONTS) document.body.style.fontFamily = `${FONTS}, system-ui, sans-serif`;
  document.title = WORDS[document.title] ?? document.title;
  words(document.body);
}
