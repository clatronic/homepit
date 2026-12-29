/* HomePit, start page: view, weather, monitors and windows with one tap. start.go keeps what is saved, sim/agent.js
 * carries it out in the simulator.
 * SPDX-License-Identifier: GPL-3.0 */
(() => {
  'use strict';
  const START = 'FLYPAD_START';
  const CAMERA = 'FLYPAD_CAMERA';
  const WEATHER = 'FLYPAD_WEATHER';
  const VARS = { state: ['CAMERA STATE', 'Enum'], type: ['CAMERA VIEW TYPE AND INDEX:0', 'Enum'], index: ['CAMERA VIEW TYPE AND INDEX:1', 'Number'] };
  const { PICTURE, parse, viewName, known } = flypadCameras;
  const { KEPT, PRESETS, picture, weatherName: nameOf } = flypadWeather;
  const OLD = T`Der Simulator läuft noch mit der alten Erweiterung. Beende ihn und starte ihn neu.`;
  const PROBLEMS = {
    camera: {
      missing: T`Ließ sich im A32NX nicht einbauen`, away: T`Geht erst, wenn du im Flugzeug sitzt`, replaced: T`Du hast inzwischen einen anderen Blick gewählt`,
      unknown: T`Der Simulator kennt diesen Blick noch nicht, starte ihn neu`, refused: T`Der Simulator hat nicht umgeschaltet`,
    },
    weather: { silent: T`Der Simulator antwortet nicht auf Wetterbefehle`, live: T`Das Live-Wetter ließ sich nicht abschalten`, replaced: T`Du hast inzwischen ein anderes Wetter gewählt` },
  };
  const screen = (x, y, w, h) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="2" fill="#5b9bd5"/><path d="M${x} ${y + h * 0.6}h${w}v${h * 0.4 - 2}q0 2-2 2h-${w - 4}q-2 0-2-2z" fill="#4d7048"/><rect x="${x}" y="${y}" width="${w}" height="${h}" rx="2" fill="none" stroke="#a9b6cc" stroke-width="2.5"/><path d="M${x + w / 2} ${y + h + 1}v7m-9 0h18" stroke="#a9b6cc" stroke-width="2.5" fill="none"/>`;
  const pane = (x, y, body) => `<rect x="${x}" y="${y}" width="38" height="38" rx="3" fill="#0a0e15" stroke="#7b8798" stroke-width="1.5"/><g transform="translate(${x} ${y})" fill="none" stroke-width="2">${body}</g>`;
  const MONITORS = `<svg viewBox="0 0 210 90" preserveAspectRatio="xMidYMid slice" aria-hidden="true">${screen(14, 26, 46, 30)}${screen(68, 20, 74, 36)}${screen(150, 26, 46, 30)}</svg>`;
  const WINDOWS = `<svg viewBox="0 0 210 90" preserveAspectRatio="xMidYMid slice" aria-hidden="true">${pane(38, 26, '<path d="M4 4h30v15H4z" fill="#5b9bd5"/><path d="M4 19h30v15H4z" fill="#8a5a33"/><path d="M11 19h16" stroke="#ffe27a"/>')}${pane(86, 26, '<path d="M7 30a13 13 0 0 1 24 0" stroke="#a9b6cc"/><path d="M19 31V10" stroke="#7be0a3"/><path d="M15 32h8" stroke="#ffe27a"/>')}${pane(134, 26, '<path d="M9 24a7 7 0 0 1 9-9M23 24a7 7 0 0 1 9-9" stroke="#7be0a3"/><path d="M7 31h24" stroke="#a9b6cc"/>')}</svg>`;

  const TABLET = `<svg viewBox="0 0 210 90" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><rect x="62" y="22" width="60" height="44" rx="5" fill="#0a0e15" stroke="#a9b6cc" stroke-width="2.5"/><path d="M68 28h48v14H68z" fill="#5b9bd5"/><path d="M68 42h48v18H68z" fill="#8a5a33"/><path d="M80 42h24" stroke="#ffe27a" stroke-width="2"/><rect x="132" y="28" width="22" height="38" rx="4" fill="#0a0e15" stroke="#a9b6cc" stroke-width="2.5"/><path d="M137 36h12M137 42h12M137 48h8" stroke="#7be0a3" stroke-width="2"/></svg>`;
  const KINDS = { tablet: T`Tablet`, phone: T`Handy`, pc: T`PC` };
  const pageName = (d) => { const v = VIEWS[d.View.split('-')[0]]; return `${KINDS[d.Kind]}: ${v ? v.label : ''}`; };
  const $ = (id) => document.getElementById(id);
  const sim = {};
  let saved = null; // from the PC
  let run = null; // how the last start went
  let weather = null;
  let first;
  let ids = [];
  let online = false;
  let hidden = false;
  let socket = null;
  let tapped = false;
  let busy = false;
  let answer = null; // what the PC said last
  let asked = 0;

  const parts = {};
  for (const [id, name] of [['camera', T`Ansicht`], ['weather', T`Wetter`], ['monitors', T`Monitore`], ['windows', T`Fenster am PC`], ['pages', T`Tablet und Handy`]]) {
    const box = document.createElement('div');
    box.className = 'part';
    box.dataset.id = id;
    box.innerHTML = '<div class="pic"></div><label class="switch"><b></b><input type="checkbox" role="switch"></label><div class="value"></div><p class="state"></p>';
    box.querySelector('b').textContent = name;
    box.querySelector('input').onchange = (e) => ask({ Do: 'set', Part: id, On: e.target.checked });
    $('parts').append(box);
    parts[id] = { box, pic: box.querySelector('.pic'), input: box.querySelector('input'), value: box.querySelector('.value'), state: box.querySelector('.state') };
  }
  function draw(part, svg) {
    if (part.svg === svg) return;
    part.svg = svg;
    part.pic.innerHTML = svg;
  }

  function currentCamera() {
    if (sim.state !== 2 || first === undefined) return null;
    if (sim.type === 1) return 'cockpit';
    return sim.type === 2 && first >= 0 ? ids[sim.index - first] || null : null;
  }
  const currentWeather = () => (weather && /^(ok|ramp)$/.test(weather.state) && weather.wish && weather.wish.plan) || null;
  const weatherName = (w) => (w.live ? T`Live-Wetter` : nameOf(w));
  // The PC may write numbers and the order of the fields differently.
  const same = (a, b) => !!a && !!b && [...new Set([...Object.keys(a), ...Object.keys(b)])].every((k) => a[k] === b[k] || (!a[k] && !b[k]) || JSON.stringify(a[k]) === JSON.stringify(b[k]));

  function weatherPicture(w) {
    const p = w && PRESETS.find((x) => x.id === w.id);
    return picture(p || PRESETS[1], p ? Math.max(0, KEPT.indexOf(w.level)) : 1);
  }

  // What the card says below its name: text and kind.
  function outcome(id) {
    if (tapped || !run || run.state === 'idle' || !online) return null;
    const r = run[id];
    if (!r) return null;
    if (r === 'busy') return [T`Stelle ein …`, ''];
    if (r === 'ok') {
      if (id === 'weather' && run.nose) return [T`Eingestellt. Der Wind richtet sich nach der Flugzeugnase, weil im FMS noch keine Bahn steht. Tippe später noch einmal.`, 'ok'];
      return [T`Eingestellt`, 'ok'];
    }
    if (r === 'ramp') return [T`Der Wind ändert sich über eine Minute`, 'ok'];
    return [PROBLEMS[id][r] || T`Der Simulator hat das Wetter nicht angenommen`, r === 'replaced' ? '' : 'bad'];
  }

  function card(id, value, svg, on, usable, state) {
    const p = parts[id];
    draw(p, svg);
    p.value.textContent = value;
    p.input.checked = on && usable;
    p.input.disabled = !usable || busy;
    p.box.classList.toggle('off', !on || !usable);
    const [text, kind] = on && usable ? state || ['', ''] : usable ? [T`Bleibt, wie es ist`, ''] : state;
    p.state.textContent = text;
    p.state.className = `state ${kind}`;
  }

  function render() {
    if (!saved) { hint(); return; }
    const { On } = saved;
    if (saved.Camera) [saved.Camera] = known([saved.Camera]);
    const { card: view, part, seat } = parse(saved.Camera);
    parts.camera.box.classList.toggle('mid', seat === 'mid');
    parts.camera.box.classList.toggle('flip', part === 'right');
    const active = saved.Lineups.find((l) => l.Name === saved.Active);
    const look = active && active.HasLook && (active.Look || T`Ansicht gespeichert`); // the text is missing in another language
    card('camera', look && On.camera ? look : saved.Camera ? viewName(saved.Camera) : T`Noch nichts gespeichert`, `<svg viewBox="0 0 210 90" preserveAspectRatio="xMidYMid slice" aria-hidden="true">${PICTURE[view] || PICTURE.cockpit}</svg>`,
      On.camera, !!(saved.Camera || look), saved.Camera || look ? outcome('camera') : [T`Wähle sie unter „Blick“ und tippe unten auf „Speichern“.`, '']);
    card('weather', saved.Weather ? weatherName(saved.Weather) : T`Noch nichts gespeichert`, weatherPicture(saved.Weather),
      On.weather, !!saved.Weather, saved.Weather ? outcome('weather') : [T`Stell es auf der Seite „Wetter“ ein und tippe unten auf „Speichern“.`, '']);
    const ready = saved.Monitors === 'ok';
    card('monitors', saved.Monitors ? (saved.Setup === 'Cockpitfenster' ? '' : said(saved.Setup)) : T`Noch nicht eingerichtet`, MONITORS, On.monitors, !!saved.Monitors,
      !saved.Monitors ? [T`Richte sie unter „Einrichten“, „Monitore“ ein.`, ''] : ready ? [T`Im Simulator eingerichtet`, 'ok']
        : saved.Running ? [T`Passt nicht mehr. Beende den Simulator und tippe dann hier auf den großen Knopf.`, 'bad'] : [T`Wird vor dem Start des Simulators eingerichtet`, '']);
    card('windows', saved.Windows ? `${saved.Windows} ${saved.Windows === 1 ? T`Ansicht` : T`Ansichten`}` : T`Noch keine Fenster`, WINDOWS, On.windows, saved.Windows > 0,
      saved.Windows ? [T`Geschlossene gehen wieder auf`, ''] : [T`Leg sie am PC in den Einstellungen von HomePit an.`, '']);

    const pages = active ? active.Devices || [] : [];
    card('pages', pages.length ? pages.map(pageName).join(', ') : T`Noch nichts gespeichert`, TABLET, On.pages, pages.length > 0,
      pages.length ? [T`Jedes Gerät öffnet wieder seine Seite`, ''] : [T`Öffne auf jedem Gerät die Seite, die dort stehen soll, und tippe hier unten auf „Speichern“.`, '']);
    drawLineups(active);

    const plan = (saved.Camera && On.camera) || (saved.Weather && On.weather);
    const prepare = !online && !saved.Running && saved.Monitors === 'missing' && On.monitors;
    const windows = saved.Windows > 0 && On.windows;
    const working = busy || tapped || (online && run && run.state === 'busy');
    $('go').disabled = working || !(prepare || active || (online && (plan || windows)));
    $('goText').textContent = working ? T`Moment …` : prepare ? T`Monitore vorbereiten` : active ? T`„${active.Name}“ anwenden` : T`Jetzt anwenden`;
    $('auto').checked = saved.Auto;
    $('auto').disabled = busy;

    const camera = online ? currentCamera() : null;
    const w = online ? currentWeather() : null;
    nameSays();
    $('renew').hidden = !active;
    $('renew').disabled = busy;
    $('renew').textContent = active ? T`„${active.Name}“ mit dem jetzigen Stand überschreiben` : '';
    $('undo').hidden = !saved.Undo;
    $('undo').disabled = busy;
    const now = [camera && (saved.Look || viewName(camera)), w && weatherName(w)].filter(Boolean).join(' · ');
    const devices = (saved.Devices || []).filter((d) => d.ID !== device || d.Kind !== 'pc').map(pageName).join(', ');
    $('nowText').textContent = [now ? T`Jetzt: ${now}` : T`Blick und Wetter lassen sich merken, sobald du im Flugzeug sitzt.`, devices && T`Offen: ${devices}`].filter(Boolean).join(' · ');
    hint();
  }

  let drawn = '';
  let kept = ''; // the name just saved, said next to the button until the pilot types again
  function drawLineups(active) {
    $('lineups').hidden = !saved.Lineups.length;
    $('what').textContent = active ? T`Das gehört zu „${active.Name}“` : T`Das wird eingestellt`;
    const key = JSON.stringify([saved.Lineups, saved.Active, busy, tapped]);
    if (key === drawn) return;
    drawn = key;
    $('list').textContent = '';
    for (const l of saved.Lineups) {
      const box = document.createElement('div');
      const b = document.createElement('button');
      b.type = 'button';
      b.textContent = l.Name;
      b.disabled = busy || tapped;
      b.setAttribute('aria-pressed', l === active);
      b.onclick = () => go(l);
      const x = document.createElement('button');
      x.type = 'button';
      x.className = 'drop';
      x.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13M10 11v5M14 11v5"/></svg>';
      x.setAttribute('aria-label', T`${l.Name} löschen`);
      x.disabled = busy;
      x.onclick = () => ask({ Do: 'drop', Name: l.Name });
      box.append(b, x);
      $('list').append(box);
    }
  }
  function nameSays() {
    const name = $('name').value.trim().toLowerCase();
    const some = saved && saved.Lineups.length > 0;
    $('save').disabled = busy || (some && !name); // only the first one gets a name by itself
    $('over').textContent = kept ? T`„${kept}“ ist gespeichert.` : !name ? (some ? T`Gib einen neuen Namen ein, dann kommt eine weitere dazu.` : '') : saved && saved.Lineups.some((l) => l.Name.toLowerCase() === name) ? T`Ersetzt den alten Stand unter diesem Namen.` : '';
  }
  $('name').oninput = () => { kept = ''; nameSays(); };
  $('undo').onclick = () => ask({ Do: 'undo', Device: device });

  function fade() { // good news makes room for the state again
    const old = answer;
    if (old && !old.bad) setTimeout(() => { if (answer === old) { answer = null; render(); } }, 8000);
  }

  function hint() {
    let text = '';
    let bad = false;
    const nothing = saved && !saved.Camera && !saved.Weather;
    if (socket && socket.readyState > 1) text = T`Keine Verbindung zum PC. Läuft HomePit dort noch?`;
    else if (answer && answer.text) { text = answer.text; bad = answer.bad; }
    else if (!online) {
      text = saved && saved.Auto && !nothing ? T`Lade einen Flug. Sobald du im Cockpit sitzt, stellt sich alles von selbst ein.` : T`Warte auf den Simulator. Lade einen Flug mit dem FlyByWire A32NX.`;
      if (saved && !saved.Running && saved.Monitors === 'ok') text = T`Die Monitore sind bereit. ${text}`;
    }
    else if (nothing) text = T`Stell Blick und Wetter so ein, wie du sie magst, und tippe unten auf „Speichern“.`;
    else if (tapped || (run && run.state === 'busy')) text = T`Stelle alles ein …`;
    else if (run && run.state === 'done') {
      bad = ['camera', 'weather'].some((k) => run[k] && !/^(ok|ramp|replaced)$/.test(run[k]));
      text = bad ? T`Nicht alles hat geklappt. Was fehlt, steht unten.` : run.auto ? T`Neuer Flug: Dein Cockpit ist eingerichtet.` : T`Dein Cockpit ist eingerichtet.`;
    }
    else text = T`Alles bereit.`;
    if ($('hint').textContent !== text) $('hint').textContent = text;
    $('hint').classList.toggle('bad', bad);
  }

  async function ask(body) {
    const mine = ++asked;
    if (body) { busy = true; answer = null; render(); }
    let next = null;
    try {
      const r = await fetch('/start', body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      if (r.ok) next = await r.json();
    } catch { /* shown below */ }
    if (mine !== asked) return next;
    busy = false;
    if (next) saved = next;
    if (body) answer = next ? { text: said(next.Say), bad: next.Bad } : { text: T`Keine Verbindung zum PC. Läuft HomePit dort noch?`, bad: true };
    render();
    // Good news go after a while, then the line says again how things are.
    fade();
    return next;
  }

  $('auto').onchange = (e) => ask({ Do: 'set', Part: 'auto', On: e.target.checked });
  $('keep').onsubmit = (e) => {
    e.preventDefault();
    $('name').blur();
    keep($('name').value.trim() || T`Mein Cockpit`);
  };
  function keep(name) {
    ask({ Do: 'save', Name: name, Device: device, Camera: currentCamera() || '', Weather: currentWeather() }).then((next) => {
      if (!next || next.Bad) return;
      kept = name;
      $('name').value = '';
      render();
    });
  }
  $('renew').onclick = () => keep(saved.Active);
  const device = localStorage.getItem('homepit-device') || '';
  $('go').onclick = () => go(saved.Lineups.find((l) => l.Name === saved.Active));
  async function go(lineup) {
    kept = '';
    if (lineup) saved = { ...saved, Camera: lineup.Camera, Weather: lineup.Weather };
    const waits = online && ((saved.Camera && saved.On.camera) || (saved.Weather && saved.On.weather));
    const before = run;
    tapped = !!waits;
    const next = await ask({ Do: 'go', Name: lineup ? lineup.Name : '', Device: device });
    // The page around this one opens the view that belongs to this device.
    if (lineup && next && !next.Bad && window.parent !== window) window.parent.postMessage({ lineup: { all: next, now: lineup } }, location.origin);
    if (lineup && next && !next.Bad && !online) { answer = { text: next.Auto ? T`„${lineup.Name}“ ist gewählt. Blick und Wetter kommen, sobald du einen Flug geladen hast.` : T`„${lineup.Name}“ ist gewählt. Tippe noch einmal darauf, sobald du im Cockpit sitzt, dann kommen Blick und Wetter.` }; fade(); render(); }
    if (!waits) return;
    if (!next || next.Bad) { tapped = false; render(); return; }
    // The simulator answers at once. An extension from before this page never does.
    setTimeout(() => {
      if (!tapped) return;
      tapped = false;
      if (run === before) answer = { text: OLD, bad: true };
      render();
    }, 4000);
  }

  // ---------- connection ----------
  const send = (m) => socket && socket.readyState === 1 && socket.send(JSON.stringify(m));
  const status = (text) => window.parent !== window && window.parent.postMessage({ flypad: text }, location.origin);
  const byId = new Map(Object.entries(VARS).map(([key, [n, u]]) => [`S|${n}|${u}`, key]));
  const rest = () => send({ t: 'rest', on: hidden });
  function lost() {
    online = tapped = false;
    first = undefined;
    run = weather = null;
    for (const key of Object.keys(sim)) delete sim[key];
  }
  function connect() {
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(socket);
    socket.onopen = () => {
      if (hidden) rest();
      send({ t: 'sub', v: Object.values(VARS).map(([n, u]) => ({ id: `S|${n}|${u}`, k: 'S', n, u })) });
      for (const e of [START, CAMERA, WEATHER]) send({ t: 'gd', e });
      ask();
    };
    socket.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.t === 'v') for (const [id, v] of m.v) { if (byId.has(id)) sim[byId.get(id)] = v; }
      else if (m.t === 'gd') {
        // An extension from before 0.36 never ends a run with nothing to do.
        if (m.e === START && m.d.state === 'busy' && m.d.camera !== 'busy' && m.d.weather !== 'busy') m.d.state = 'done';
        if (m.e === START) { if (answer && !answer.bad && m.d.state !== 'idle' && JSON.stringify(m.d) !== JSON.stringify(run)) answer = null; run = m.d; if (run.state !== 'idle') tapped = false; }
        if (m.e === CAMERA) { first = m.d.first; ids = known(m.d.ids); }
        if (m.e === WEATHER) weather = m.d;
      } else if (m.t === 'sim') {
        if (m.on) online = true;
        else lost();
        status('online'); // the page itself says when it waits for the simulator
        ask();
      }
      render();
    };
    socket.onclose = () => {
      lost();
      status('disconnected');
      render();
      setTimeout(connect, 2000);
    };
  }
  addEventListener('message', (e) => {
    if (e.origin !== location.origin || !e.data || !('hidden' in e.data)) return;
    hidden = e.data.hidden;
    rest();
    if (!hidden) ask();
  });
  // Monitors, windows and the simulator can change without this page.
  setInterval(() => { if (!hidden && !busy && !document.hidden) ask(); }, 5000);
  connect();
  render();
})();
