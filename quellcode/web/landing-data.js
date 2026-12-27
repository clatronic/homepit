/* HomePit, landing: works out how the approach and the touchdown went, and what to do better. Used by the page "Landung"
 * and by the flight instructor. The recording comes from sim/agent.js, the runway from landings.go.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
const LANDING = (() => {
  const RAD = Math.PI / 180;
  const FT = 3.28084;
  const NM = 1852;
  const WHEELS = 4.3; // metres, the main wheels are behind the reported position
  const CROSSING = 40; // feet, height of the wheels over the threshold on a normal glide path
  const HARD = 540; // feet per minute. From here on (9 ft/s), or from 2.6 g, the real aircraft prints a load report.
  const HARD_G = 2.6;
  const thousands = (n) => grouped(Math.round(n));
  const comma = (n, d = 1) => decimal(n.toFixed(d));
  const known = (n) => typeof n === 'number' && !Number.isNaN(n);

  function offset(aLat, aLon, bLat, bLon) {
    const p = ((aLat + bLat) / 2) * RAD;
    return [(bLon - aLon) * (111412.84 * Math.cos(p) - 93.5 * Math.cos(3 * p)), (bLat - aLat) * (111132.92 - 559.82 * Math.cos(2 * p) + 1.175 * Math.cos(4 * p))];
  }
  function place(r, lat, lon) {
    const [e, n] = offset(r.lat, r.lon, lat, lon);
    const s = Math.sin(r.course * RAD);
    const c = Math.cos(r.course * RAD);
    return { x: e * s + n * c - WHEELS, y: e * c - n * s };
  }
  // The value of one column at a height on the way down, between the two readings around it.
  function at(rows, agl, key) {
    for (let i = rows.length - 1; i > 0; i--) {
      const [a, b] = [rows[i - 1], rows[i]];
      if (a.agl >= agl && b.agl < agl && known(a[key]) && known(b[key])) return b[key] + ((a[key] - b[key]) * (agl - b.agl)) / (a.agl - b.agl);
    }
    return undefined;
  }
  const turn = (a) => ((a % 360) + 540) % 360 - 180;
  const sinkRate = (c) => { const own = Math.max(0, -c.vs); return known(c.sim) && c.sim > 0 && Math.abs(c.sim - own) < 150 ? c.sim : own; };

  const FEEL = [[60, T`Butterweich`, 'good'], [180, T`Weich`, 'good'], [300, T`Normal`, 'good'], [420, T`Fest`, 'warn'], [HARD, T`Ziemlich hart`, 'warn'], [Infinity, T`Hart`, 'bad']];
  const feel = (rate, g) => (g >= HARD_G ? FEEL[FEEL.length - 1] : FEEL.find(([limit]) => rate < limit));

  /** file: what landings.go hands out. Heights are those of the wheels, in feet. */
  function analyse(file) {
    const { data, runway } = file;
    const rows = data.s.map((r) => Object.fromEntries(data.cols.map((c, i) => [c, r[i]])));
    const contacts = data.contacts;
    const first = contacts[0];
    const down = first.t;
    const slope = data.glide > 2.5 && data.glide < 6.5 ? data.glide : 3;
    const spot = runway ? place(runway, first.lat, first.lon) : null;
    // Without a known runway the distance counts from the touchdown.
    let gone = 0;
    for (let i = 0; i < rows.length; i++) {
      const r = rows[i];
      if (runway) Object.assign(r, place(runway, r.lat, r.lon));
      else {
        if (i) gone += Math.hypot(...offset(rows[i - 1].lat, rows[i - 1].lon, r.lat, r.lon));
        r.gone = gone;
      }
    }
    if (!runway) {
      const zero = rows.find((r) => r.t >= down) || rows[rows.length - 1];
      for (const r of rows) r.x = r.gone - zero.gone;
    }
    const air = rows.filter((r) => r.t <= down);
    // Height of the resting aircraft at the threshold, or at the touchdown. Hills before the runway do not count.
    const low = runway ? air.filter((r) => Math.abs(r.x) < 60) : [];
    const base = (low.length ? low : air.slice(-1)).reduce((s, r) => s + r.alt - r.agl, 0) / (low.length || 1);
    const aim = runway ? CROSSING / FT / Math.tan(slope * RAD) : 0;
    for (const r of rows) {
      r.h = r.alt - base;
      r.ref = r.x < aim ? (aim - r.x) * Math.tan(slope * RAD) * FT : null;
      r.fast = known(r.cas) && known(r.tgt) && r.tgt > 80 ? r.cas - r.tgt : null;
    }

    // Stable: from which height down to 100 feet everything stayed within the limits of Airbus. Short gusts do not count.
    const checks = [
      ['gear', T`das Fahrwerk noch nicht unten war`, (r) => !r.gear],
      ['flaps', T`die Klappen noch nicht in Landestellung waren`, (r) => r.flaps < 3],
      ['fast', T`du mehr als 10 Knoten zu schnell warst`, (r) => r.fast > 10],
      ['slow', T`du mehr als 5 Knoten zu langsam warst`, (r) => known(r.fast) && r.fast < -5],
      ['sink', T`du schneller als 1.000 Fuß pro Minute gesunken bist`, (r) => r.vs < -1000 / 3 * slope],
      ['bank', T`die Querneigung über 7 Grad lag`, (r) => Math.abs(r.roll) > 7],
      ['high', T`du über dem Gleitweg warst`, (r) => runway && r.ref > 0 && r.h - r.ref > 25 && Math.atan((r.h - r.ref) / FT / (aim - r.x)) / RAD > 0.4],
      ['low', T`du unter dem Gleitweg warst`, (r) => runway && r.ref > 0 && r.h - r.ref < -25 && Math.atan((r.ref - r.h) / FT / (aim - r.x)) / RAD > 0.4],
      ['side', T`du noch nicht auf der Mittellinie warst`, (r) => runway && Math.abs(r.y) > 15 && Math.atan(Math.abs(r.y) / (aim - r.x + 3000)) / RAD > 0.8],
    ];
    const gate = air.filter((r) => r.agl <= 1500 && r.agl >= 100);
    let stable = null;
    for (const [id, text, wrong] of checks) {
      let until = null; // when it was wrong for the last time, for at least two seconds
      let since = null;
      let height = 0;
      for (const r of gate) {
        if (!wrong(r)) { since = null; continue; }
        if (since === null) since = r.t;
        if (r.t - since >= 2) { until = r.t; height = r.h; }
      }
      if (until !== null && (!stable || until > stable.t)) stable = { id, text, t: until, h: height };
    }
    const seen = gate.length ? gate[0].h : 0;

    const hardest = contacts.reduce((a, b) => (sinkRate(b) > sinkRate(a) ? b : a));
    const rate = sinkRate(hardest);
    const g = Math.max(...contacts.map((c) => c.g || 0));
    const hops = contacts.slice(0, -1).map((c) => c.hop); // after the last contact the aircraft stayed down or flew away
    const hop = Math.max(0, ...hops);
    const touch = rows.find((r) => r.t >= down) || rows[rows.length - 1];
    const before = air[air.length - 1] || touch;
    const over = runway && air.find((r) => r.x >= 0 && r.x < 400);
    const t30 = at(air, 30, 't');
    const t50 = at(air, 50, 't');
    const idleRow = air.find((r) => r.agl < 100 && r.tla < 1);
    const manual = [...air].reverse().find((r) => r.ap);
    const roll = rows.filter((r) => r.t >= down && r.gs > 60 && r.agl < 3);
    const stop = rows.find((r) => r.t > down && r.gs <= 60);
    const m = {
      rate, g, feel: feel(rate, g), hop, bounces: hops.filter((h) => h > 0.5).length, again: hardest !== contacts[0], spot, slope, aim, down, runway, go: !!data.go,
      zone: runway ? Math.min(900, runway.length / 3) : 900,
      crab: runway ? turn(before.hdg - runway.course) : null, pitch: before.pitch, bank: before.roll, speed: before.cas,
      over: over ? { h: over.agl, fast: over.fast, cas: over.cas } : null,
      vs30: known(at(air, 30, 'vs')) ? -at(air, 30, 'vs') : null, pitch30: at(air, 50, 'pitch'), float: known(t30) ? down - t30 : null, t50,
      idle: idleRow ? idleRow.agl : null, auto: !!before.ap, manual: manual && !before.ap ? manual.agl : null,
      stable: stable ? stable.h : null, why: stable, seen,
      drift: runway && roll.length ? roll.reduce((a, b) => (Math.abs(b.y) > Math.abs(a.y) ? b : a)).y : null,
      brake: runway && stop && !data.go ? stop.x - spot.x : null, wind: null, weight: data.weight,
    };
    if (data.wind && known(data.wind[0]) && runway) {
      const d = (data.wind[0] - runway.course) * RAD;
      m.wind = { speed: data.wind[1], head: data.wind[1] * Math.cos(d), cross: data.wind[1] * Math.sin(d) };
    }
    return { rows, m, tips: tips(m) };
  }

  const side = (y) => (y > 0 ? T`rechts` : T`links`);
  /** The findings, the most important first: { kind: good | warn | bad, title, text }. */
  function tips(m) {
    const out = [];
    const add = (weight, kind, title, text) => out.push({ weight, kind, title, text });
    const cut = known(m.vs30) && m.vs30 > 0 ? m.rate / m.vs30 : null;
    if (m.spot && m.spot.x < 0) add(100, 'bad', T`Vor der Bahn aufgesetzt`, T`Du warst zu tief. Bleib bis 50 Fuß auf dem Gleitweg und nimm den Schub erst über der Bahn weg.`);
    if (m.auto) {
      add(5, 'good', T`Automatische Landung`, T`Der Autopilot hat bis zum Aufsetzen geflogen. Für deine eigene Landung schalte ihn bei etwa 500 Fuß mit dem roten Knopf am Sidestick ab.`);
    } else if (m.rate >= 300 || m.g >= HARD_G) {
      const kind = m.rate >= HARD || m.g >= HARD_G ? 'bad' : 'warn';
      const w = kind === 'bad' ? 90 : 70;
      if (m.again && m.hop > 3) add(w, kind, T`Hart nach dem Hüpfer`, T`Der zweite Kontakt war der harte. Halte nach einem Hüpfer die Nase, wie sie ist, und drück nicht nach. Springt er hoch, starte durch.`);
      else if (m.over && m.over.fast < -5) add(w, kind, T`Zu langsam zum Abfangen`, T`Über der Schwelle warst du ${Math.round(-m.over.fast)} Knoten unter dem Ziel. Dann trägt der Flügel beim Ziehen nicht mehr genug. Lass den automatischen Schub bis 20 Fuß arbeiten.`);
      else if (m.idle > 45) add(w, kind, T`Schub zu früh weg`, T`Die Hebel standen schon in ${Math.round(m.idle)} Fuß auf Leerlauf. Zieh sie erst bei „Retard“ zurück, also in etwa 20 Fuß.`);
      else if (m.vs30 > 950) add(w, kind, T`Zu steil angekommen`, T`In 30 Fuß bist du noch mit ${thousands(m.vs30)} Fuß pro Minute gesunken, normal sind etwa 700. Fang dann früher an zu ziehen, bei etwa 40 Fuß.`);
      else if (cut > 0.65) add(w, kind, T`Kaum abgefangen`, T`Das Sinken wurde vor dem Boden fast nicht langsamer. Zieh ab 30 Fuß sanft und stetig am Sidestick, bis die Nase etwa 2 Grad höher steht, und halte sie dort.`);
      else add(w, kind, T`Etwas zu spät abgefangen`, T`Du hast gezogen, aber es hat nicht ganz gereicht. Beginne bei 30 Fuß, nicht erst bei „Retard“, und schau dabei ans Ende der Bahn.`);
    }
    if (m.bounces && !(m.again && m.rate >= 300 && m.hop > 3)) add(45, 'warn', m.bounces > 1 ? T`${m.bounces} Hüpfer` : T`Kleiner Hüpfer`, T`Die Räder kamen noch einmal ${comma(m.hop)} Fuß hoch. Halte die Nase ruhig und lass ihn von selbst wieder aufsetzen. Die Hebel müssen auf Leerlauf stehen, sonst bleiben die Bremsklappen drin.`);
    if (m.spot && m.spot.x > m.zone) {
      const why = m.over && m.over.fast > 10 ? T`Du warst über der Schwelle ${Math.round(m.over.fast)} Knoten zu schnell, dann schwebt er weiter.` : m.over && m.over.h > 65 ? T`Über der Schwelle warst du mit ${Math.round(m.over.h)} Fuß zu hoch.` : m.float > 7 ? T`Vom Abfangen bis zum Boden vergingen ${Math.round(m.float)} Sekunden.` : '';
      add(65, 'warn', T`Spät aufgesetzt`, T`${why} Setz lieber etwas fester in der Aufsetzzone auf, als weich dahinter.`.trim());
    } else if (m.spot && m.spot.x >= 0 && m.spot.x < 150) add(60, 'warn', T`Sehr früh aufgesetzt`, T`Nur ${Math.round(m.spot.x)} Meter hinter der Schwelle. Ziel auf die dicken weißen Balken, etwa 300 bis 400 Meter dahinter.`);
    if (m.spot && Math.abs(m.spot.y) > 5) {
      const from = m.wind && Math.abs(m.wind.cross) > 7 && Math.sign(m.wind.cross) !== Math.sign(m.spot.y) ? T` Der Wind kam mit ${Math.round(Math.abs(m.wind.cross))} Knoten von ${side(m.wind.cross)} und hat dich versetzt.` : '';
      add(Math.abs(m.spot.y) > 10 ? 68 : 50, Math.abs(m.spot.y) > 15 ? 'bad' : 'warn', T`${Math.round(Math.abs(m.spot.y))} Meter ${side(m.spot.y)} der Mitte`, T`Schau beim Abfangen ans Ende der Bahn, dann siehst du die Drift früher.${from} Korrigiere mit kleinen Rollbewegungen nach ${side(-m.spot.y)}.`);
    }
    if (known(m.crab) && Math.abs(m.crab) > 5) add(48, 'warn', T`Nase ${Math.round(Math.abs(m.crab))} Grad schräg`, T`Tritt beim Abfangen sanft ins ${m.crab > 0 ? T`linke` : T`rechte`} Pedal, bis die Nase entlang der Bahn zeigt.`);
    if (m.pitch > 9) add(75, 'warn', T`Nase sehr hoch`, T`Beim Aufsetzen stand sie auf ${comma(m.pitch)} Grad. Ab etwa 11 Grad berührt das Heck den Boden. Zieh weniger lang und lass ihn aufsetzen.`);
    if (!m.auto && m.idle === null) add(55, 'warn', T`Schub beim Aufsetzen nicht auf Leerlauf`, T`Zieh die Hebel spätestens beim Aufsetzen ganz zurück. Sonst fahren die Bremsklappen auf dem Flügel nicht aus.`);
    if (m.stable !== null && m.stable < 500) add(62, 'warn', T`Anflug spät stabil`, T`Noch in ${thousands(Math.round(m.stable / 10) * 10)} Fuß kam vor, dass ${m.why.text}. Bis 500 Fuß sollte alles passen, bei schlechter Sicht bis 1.000. Sonst starte durch.`);
    if (m.over && m.over.fast > 10 && !(m.spot.x > m.zone)) add(40, 'warn', T`Schnell über der Schwelle`, T`${Math.round(m.over.fast)} Knoten über dem Ziel. Fahre die Klappen früher aus und lass das Tempo vom Bordcomputer regeln.`);
    if (m.drift !== null && Math.abs(m.drift) > 10 && Math.abs(m.drift) > Math.abs(m.spot.y) + 4) add(35, 'warn', T`Beim Ausrollen abgekommen`, T`Bis zu ${Math.round(Math.abs(m.drift))} Meter ${side(m.drift)} der Mitte. Halte die Linie mit den Pedalen, nicht mit dem Sidestick.`);
    out.sort((a, b) => b.weight - a.weight);
    const list = out.slice(0, 3);
    if (!list.some((t) => t.kind !== 'good')) {
      if (!m.auto) list.push({ kind: 'good', title: T`Saubere Landung`, text: T`Sanft genug, in der Aufsetzzone und auf der Mitte. Genau so weiter.` });
    } else if (m.rate < 300 && !m.auto && m.g < HARD_G) list.push({ kind: 'good', title: T`Gut abgefangen`, text: T`Mit ${Math.round(m.rate)} Fuß pro Minute war das Aufsetzen sanft genug.` });
    return list.map(({ kind, title, text }) => ({ kind, title, text }));
  }

  const when = (id) => new Date(Number(id));
  /** Short lines for the AI and for the instructor's own answer. */
  function facts(file) {
    const { m, tips: list } = analyse(file);
    const r = m.runway;
    return [
      `Zeitpunkt: vor ${Math.max(0, Math.round((Date.now() - when(file.id)) / 60000))} Minuten`, r && `Bahn: ${r.icao} ${r.name}`, `Aufsetzen: ${Math.round(m.rate)} Fuß pro Minute, ${comma(m.g, 2)} g, ${m.feel[1]}`,
      m.bounces && `Hüpfer: ${m.bounces}, bis ${comma(m.hop)} Fuß`, m.spot && `Aufsetzpunkt: ${Math.round(m.spot.x)} Meter hinter der Schwelle, ${comma(Math.abs(m.spot.y))} Meter ${side(m.spot.y)} der Mittellinie`,
      m.over && `Über der Schwelle: ${Math.round(m.over.h)} Fuß${known(m.over.fast) ? `, ${Math.round(m.over.fast)} Knoten gegenüber dem Ziel` : ''}`, known(m.vs30) && `Sinkrate in 30 Fuß: ${Math.round(m.vs30)} Fuß pro Minute`, m.idle !== null && `Schub auf Leerlauf in ${Math.round(m.idle)} Fuß`,
      m.auto ? 'Automatische Landung' : m.manual !== null && `Autopilot aus in ${Math.round(m.manual)} Fuß`, m.stable !== null && `Stabil erst unter ${Math.round(m.stable)} Fuß, weil ${m.why.text}`,
      m.wind && `Wind: ${Math.round(m.wind.speed)} Knoten, davon ${Math.round(Math.abs(m.wind.cross))} von ${side(m.wind.cross)}`, `Befund: ${list.map((t) => `${t.title}. ${t.text}`).join(' ')}`,
    ].filter(Boolean).join('\n');
  }
  function answer(file) {
    if (!file) return T`Ich habe noch keine Landung von dir aufgezeichnet. Nach der nächsten sage ich dir, wie sie war.`;
    const { m, tips: list } = analyse(file);
    const t = list[0];
    const off = m.spot && Math.round(Math.abs(m.spot.y));
    return T`${m.feel[1]} aufgesetzt, mit ${Math.round(m.rate)} Fuß pro Minute${!m.spot ? '' : off === 1 ? T`, 1 Meter ${side(m.spot.y)} der Mitte` : T`, ${off} Meter ${side(m.spot.y)} der Mitte`}. ${t.title}: ${t.text}`;
  }

  /** A made-up landing with everything the recorder would write. For the example on the page and for the tests. */
  function example(o = {}) {
    const p = { lat: 50.0275, lon: 8.5342, course: 69.6, length: 4000, width: 45, icao: 'EDDF', name: '07R', rate: 190, side: -3.4, sideFar: 45, flare: 28, hop: 0, fast: 2, slow: 0, high: 0, gust: 1, idle: 18, ap: 600, flapsAt: 1700, gs: 136, wind: [30, 12], pitch: 2.6, step: 0, id: '1766600000000', drift: 0, ground: 364, ...o };
    const cols = ['t', 'lat', 'lon', 'alt', 'agl', 'cas', 'tgt', 'vs', 'pitch', 'roll', 'hdg', 'gs', 'ap', 'tla', 'gear', 'flaps'];
    const s = [];
    const contacts = [];
    const v = p.gs * 0.514444;
    const aim = CROSSING / FT / Math.tan(3 * RAD);
    const speed = p.gs * 101.269 * Math.tan(3 * RAD); // sink rate on the glide path
    let x = -5.6 * NM;
    let h = (aim - x) * Math.tan(3 * RAD) * FT + p.high;
    let t = 0;
    let gs = p.gs;
    let vs = -speed;
    let up = 0;
    let down = false;
    const [east, north] = [offset(p.lat, p.lon, p.lat, p.lon + 0.01)[0] * 100, offset(p.lat, p.lon, p.lat + 0.01, p.lon)[1] * 100];
    const where = (y) => { const X = x + WHEELS; const sin = Math.sin(p.course * RAD); const cos = Math.cos(p.course * RAD); return [p.lat + (X * cos - y * sin) / north, p.lon + (X * sin + y * cos) / east]; };
    const w = (a, b) => Math.sin(t / a + b) * p.gust;
    let next = 0;
    let touched = null;
    while (gs > 40) {
      const ground = h <= 0;
      const far = Math.min(1, Math.max(0, h) / 1900);
      const y = p.side * Math.exp(-Math.max(0, h) / 90) + p.sideFar * far ** 1.4 * Math.sin(3.2 * far + 0.4) + w(5, 1) * 3 * Math.min(1, h > 0 ? h / 200 : 0) + (touched ? p.drift * Math.min(1, (t - touched) / 8) : 0);
      const [lat, lon] = where(y);
      if (ground && !up && !down) {
        down = true;
        contacts.push({ t, lat, lon, vs: Math.round(vs), sim: Math.round(-vs * 1.02), g: 1 + (-vs / 600) * 0.95, hop: 0 });
        if (touched === null) touched = t;
        if (p.hop && contacts.length === 1) { up = 1; vs = 60 * Math.sqrt(10 * p.hop); contacts[0].hop = p.hop; }
      }
      const near = Math.max(0, Math.min(1, (p.flare - h) / p.flare));
      const row = [t, lat, lon, p.ground + Math.max(0, h) + 8.9, Math.max(0, h), touched ? gs + 4 + p.fast : p.gs + 8 + p.fast + w(3, 0) * 2.5 + (h > 1000 ? (h - 1000) / 45 : 0) - near * 4, p.gs + 8, ground ? 0 : vs, touched ? Math.max(-0.2, p.pitch + 2.2 - (t - touched) * 1.4) : p.pitch + near * 2.2 + w(4, 2) * 0.4, touched ? 0 : w(2.5, 0) * 1.6,
        (p.course + Math.sign(Math.sin((p.wind[0] - p.course) * RAD)) * (touched ? Math.max(0, 3 - (t - touched)) : 3) + 360) % 360, gs, h > p.ap ? 1 : 0, h > p.idle ? 25 : touched && t - touched > 1 && gs > 70 ? -10 : 0, 1, h > p.flapsAt ? 2 : 4];
      if (t >= next || (ground && t - touched < 0.02)) {
        s.push(row.map((n, i) => (typeof n === 'number' ? Number(n.toFixed(i === 1 || i === 2 ? 7 : 2)) : n)));
        next = t + (p.step || (touched ? (t - touched < 4 ? 0.1 : 1) : h > 500 ? 1 : h > 120 ? 0.5 : 0.06));
      }
      const dt = 0.02;
      if (up) {
        down = false;
        vs = Math.max(-p.rate * 0.7, vs - 300 * dt);
        h = Math.max(0, h + (vs / 60) * dt);
        if (h === 0 && vs < 0) up = 0;
      } else if (!touched) {
        const on = (aim - x) * Math.tan(3 * RAD) * FT + p.high * Math.max(0, Math.min(1, (h - 300) / 1200));
        vs = h > p.flare ? -speed + Math.max(-250, Math.min(250, (on - h) * 8)) * (h > 60 ? 1 : 0) + w(2, 1) * 40 : -(p.rate + (speed - p.rate) * (1 - near) ** 1.3);
        h = Math.max(0, h + (vs / 60) * dt);
      } else gs -= 3.6 * dt;
      x += gs * 0.514444 * dt;
      t += dt;
    }
    for (const c of contacts) for (const k of ['t', 'g']) c[k] = Number(c[k].toFixed(2));
    const runway = { icao: p.icao, name: p.name, lat: p.lat, lon: p.lon, course: p.course, length: p.length, width: p.width, sim: true };
    return { id: p.id, airport: 'Frankfurt', city: 'Frankfurt am Main', runway, rate: Math.max(...contacts.map(sinkRate)), g: Math.max(...contacts.map((c) => c.g)), data: { id: p.id, cols, s, contacts, wind: p.wind, weight: 62400, glide: 3 } };
  }

  return { analyse, tips, facts, answer, example, place, feel, HARD, HARD_G, NM, thousands, comma, side, known, when };
})();
if (typeof module !== 'undefined') module.exports = LANDING;
