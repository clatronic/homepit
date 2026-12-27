// The language of the pages, all of them load this first. The texts in the pages are German, they are also the keys of WORDS,
// which the program puts in front of this together with LANG. What has no translation stays German.
const put = (text, values) => text.replace(/\{(\d)\}/g, (_, i) => values[i]);
const T = (parts, ...values) => {
  const key = parts.reduce((all, part, i) => `${all}{${i - 1}}${part}`), at = key.search(/\S/), core = key.trim();
  return ' '.repeat(Math.max(at, 0)) + put(WORDS[core] ?? core, values) + (/\s$/.test(key) ? ' ' : '');
};
// What the program on the PC says, there are names and numbers in it.
const said = (() => {
  const forms = Object.keys(WORDS).filter(k => k.includes('{0}') && k !== '{0} bis {1}').map(k => [new RegExp('^' + k.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\d\}/g, '(.+?)') + '$'), k, [...k.matchAll(/\{(\d)\}/g)].map(m => m[1])]);
  const one = (s) => {
    if (WORDS[s] !== undefined) return WORDS[s];
    for (const [form, key, order] of forms) { const m = s.match(form); if (m) return put(WORDS[key], order.reduce((v, n, i) => { v[n] = /[.!?]$/.test(m[i + 1]) ? said(m[i + 1]) : m[i + 1]; return v; }, [])); }
  };
  return (s) => !s ? s : one(s) ?? s.split(/(?<=[.!?]) (?=[A-ZÄÖÜ„])/).map(p => one(p) ?? p).join(' ');
})();
const count = (v, digits = 1) => v.toLocaleString(LANG, { maximumFractionDigits: digits });
// The texts that stand in the HTML. A paragraph is one text, also with something bold inside.
function words(root) {
  const swap = (s) => { const k = s.trim().replace(/\s+/g, ' '); return WORDS[k] === undefined ? s : s.match(/^\s*/)[0] + WORDS[k] + s.match(/\s*$/)[0]; };
  for (const e of [root, ...root.querySelectorAll('*')]) {
    for (const a of ['aria-label', 'placeholder']) if (e.hasAttribute(a)) e.setAttribute(a, swap(e.getAttribute(a)));
    if (/^(script|style|title)$/i.test(e.tagName) || !e.isConnected && e !== root && !root.contains(e)) continue;
    if (e.querySelector(':scope > strong')) { e.innerHTML = swap(e.innerHTML); continue; }
    for (const n of e.childNodes) if (n.nodeType === 3 && n.data.trim()) n.data = swap(n.data);
  }
}
document.documentElement.lang = LANG === 'zh' ? 'zh-Hans' : LANG;
const FONTS = { zh: '"Microsoft YaHei UI", "PingFang SC", "Noto Sans SC"', ja: '"Yu Gothic UI", "Hiragino Sans", "Noto Sans JP"' }[LANG];
if (FONTS) document.addEventListener('DOMContentLoaded', () => { document.body.style.fontFamily = `${FONTS}, system-ui, sans-serif`; });
