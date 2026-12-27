/* HomePit, real flights: find a real flight and fly it again. The PC program (flights.go) asks the services.
 * SPDX-License-Identifier: GPL-3.0 */
(() => {
  'use strict';
  const AIRLINES = {
    AAL: 'American Airlines', ACA: 'Air Canada', AEE: 'Aegean', AFR: 'Air France', ASL: 'Air Serbia', AUA: 'Austrian', BAW: 'British Airways', BEL: 'Brussels Airlines', BTI: 'airBaltic',
    CFG: 'Condor', DAL: 'Delta', DLH: 'Lufthansa', EDW: 'Edelweiss', EIN: 'Aer Lingus', EJU: 'easyJet Europe', EWG: 'Eurowings', EZS: 'easyJet Switzerland', EZY: 'easyJet', FIN: 'Finnair',
    IBE: 'Iberia', IBS: 'Iberia Express', ITY: 'ITA Airways', JBU: 'JetBlue', KLM: 'KLM', LOT: 'LOT', PGT: 'Pegasus', QTR: 'Qatar Airways', RYR: 'Ryanair', SAS: 'SAS', SWR: 'Swiss',
    TAP: 'TAP', THY: 'Turkish Airlines', UAL: 'United', VLG: 'Vueling', WMT: 'Wizz Air Malta', WZZ: 'Wizz Air',
  };
  const A320 = ['A320', 'A20N'];
  const FAMILY = ['A318', 'A319', 'A320', 'A321', 'A19N', 'A20N', 'A21N'];
  const TYPES = { A19N: 'A319neo', A20N: 'A320neo', A21N: 'A321neo' };
  const LEAD = 30 * 60; // the simulator clock is set this long before take-off, for the preparation
  const DAY = 86400;

  const $ = (id) => document.getElementById(id);
  const saved = (() => { try { return JSON.parse(localStorage.getItem('flypad-remote-flights')) || {}; } catch { return {}; } })();
  let config = { opensky: false, aerodatabox: false };
  let airport = null;
  let day = null; // 'today' or a local date such as 2026-12-22
  let dir = 'arrival';
  let board = null;
  let request = 0;
  let open = null;
  let scroll = 0;
  let sim = null;
  let simOnline = false;

  function el(tag, text, props, ...children) {
    const e = Object.assign(document.createElement(tag), props);
    if (text) e.textContent = text;
    e.append(...children);
    return e;
  }

  async function api(path, options) {
    let res;
    try {
      res = await fetch(`/flights/${path}`, path.startsWith('airports') ? { signal: AbortSignal.timeout?.(8000) } : options);
    } catch {
      throw new Error(T`Keine Verbindung zum PC. Läuft HomePit dort noch?`);
    }
    const data = await res.json().catch(() => null);
    if (!res.ok || data === null) throw new Error((data && said(data.error)) || T`Das hat nicht geklappt.`);
    return data;
  }

  const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const ago = (n) => { const d = new Date(); return iso(new Date(d.getFullYear(), d.getMonth(), d.getDate() - n)); };
  const clock = (t) => (t ? new Date(t * 1000).toLocaleTimeString(LOCALE, { hour: '2-digit', minute: '2-digit' }) : '--:--');
  const zulu = (t) => new Date(t * 1000).toISOString().slice(11, 16);
  const date = (t) => new Date(t * 1000).toLocaleDateString(LOCALE, { weekday: 'long', day: 'numeric', month: 'long' });
  const place = (a) => (a ? a.city || a.name || a.icao : T`Unbekannt`);
  const codes = (a) => (a ? [a.iata, a.icao].filter(Boolean).join(' / ') : '');
  const airline = (f) => f.airline || AIRLINES[(f.callsign || '').slice(0, 3)] || '';
  const name = (f) => f.number || f.callsign || T`Ohne Rufzeichen`;

  // Search
  let typing = 0;
  let failed = false; // the last search, its reason stands in the hint
  let found = [];
  $('airport').oninput = () => {
    clearTimeout(typing);
    typing = setTimeout(async () => {
      const q = $('airport').value.trim();
      let problem = '';
      const list = q.length < 2 ? [] : await api(`airports?q=${encodeURIComponent(q)}`).catch((e) => { problem = e.message; return []; });
      if (q !== $('airport').value.trim()) return;
      if (problem || failed) hint(problem);
      failed = !!problem;
      showMatches(list);
    }, 150);
  };
  function showMatches(list) {
    found = list;
    $('matches').textContent = '';
    for (const a of list) {
      $('matches').append(el('li', '', {}, el('button', `${place(a)} (${codes(a)})`, { type: 'button', onclick: () => choose(a) }, el('small', [a.name, a.country].filter(Boolean).join(', ')))));
    }
    $('matches').hidden = !list.length;
  }
  $('search').onsubmit = async (e) => {
    e.preventDefault();
    clearTimeout(typing);
    const q = $('airport').value.trim();
    if (q.length < 2) return;
    try {
      const list = await api(`airports?q=${encodeURIComponent(q)}`);
      if (list.length) choose(list[0]);
      else hint(T`Diesen Flughafen kenne ich nicht. Versuch es mit dem Code, zum Beispiel FRA.`);
    } catch (err) {
      hint(err.message);
    }
  };
  addEventListener('pointerdown', (e) => { if (!e.target.closest('.field')) $('matches').hidden = true; });
  addEventListener('keydown', (e) => { if (e.key === 'Escape') $('matches').hidden = true; });
  $('airport').onfocus = () => { $('airport').select(); if (found.length) $('matches').hidden = false; };

  function choose(a) {
    airport = a;
    showMatches([]);
    $('airport').value = `${place(a)} (${codes(a)})`;
    $('airport').blur();
    saved.recent = [a, ...(saved.recent || []).filter((r) => r.icao !== a.icao)].slice(0, 5);
    localStorage.setItem('flypad-remote-flights', JSON.stringify(saved));
    load();
  }

  const hint = (text) => { $('hint').textContent = text; };

  function showControls() {
    $('controls').hidden = !airport;
    $('recent').textContent = '';
    for (const a of (saved.recent || []).filter((r) => !airport || r.icao !== airport.icao)) $('recent').append(el('button', place(a), { type: 'button', onclick: () => choose(a) }));
    $('days').textContent = '';
    for (const [id, label] of [['today', T`Heute`], [ago(1), T`Gestern`], [ago(2), T`Vorgestern`]]) {
      const b = el('button', label, { type: 'button', onclick: () => { day = id; load(); } });
      b.setAttribute('aria-pressed', day === id);
      $('days').append(b);
    }
    const other = el('input', '', { type: 'date', max: ago(1), min: ago(30), value: day === 'today' ? '' : day });
    other.setAttribute('aria-label', T`Anderer Tag`);
    other.onchange = () => { if (other.value && other.checkValidity()) { day = other.value; load(); } };
    $('days').append(other);
    for (const b of $('dirs').children) b.setAttribute('aria-pressed', b.dataset.dir === dir);
  }
  for (const b of $('dirs').children) b.onclick = () => { dir = b.dataset.dir; if (board && board[dir]) { showControls(); render(); } else load(); };

  async function load() {
    const mine = ++request;
    board = null;
    showControls();
    render();
    hint(T`Suche Flüge …`);
    let query = `board?airport=${airport.icao}`;
    if (day === 'today') query += '&day=today';
    else {
      const [y, m, d] = day.split('-').map(Number);
      query += `&dir=${dir}&from=${new Date(y, m - 1, d) / 1000}&to=${new Date(y, m - 1, d + 1) / 1000 - 1}`;
    }
    try {
      const data = await api(query);
      if (mine !== request) return;
      board = data;
      render();
    } catch (err) {
      if (mine !== request) return;
      hint(err.message);
      if (day === 'today' && !config.aerodatabox) $('access').open = true;
    }
  }

  function render() {
    $('flights').textContent = '';
    if (!board) return;
    const here = (f) => (dir === 'arrival' ? f.arr : f.dep) || 0;
    const there = (f) => (dir === 'arrival' ? f.from : f.to);
    const all = [...(board[dir] || [])].sort((a, b) => here(a) - here(b));
    const wanted = $('types').value;
    const typed = all.filter((f) => wanted === 'all' || (wanted === 'family' ? FAMILY : A320).includes(f.type));
    const q = $('filter').value.trim().toLowerCase();
    const list = typed.filter((f) => !q || [place(there(f)), codes(there(f)), there(f) && there(f).name, f.callsign, f.number, airline(f), f.reg].join(' ').toLowerCase().includes(q));
    const what = dir === 'arrival' ? T`Ankünfte` : T`Abflüge`;
    hint(!all.length ? T`Keine ${what} gefunden.` : T`${list.length} von ${all.length} ${dir === 'arrival' ? T`Ankünften` : T`Abflügen`}` + T`. Uhrzeiten in deiner Zeit.`);
    for (const f of list) {
      const town = el('span', place(there(f)), {}, el('small', [name(f), airline(f)].filter(Boolean).join(', ')));
      if (f.cancelled) town.firstChild.replaceWith(el('span', place(there(f)), { className: 'gone' }));
      if (f.cancelled) town.append(el('small', T`Gestrichen`));
      const b = el('button', '', { type: 'button', onclick: () => show(f) }, el('time', clock(here(f))), town, el('span', TYPES[f.type] || f.type || '', { className: 'kind' }, el('small', f.reg)));
      $('flights').append(el('li', '', {}, b));
    }
  }
  $('types').onchange = render;
  $('filter').oninput = render;

  // One flight
  function simBrief(f, level) {
    const p = new URLSearchParams();
    const call = (f.callsign || '').replace(/\s/g, '');
    const m = call.match(/^([A-Z]{3})(\d\w*)$/);
    if (m) p.set('airline', m[1]);
    const digits = f.number ? f.number.replace(/^\s*\w{2}\s*/, '').replace(/\D/g, '') : m && m[2];
    if (digits) p.set('fltnum', digits);
    if (call) p.set('callsign', call);
    p.set('type', 'A20N');
    p.set('orig', f.from.icao);
    p.set('dest', f.to.icao);
    if (f.dep) {
      const d = new Date(f.dep * 1000);
      // A past date would ask for weather that no longer exists. Without one SimBrief plans for today.
      if (d > Date.now()) p.set('date', `${String(d.getUTCDate()).padStart(2, '0')}${['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC'][d.getUTCMonth()]}${String(d.getUTCFullYear()).slice(2)}`);
      p.set('deph', d.getUTCHours());
      p.set('depm', d.getUTCMinutes());
    }
    if (level) p.set('fl', level);
    p.set('navlog', 1); // the MCDU import needs the detailed navlog
    return `https://dispatch.simbrief.com/options/custom?${p}`;
  }

  function show(f) {
    open = f;
    scroll = scrollY;
    $('list').hidden = true;
    $('detail').hidden = false;
    scrollTo(0, 0);
    $('title').textContent = T`${place(f.from)} nach ${place(f.to)}`;
    $('title').focus();
    $('sub').textContent = [name(f), airline(f), f.dep || f.arr ? date(f.dep || f.arr) : ''].filter(Boolean).join(', ');
    $('map').hidden = true;
    $('trackhint').textContent = '';
    facts(f, null);
    steps(f, null);
    if (f.hex && f.dep && f.dep < Date.now() / 1000 && f.dep > Date.now() / 1000 - 30 * DAY) loadTrack(f);
  }
  $('back').onclick = () => {
    open = null;
    $('detail').hidden = true;
    $('list').hidden = false;
    scrollTo(0, scroll);
  };

  function facts(f, track) {
    const minutes = f.dep && f.arr ? Math.round((f.arr - f.dep) / 60) : 0;
    $('facts').textContent = '';
    for (const [k, v] of [
      [T`Von`, codes(f.from)], [T`Nach`, codes(f.to)],
      [T`Abflug`, f.dep && `${clock(f.dep)} (${zulu(f.dep)} UTC)`], [T`Ankunft`, f.arr && `${clock(f.arr)} (${zulu(f.arr)} UTC)`],
      [T`Dauer`, minutes > 0 && T`${Math.floor(minutes / 60)} Std. ${minutes % 60} Min.`],
      [T`Flugzeug`, [TYPES[f.type] || f.type, f.reg].filter(Boolean).join(', ')], [T`Rufzeichen`, f.callsign], [T`Gate`, f.gate], [T`Startbahn`, f.runway],
      [T`Größte Höhe`, track && T`${track.feet.toLocaleString(LOCALE)} Fuß`], [T`Geflogene Strecke`, track && `${track.miles.toLocaleString(LOCALE)} NM`],
    ]) if (v) $('facts').append(el('div', '', {}, el('dt', k), el('dd', v)));
  }

  function steps(f, track) {
    $('steps').textContent = '';
    const step = (text, ...more) => $('steps').append(el('li', '', {}, el('p', text), ...more));
    if (!(f.from && f.from.icao && f.to && f.to.icao)) {
      step(T`Bei diesem Flug fehlt der Start oder das Ziel, deshalb lässt er sich nicht planen. Such dir einen anderen aus.`);
      return;
    }
    step(T`Öffne den Flug in SimBrief und erzeuge dort den Flugplan. Strecke, Abflugzeit und A320neo sind schon eingetragen.`,
      el('a', T`In SimBrief öffnen`, { className: 'go main', href: simBrief(f, track && track.level), target: '_blank', rel: 'noopener' }));
    step(T`Lade im Simulator einen Flug mit Start in ${place(f.from)} (${f.from.icao})${f.gate ? T`, am besten am Gate ${f.gate}` : ''}. Wähle kein Ziel aus, sonst klappt der Import nicht. Live-Wetter gibt dir das Wetter von jetzt.`);
    if (f.dep) {
      const at = f.dep - LEAD;
      const out = el('small', simOnline ? '' : T` Geht, sobald ein Flug geladen ist.`, { id: 'clocknote' });
      const b = el('button', T`Uhr auf ${zulu(at)} UTC stellen`, { type: 'button', id: 'clock', disabled: !simOnline });
      b.onclick = () => {
        const d = new Date(at * 1000);
        send({ t: 'set', n: 'K:ZULU_HOURS_SET', u: 'number', v: d.getUTCHours() });
        send({ t: 'set', n: 'K:ZULU_MINUTES_SET', u: 'number', v: d.getUTCMinutes() });
        out.textContent = T` An den Simulator geschickt.`;
      };
      step(T`Stell die Uhr im Simulator auf 30 Minuten vor dem echten Start.`, b, out);
    }
    step(T`Drück im flyPad auf dem Dashboard „Load from SimBrief“ und im MCDU auf der Seite INIT A „INIT REQUEST“. Bahn, SID, STAR und Anflug trägst du im MCDU selbst ein.`);
  }

  async function loadTrack(f) {
    $('trackhint').textContent = T`Lade die geflogene Strecke …`;
    let path;
    try {
      path = await api(`track?hex=${f.hex}&time=${f.dep + (f.arr > f.dep ? Math.round((f.arr - f.dep) / 2) : 600)}`);
    } catch (err) {
      if (open === f) $('trackhint').textContent = T`Die geflogene Strecke fehlt: ${err.message}`;
      return;
    }
    if (open !== f) return;
    // The service may answer with another flight of the same aircraft.
    if (f.arr) path = path.filter((p) => p[0] > f.dep - 1800 && p[0] < f.arr + 1800);
    if (path.length < 2) {
      $('trackhint').textContent = T`Zu diesem Flug gibt es keine Flugspur.`;
      return;
    }
    $('trackhint').textContent = '';
    const rad = Math.PI / 180;
    let miles = 0;
    for (let i = 1; i < path.length; i++) {
      const [, a, b] = path[i - 1];
      const [, c, d] = path[i];
      miles += 2 * 3440.065 * Math.asin(Math.sqrt(Math.sin((c - a) * rad / 2) ** 2 + Math.cos(a * rad) * Math.cos(c * rad) * Math.sin((d - b) * rad / 2) ** 2));
    }
    const feet = Math.round(Math.max(...path.map((p) => p[3])) * 3.28084 / 100) * 100;
    // Only a real cruise is worth handing over, not a track that ends in the climb.
    const complete = f.arr && path[path.length - 1][0] > f.arr - 1800;
    const track = { feet, miles: Math.round(miles), level: complete && feet >= 10000 && feet <= 39800 ? Math.round(feet / 1000) * 1000 : 0 };
    draw(f, path);
    facts(f, track);
    steps(f, track);
  }

  function draw(f, path) {
    const first = path[0][2];
    const near = (lon) => lon - 360 * Math.round((lon - first) / 360); // across the date line
    const ends = [f.from, f.to].filter((a) => a && a.lat);
    const points = path.map((p) => [near(p[2]), p[1]]);
    const all = [...points, ...ends.map((a) => [near(a.lon), a.lat])];
    const [x0, x1] = [Math.min(...all.map((p) => p[0])), Math.max(...all.map((p) => p[0]))];
    const [y0, y1] = [Math.min(...all.map((p) => p[1])), Math.max(...all.map((p) => p[1]))];
    const squeeze = Math.cos((y0 + y1) / 2 * Math.PI / 180);
    const W = 800;
    const H = 360;
    const pad = 44;
    const s = Math.min((W - 2 * pad) / Math.max((x1 - x0) * squeeze, 0.01), (H - 2 * pad) / Math.max(y1 - y0, 0.01));
    const at = (lon, lat) => [W / 2 + (lon - (x0 + x1) / 2) * squeeze * s, H / 2 - (lat - (y0 + y1) / 2) * s];
    const ns = 'http://www.w3.org/2000/svg';
    const node = (tag, attrs, text) => {
      const e = document.createElementNS(ns, tag);
      for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
      if (text) e.textContent = text;
      return e;
    };
    const svg = node('svg', { viewBox: `0 0 ${W} ${H}`, role: 'img', 'aria-label': T`Geflogene Strecke von ${place(f.from)} nach ${place(f.to)}` });
    svg.append(node('polyline', { points: points.map((p) => at(...p).map((v) => v.toFixed(1)).join(',')).join(' '), fill: 'none', stroke: '#7fd5ff', 'stroke-width': 3, 'stroke-linejoin': 'round' }));
    for (const a of ends) {
      const [x, y] = at(near(a.lon), a.lat);
      const right = x > W / 2;
      svg.append(node('circle', { cx: x, cy: y, r: 6, fill: '#fff' }), node('text', { x: x + (right ? -12 : 12), y: y < H / 2 ? y - 12 : y + 24, 'text-anchor': right ? 'end' : 'start' }, place(a)));
    }
    $('map').replaceChildren(svg);
    $('map').hidden = false;
  }

  // Access data
  for (const form of document.querySelectorAll('details form')) {
    form.onsubmit = async (e) => {
      e.preventDefault();
      const out = form.querySelector('output');
      try {
        config = await api('config', { method: 'POST', body: JSON.stringify(Object.fromEntries(new FormData(form))) });
        out.textContent = config[form.id] ? T`Gespeichert.` : T`Entfernt.`;
        form.reset();
        labels();
        if (airport) load();
      } catch (err) {
        out.textContent = err.message;
      }
    };
  }
  function labels() {
    for (const form of document.querySelectorAll('details form')) for (const i of form.querySelectorAll('input')) i.placeholder = config[form.id] ? T`Eingerichtet, zum Entfernen leer speichern` : '';
  }

  // The simulator is only needed for its clock.
  const send = (m) => sim && sim.readyState === 1 && sim.send(JSON.stringify(m));
  function connect() {
    sim = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(sim);
    const online = (on) => {
      simOnline = on;
      if ($('clock')) {
        $('clock').disabled = !on;
        $('clocknote').textContent = on ? '' : T` Geht, sobald ein Flug geladen ist.`;
      }
    };
    sim.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.t === 'sim') online(m.on);
    };
    sim.onclose = () => { online(false); setTimeout(connect, 2000); };
  }

  if (window.parent !== window) window.parent.postMessage({ flypad: 'online' }, location.origin);
  connect();
  (async () => {
    config = await api('config').catch(() => config);
    day = config.aerodatabox ? 'today' : ago(1);
    labels();
    showControls();
  })();
})();
