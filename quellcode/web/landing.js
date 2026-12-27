/* HomePit, landing: how the last landing went, as numbers, curves and advice. landing-data.js does the arithmetic.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
(() => {
  const L = LANDING;
  const { comma, thousands, known, side, NM } = L;
  const $ = (id) => document.getElementById(id);
  const TOPIC = 'FLYPAD_LANDING';
  const MARK = {
    good: '<path d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>',
    warn: '<path d="M12 3 1.8 21h20.4z" fill="currentColor"/><path d="M12 9.5v5.5m0 2v1.6" stroke="#202a3c" stroke-width="2.2"/>',
    bad: '<circle cx="12" cy="12" r="10.5" fill="currentColor"/><path d="M8 8l8 8m0-8l-8 8" stroke="#202a3c" stroke-width="2.6" stroke-linecap="round"/>',
  };
  const mark = (kind) => `<svg class="mark ${kind}" viewBox="0 0 24 24" role="img" aria-label="${{ good: T`Gut`, warn: T`Verbessern`, bad: T`Schlecht` }[kind]}">${MARK[kind]}</svg>`;
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text !== undefined) e.textContent = text; return e; };
  const n1 = (x) => Math.round(x * 10) / 10;
  const signed = (x, unit) => `${x > 0 ? '+' : x < 0 ? '−' : ''}${Math.abs(x)} ${unit}`;
  const date = (id) => L.when(id).toLocaleString(LOCALE, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });

  let list = [];
  let chosen = null; // id
  let example = false;
  let file = null;
  let result = null;
  let sure = false;
  let link = true;
  let asked = 0;

  // ---------- one landing ----------
  function hero({ m }) {
    const [, word, kind] = m.feel;
    const max = 720;
    const parts = [[0, 300, '--good'], [300, L.HARD, '--warn'], [L.HARD, max, '--bad']];
    const pos = (x) => (Math.min(x, max) / max) * 100;
    $('hero').innerHTML = `<p class="feel">${mark(kind)}<span>${word}${m.auto ? T`, vom Autopiloten` : ''}</span></p>
<p class="rate">${Math.round(m.rate)}<small>${T`Fuß pro Minute`}</small></p>
<p class="extra">${comma(m.g, 2)} g${m.bounces ? T`, ${m.bounces === 1 ? T`ein Hüpfer` : T`${m.bounces} Hüpfer`} bis ${comma(m.hop)} Fuß` : T`, kein Hüpfer`}${m.go ? T`. Danach durchgestartet` : ''}</p>
<div class="scale" role="img" aria-label="${T`Skala: bis 300 sanft genug, ab ${L.HARD} hart`}"><div class="track">${parts.map(([a, b, c]) => `<i style="flex:${b - a};background:var(${c})"></i>`).join('')}</div><div class="pin" style="left:${pos(m.rate)}%"></div>
<span style="left:${pos(150)}%">${T`sanft genug`}</span><span style="left:${pos(420)}%">${T`fest`}</span><span style="left:${pos(630)}%">${T`hart`}</span></div>`;
  }

  // The runway from above. Across it is drawn wider than it is, otherwise a few metres could not be seen.
  function runway({ rows, m }) {
    const box = $('runway');
    const plot = box.querySelector('.plot');
    const text = box.querySelector('.sub');
    if (!m.spot) {
      plot.innerHTML = '';
      text.textContent = T`Zu diesem Platz kenne ich keine Bahn. Deshalb fehlen Mittellinie und Aufsetzpunkt.`;
      return;
    }
    const W = plot.clientWidth || 600;
    const H = 190;
    const { x, y } = m.spot;
    const wide = Math.max(30, m.runway.width);
    const from = Math.min(-120, x - 150);
    const to = Math.max(1300, x + 350);
    const X = (d) => ((d - from) / (to - from)) * W;
    const top = 26;
    const bottom = H - 30;
    const reach = Math.max(wide / 2, Math.abs(y) + 5);
    const Y = (d) => (top + bottom) / 2 + (d / reach) * ((bottom - top) / 2);
    const edge = [Y(-wide / 2), Y(wide / 2)];
    const rect = (a, b, c, d, fill, more = '') => `<rect x="${n1(X(a))}" y="${n1(Math.min(c, d))}" width="${n1(X(b) - X(a))}" height="${n1(Math.abs(d - c))}" fill="${fill}" ${more}/>`;
    let s = rect(0, to, edge[0], edge[1], '#39424f');
    s += rect(150, m.zone, edge[0], edge[1], 'var(--good)', 'opacity=".14"');
    for (let i = 0; i < 8; i++) { const w = wide * 0.09; const c = (i < 4 ? -1 : 1) * wide * (0.09 + (i % 4) * 0.105); s += rect(12, 52, Y(c - w / 3), Y(c + w / 3), '#dfe5ee'); }
    for (const k of [-1, 1]) s += rect(300, 350, Y(k * wide * 0.13), Y(k * wide * 0.27), '#dfe5ee');
    for (let d = 90; d < to; d += 50) if (d + 30 < 290 || d > 360) s += rect(d, Math.min(to, d + 30), Y(0) - 1, Y(0) + 1, '#dfe5ee', 'opacity=".75"');
    const path = rows.filter((r) => r.x > from && r.x < to && Math.abs(r.y) < reach * 1.15);
    s += `<path class="data" d="M${path.map((r) => `${n1(X(r.x))} ${n1(Y(r.y))}`).join('L')}"/>`;
    s += `<path class="cross" d="M${n1(X(x))} 19V${n1(Y(y))}"/><circle class="dot" cx="${n1(X(x))}" cy="${n1(Y(y))}" r="8"/>`;
    const at = Math.min(W - 70, Math.max(60, X(x)));
    s += `<text class="strong" x="${n1(at)}" y="14" text-anchor="middle">${y > -0.5 && y < 0.5 ? T`genau mittig` : `${comma(Math.abs(y))} m ${side(y)}`}</text>`;
    for (let d = 0; d < to - 60; d += W < 420 ? 600 : 300) s += `<text x="${n1(X(d))}" y="${H - 6}" text-anchor="middle">${d ? `${thousands(d)} m` : T`Schwelle`}</text>`;
    plot.innerHTML = `<svg height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="${T`Aufgesetzt ${Math.round(x)} Meter hinter der Schwelle, ${comma(Math.abs(y))} Meter ${side(y)} der Mitte`}">${s}</svg>`;
    text.textContent = T`${x < 0 ? T`${Math.round(-x)} Meter vor` : T`${thousands(x)} Meter hinter`} der Schwelle aufgesetzt. Grün ist die Aufsetzzone, die Breite ist vergrößert gezeichnet.${m.runway.sim ? '' : T` Die Bahn stammt aus einer Datenbank und kann einige Meter abweichen.`}`;
  }

  function values({ m }) {
    const list = [];
    const add = (name, value, more) => list.push([name, value, more]);
    if (m.over) {
      add(T`Über der Schwelle`, T`${Math.round(m.over.h)} Fuß`, T`normal sind etwa 40`);
      if (known(m.over.fast)) add(T`Tempo dort`, T`${Math.round(m.over.cas)} Knoten`, Math.abs(m.over.fast) < 1 ? T`genau das Ziel` : `${signed(Math.round(m.over.fast), T`zum Ziel`)}`);
    }
    if (known(m.float)) add(T`Ab 30 Fuß`, `${comma(m.float)} s`, T`bis zum Aufsetzen`);
    if (!m.auto) add(T`Schub auf Leerlauf`, m.idle === null ? T`nicht vorher` : T`in ${Math.round(m.idle)} Fuß`, T`„Retard“ bei 20`);
    if (known(m.pitch)) add(T`Nase`, `${comma(m.pitch)}°`, known(m.crab) ? (Math.abs(m.crab) < 1 ? T`gerade zur Bahn` : T`${Math.round(Math.abs(m.crab))}° nach ${side(m.crab)} gedreht`) : T`beim Aufsetzen`);
    if (m.wind) add(T`Wind`, T`${Math.round(m.wind.speed)} Knoten`, [Math.abs(m.wind.cross) >= 1 && T`${Math.round(Math.abs(m.wind.cross))} von ${side(m.wind.cross)}`, Math.abs(m.wind.head) >= 1 && T`${Math.round(Math.abs(m.wind.head))} von ${m.wind.head > 0 ? T`vorn` : T`hinten`}`].filter(Boolean).join(', '));
    add(T`Autopilot aus`, m.auto ? T`gar nicht` : m.manual === null ? T`schon vorher` : T`in ${thousands(m.manual)} Fuß`, m.auto ? T`automatisch gelandet` : T`danach von Hand`);
    if (m.brake) add(T`Bis 60 Knoten`, `${thousands(Math.round(m.brake / 10) * 10)} m`, T`nach dem Aufsetzen`);
    $('values').textContent = '';
    for (const [name, value, more] of list) {
      const d = el('div');
      const dd = el('dd', '', value);
      dd.append(el('small', '', more));
      d.append(el('dt', '', name), dd);
      $('values').append(d);
    }
  }

  function tips({ tips: found }) {
    $('tips').textContent = '';
    for (const t of found) {
      const box = el('div', 'tip');
      box.innerHTML = mark(t.kind);
      const body = el('div');
      body.append(el('b', '', t.title), el('p', '', t.text));
      box.append(body);
      $('tips').append(box);
    }
  }

  // ---------- curves ----------
  const ticks = (lo, hi, count) => {
    const raw = (hi - lo) / count;
    const p = 10 ** Math.floor(Math.log10(raw));
    const step = [1, 2, 5, 10].map((k) => k * p).find((k) => k >= raw);
    const out = [];
    for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step) out.push(Math.round(v * 100) / 100);
    return out;
  };
  let charts = []; // those that share the distance show the same place
  function chart(o) {
    const box = el('div', 'card');
    const sub = el('p', 'sub', o.sub);
    const plot = el('div', 'plot');
    box.append(el('h3', '', o.title), sub, plot);
    $('charts').append(box);
    const W = plot.clientWidth || 500;
    const H = 200;
    const [l, r, t, b] = [44, 12, 12, 26];
    const X = (v) => l + ((v - o.x[0]) / (o.x[1] - o.x[0])) * (W - l - r);
    const Y = (v) => t + ((o.y[1] - Math.max(o.y[0], Math.min(o.y[1], v))) / (o.y[1] - o.y[0])) * (H - t - b);
    let s = '';
    if (o.band) s += `<rect class="band" x="${l}" width="${W - l - r}" y="${n1(Y(o.band[1]))}" height="${n1(Y(o.band[0]) - Y(o.band[1]))}"/>`;
    for (const v of ticks(...o.y, 4)) s += `<path class="grid" d="M${l} ${n1(Y(v))}H${W - r}"/><text x="${l - 6}" y="${n1(Y(v) + 4)}" text-anchor="end">${o.yText ? o.yText(v) : thousands(Math.abs(v)).replace(/^/, v < 0 ? '−' : '')}</text>`;
    for (const v of ticks(...o.x, W < 400 ? 3 : 6)) s += `<text x="${n1(X(v))}" y="${H - 6}" text-anchor="${X(v) > W - 40 ? 'end' : 'middle'}">${o.xText(v)}</text>`;
    const line = (key, cls) => {
      let d = '';
      let pen = false;
      for (const p of o.rows) { if (!known(p[key])) { pen = false; continue; } d += `${pen ? 'L' : 'M'}${n1(X(o.at(p)))} ${n1(Y(p[key]))}`; pen = true; }
      return `<path class="${cls}" d="${d}"/>`;
    };
    if (o.ref) s += line(o.ref, 'goal');
    if (o.zero) s += `<path class="goal" d="M${l} ${n1(Y(0))}H${W - r}"/>`;
    s += line(o.key, 'data');
    for (const p of o.points || []) {
      const px = X(p.x);
      const right = px < W * 0.7; // the curves go down, so there is room on the upper right
      s += `<circle class="dot" cx="${n1(px)}" cy="${n1(Y(p.y))}" r="5"/><text class="strong" x="${n1(px + (right ? 9 : -9))}" y="${n1(Math.max(12, Y(p.y) + (right ? -7 : 18)))}" text-anchor="${right ? 'start' : 'end'}">${p.text}</text>`;
    }
    s += `<g class="here" visibility="hidden"><path class="cross" d="M0 ${t}V${H - b}"/><circle class="dot" r="5"/></g>`;
    plot.innerHTML = `<svg height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="${o.title}. ${o.sub}">${s}</svg>`;
    const svg = plot.firstChild;
    const here = svg.querySelector('.here');
    const me = {
      group: o.group,
      show(v) {
        const p = v === null ? null : o.rows.reduce((a, c) => (known(c[o.key]) && (!a || Math.abs(o.at(c) - v) < Math.abs(o.at(a) - v)) ? c : a), null);
        here.setAttribute('visibility', p ? 'visible' : 'hidden');
        sub.textContent = p ? o.tell(p) : o.sub;
        if (!p) return;
        here.setAttribute('transform', `translate(${n1(X(o.at(p)))} 0)`);
        here.lastChild.setAttribute('cy', n1(Y(p[o.key])));
      },
    };
    const move = (e) => {
      const box = svg.getBoundingClientRect();
      const v = o.x[0] + ((e.clientX - box.left - l) / (W - l - r)) * (o.x[1] - o.x[0]);
      for (const c of charts) if (c.group === o.group) c.show(Math.max(o.x[0], Math.min(o.x[1], v)));
    };
    svg.addEventListener('pointermove', move);
    svg.addEventListener('pointerdown', move);
    svg.addEventListener('pointerleave', () => { for (const c of charts) c.show(null); });
    charts.push(me);
  }

  function curves({ rows, m }) {
    $('charts').textContent = '';
    charts = [];
    const air = rows.filter((r) => r.t <= m.down);
    for (const r of air) r.nm = r.x / NM;
    const start = Math.max(-5, Math.min(-0.5, air[0].nm));
    const near = air.filter((r) => r.nm >= start);
    const x = [start, Math.max(0.2, near[near.length - 1].nm)];
    const base = { rows: near, x, at: (r) => r.nm, group: 'way', xText: (v) => (v === 0 ? (m.spot ? T`Schwelle` : T`Aufsetzen`) : v > 0 ? '' : `${decimal(-v)} NM`) };
    const far = (r) => (r.nm > 0 ? T`${thousands(r.x)} m hinter der Schwelle` : T`${comma(-r.nm)} NM davor`);
    const top = Math.max(...near.map((r) => Math.max(r.h, r.ref || 0)));
    const points = [];
    if (m.stable !== null && m.stable < 1200) { const p = near.find((r) => r.t >= m.why.t); if (p) points.push({ x: p.nm, y: p.h, text: T`ab hier stabil` }); }
    if (m.manual !== null) { const p = near.find((r) => !r.ap); if (p && p !== near[0] && !points.some((q) => Math.abs(q.x - p.nm) < 0.6)) points.push({ x: p.nm, y: p.h, text: T`Autopilot aus` }); }
    chart({ ...base, title: T`Höhe über der Bahn`, sub: T`Fuß, gestrichelt der Gleitweg mit ${comma(m.slope)}°`, key: 'h', ref: m.spot ? 'ref' : null, y: [0, top * 1.05], points,
      tell: (r) => T`${far(r)}: ${thousands(r.h)} Fuß${known(r.ref) && m.spot ? `, ${Math.abs(r.h - r.ref) < 10 ? T`auf dem Gleitweg` : `${thousands(Math.abs(r.h - r.ref))} ${r.h > r.ref ? T`zu hoch` : T`zu tief`}`}` : ''}` });
    // The last seconds, where the landing is decided
    const last = air.filter((r) => r.agl <= 80);
    if (last.length > 3) {
      for (const r of last) r.left = r.t - m.down;
      const idle = last.find((r) => r.tla < 1);
      chart({ rows: last, x: [last[0].left, 0], at: (r) => r.left, group: 'flare', title: T`Abfangen`, sub: T`Fuß über dem Boden in den letzten Sekunden`, key: 'agl', y: [0, 80], xText: (v) => (v === 0 ? T`Aufsetzen` : `${decimal(-v)} s`),
        points: idle && !m.auto ? [{ x: idle.left, y: idle.agl, text: T`Schub auf Leerlauf` }] : [], tell: (r) => T`${comma(-r.left)} s vorher: ${Math.round(r.agl)} Fuß, sinkt mit ${thousands(Math.max(0, -r.vs))}, Nase ${comma(r.pitch)}°` });
    }
    if (m.spot) {
      const close = near.filter((r) => r.nm > -3);
      const reach = Math.min(200, Math.max(30, ...close.map((r) => Math.abs(r.y) * 1.15)));
      chart({ ...base, title: T`Neben der Mittellinie`, sub: T`Meter, oben ist links`, key: 'left', zero: true, y: [-reach, reach], rows: near.map((r) => Object.assign(r, { left: -r.y })), yText: (v) => String(Math.abs(v)),
        tell: (r) => `${far(r)}: ${Math.abs(r.y) < 1 ? T`genau auf der Linie` : `${thousands(Math.abs(r.y))} m ${side(r.y)}`}` });
    }
    if (near.some((r) => known(r.fast))) chart({ ...base, title: T`Tempo gegenüber dem Ziel`, sub: T`Knoten, grün ist der erlaubte Bereich`, key: 'fast', zero: true, band: [-5, 10], y: [-15, 25], yText: (v) => (v > 0 ? `+${v}` : String(v).replace('-', '−')),
      tell: (r) => T`${far(r)}: ${Math.round(r.cas)} Knoten, ${signed(Math.round(r.fast), T`zum Ziel`)}` });
  }

  // ---------- all landings ----------
  function past() {
    $('past').hidden = example || !list.length;
    if ($('past').hidden) return;
    const plot = $('bars');
    const W = plot.clientWidth || 600;
    const H = 162;
    const [l, t, b] = [40, 22, 24];
    const room = Math.floor((W - l) / 30);
    const shown = list.slice(0, Math.max(5, room)).reverse();
    const step = Math.min(64, (W - l) / shown.length);
    const max = Math.max(600, ...shown.map((x) => x.rate));
    const Y = (v) => t + (1 - v / max) * (H - t - b);
    let s = '';
    for (const v of [0, 200, 400]) s += `<path class="grid" d="M${l} ${n1(Y(v))}H${W}"/><text x="${l - 6}" y="${n1(Y(v) + 4)}" text-anchor="end">${v}</text>`;
    s += `<path class="goal" d="M${l} ${n1(Y(L.HARD))}H${W}"/><text x="${W}" y="${n1(Y(L.HARD) - 5)}" text-anchor="end">${T`hart ab ${L.HARD}`}</text>`;
    shown.forEach((x, i) => {
      const w = Math.min(24, step - 6);
      const cx = l + step * (i + 0.5);
      const y = Math.min(Y(x.rate), Y(0) - 2);
      const h = Y(0) - y;
      const c = Math.min(4, h);
      const on = x.id === chosen;
      const label = T`${date(x.id)}${x.runway ? `, ${x.runway.icao} ${x.runway.name}` : ''}: ${Math.round(x.rate)} Fuß pro Minute`;
      s += `<g class="bar" data-id="${x.id}" role="button" tabindex="0" aria-pressed="${on}" aria-label="${label}"><title>${label}</title><rect class="hit" x="${n1(cx - step / 2)}" y="${t}" width="${n1(step)}" height="${H - t}"/><path class="fill" d="M${n1(cx - w / 2)} ${n1(Y(0))}v${n1(-h + c)}q0 ${-c} ${c} ${-c}h${n1(w - 2 * c)}q${c} 0 ${c} ${c}v${n1(h - c)}z"/>`;
      if (on) s += `<text class="strong" x="${n1(cx)}" y="${n1(Math.max(12, y - 5))}" text-anchor="middle">${Math.round(x.rate)}</text>`;
      if (step >= 44 && x.runway) s += `<text x="${n1(cx)}" y="${H - 6}" text-anchor="middle">${x.runway.icao}</text>`;
      s += '</g>';
    });
    plot.innerHTML = `<svg height="${H}" viewBox="0 0 ${W} ${H}">${s}</svg>`;
    for (const g of plot.querySelectorAll('.bar')) {
      g.onclick = () => pick(g.dataset.id);
      g.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); pick(g.dataset.id); } };
    }
    $('table').textContent = '';
    for (const x of list) {
      const tr = el('tr');
      for (const v of [date(x.id), x.runway ? `${x.runway.icao} ${x.runway.name}` : '–', Math.round(x.rate), comma(x.g, 2), x.runway ? `${comma(Math.abs(x.side))} m ${side(x.side)}` : '–', x.runway ? `${thousands(x.along)} m` : '–']) tr.append(el('td', '', v));
      $('table').append(tr);
    }
  }

  function render() {
    const shown = file && result;
    $('report').hidden = !shown;
    $('example').hidden = !example && list.length > 0;
    $('example').textContent = example ? T`Beispiel schließen` : T`Beispiel ansehen`;
    $('hint').textContent = !link ? T`Keine Verbindung zum PC. Läuft HomePit dort noch?` : example ? T`Das ist ein erfundenes Beispiel. So sieht deine Auswertung nach der ersten Landung aus.` : !list.length ? T`Noch keine Landung aufgezeichnet. Flieg einfach einen Anflug: HomePit schreibt ab 3.000 Fuß über dem Boden von selbst mit. Die Auswertung steht hier, sobald du ausgerollt bist.` : '';
    $('where').textContent = !shown || !list.length && !example ? '' : [file.runway ? T`${file.city || file.airport}, Bahn ${file.runway.name}` : file.airport, !example && date(file.id)].filter(Boolean).join(' · ');
    if (shown) for (const part of [hero, runway, tips, values, curves]) part(result);
    past();
  }

  async function get(path) {
    const r = await fetch(`/landings/${path}`);
    if (!r.ok) throw new Error(r.status);
    return r.json();
  }
  function use(next) {
    file = next;
    result = null;
    if (!next) return;
    try { result = L.analyse(next); } catch (e) { console.error(e); }
  }
  async function pick(id) {
    const mine = ++asked;
    chosen = id;
    example = false;
    unsure();
    try {
      const next = id ? await get(id) : null;
      if (mine !== asked) return;
      use(next);
      link = true;
    } catch { if (mine !== asked) return; use(null); }
    render();
  }
  // A new landing comes to the front by itself.
  async function load(latest) {
    try {
      list = await get('');
      link = true;
    } catch { link = false; render(); return; }
    if (example && !latest) { render(); return; }
    await pick(!latest && list.some((x) => x.id === chosen) ? chosen : list.length ? list[0].id : null);
  }

  $('example').onclick = () => {
    if (example) { example = false; pick(list.length ? list[0].id : null); return; }
    asked++;
    example = true;
    use(L.example({ side: 7.5, rate: 330, flare: 22, wind: [130, 14], idle: 24, fast: 3 }));
    render();
  };
  function unsure() { sure = false; $('remove').textContent = T`Diese Landung löschen`; }
  $('remove').onclick = async () => {
    if (!sure) { sure = true; $('remove').textContent = T`Wirklich löschen?`; setTimeout(unsure, 4000); return; }
    unsure();
    await fetch(`/landings/${chosen}`, { method: 'DELETE' }).catch(() => {});
    load();
  };
  let width = innerWidth;
  addEventListener('resize', () => { if (innerWidth !== width) { width = innerWidth; render(); } });

  // ---------- connection ----------
  let socket;
  const status = (text) => window.parent !== window && window.parent.postMessage({ flypad: text }, location.origin);
  function connect() {
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(socket);
    socket.onopen = () => {
      socket.send(JSON.stringify({ t: 'gd', e: TOPIC }));
      status('online'); // past landings need no simulator
      load();
    };
    socket.onmessage = (e) => { const m = JSON.parse(e.data); if (m.t === 'gd' && m.e === TOPIC) load(!list.some((x) => x.id === m.d) || m.d === list[0].id && m.d === chosen); };
    socket.onclose = () => { link = false; status('disconnected'); render(); setTimeout(connect, 2000); };
  }
  connect();
})();
