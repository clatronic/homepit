/* HomePit, weather page. It works out plain numbers, sim/agent.js hands them to the simulator.
 * SPDX-License-Identifier: GPL-3.0 */
(() => {
  'use strict';
  const WEATHER = 'FLYPAD_WEATHER';
  const ROUTE = 'FLYPAD_ROUTE';
  const { LEVELS, KEPT, PRESETS, picture, weatherName } = flypadWeather;
  const FROM = [[T`von vorn`, 0], [T`von links`, -90], [T`von rechts`, 90], [T`von hinten`, 180]];
  const VARS = {
    wind: ['AMBIENT WIND VELOCITY', 'knots'], from: ['AMBIENT WIND DIRECTION', 'degrees'], temp: ['AMBIENT TEMPERATURE', 'celsius'], press: ['SEA LEVEL PRESSURE', 'millibars'],
    precip: ['AMBIENT PRECIP STATE', 'mask'], rate: ['AMBIENT PRECIP RATE', 'millimeters of water'], nose: ['PLANE HEADING DEGREES TRUE', 'degrees'], magvar: ['MAGVAR', 'degrees'], ground: ['SIM ON GROUND', 'bool'],
    zulu: ['E:ZULU TIME', 'seconds'], local: ['E:LOCAL TIME', 'seconds'], day: ['E:ZULU DAY OF YEAR', 'number'], lat: ['PLANE LATITUDE', 'degrees latitude'], lon: ['PLANE LONGITUDE', 'degrees longitude'],
  };
  const ERRORS = {
    silent: T`Der Simulator antwortet nicht auf Wetterbefehle. Lade einen Flug und versuch es noch einmal.`,
    live: T`Das Live-Wetter ließ sich nicht abschalten. Wähle im Wettermenü des Simulators einmal ein festes Wetter und versuch es dann noch einmal.`,
  };

  ERRORS.old = T`Der Simulator läuft noch mit der alten Erweiterung. Beende ihn und starte ihn neu, dann geht auch das Wetter.`;

  const $ = (id) => document.getElementById(id);
  const saved = JSON.parse(localStorage.getItem('flypad-remote-weather') || '{}');
  let level = saved.level in LEVELS ? saved.level : 1;
  let picked = null;
  let rel = 0;
  let fine = 0;
  let ref = null; // null: chosen by the page until the pilot picks one
  let ac = {};
  let route = null;
  let state = null;
  let online = false;
  let hidden = false;
  let socket = null;
  let calls = 0;

  const round10 = (d) => ((Math.round(d / 10) * 10 + 359) % 360 + 360) % 360 + 1;
  const three = (d) => String(d).padStart(3, '0');
  const thousands = (n) => grouped(n);

  // ---------- wind direction ----------
  const runway = (id) => { const m = /(\d\d)([LCRT]?)$/.exec(id || ''); return m && { name: m[1] + m[2], heading: Number(m[1]) * 10 + (ac.magvar || 0) }; };
  function references() {
    const out = [{ id: 'nose', name: T`Flugzeugnase`, short: T`zur Flugzeugnase`, heading: ac.nose || 0 }];
    const to = runway(route && route.toRwy);
    const from = runway(route && route.fromRwy);
    if (to) out.unshift({ id: 'to', name: T`Landebahn ${to.name}`, short: T`auf Bahn ${to.name}`, heading: to.heading });
    if (from) out.unshift({ id: 'from', name: T`Startbahn ${from.name}`, short: T`auf Bahn ${from.name}`, heading: from.heading });
    return out;
  }
  function reference() {
    const all = references();
    return all.find((r) => r.id === ref) || all.find((r) => r.id === (ac.ground === 0 || ac.ground === false ? 'to' : 'from')) || all[all.length - 1];
  }
  const direction = () => round10(reference().heading + rel + fine);

  function wish() {
    const p = picked;
    const metres = (ft) => Math.round(ft * 0.3048);
    const at = (list) => (list ? list[level] : 0);
    const plan = {
      id: p.id, name: p.name, level: KEPT[level], rel: rel + fine, ref: ref || 'auto',
      clouds: p.clouds(level).map(([a, b, ...rest]) => [metres(a), metres(b), ...rest]),
      wind: at(p.wind), gust: at(p.gust), aloft: p.aloft, temp: p.temp, rain: at(p.rain), snow: at(p.ground), storm: at(p.storm), haze: p.haze || 0,
    };
    // The start page can keep the plan. Its wind goes with the runway, not with the compass.
    return { ...plan, dir: direction(), label: { id: p.id, name: p.name, level: KEPT[level], dir: direction(), plan } };
  }

  function detail() {
    const w = picked;
    const [base, top] = w.clouds(level)[0];
    const parts = [T`Wind ${three(direction())}° mit ${w.wind[level]} kt${w.gust[level] > w.wind[level] ? T`, Böen ${w.gust[level]}` : ''}`];
    const angle = ((direction() - reference().heading + 540) % 360 - 180) * Math.PI / 180;
    const cross = Math.round(w.wind[level] * Math.sin(angle));
    if (Math.abs(cross) >= 3) parts.push(T`${Math.abs(cross)} kt Seitenwind von ${cross < 0 ? T`links` : T`rechts`} ${reference().short}`);
    parts.push(base < 0 ? T`Nebel bis ${top} ft` : T`Wolken ab ${thousands(base)} ft`);
    if (w.rain) parts.push(`${w.temp < 0 ? T`Schnee` : T`Regen`} ${[T`leicht`, T`mäßig`, T`stark`][level]}`);
    parts.push(`${String(w.temp).replace('-', '−')} °C`);
    return parts.join(' · ');
  }

  // ---------- time of day ----------
  const DAY = 1440;
  const turn = (m) => ((Math.round(m) % DAY) + DAY) % DAY;
  const clock = (m) => `${String(Math.floor(turn(m) / 60)).padStart(2, '0')}:${String(turn(m) % 60).padStart(2, '0')}`;
  const timed = () => online && [ac.zulu, ac.local].every(Number.isFinite);
  const shift = () => { const d = turn((ac.local - ac.zulu) / 60); return d > 840 ? d - DAY : d; }; // minutes from UTC to the local time
  // When the sun rises and sets at the aircraft on this day, in minutes UTC. Good to a few minutes.
  function sun() {
    if (![ac.day, ac.lat, ac.lon].every(Number.isFinite)) return null;
    const rad = Math.PI / 180;
    const b = 360 / 365 * (ac.day - 81) * rad;
    const noon = 720 - 4 * ac.lon - (9.87 * Math.sin(2 * b) - 7.53 * Math.cos(b) - 1.5 * Math.sin(b));
    const tilt = -23.44 * Math.cos(360 / 365 * (ac.day + 10) * rad) * rad;
    const c = (Math.sin(-0.833 * rad) - Math.sin(ac.lat * rad) * Math.sin(tilt)) / (Math.cos(ac.lat * rad) * Math.cos(tilt));
    return { noon, half: Math.abs(c) < 1 ? 4 * Math.acos(c) / rad : null };
  }
  // The buttons follow the sun: seven in the morning is dark in winter and bright in summer.
  function hours() {
    const s = sun();
    const at = s && s.half ? (n) => turn(s.noon + n + shift()) : null;
    return [
      ['morning', T`Morgen`, at ? at(-s.half + 30) : 420, '#f0a868', '#8fb6d8'], ['noon', T`Mittag`, at ? at(0) : 780, '#b9def2', '#3f8fd0'], ['evening', T`Abend`, at ? at(s.half - 30) : 1140, '#f08a4b', '#5a78a8'],
      ['dusk', T`Dämmerung`, at ? at(s.half + 20) : 1230, '#b0607a', '#2a3560'], ['night', T`Nacht`, at ? at(DAY / 2) : 0, '#1c2846', '#05080f'],
    ];
  }
  let wanted = null; // the time that was sent, until the simulator shows it
  function setUTC(minutes) {
    const m = turn(minutes);
    wanted = { m, sent: Date.now() };
    send({ t: 'set', n: 'K:ZULU_HOURS_SET', u: 'number', v: Math.floor(m / 60) });
    send({ t: 'set', n: 'K:ZULU_MINUTES_SET', u: 'number', v: m % 60 });
    timeNote(T`Stelle die Uhr …`);
    setTimeout(words, 5200);
  }
  const setLocal = (m) => timed() && setUTC(m - shift());
  function timeNote(text, bad) {
    if ($('timeNote').textContent !== text) $('timeNote').textContent = text;
    $('timeNote').classList.toggle('bad', !!bad);
  }
  function timeWords() {
    const ready = timed();
    $('nowTime').textContent = ready ? T`${clock(Math.floor(ac.local / 60))} am Flugzeug, ${clock(Math.floor(ac.zulu / 60))} UTC` : '–';
    for (const b of document.querySelectorAll('#time button, #time input')) b.disabled = !ready;
    if (!$('hours').children.length) for (const [id, name, , low, top] of hours()) {
      const b = Object.assign(document.createElement('button'), { type: 'button', textContent: name, disabled: !ready });
      b.style.setProperty('--sky', `linear-gradient(${top}, ${low})`);
      b.append(document.createElement('small'));
      b.onclick = () => setLocal(hours().find((h) => h[0] === id)[2]);
      $('hours').append(b);
    }
    hours().forEach(([, , m], i) => { $('hours').children[i].lastChild.textContent = ready ? clock(m) : ''; });
    if (ready && !$('exact').value) $('exact').value = clock(Math.floor(ac.local / 60));
    if (!wanted) return;
    if (!ready) { wanted = null; return; }
    const off = turn(ac.zulu / 60 - wanted.m);
    if (off <= 1 || off >= DAY - 1) { wanted = null; timeNote(T`Die Uhr steht jetzt auf ${clock(Math.floor(ac.local / 60))}.`); }
    else if (Date.now() - wanted.sent > 5000) { wanted = null; timeNote(T`Der Simulator hat die Uhrzeit nicht angenommen. Stell sie dort im Menü für Wetter und Uhrzeit ein.`, true); }
  }
  for (const b of document.querySelectorAll('#time [data-by]')) b.onclick = () => timed() && setUTC((wanted ? wanted.m : Math.floor(ac.zulu / 60)) + Number(b.dataset.by));
  $('setTime').onclick = () => { const m = /^(\d\d):(\d\d)/.exec($('exact').value); if (m) setLocal(m[1] * 60 + Number(m[2])); };
  $('real').onclick = () => { const d = new Date(); if (timed()) setUTC(d.getUTCHours() * 60 + d.getUTCMinutes()); };

  // ---------- page ----------
  function segment(box, items, chosen, pick) {
    box.textContent = '';
    items.forEach(([name, value]) => {
      const b = Object.assign(document.createElement('button'), { type: 'button', textContent: name, onclick: () => { pick(value); render(); box.children[items.findIndex((i) => i[1] === value)].focus(); } });
      b.setAttribute('aria-pressed', value === chosen);
      box.append(b);
    });
  }

  function cards() {
    $('presets').textContent = '';
    for (const p of PRESETS) {
      const b = Object.assign(document.createElement('button'), { type: 'button', className: 'card', innerHTML: picture(p, level) });
      const text = document.createElement('span');
      text.textContent = p.name;
      text.append(Object.assign(document.createElement('small'), { textContent: p.note }));
      b.append(text);
      b.dataset.id = p.id;
      b.onclick = () => {
        if (p.cross && Math.abs(rel) !== 90) { rel = 90; fine = 0; } else if (!p.cross && picked && picked.cross) rel = 0;
        picked = p;
        render();
      };
      $('presets').append(b);
    }
  }

  function render() {
    sent = false;
    for (const b of $('presets').children) b.setAttribute('aria-pressed', !!picked && picked.id === b.dataset.id);
    segment($('level'), LEVELS.map((name, n) => [name, n]), level, (n) => { level = n; localStorage.setItem('flypad-remote-weather', JSON.stringify({ level })); cards(); });
    segment($('from'), FROM, rel, (v) => { rel = v; fine = 0; });
    words();
  }

  function words() {
    const refs = references();
    const names = refs.map((r) => r.id + r.name).join();
    if ($('ref').dataset.names !== names) {
      $('ref').dataset.names = names;
      $('ref').replaceChildren(...refs.map((r) => new Option(r.name, r.id)));
    }
    $('ref').value = reference().id;
    const ready = online && ac.nose !== undefined;
    $('dir').textContent = ready ? `${three(direction())}°` : '–';
    const busy = !!state && state.state === 'busy';
    $('go').disabled = !ready || !picked || busy;
    $('live').disabled = !ready || busy;
    $('go').textContent = busy ? T`Moment …` : T`Wetter anwenden`;
    $('title').textContent = picked ? `${picked.name}, ${LEVELS[level].toLowerCase()}` : T`Kein Wetter gewählt`;
    $('detail').textContent = !picked ? T`Tippe oben auf ein Wetter.` : ready ? detail() : '';
    const known = (v) => online && v !== undefined;
    $('nowWind').textContent = !known(ac.wind) || ac.from === undefined ? '–' : ac.wind < 1 ? T`still` : T`${three(Math.round(ac.from) || 360)}° mit ${Math.round(ac.wind)} kt`;
    $('nowTemp').textContent = known(ac.temp) ? `${String(Math.round(ac.temp)).replace('-', '−')} °C` : '–';
    $('nowPress').textContent = known(ac.press) ? `${Math.round(ac.press)} hPa` : '–';
    $('nowRain').textContent = precipitation();
    timeWords();
    message();
  }

  // In visible rain the simulator can still report the state "none" (measured in MSFS 2020), so the rate counts too.
  function precipitation() {
    if (!online || (ac.precip === undefined && ac.rate === undefined)) return '–';
    if (ac.precip & 8) return T`Schnee`;
    if (ac.precip & 4) return T`Regen`;
    if (!(ac.rate > 0)) return T`keiner`;
    return ac.temp <= 0 ? T`Schnee` : T`Regen`;
  }

  let sent = false; // the bar at the bottom says how it went until the pilot changes something
  function message() {
    let text = '';
    let bad = false;
    if (socket && socket.readyState > 1) text = T`Keine Verbindung zum PC. Läuft HomePit dort noch?`;
    else if (!online) text = T`Warte auf den Simulator. Lade einen Flug mit dem FlyByWire A32NX.`;
    else if (state) {
      const l = state.wish || {};
      const name = l.live ? T`Live-Wetter` : weatherName(l);
      if (state.state === 'busy') text = T`Stelle ein: ${name} …`;
      else if (state.state === 'ramp') text = T`${name}: Der Wind ändert sich über eine Minute, damit das Flugzeug ruhig bleibt.`;
      else if (state.state === 'ok') text = T`Zuletzt eingestellt: ${name}`;
      else {
        bad = true;
        text = ERRORS[state.text] || T`Der Simulator hat das Wetter nicht angenommen. Dein bisheriges Wetter kann sich trotzdem geändert haben.`;
      }
    }
    if ($('hint').textContent !== text) $('hint').textContent = text;
    $('hint').classList.toggle('bad', bad);
    if (sent && text) $('detail').textContent = text;
    $('detail').classList.toggle('done', sent && !!text && !bad);
    $('detail').classList.toggle('bad', sent && bad);
  }

  const send = (m) => socket && socket.readyState === 1 && socket.send(JSON.stringify(m));
  const apply = (m) => {
    // The simulator side answers at once with "busy". Until then a second tap must not start the same again.
    state = { state: 'busy', wish: m.label };
    sent = true;
    words();
    send({ t: 'call', id: ++calls, n: WEATHER, a: [m] });
  };
  $('go').onclick = () => apply(wish());
  $('live').onclick = () => apply({ live: true, label: { live: true, plan: { live: true } } });
  $('less').onclick = () => { sent = false; fine -= 10; words(); };
  $('more').onclick = () => { sent = false; fine += 10; words(); };
  $('ref').onchange = () => { sent = false; ref = $('ref').value; fine = 0; words(); };

  // ---------- connection ----------
  const status = (text) => window.parent !== window && window.parent.postMessage({ flypad: text }, location.origin);
  const byId = new Map(Object.entries(VARS).map(([key, [n, u]]) => [`S|${n}|${u}`, key]));
  const rest = () => send({ t: 'rest', on: hidden });
  let later = null;
  const soon = () => { later = later || setTimeout(() => { later = null; if (!hidden) words(); }, 500); };
  function connect() {
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(socket);
    socket.onopen = () => {
      if (hidden) rest();
      send({ t: 'sub', v: Object.values(VARS).map(([n, u]) => ({ id: `S|${n}|${u}`, k: 'S', n, u })) });
      for (const e of [WEATHER, ROUTE]) send({ t: 'gd', e });
    };
    socket.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.t === 'v') {
        const first = ac.nose === undefined;
        for (const [id, v] of m.v) if (byId.has(id)) ac[byId.get(id)] = v;
        if (first) words();
        else soon();
      } else if (m.t === 'gd') {
        if (m.e === ROUTE) route = m.d;
        if (m.e === WEATHER) state = m.d;
        words();
      } else if (m.t === 'r') {
        // Only an extension from before the weather page refuses this call.
        if (m.ok === false && state && state.state === 'busy') { state = { state: 'error', text: 'old' }; words(); }
      } else if (m.t === 'ready') send({ t: 'call', id: ++calls, n: ROUTE, a: [] });
      else if (m.t === 'sim') {
        online = m.on;
        if (!online) { ac = {}; route = state = null; }
        status(online ? 'online' : 'offline');
        words();
      }
    };
    socket.onclose = () => {
      online = false;
      ac = {};
      route = state = null;
      status('disconnected');
      words();
      setTimeout(connect, 2000);
    };
  }
  addEventListener('message', (e) => {
    if (e.origin !== location.origin || !e.data || !('hidden' in e.data)) return;
    hidden = e.data.hidden;
    rest();
    if (!hidden) words();
  });
  connect();
  cards();
  render();
})();
