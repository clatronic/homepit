/* HomePit: reads the warnings of the aircraft for the line above every view.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
const LINES = [1, 2, 3, 4, 5, 6, 7].map((n) => `L:A32NX_Ewd_LOWER_LEFT_LINE_${n}`);
const VARS = [
  ...LINES.map((n) => [n, 'number']),
  ['L:A32NX_MASTER_WARNING', 'bool'], ['L:A32NX_MASTER_CAUTION', 'bool'],
  ['L:A32NX_ENGINE_STATE:1', 'number'], ['L:A32NX_ENGINE_STATE:2', 'number'],
  ['SIM ON GROUND', 'bool'], ['L:A32NX_IS_READY', 'bool'],
];

// The texts come from the installed aircraft, so they always fit its version.
async function warningTexts() {
  const res = await fetch('/Pages/VCockpit/Instruments/A32NX/EWD/ewd.js');
  if (!res.ok) throw new Error(`ewd.js: ${res.status}`);
  const source = await res.text();
  const text = (s) => JSON.parse(`"${s.replace(/\\x([0-9a-fA-F]{2})/g, '\\u00$1').replace(/\\'/g, "'")}"`);
  const str = '"((?:[^"\\\\]|\\\\.)*)"';
  const groups = new Map();
  const texts = new Map();
  for (const m of source.matchAll(new RegExp(`"([^"]+\\$\\d+)":\\s*${str}`, 'g'))) groups.set(m[1], text(m[2]));
  for (const m of source.matchAll(new RegExp(`\\["(\\d{9})",\\s*\\{\\s*(?:group:\\s*"([^"]+)",\\s*)?text:\\s*${str}`, 'g'))) {
    texts.set(m[1], (groups.get(m[2]) || '') + text(m[3]));
  }
  // Older versions keep each line as one plain text.
  for (const m of source.matchAll(new RegExp(`"(\\d{9})":\\s*${str}`, 'g'))) if (!texts.has(m[1])) texts.set(m[1], text(m[2]));
  if (!texts.size) throw new Error('ewd.js: no texts');
  return texts;
}

// onChange gets { online: whether the aircraft sends its warnings at all, level: 'red' | 'amber' | '', titles: [text], isNew: whether the pilot
// has not confirmed it yet, known: whether the texts of the warnings are there }.
function watchAlerts(onChange) {
  const values = {};
  let texts = new Map();
  let last = '';
  const get = (n) => values[n] || 0;

  function update() {
    const red = [];
    const amber = [];
    if (values['SIM ON GROUND'] === 0 && get('L:A32NX_IS_READY')) {
      const off = [1, 2].filter((n) => `L:A32NX_ENGINE_STATE:${n}` in values && get(`L:A32NX_ENGINE_STATE:${n}`) !== 1);
      if (off.length === 2) red.push(T`BEIDE TRIEBWERKE AUS`);
      else if (off.length) red.push(T`TRIEBWERK ${off[0]} AUS`);
    }
    for (const line of LINES) {
      const raw = texts.get(String(get(line)).padStart(9, '0'));
      const colour = raw && raw.match(/^\x1b<([24])m/);
      if (!colour) continue;
      // eslint-disable-next-line no-control-regex
      const plain = raw.replace(/\x1b(<\d|[4)'])?m/g, '').replace(/\s+/g, ' ').trim();
      const list = colour[1] === '2' ? red : amber;
      if (!list.includes(plain)) list.push(plain);
    }
    const warning = !!get('L:A32NX_MASTER_WARNING');
    const caution = !!get('L:A32NX_MASTER_CAUTION');
    if (warning && !red.length) red.push('MASTER WARN');
    if (caution && !amber.length && !red.length) amber.push('MASTER CAUT');
    const state = { online: LINES[0] in values, level: red.length ? 'red' : amber.length ? 'amber' : '', titles: [...red, ...amber], isNew: warning || caution, known: texts.size > 0 };
    const key = JSON.stringify(state);
    if (key !== last) onChange(state);
    last = key;
  }

  function connect() {
    const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(ws);
    ws.onopen = () => ws.send(JSON.stringify({ t: 'sub', v: VARS.map(([n, u]) => ({ id: `S|${n}|${u}`, k: 'S', n, u })) }));
    ws.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.t === 'v') for (const [id, v] of m.v) values[id.split('|')[1]] = v;
      else if (m.t === 'sim' && !m.on) for (const k of Object.keys(values)) delete values[k];
      else return;
      update();
    };
    ws.onclose = () => {
      for (const k of Object.keys(values)) delete values[k];
      update();
      setTimeout(connect, 2000);
    };
  }
  connect();
  const load = () => warningTexts().then((t) => { texts = t; update(); }).catch((e) => { console.warn(e); setTimeout(load, 5000); });
  load();
}
