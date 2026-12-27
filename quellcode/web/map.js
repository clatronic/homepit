/* HomePit: live map with the aircraft and the route that is still ahead.
 * Base map: Natural Earth, airports and radio aids: OurAirports (both public domain), part of the program, so no internet is
 * needed. Taxiways and parking positions come from the simulator, see taxi.go.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
(() => {
  const $ = (id) => document.getElementById(id);
  const RAD = Math.PI / 180;
  const NM = 3440.065;
  const VARS = {
    lat: ['PLANE LATITUDE', 'degrees'], lon: ['PLANE LONGITUDE', 'degrees'], hdg: ['PLANE HEADING DEGREES TRUE', 'degrees'],
    gs: ['GROUND VELOCITY', 'knots'], alt: ['INDICATED ALTITUDE', 'feet'], vs: ['VERTICAL SPEED', 'feet per minute'],
    ground: ['SIM ON GROUND', 'bool'], zulu: ['E:ZULU TIME', 'seconds'],
  };
  const TOPICS = ['FLYPAD_ROUTE', 'A32NX_EFIS_VECTORS_L_ACTIVE', 'A32NX_EFIS_VECTORS_L_DASHED', 'A32NX_EFIS_L_SYMBOLS'];
  const PSEUDO = { 2: 'DECEL', 4: 'T/D', 16: 'T/C' };

  const ac = {};
  const topics = {};
  let online = false;

  // ---------- geometry ----------
  const dist = (a, b) => {
    const h = Math.sin(((b[0] - a[0]) * RAD) / 2) ** 2 + Math.cos(a[0] * RAD) * Math.cos(b[0] * RAD) * Math.sin(((b[1] - a[1]) * RAD) / 2) ** 2;
    return 2 * NM * Math.asin(Math.min(1, Math.sqrt(h)));
  };
  const wrap = (lon, near) => lon - 360 * Math.round((lon - near) / 360);
  // World coordinates: x is the longitude in degrees, y the Mercator latitude in degrees, downwards.
  const my = (lat) => -Math.log(Math.tan(Math.PI / 4 + (Math.max(-85, Math.min(85, lat)) * RAD) / 2)) / RAD;

  const XYZ = (p) => [Math.cos(p[0] * RAD) * Math.cos(p[1] * RAD), Math.cos(p[0] * RAD) * Math.sin(p[1] * RAD), Math.sin(p[0] * RAD)];
  function greatCircle(a, b) {
    const d = dist(a, b);
    const n = Math.min(64, Math.ceil(d / 25));
    if (n < 2) return [a, b];
    const [A, B, w] = [XYZ(a), XYZ(b), d / NM];
    const out = [a];
    for (let i = 1; i < n; i++) {
      const [f, g] = [Math.sin((1 - i / n) * w) / Math.sin(w), Math.sin((i / n) * w) / Math.sin(w)];
      const [x, y, z] = A.map((v, k) => v * f + B[k] * g);
      out.push([Math.atan2(z, Math.hypot(x, y)) / RAD, Math.atan2(y, x) / RAD]);
    }
    out.push(b);
    return out;
  }
  function arc(a, b, c, sweep) {
    const n = Math.max(2, Math.ceil(Math.abs(sweep) / 6));
    const k = Math.cos(c[0] * RAD);
    const r = Math.hypot(a[0] - c[0], wrap(a[1] - c[1], 0) * k);
    const from = Math.atan2(wrap(a[1] - c[1], 0) * k, a[0] - c[0]);
    const out = [a];
    for (let i = 1; i < n; i++) {
      const t = from + (sweep * RAD * i) / n;
      out.push([c[0] + r * Math.cos(t), c[1] + (r * Math.sin(t)) / k]);
    }
    out.push(b);
    return out;
  }
  const piece = (v) => (v[2] ? arc(v[0], v[1], v[2], v[3]) : greatCircle(v[0], v[1]));
  const ll = (p) => [p.lat, p.long];
  const fromVector = (v) => (v.type === 0 ? piece([ll(v.startPoint), ll(v.endPoint)]) : v.type === 1 ? piece([ll(v.startPoint), ll(v.endPoint), ll(v.centrePoint), v.sweepAngle]) : null);
  /** Joins pieces to lines. A new line starts where the route has a gap. */
  function join(pieces) {
    const lines = [];
    for (const p of pieces) {
      if (!p) continue;
      const last = lines[lines.length - 1];
      if (last && dist(last[last.length - 1], p[0]) < 0.3) last.push(...p.slice(1));
      else lines.push([...p]);
    }
    return lines;
  }

  // ---------- route ----------
  let ahead = []; // lines still to be flown, starting at the active leg
  let behind = [];
  let managed = true;
  let points = []; // waypoints ahead: { n, p, d (NM from the previous one), alt, spd, gap }
  let extra = []; // T/C, T/D and so on
  let progress = null; // { total, at: [NM to each waypoint], lines, flown }

  function altText(c) {
    if (!c) return '';
    const [kind, a, b] = c;
    const f = (v) => `${Math.round(v)}`;
    if (kind === 'B' && a && b) return `${f(Math.min(a, b))}–${f(Math.max(a, b))} ft`;
    if (kind === 'C') return b ? `≥ ${f(b)} ft` : '';
    if (!a) return '';
    return `${/[+HJV]/.test(kind) ? '≥ ' : /[-Y]/.test(kind) ? '≤ ' : ''}${f(a)} ft`;
  }

  function rebuild() {
    const route = topics.FLYPAD_ROUTE;
    const active = topics.A32NX_EFIS_VECTORS_L_ACTIVE;
    const dashed = topics.A32NX_EFIS_VECTORS_L_DASHED;
    managed = !!(active && active.length) || !(dashed && dashed.length);
    const vectors = active && active.length ? active : dashed || [];
    const legs = (route && route.legs) || [];
    ahead = join(vectors.map(fromVector));
    behind = [];
    points = [];
    let gap = false;
    if (legs.length) {
      const legPath = (l) => (l.path && l.path.length ? l.path.map(piece) : []);
      behind = join(legs.slice(0, Math.max(0, route.active)).flatMap((l) => (l.gap ? [] : legPath(l))));
      const next = legs.slice(Math.max(0, route.active));
      if (!ahead.length) ahead = join(next.flatMap((l) => (l.gap ? [] : legPath(l))));
      for (const l of next) {
        if (l.gap) gap = points.length > 0;
        else if (l.p) {
          const before = points[points.length - 1];
          // Without a computed length, and across gaps, the straight distance is the best guess.
          const straight = before ? dist(before.p, l.p) : 0;
          points.push({ n: l.n, p: l.p, d: !gap && l.d > 0 ? l.d : straight, alt: altText(l.alt), spd: l.spd ? `${Math.round(l.spd)} kt` : '', gap });
          gap = false;
        }
      }
      // The path of the FMS can be missing for a moment after a change.
      if (!ahead.length && points.length > 1) ahead = join(points.slice(1).map((w, i) => (w.gap ? null : greatCircle(points[i].p, w.p))));
    }
    const symbols = topics.A32NX_EFIS_L_SYMBOLS || [];
    extra = [];
    for (const s of symbols) {
      if (!s.location) continue;
      const kind = Object.keys(PSEUDO).find((bit) => s.typePwp & bit);
      if (kind) extra.push({ n: PSEUDO[kind], p: ll(s.location), pseudo: true });
      else if (!legs.length && s.type & 4096) extra.push({ n: s.ident, p: ll(s.location) });
    }
    follow();
    fillList();
    draw();
  }

  /** Works out where on the route the aircraft is and how far everything is from there. */
  function follow() {
    progress = null;
    if (ac.lat === undefined || !ahead.length) return;
    const me = [ac.lat, ac.lon];
    // Only the way to the active waypoint counts, a later part of the route may pass close by.
    const line = ahead[0];
    const target = points[0] && points[0].p;
    let end = line.length - 1;
    if (target) {
      let best = Infinity;
      for (let i = 0; i < line.length; i++) {
        const d = dist(line[i], target);
        if (d < best - 0.01) [best, end] = [d, i];
        if (best < 0.5 && d > best + 5) break;
      }
      end = Math.max(1, end);
    }
    let near = { off: Infinity };
    const k = Math.cos(me[0] * RAD);
    for (let i = 0; i < end; i++) {
      const [ax, ay] = [wrap(line[i][1] - me[1], 0) * k, line[i][0] - me[0]];
      const [bx, by] = [wrap(line[i + 1][1] - me[1], 0) * k, line[i + 1][0] - me[0]];
      const len = (bx - ax) ** 2 + (by - ay) ** 2;
      const t = len ? Math.max(0, Math.min(1, -(ax * (bx - ax) + ay * (by - ay)) / len)) : 0;
      const off = Math.hypot(ax + t * (bx - ax), ay + t * (by - ay)) * 60;
      if (off < near.off) near = { off, i, p: [me[0] + ay + t * (by - ay), me[1] + (ax + t * (bx - ax)) / k] };
    }
    const cut = near.off < 3;
    const flown = cut ? [...line.slice(0, near.i + 1), near.p] : [];
    const rest = cut ? [near.p, ...line.slice(near.i + 1)] : line;
    let first = target ? dist(me, target) : 0;
    if (cut && target) {
      first = 0;
      for (let i = near.i + 1, from = near.p; i <= end; i++) {
        first += dist(from, line[i]);
        from = line[i];
      }
    }
    const lines = [rest, ...ahead.slice(1)];
    let total = first;
    const at = points.map((w, i) => (i ? (total += w.d) : first));
    if (!points.length) {
      lines.forEach((l, n) => {
        if (n) total += dist(lines[n - 1][lines[n - 1].length - 1], l[0]);
        for (let i = 1; i < l.length; i++) total += dist(l[i - 1], l[i]);
      });
    }
    progress = { total, at, lines, flown };
  }

  /** Rough flying time in hours: the last 30 NM are slow, and while climbing the present speed is too low for the rest. */
  function hours(d, total) {
    const cruise = (topics.FLYPAD_ROUTE && topics.FLYPAD_ROUTE.cruise) || 0;
    const climbing = ac.vs > 500 || (total > 150 && ac.alt < cruise * 100 - 3000);
    const fast = Math.max(ac.gs, climbing ? 430 : 150);
    const slowFrom = Math.max(0, total - 30);
    return Math.min(d, slowFrom) / fast + Math.max(0, d - slowFrom) / Math.min(fast, 200);
  }
  const two = (n) => String(n).padStart(2, '0');
  const clock = (h) => {
    const m = Math.round(((ac.zulu || 0) / 60 + h * 60) % 1440) % 1440;
    return `${two(Math.floor(m / 60))}:${two(m % 60)}`;
  };
  const span = (h) => {
    const m = Math.max(1, Math.round(h * 60));
    return m < 60 ? `${m} min` : `${Math.floor(m / 60)}:${two(m % 60)} h`;
  };
  const nm = (d) => (d < 10 ? decimal(d.toFixed(1)) : String(Math.round(d)));
  const flying = () => !ac.ground && ac.gs > 80;

  function setFacts(parts) {
    const box = $('facts');
    box.textContent = '';
    for (const [label, value, after] of parts) {
      const s = document.createElement('span');
      const b = document.createElement('b');
      b.textContent = value;
      s.append(`${label} `, b, after || '');
      box.append(s);
    }
  }

  function showInfo() {
    const route = topics.FLYPAD_ROUTE;
    const known = online && route && route.legs && route.legs.length;
    $('title').textContent = known ? `${route.from} → ${route.to || '?'}` : T`Karte`;
    const facts = [];
    if (progress) {
      facts.push([T`Noch`, `${nm(progress.total)} NM`]);
      if (flying()) {
        const h = hours(progress.total, progress.total);
        facts.push([T`Ankunft ca.`, `${clock(h)} UTC`, ` (${span(h)})`]);
      }
      if (points.length) facts.push([T`Nächster`, points[0].n, ` ${nm(progress.at[0])} NM`]);
    }
    setFacts(facts);
    let hint = '';
    if (!online) hint = '';
    else if (ac.lat === undefined) hint = T`Warte auf die Position des Flugzeugs …`;
    else if (!ahead.length && !points.length) hint = T`Noch keine Route. Gib den Flugplan im MCDU ein, dann erscheint er hier.`;
    else if (!managed && flying()) hint = T`Das Flugzeug folgt gerade nicht der Route (kein NAV-Modus).`;
    $('hint').textContent = hint;
  }

  function fillList() {
    const rows = $('rows');
    const items = points.map((w, i) => {
      const li = document.createElement('li');
      li.className = `${i ? '' : 'next'}${i === points.length - 1 ? ' last' : ''}`;
      for (const [tag, text] of [['b', w.n], ['span', ''], ['small', [w.alt, w.spd].filter(Boolean).join(' · ')], ['small', '']]) {
        const el = document.createElement(tag);
        el.textContent = text;
        li.append(el);
      }
      if (!w.gap) return [li];
      const g = document.createElement('li');
      g.className = 'gap';
      g.textContent = T`Lücke im Flugplan (Discontinuity)`;
      return [g, li];
    });
    rows.replaceChildren(...items.flat());
    updateList();
  }
  function updateList() {
    const rows = [...$('rows').children].filter((li) => !li.classList.contains('gap'));
    rows.forEach((li, i) => {
      if (!progress) return;
      li.children[1].textContent = `${nm(progress.at[i])} NM`;
      li.children[3].textContent = flying() ? `ca. ${clock(hours(progress.at[i], progress.total))}` : '';
    });
    showInfo();
  }

  // ---------- base map ----------
  const base = { low: null, high: null, places: [] };
  function prepare(t) {
    const [[sx, sy], [tx, ty]] = [t.scale, t.translate];
    const arcs = t.arcs.map((a) => {
      const out = new Float64Array(a.length);
      for (let i = 0, x = 0, y = 0; i < a.length; i += 2) {
        out[i] = (x += a[i]) * sx + tx;
        out[i + 1] = my((y += a[i + 1]) * sy + ty);
      }
      return out;
    });
    const shape = (add) => {
      const s = { path: new Path2D(), box: [Infinity, Infinity, -Infinity, -Infinity] };
      let pts = [];
      const flush = (close) => {
        // Land on both sides of the date line stays in one piece, only a ring around the pole cannot.
        const xs = [];
        for (const [x] of pts) xs.push(xs.length ? wrap(x, xs[xs.length - 1]) : x);
        const round = close && Math.abs(xs[xs.length - 1] - xs[0]) > 180;
        pts.forEach(([x0, y], i) => {
          const x = round ? x0 : xs[i];
          if (i) s.path.lineTo(x, y);
          else s.path.moveTo(x, y);
          s.box = [Math.min(s.box[0], x), Math.min(s.box[1], y), Math.max(s.box[2], x), Math.max(s.box[3], y)];
        });
        if (close) s.path.closePath();
        pts = [];
      };
      add((x, y) => pts.push([x, y]), () => flush(true));
      if (pts.length) flush(false);
      return s;
    };
    const walk = (i, put) => {
      const a = arcs[i < 0 ? ~i : i];
      if (i < 0) for (let k = a.length - 2; k >= 0; k -= 2) put(a[k], a[k + 1]);
      else for (let k = 0; k < a.length; k += 2) put(a[k], a[k + 1]);
    };
    return {
      land: t.land.map((rings) => shape((put, close) => rings.forEach((ring) => { ring.forEach((i) => walk(i, put)); close(); }))),
      borders: t.borders.map((i) => shape((put) => walk(i, put))),
      lakes: t.lakes.map((pts) => shape((put, close) => { for (let k = 0; k < pts.length; k += 2) put(pts[k], my(pts[k + 1])); close(); })),
    };
  }
  const load = async (name) => {
    const res = await fetch(`/_app/map-${name}.json`);
    if (!res.ok) throw new Error(`map-${name}.json: ${res.status}`);
    const data = await res.json();
    if (data.places) base.places = data.places.map(([n, lon, lat, rank]) => ({ n, x: lon, y: my(lat), rank }));
    base[name] = prepare(data);
    stale = true;
    draw();
  };

  // ---------- airports, radio aids, taxiways ----------
  // The lists stay as they are in map-nav.json, tools/build-nav.py describes them.
  const nav = { airports: [], navaids: [], byIdent: new Map() };
  const HARD = '#7fd5ff';
  const SOFT = '#9fb0a0';
  const VOR = '#c4b0ff';
  const NDB = '#f2a7c3';
  async function loadNav() {
    const res = await fetch('/_app/map-nav.json');
    if (!res.ok) throw new Error(`map-nav.json: ${res.status}`);
    const data = await res.json();
    nav.airports = data.a.map(([id, iata, name, city, kind, lat, lon, elev, runways, freqs]) => ({
      id, iata, name, city, kind, lat, lon, x: lon, y: my(lat), elev, freqs,
      runways: runways.map(([a, b, l, w, hard, la, lo, lb, lob]) => ({ a, b, l, w, hard, ends: la === undefined ? null : [[la, lo], [lb, lob]] })),
    }));
    for (const a of nav.airports) nav.byIdent.set(a.id, a);
    nav.navaids = data.n.map(([id, name, kind, freq, lat, lon]) => ({ id, name, kind, freq, x: lon, y: my(lat), lat, lon }));
    draw();
  }
  const mhz = (f) => decimal(f.toFixed(3));
  const navFreq = (n) => (n.kind === 3 ? `${n.freq} kHz` : `${decimal(n.freq.toFixed(2))} MHz`);
  const metres = (m) => `${Math.round(m).toLocaleString(LOCALE)} m`;
  const longest = (a) => (a.runways[0] ? a.runways[0].l : 0);
  /** The first frequency of each kind that matters on the ground and on approach. */
  const mainFreqs = (a) => ['ATIS', T`Ground`, T`Tower`, T`Info`, 'AFIS'].map((k) => a.freqs.find((f) => f[0] === k)).filter(Boolean).slice(0, 3);

  // Pixels per degree from which the taxiways of an airport are fetched. That is about 170 pixels per kilometre in Europe.
  const TAXI_FROM = 12000;
  const charts = new Map(); // ident -> { state: 'load' | 'ok' | 'none' | 'fail', at, ... }
  function chartOf(a) {
    const known = charts.get(a.id);
    // The simulator may have been busy or not running yet.
    if (known && (known.state !== 'fail' || Date.now() - known.at < 10000)) return known;
    const chart = { state: 'load', at: Date.now() };
    charts.set(a.id, chart);
    fetch(`/taxi/${a.id}`).then(async (res) => {
      if (res.ok) Object.assign(chart, prepareChart(await res.json()), { state: 'ok' });
      else chart.state = res.status === 404 ? 'none' : 'fail';
    }).catch(() => { chart.state = 'fail'; }).then(() => {
      chart.at = Date.now();
      if (chart.state === 'fail') setTimeout(draw, 10500);
      fillCard();
      draw();
    });
    return chart;
  }
  /** Sorts a chart into shapes that can be drawn quickly. Units are metres east and south of the reference point. */
  function prepareChart(c) {
    const widths = new Map();
    const lines = { taxi: new Path2D(), stand: new Path2D(), closed: new Path2D() };
    const names = new Map();
    for (const { k, n, w, p: [ax, ay, bx, by] } of c.paths) {
      lines[k].moveTo(ax, -ay);
      lines[k].lineTo(bx, -by);
      if (k === 'stand') continue;
      const width = Math.max(8, Math.round(w || 15));
      if (!widths.has(width)) widths.set(width, new Path2D());
      widths.get(width).moveTo(ax, -ay);
      widths.get(width).lineTo(bx, -by);
      if (n && k === 'taxi') {
        if (!names.has(n)) names.set(n, []);
        names.get(n).push({ x: (ax + bx) / 2, y: -(ay + by) / 2, len: Math.hypot(bx - ax, by - ay) });
      }
    }
    // Long pieces are the better place for a name.
    for (const list of names.values()) list.sort((a, b) => b.len - a.len);
    return {
      lat: c.lat, lon: c.lon, widths: [...widths], lines,
      // Short names first: these are the main taxiways, N before N12.
      names: [...names].sort((a, b) => a[0].length - b[0].length),
      stands: c.stands.map((s) => ({ ...s, y: -s.y })),
      runways: c.runways.map((r) => ({ a: r.n[0], b: r.n[1], l: r.l, w: r.w, hard: 1, ends: runwayEnds(r) })),
    };
  }
  function runwayEnds(r) {
    const [n, e] = [Math.cos(r.h * RAD) * r.l / 2 / 111195, Math.sin(r.h * RAD) * r.l / 2 / 111195 / Math.cos(r.lat * RAD)];
    return [[r.lat - n, r.lon - e], [r.lat + n, r.lon + e]];
  }

  let hits = []; // what can be tapped: { x, y, r, a }
  let chosen = null;
  /** Airports to show at this scale. Departure and destination always count. */
  function visibleAirports() {
    const route = topics.FLYPAD_ROUTE;
    const ends = route ? [route.from, route.to] : [];
    const kinds = scale > 260 ? 3 : scale > 60 ? 2 : scale > 16 ? 1 : 0;
    // Close up, the middle of an airport can be far outside while its stands fill the screen.
    const more = Math.max(60, Math.min(5000 * perMetre((2 * Math.atan(Math.exp(-cy * RAD)) - Math.PI / 2) / RAD), 0.2 * scale));
    const [mx, m] = [(W / 2 + more) / scale, (H / 2 + more) / scale];
    const out = [];
    for (const a of nav.airports) {
      if (Math.abs(a.y - cy) > m || Math.abs(wrap(a.x, cx) - cx) > mx) continue;
      const main = ends.includes(a.id) || a === chosen;
      if (!main && a.kind >= kinds) continue;
      out.push({ a, main, x: (wrap(a.x, cx) - cx) * scale + W / 2, y: (a.y - cy) * scale + H / 2 });
    }
    return out.sort((p, q) => q.main - p.main);
  }
  const perMetre = (lat) => scale / 111195 / Math.cos(lat * RAD);

  function drawChart(c) {
    const k = perMetre(c.lat);
    ctx.save();
    ctx.translate(X(c.lon), Y(c.lat));
    ctx.scale(k, k);
    ctx.lineCap = 'round';
    ctx.strokeStyle = '#7f92b5';
    for (const [w, path] of c.widths) { ctx.lineWidth = w + 2.5 / k; ctx.stroke(path); }
    ctx.strokeStyle = '#46577a';
    for (const [w, path] of c.widths) { ctx.lineWidth = w; ctx.stroke(path); }
    if (k > 0.25) {
      ctx.lineWidth = 1.5 / k;
      ctx.strokeStyle = '#8f8246';
      ctx.stroke(c.lines.stand);
      ctx.strokeStyle = '#e3c044';
      ctx.stroke(c.lines.taxi);
    }
    ctx.lineCap = 'butt';
    ctx.lineWidth = 3 / k;
    ctx.strokeStyle = '#ff7a6b';
    ctx.setLineDash([8 / k, 6 / k]);
    ctx.stroke(c.lines.closed);
    ctx.setLineDash([]);
    ctx.restore();
  }
  function drawStands(c, tag) {
    const k = perMetre(c.lat);
    const [ox, oy] = [X(c.lon), Y(c.lat)];
    const texts = [];
    for (const s of c.stands) {
      const [x, y, r] = [ox + s.x * k, oy + s.y * k, Math.max(2, s.r * k)];
      if (x < -r || y < -r || x > W + r || y > H + r) continue;
      ctx.beginPath();
      ctx.arc(x, y, r, 0, 7);
      ctx.fillStyle = s.g ? 'rgba(127, 213, 255, .2)' : 'rgba(159, 176, 160, .2)';
      ctx.fill();
      ctx.strokeStyle = s.g ? HARD : SOFT;
      ctx.lineWidth = 1;
      if (r > 4) {
        // The short line shows where the nose points.
        ctx.moveTo(x + Math.sin(s.h * RAD) * r * 0.6, y - Math.cos(s.h * RAD) * r * 0.6);
        ctx.lineTo(x + Math.sin(s.h * RAD) * r, y - Math.cos(s.h * RAD) * r);
      }
      ctx.stroke();
      if (r > 11 && s.n) texts.push([s, x, y, r]);
    }
    ctx.font = '600 12px system-ui, sans-serif';
    ctx.textAlign = 'center';
    for (const [s, x, y, r] of texts) if (ctx.measureText(s.n).width < 2 * r + 6) tag(s.n, x, y, s.g ? '#d9f1ff' : '#dfe8df');
    ctx.textAlign = 'left';
  }
  /** Taxiway names, black with yellow letters like the signs beside the taxiway. */
  function drawTaxiNames(c, taken) {
    const k = perMetre(c.lat);
    if (k < 0.12) return;
    const [ox, oy] = [X(c.lon), Y(c.lat)];
    ctx.font = '700 13px system-ui, sans-serif';
    ctx.textAlign = 'center';
    for (const [name, spots] of c.names) {
      if (k < 0.2 && name.length > 1) continue;
      const w = ctx.measureText(name).width / 2 + 5;
      const set = [];
      for (const s of spots) {
        const [x, y] = [ox + s.x * k, oy + s.y * k];
        if (x < 10 || y < 10 || x > W - 10 || y > H - 10) continue;
        if (set.some((o) => Math.hypot(o[0] - x, o[1] - y) < 260)) continue;
        const box = [x - w, y - 10, x + w, y + 10];
        if (hit(taken, box)) continue;
        taken.push(box);
        set.push([x, y]);
        ctx.beginPath();
        ctx.roundRect(x - w, y - 10, 2 * w, 20, 4);
        ctx.fillStyle = '#10151f';
        ctx.fill();
        ctx.strokeStyle = '#ffd84a';
        ctx.lineWidth = 1.5;
        ctx.stroke();
        ctx.fillStyle = '#ffd84a';
        ctx.fillText(name, x, y + 4.5);
      }
    }
    ctx.textAlign = 'left';
  }
  const hit = (taken, box) => taken.some((t) => t[0] < box[2] && t[2] > box[0] && t[1] < box[3] && t[3] > box[1]);

  function drawRunway(r, lat) {
    const [[ax, ay], [bx, by]] = r.ends.map((p) => [X(p[1]), Y(p[0])]);
    const w = Math.max(3, (r.w || 30) * perMetre(lat));
    const line = (color, width, dash = []) => {
      ctx.beginPath();
      ctx.moveTo(ax, ay);
      ctx.lineTo(bx, by);
      ctx.setLineDash(dash);
      ctx.strokeStyle = color;
      ctx.lineWidth = width;
      ctx.stroke();
      ctx.setLineDash([]);
    };
    line(r.hard ? '#dfe8f7' : SOFT, w + 2);
    line(r.hard ? '#1a2130' : '#3d4a40', w);
    if (w > 9) line('#dfe8f7', 1.5, [16, 12]);
  }
  /** The number of a runway end, written beside the threshold and turned the way it is read on approach. */
  function drawRunwayEnds(r, lat, taken) {
    const [a, b] = r.ends.map((p) => [X(p[1]), Y(p[0])]);
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]);
    if (len < 90) return;
    const [ux, uy] = [(b[0] - a[0]) / len, (b[1] - a[1]) / len];
    ctx.font = '700 14px system-ui, sans-serif';
    ctx.textAlign = 'center';
    for (const [name, p, s] of [[r.a, a, -1], [r.b, b, 1]]) {
      if (!name) continue;
      const w = ctx.measureText(name).width / 2 + 5;
      const [x, y] = [p[0] + ux * s * (w + 6), p[1] + uy * s * (w + 6)];
      const box = [x - w, y - 10, x + w, y + 10];
      if (x < 0 || y < 0 || x > W || y > H || hit(taken, box)) continue;
      taken.push(box);
      ctx.beginPath();
      ctx.roundRect(x - w, y - 10, 2 * w, 20, 4);
      ctx.fillStyle = '#dfe8f7';
      ctx.fill();
      ctx.fillStyle = '#10151f';
      ctx.fillText(name, x, y + 5);
    }
    // Length beside the middle of the runway
    const text = metres(r.l);
    ctx.font = '600 12px system-ui, sans-serif';
    const half = ctx.measureText(text).width / 2 + 4;
    if (len > 260) {
      const off = Math.max(3, (r.w || 30) * perMetre(lat)) / 2 + 12;
      const [x, y] = [(a[0] + b[0]) / 2 + uy * off, (a[1] + b[1]) / 2 - ux * off];
      let turn = Math.atan2(uy, ux);
      if (Math.abs(turn) > Math.PI / 2) turn += Math.PI;
      const [ex, ey] = [Math.abs(ux) * half + 8, Math.abs(uy) * half + 8];
      const box = [x - ex, y - ey, x + ex, y + ey];
      if (x > 0 && y > 0 && x < W && y < H && !hit(taken, box)) {
        taken.push(box);
        ctx.save();
        ctx.translate(x, y);
        ctx.rotate(turn);
        ctx.lineWidth = 4;
        ctx.strokeStyle = 'rgba(5, 10, 20, .85)';
        ctx.strokeText(text, 0, 4);
        ctx.fillStyle = '#dfe8f7';
        ctx.fillText(text, 0, 4);
        ctx.restore();
      }
    }
    ctx.textAlign = 'left';
  }

  function drawAirportSymbol(p) {
    const { a, x, y } = p;
    const big = a.kind === 0 || p.main;
    const r = big ? 7 : a.kind === 1 ? 6 : 4.5;
    const hard = !a.runways.length || a.runways.some((w) => w.hard);
    ctx.beginPath();
    ctx.arc(x, y, r, 0, 7);
    ctx.fillStyle = '#10151f';
    ctx.fill();
    ctx.strokeStyle = hard ? HARD : SOFT;
    ctx.lineWidth = 2;
    ctx.stroke();
    const way = a.runways[0];
    if (way && a.kind < 2) {
      // The line inside lies like the longest runway.
      let turn = parseInt(way.a, 10) * 10 * RAD || 0;
      if (way.ends) turn = Math.atan2(wrap(way.ends[1][1] - way.ends[0][1], 0) * Math.cos(a.lat * RAD), way.ends[1][0] - way.ends[0][0]);
      ctx.beginPath();
      ctx.moveTo(x - Math.sin(turn) * (r - 2), y + Math.cos(turn) * (r - 2));
      ctx.lineTo(x + Math.sin(turn) * (r - 2), y - Math.cos(turn) * (r - 2));
      ctx.stroke();
    }
  }
  /** Lines of text beside an airport: the closer, the more. */
  function airportText(a) {
    if (scale < 500) return [a.id];
    const lines = [`${a.id}  ${a.name.replace(/ (International )?Airport$/, '')}`];
    if (scale > 1100) lines.push([a.elev === null ? '' : `${Math.round(a.elev)} ft`, longest(a) ? metres(longest(a)) : ''].filter(Boolean).join(' · '));
    if (scale > 2200) lines.push(...mainFreqs(a).map(([k, f]) => `${k} ${mhz(f)}`));
    return lines.filter(Boolean);
  }
  function drawAirportText(p, taken) {
    const { a, x, y } = p;
    const lines = airportText(a);
    const font = (i) => { ctx.font = i ? '12px system-ui, sans-serif' : `${a.kind < 2 || p.main ? 600 : 400} 13px system-ui, sans-serif`; };
    const width = Math.max(...lines.map((t, i) => (font(i), ctx.measureText(t).width)));
    const h = lines.length * 15;
    // Between the frames of the map the text keeps out of the way of runways that are drawn to scale.
    const gap = p.half || 11;
    for (const [ox, oy] of [[gap, 5], [-gap - width, 5], [-width / 2, gap + 12], [-width / 2, -gap - h + 10]]) {
      const box = [x + ox - 3, y + oy - 12, x + ox + width + 3, y + oy - 12 + h];
      if (hit(taken, box)) continue;
      taken.push(box);
      lines.forEach((t, i) => {
        font(i);
        ctx.lineWidth = 4;
        ctx.strokeStyle = 'rgba(5, 10, 20, .8)';
        ctx.strokeText(t, x + ox, y + oy + i * 15);
        ctx.fillStyle = i ? '#c3cee2' : a.kind === 2 && !p.main ? '#b9c6d9' : '#e6f5ff';
        ctx.fillText(t, x + ox, y + oy + i * 15);
      });
      return;
    }
  }
  function drawNavaids(taken) {
    if (scale < 110) return;
    const [mx, m] = [W / 2 / scale, H / 2 / scale];
    const shown = [];
    for (const n of nav.navaids) {
      if (Math.abs(n.y - cy) > m || (n.kind > 1 && scale < 300)) continue;
      const dx = wrap(n.x, cx) - cx;
      if (Math.abs(dx) > mx) continue;
      const [x, y] = [dx * scale + W / 2, (n.y - cy) * scale + H / 2];
      ctx.lineWidth = 1.8;
      ctx.strokeStyle = n.kind === 3 ? NDB : VOR;
      ctx.fillStyle = ctx.strokeStyle;
      ctx.beginPath();
      if (n.kind === 3) {
        ctx.setLineDash([2, 2.4]);
        ctx.arc(x, y, 7, 0, 7);
        ctx.stroke();
        ctx.setLineDash([]);
      } else {
        if (n.kind < 2) for (let i = 0; i <= 6; i++) ctx.lineTo(x + 8 * Math.cos(i * 60 * RAD), y + 8 * Math.sin(i * 60 * RAD));
        if (n.kind > 0) ctx.rect(x - 8, y - 7, 16, 14);
        ctx.stroke();
      }
      ctx.beginPath();
      ctx.arc(x, y, 2, 0, 7);
      ctx.fill();
      taken.push([x - 8, y - 7, x + 8, y + 7]);
      shown.push([n, x, y]);
    }
    for (const [n, x, y] of shown) {
      const lines = scale > 420 ? [n.id, navFreq(n)] : [n.id];
      ctx.font = '600 12px system-ui, sans-serif';
      const width = Math.max(...lines.map((t) => ctx.measureText(t).width));
      for (const [ox, oy] of [[12, 4], [-12 - width, 4], [-width / 2, 22]]) {
        const box = [x + ox - 2, y + oy - 11, x + ox + width + 2, y + oy - 11 + 14 * lines.length];
        if (hit(taken, box)) continue;
        taken.push(box);
        lines.forEach((t, i) => {
          ctx.lineWidth = 4;
          ctx.strokeStyle = 'rgba(5, 10, 20, .8)';
          ctx.strokeText(t, x + ox, y + oy + i * 14);
          ctx.fillStyle = n.kind === 3 ? NDB : VOR;
          ctx.fillText(t, x + ox, y + oy + i * 14);
        });
        break;
      }
    }
  }

  // The card with everything about one airport
  function choose(a) {
    chosen = a;
    fillCard();
    draw();
  }
  function fillCard() {
    const card = $('card');
    card.hidden = !chosen;
    if (!chosen) return;
    const a = chosen;
    $('card-title').textContent = [a.id, a.iata].filter(Boolean).join(' · ');
    $('card-name').textContent = a.name;
    $('card-place').textContent = [a.city && !a.name.includes(a.city) ? a.city : '', a.elev === null ? '' : T`Höhe ${Math.round(a.elev)} ft`].filter(Boolean).join(' · ');
    const rows = (box, list) => box.replaceChildren(...list.map(([l, r]) => {
      const li = document.createElement('li');
      for (const t of [l, r]) li.append(Object.assign(document.createElement('span'), { textContent: t }));
      return li;
    }));
    const chart = charts.get(a.id);
    const runways = chart && chart.state === 'ok' && chart.runways.length ? chart.runways : a.runways;
    rows($('card-runways'), runways.map((r) => [r.b ? `${r.a} / ${r.b}` : r.a, `${metres(r.l)}${r.w ? ` × ${Math.round(r.w)} m` : ''}${r.hard ? '' : T`, Gras`}`]));
    rows($('card-freqs'), a.freqs.map(([k, f]) => [k, mhz(f)]));
    $('card-freqs-title').hidden = !a.freqs.length;
    $('card-runways-title').hidden = !runways.length;
  }
  function showChart(a) {
    const size = Math.max(1500, longest(a)) * 1.25;
    choose(null); // the card would cover the chart
    setMode('free');
    [cx, cy] = [a.x, a.y];
    scale = limit(Math.max(TAXI_FROM * 1.05, (Math.min(W, H) / size) * 111195 * Math.cos(a.lat * RAD)));
    draw();
  }

  // ---------- view ----------
  const canvas = $('canvas');
  const ctx = canvas.getContext('2d');
  const sheet = document.createElement('canvas'); // the base map, larger than the screen, so that moving is smooth
  const sctx = sheet.getContext('2d');
  const MARGIN = 0.3;
  let W = 0;
  let H = 0;
  let ratio = 1;
  let scale = 60; // pixels per degree of longitude
  let cx = 10;
  let cy = my(50);
  let mode = 'follow'; // 'follow' | 'whole' | 'free'
  let stale = true;
  let sheetView = null;
  let hidden = false;
  let queued = false;
  let settle = null;
  const limit = (s) => Math.max(W / 360, Math.min(160000, s));
  const X = (lon) => (wrap(lon, cx) - cx) * scale + W / 2;
  const Y = (lat) => (my(lat) - cy) * scale + H / 2;

  function resize() {
    const box = canvas.getBoundingClientRect();
    if (!box.width || !box.height) return;
    W = box.width;
    H = box.height;
    ratio = Math.min(2, window.devicePixelRatio || 1);
    canvas.width = Math.round(W * ratio);
    canvas.height = Math.round(H * ratio);
    sheet.width = Math.round(W * (1 + 2 * MARGIN) * ratio);
    sheet.height = Math.round(H * (1 + 2 * MARGIN) * ratio);
    scale = limit(scale);
    stale = true;
    draw();
  }

  function paintSheet() {
    stale = false;
    const w = sheet.width / ratio;
    const h = sheet.height / ratio;
    if (scale > 25 && !base.high && base.low && !base.asked) {
      base.asked = true;
      load('high').catch((e) => console.error(e));
    }
    const set = (scale > 25 && base.high) || base.low;
    sheetView = { cx, cy, scale };
    sctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    sctx.fillStyle = '#0d1a2f';
    sctx.fillRect(0, 0, w, h);
    if (!set) return;
    // The coastline is only good to a few hundred metres. Close to an airport it would run right through the taxiways.
    if (scale > TAXI_FROM) {
      sctx.fillStyle = '#26334a';
      sctx.fillRect(0, 0, w, h);
      return;
    }
    const [left, top, right, bottom] = [cx - w / 2 / scale, cy - h / 2 / scale, cx + w / 2 / scale, cy + h / 2 / scale];
    for (let turn = Math.floor((left - 180) / 360) * 360; turn < right + 540; turn += 360) {
      const see = (s) => s.box[2] + turn > left && s.box[0] + turn < right && s.box[3] > top && s.box[1] < bottom;
      sctx.setTransform(ratio * scale, 0, 0, ratio * scale, ((turn - cx) * scale + w / 2) * ratio, (-cy * scale + h / 2) * ratio);
      sctx.fillStyle = '#26334a';
      sctx.strokeStyle = '#4a5f84';
      sctx.lineWidth = 1 / scale;
      for (const s of set.land) if (see(s)) { sctx.fill(s.path, 'evenodd'); sctx.stroke(s.path); }
      sctx.fillStyle = '#0d1a2f';
      for (const s of set.lakes) if (see(s)) sctx.fill(s.path);
      sctx.strokeStyle = '#5a6a88';
      sctx.setLineDash([4 / scale, 3 / scale]);
      for (const s of set.borders) if (see(s)) sctx.stroke(s.path);
      sctx.setLineDash([]);
    }
  }

  /** Towns come last: their names only fill the room that is left. */
  function drawPlaces(taken) {
    if (scale > TAXI_FROM) return;
    ctx.font = '12px system-ui, sans-serif';
    ctx.fillStyle = '#8fa0bf';
    const rank = scale < 12 ? 0 : scale < 30 ? 1 : scale < 60 ? 3 : scale < 120 ? 5 : scale < 250 ? 7 : 10;
    for (const p of base.places) {
      if (p.rank > rank) break;
      const [x, y] = [(wrap(p.x, cx) - cx) * scale + W / 2, (p.y - cy) * scale + H / 2];
      if (x < 0 || y < 0 || x > W || y > H) continue;
      const box = [x - 4, y - 9, x + 10 + ctx.measureText(p.n).width, y + 9];
      if (hit(taken, box)) continue;
      taken.push(box);
      ctx.fillRect(x - 1.5, y - 1.5, 3, 3);
      ctx.fillText(p.n, x + 6, y + 4);
    }
  }

  function trace(line) {
    let last = null;
    ctx.beginPath();
    for (const [lat, lon] of line) {
      // Keep the line in one piece where it leaves one side of the world and enters the other.
      const l = last === null ? wrap(lon, cx) : wrap(lon, last);
      const [x, y] = [(l - cx) * scale + W / 2, Y(lat)];
      if (last === null) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
      last = l;
    }
  }
  function stroke(line, color, width, dash = []) {
    trace(line);
    ctx.setLineDash(dash);
    ctx.strokeStyle = 'rgba(5, 10, 20, .8)';
    ctx.lineWidth = width + 3;
    if (!dash.length) ctx.stroke();
    ctx.strokeStyle = color;
    ctx.lineWidth = width;
    ctx.stroke();
    ctx.setLineDash([]);
  }

  function fitWhole() {
    const all = progress ? [[ac.lat, ac.lon], ...progress.lines.flat()] : [];
    if (all.length < 2) return false;
    let last = all[0][1];
    let [x0, x1, y0, y1] = [Infinity, -Infinity, Infinity, -Infinity];
    for (const [lat, lon] of all) {
      last = wrap(lon, last);
      [x0, x1, y0, y1] = [Math.min(x0, last), Math.max(x1, last), Math.min(y0, my(lat)), Math.max(y1, my(lat))];
    }
    cx = (x0 + x1) / 2;
    scale = limit(Math.min((W - 110) / Math.max(x1 - x0, 0.02), (H - 150) / Math.max(y1 - y0, 0.02)));
    cy = (y0 + y1) / 2 + 12 / scale; // a little room for the buttons
    return true;
  }

  function draw() {
    if (queued || hidden) return;
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      if (W) paint();
    });
  }

  function paint() {
    if (mode === 'whole') fitWhole();
    if (mode === 'follow' && ac.lat !== undefined) [cx, cy] = [ac.lon, my(ac.lat)];
    const moved = () => {
      const v = sheetView;
      const z = scale / v.scale;
      return { z, dx: (wrap(v.cx, cx) - cx) * scale, dy: (v.cy - cy) * scale };
    };
    let m = sheetView && moved();
    const covers = m && Math.abs(m.dx) < W * (m.z * (0.5 + MARGIN) - 0.5) && Math.abs(m.dy) < H * (m.z * (0.5 + MARGIN) - 0.5);
    if (stale || !m || (!gesture && (!covers || Math.abs(m.z - 1) > 0.001))) {
      paintSheet();
      m = moved();
    }
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    ctx.fillStyle = '#0d1a2f';
    ctx.fillRect(0, 0, W, H);
    const [w, h] = [(sheet.width / ratio) * m.z, (sheet.height / ratio) * m.z];
    ctx.drawImage(sheet, W / 2 + m.dx - w / 2, H / 2 + m.dy - h / 2, w, h);
    ctx.lineJoin = 'round';
    ctx.lineCap = 'butt';

    const fields = visibleAirports();
    const sheets = []; // airports drawn with their taxiways
    let nearest = null;
    hits = [];
    for (const p of fields) {
      const { a } = p;
      hits.push({ x: p.x, y: p.y, r: 22, a });
      if (scale > TAXI_FROM) {
        const off = Math.hypot(p.x - W / 2, p.y - H / 2);
        if (!nearest || off < nearest.off) nearest = { off, a };
      }
    }
    // One airport at a time is enough, except for those that are already there.
    if (nearest && !gesture) chartOf(nearest.a);
    for (const p of fields) {
      const c = scale > TAXI_FROM / 2 ? charts.get(p.a.id) : null;
      if (c && c.state === 'ok') {
        sheets.push(c);
        drawChart(c);
      }
      const runways = c && c.state === 'ok' && c.runways.length ? c.runways : p.a.runways.filter((r) => r.ends);
      const px = longest(p.a) * perMetre(p.a.lat);
      p.scaled = runways.length && px > 26 ? runways : null;
      if (p.scaled) for (const r of runways) drawRunway(r, p.a.lat);
      else drawAirportSymbol(p);
      // Beside the runways, but never far away from the airport.
      if (p.scaled) p.half = Math.min(60, px / 2) + 8;
    }

    for (const line of behind) stroke(line, '#7d8aa3', 2);
    const lines = progress ? progress.lines : ahead;
    if (progress && progress.flown.length > 1) stroke(progress.flown, '#7d8aa3', 2);
    lines.forEach((line, i) => {
      if (i) stroke([lines[i - 1][lines[i - 1].length - 1], line[0]], '#ffb74d', 2, [3, 6]);
      stroke(line, '#3df07c', 4, managed ? [] : [14, 9]);
    });

    ctx.font = '600 14px system-ui, sans-serif';
    const taken = [];
    const label = (text, x, y, color) => {
      const tw = ctx.measureText(text).width;
      for (const [ox, oy] of [[10, -8], [10, 18], [-10 - tw, -8], [-10 - tw, 18]]) {
        const box = [x + ox - 3, y + oy - 13, x + ox + tw + 3, y + oy + 4];
        if (hit(taken, box)) continue;
        taken.push(box);
        ctx.lineWidth = 4;
        ctx.strokeStyle = 'rgba(5, 10, 20, .85)';
        ctx.strokeText(text, x + ox, y + oy);
        ctx.fillStyle = color;
        ctx.fillText(text, x + ox, y + oy);
        return;
      }
    };
    const onScreen = (x, y) => x > -20 && y > -20 && x < W + 20 && y < H + 20;
    const marks = points.map((p, i) => ({ ...p, first: i === 0, last: i === points.length - 1 })).concat(extra);
    // The destination and the next waypoint get their names first.
    marks.sort((a, b) => !!b.last - !!a.last || !!b.first - !!a.first || !!b.pseudo - !!a.pseudo);
    if (ac.lat !== undefined) taken.push([X(ac.lon) - 16, Y(ac.lat) - 16, X(ac.lon) + 16, Y(ac.lat) + 16]);
    for (const w of marks) {
      const [x, y] = [X(w.p[1]), Y(w.p[0])];
      if (!onScreen(x, y)) continue;
      const color = w.last ? '#7dffa0' : w.first ? '#ffffff' : w.pseudo ? '#7fd5ff' : '#c9f7d6';
      ctx.beginPath();
      if (w.last) ctx.arc(x, y, 7, 0, 7);
      else if (w.pseudo) ctx.arc(x, y, 4, 0, 7);
      else for (const [dx, dy] of [[0, -6], [6, 0], [0, 6], [-6, 0], [0, -6]]) ctx.lineTo(x + dx, y + dy);
      ctx.fillStyle = '#0b1220';
      ctx.fill();
      ctx.strokeStyle = color;
      ctx.lineWidth = 2;
      ctx.stroke();
      label(w.n, x, y, color);
    }

    for (const p of fields) if (p.scaled) for (const r of p.scaled) drawRunwayEnds(r, p.a.lat, taken);
    for (const c of sheets) {
      drawTaxiNames(c, taken);
      drawStands(c, (text, x, y, color) => {
        const half = ctx.measureText(text).width / 2;
        if (hit(taken, [x - half, y - 6, x + half, y + 6])) return;
        ctx.fillStyle = color;
        ctx.fillText(text, x, y + 4);
      });
    }
    // Symbols first, so that no name covers the symbol next to it.
    if (scale < TAXI_FROM) for (const p of fields) if (!p.scaled) taken.push([p.x - 8, p.y - 8, p.x + 8, p.y + 8]);
    if (scale < TAXI_FROM) for (const p of fields) drawAirportText(p, taken);
    drawNavaids(taken);
    drawPlaces(taken);
    let note = '';
    if (nearest) {
      const c = charts.get(nearest.a.id);
      if (c && c.state === 'load') note = T`Rollkarte ${nearest.a.id} wird aus dem Simulator geladen …`;
      else if (c && c.state === 'fail') note = T`Rollwege kommen aus dem Simulator. Er antwortet gerade nicht.`;
      else if (c && (c.state === 'none' || (c.state === 'ok' && !c.widths.length))) note = T`Für ${nearest.a.id} hat der Simulator keine Rollwege.`;
    }
    if ($('chart-note').textContent !== note) $('chart-note').textContent = note;

    if (ac.lat !== undefined) {
      const [x, y] = [X(ac.lon), Y(ac.lat)];
      ctx.save();
      ctx.translate(x, y);
      ctx.rotate((ac.hdg || 0) * RAD);
      // Close to the ground plan the symbol grows to the real wingspan of 35.8 m.
      const size = Math.max(1.25, (35.8 * perMetre(ac.lat)) / 26);
      ctx.scale(size, size);
      ctx.beginPath();
      for (const [px, py] of [[0, -14], [2, -10], [2, -4], [13, 4], [13, 7], [2, 3], [1.5, 10], [5, 13], [5, 15], [0, 13.5]]) ctx.lineTo(px, py);
      for (const [px, py] of [[-5, 15], [-5, 13], [-1.5, 10], [-2, 3], [-13, 7], [-13, 4], [-2, -4], [-2, -10]]) ctx.lineTo(px, py);
      ctx.closePath();
      ctx.lineWidth = 3;
      ctx.strokeStyle = '#0b1220';
      ctx.stroke();
      ctx.fillStyle = '#ffe14d';
      ctx.fill();
      ctx.restore();
    }

    // scale bar
    const perNm = scale / 60 / Math.cos((2 * Math.atan(Math.exp(-cy * RAD)) - Math.PI / 2));
    const perM = perNm / 1852;
    const small = [20, 50, 100, 200, 500].find((s) => s * perM > 50);
    const size = small ? small / 1852 : [0.5, 1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000].find((s) => s * perNm > 50) || 5000;
    const bottom = H - (W < 480 ? 70 : 14); // on a phone above the buttons
    ctx.fillStyle = '#d6e0f3';
    ctx.font = '12px system-ui, sans-serif';
    ctx.textAlign = 'right';
    ctx.fillText(small ? `${small} m` : `${decimal(size)} NM`, W - 14, bottom - 6);
    ctx.textAlign = 'left';
    ctx.fillRect(W - 14 - size * perNm, bottom, size * perNm, 3);
    window.__map = { mode, scale, cx, cy, points, progress, behind, extra, managed, detail: scale > 25 && !!base.high, airports: fields.map((p) => p.a.id), sheets: sheets.length, hits, chosen: chosen && chosen.id };
  }

  function setMode(next) {
    mode = next;
    $('follow').setAttribute('aria-pressed', mode === 'follow');
    $('whole').setAttribute('aria-pressed', mode === 'whole');
    draw();
  }
  function zoom(f, x = W / 2, y = H / 2) {
    if (mode === 'whole') setMode('free');
    if (mode === 'follow') [x, y] = [W / 2, H / 2];
    const next = limit(scale * f);
    cx += (x - W / 2) * (1 / scale - 1 / next);
    cy += (y - H / 2) * (1 / scale - 1 / next);
    scale = next;
    draw();
  }

  // ---------- touch and mouse ----------
  const fingers = new Map();
  let gesture = false;
  const middle = () => {
    const p = [...fingers.values()];
    const x = p.reduce((s, f) => s + f.x, 0) / p.length;
    const y = p.reduce((s, f) => s + f.y, 0) / p.length;
    return { x, y, spread: p.length > 1 ? Math.hypot(p[0].x - p[1].x, p[0].y - p[1].y) : 0 };
  };
  const done = () => {
    clearTimeout(settle);
    settle = setTimeout(() => { gesture = false; draw(); }, 120);
  };
  const spot = (e) => {
    const b = canvas.getBoundingClientRect();
    return { x: e.clientX - b.left, y: e.clientY - b.top };
  };
  canvas.addEventListener('pointerdown', (e) => {
    canvas.setPointerCapture(e.pointerId);
    fingers.set(e.pointerId, spot(e));
    clearTimeout(settle);
  });
  canvas.addEventListener('pointermove', (e) => {
    if (!fingers.has(e.pointerId)) return;
    const before = middle();
    fingers.set(e.pointerId, spot(e));
    const now = middle();
    gesture = true;
    if (before.spread && now.spread) zoom(now.spread / before.spread, now.x, now.y);
    const [dx, dy] = [now.x - before.x, now.y - before.y];
    // Pinching while following keeps the aircraft in the middle, dragging with one finger lets go of it.
    if (fingers.size > 1 && mode === 'follow') return;
    if (dx || dy) {
      cx -= dx / scale;
      cy -= dy / scale;
      if (mode !== 'free') setMode('free');
    }
    draw();
  });
  let tap = null;
  canvas.addEventListener('pointerdown', (e) => { tap = fingers.size === 1 ? spot(e) : null; });
  canvas.addEventListener('pointerup', (e) => {
    const p = spot(e);
    if (!tap || Math.hypot(p.x - tap.x, p.y - tap.y) > 8) return;
    const near = hits.map((h) => ({ ...h, d: Math.hypot(h.x - p.x, h.y - p.y) })).filter((h) => h.d < h.r).sort((a, b) => a.d - b.d)[0];
    if (near || scale < TAXI_FROM) choose(near ? near.a : null);
  });
  $('card-close').onclick = () => choose(null);
  $('card-chart').onclick = () => showChart(chosen);
  for (const type of ['pointerup', 'pointercancel']) canvas.addEventListener(type, (e) => { fingers.delete(e.pointerId); if (!fingers.size) done(); });
  canvas.addEventListener('wheel', (e) => {
    e.preventDefault();
    gesture = true;
    zoom(Math.exp(-e.deltaY / 400), spot(e).x, spot(e).y);
    done();
  }, { passive: false });
  $('plus').onclick = () => zoom(1.6);
  $('minus').onclick = () => zoom(1 / 1.6);
  $('follow').onclick = () => setMode('follow');
  $('whole').onclick = () => setMode('whole');
  $('toggle').onclick = () => $('toggle').setAttribute('aria-expanded', $('toggle').getAttribute('aria-expanded') !== 'true');

  // ---------- connection ----------
  const status = (text) => window.parent !== window && window.parent.postMessage({ flypad: text }, location.origin);
  const byId = new Map(Object.entries(VARS).map(([key, [n, u]]) => [`S|${n}|${u}`, key]));
  let refresh = null;
  let calls = 0;
  function moved() {
    if (refresh) return;
    // Twice a second is plenty for a map.
    refresh = setTimeout(() => {
      refresh = null;
      if (hidden) return;
      follow();
      updateList();
      draw();
    }, 500);
  }
  function reset() {
    for (const k of Object.keys(ac)) delete ac[k];
    for (const k of Object.keys(topics)) delete topics[k];
    rebuild();
  }
  let socket;
  // While another view covers the map, the simulator does not have to read its values.
  const rest = () => { if (socket && socket.readyState === 1) socket.send(JSON.stringify({ t: 'rest', on: hidden })); };
  function connect() {
    const ws = socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(ws);
    const send = (m) => ws.send(JSON.stringify(m));
    ws.onopen = () => {
      if (hidden) rest();
      send({ t: 'sub', v: Object.values(VARS).map(([n, u]) => ({ id: `S|${n}|${u}`, k: 'S', n, u })) });
      for (const e of TOPICS) send({ t: 'gd', e });
    };
    ws.onmessage = (msg) => {
      const m = JSON.parse(msg.data);
      if (m.t === 'v') {
        const first = ac.lat === undefined;
        for (const [id, v] of m.v) if (byId.has(id)) ac[byId.get(id)] = v;
        if (first && ac.lat !== undefined) rebuild();
        else moved();
      } else if (m.t === 'gd') {
        topics[m.e] = m.d;
        rebuild();
      } else if (m.t === 'ready') {
        // From now on the aircraft also sends the whole flight plan, not only what the ND shows.
        send({ t: 'call', id: ++calls, n: 'FLYPAD_ROUTE', a: [] });
      } else if (m.t === 'sim') {
        // Another start of the simulator can bring other airports.
        if (m.on && !online) charts.clear();
        online = m.on;
        status(m.on ? 'online' : 'offline');
        if (!m.on) reset();
        else showInfo();
      }
    };
    ws.onclose = () => {
      online = false;
      reset();
      status('disconnected');
      setTimeout(connect, 2000);
    };
  }

  addEventListener('message', (e) => {
    if (e.origin !== location.origin || !e.data || !('hidden' in e.data)) return;
    hidden = e.data.hidden;
    rest();
    if (!hidden) {
      follow();
      updateList();
      draw();
    }
  });
  new ResizeObserver(resize).observe($('map'));
  resize();
  load('low').catch((e) => console.error(e));
  loadNav().catch((e) => console.error(e));
  connect();
})();
