/* HomePit, view page: what the simulator's own window shows. sim/agent.js switches the camera.
 * SPDX-License-Identifier: GPL-3.0 */
(() => {
  'use strict';
  const CAMERA = 'FLYPAD_CAMERA';
  const VARS = { state: ['CAMERA STATE', 'Enum'], type: ['CAMERA VIEW TYPE AND INDEX:0', 'Enum'], index: ['CAMERA VIEW TYPE AND INDEX:1', 'Number'], zoom: ['COCKPIT CAMERA ZOOM', 'Percentage'] };
  const { PICTURE: picture, AHEAD, CABIN, SEATS, FORMATS, SIDES, parse, nameOf, known } = flypadCameras;
  const ERRORS = {
    missing: 'Die Sicht ohne Cockpit ließ sich im A32NX nicht einbauen. Der Grund steht auf dem PC in protokoll.txt.',
    old: 'Der Simulator läuft noch mit der alten Erweiterung. Starte ihn einmal neu.',
    busy: 'Das geht erst, wenn du im Flugzeug sitzt.',
    refused: 'Der Simulator hat nicht umgeschaltet. Starte ihn einmal neu und versuch es dann noch einmal.',
  };
  const $ = (id) => document.getElementById(id);
  const sim = {};
  let socket = null;
  let online = false;
  let first; // place of our cameras among the instrument views
  let hidden = false;
  let calls = 0;
  let waiting = null; // the card tapped last, until the simulator answers
  let timer = null;
  let problem = '';
  let lens; // the zoom that is written in our cameras for several monitors
  let ids = []; // our cameras in the order of their places
  // The monitor's shape and the side of the cabin that the cards stand for.
  let format = localStorage.getItem('flypad-remote-format');
  if (!FORMATS.some((f) => f[0] === format)) format = 'wide';
  let side = 'left';
  let seat = localStorage.getItem('flypad-remote-seat') === 'mid' ? 'mid' : 'capt';

  // "glassmid-wide" is the view through the window from the middle, for a widescreen.
  const camera = (card) => {
    if (!AHEAD.some((c) => c.id === card)) return `${card}-${side}`;
    return card + (seat === 'mid' ? 'mid' : '') + (card === 'cockpit' && format !== 'multi' ? '' : `-${format}`);
  };
  function current() {
    if (sim.state !== 2 || first === undefined) return null;
    if (sim.type === 1) return 'cockpit';
    return sim.type === 2 && first >= 0 ? ids[sim.index - first] || null : null;
  }

  // For the management of the monitors.
  window.flypadView = () => ({ view: online ? current() : null, zoom: sim.zoom, lens });

  // The camera may have been chosen on another device. The two switches follow it.
  function follow() {
    const { part, seat: from } = parse(current());
    if (from && from !== 'fo') seat = from;
    if (FORMATS.some((f) => f[0] === part)) format = part;
    if (SIDES.some((f) => f[0] === part)) side = part;
  }

  function render() {
    document.querySelector('.link').classList.toggle('now', format === 'multi');
    const lit = waiting || current();
    for (const b of document.querySelectorAll('.card')) {
      b.disabled = !online;
      b.setAttribute('aria-pressed', online && lit === camera(b.dataset.id));
      const c = AHEAD.find((x) => x.id === b.dataset.id);
      if (c && c.mid) b.querySelector('small').textContent = seat === 'mid' ? c.mid : c.note;
    }
    for (const [box, value] of [['seat', seat], ['format', format], ['side', side]]) for (const b of $(box).children) b.setAttribute('aria-pressed', b.dataset.id === value);
    $('cabin').classList.toggle('flip', side === 'right');
    $('ahead').classList.toggle('mid', seat === 'mid');
    const now = current();
    let text = '';
    if (socket && socket.readyState > 1) text = 'Keine Verbindung zum PC. Läuft HomePit dort noch?';
    else if (!online) text = 'Warte auf den Simulator. Lade einen Flug mit dem FlyByWire A32NX.';
    else if (waiting) text = 'Schalte um …';
    else if (problem) text = problem;
    else text = now ? `Gerade: ${nameOf(now)}` : 'Gerade: eine andere Kamera';
    if ($('hint').textContent !== text) $('hint').textContent = text;
    $('hint').classList.toggle('bad', !!problem && online && !waiting);
  }

  const send = (m) => socket && socket.readyState === 1 && socket.send(JSON.stringify(m));
  function answer(error) {
    clearTimeout(timer);
    waiting = null;
    problem = error ? ERRORS[error] || (/^(not allowed|unknown)/.test(error) ? ERRORS.old : ERRORS.refused) : '';
    render();
  }
  function pick(id) {
    waiting = id;
    problem = '';
    send({ t: 'call', id: ++calls, n: CAMERA, a: [id] });
    clearTimeout(timer);
    timer = setTimeout(() => answer('refused'), 6000);
    render();
  }

  for (const [box, cards] of [['ahead', AHEAD], ['cabin', CABIN]]) for (const c of cards) {
    const b = Object.assign(document.createElement('button'), { type: 'button', className: 'card', innerHTML: `<svg viewBox="0 0 210 90" preserveAspectRatio="xMidYMid slice" aria-hidden="true">${picture[c.id]}</svg>`, onclick: () => pick(camera(c.id)) });
    const text = Object.assign(document.createElement('span'), { textContent: c.name });
    text.append(Object.assign(document.createElement('small'), { textContent: c.note }));
    b.append(text);
    b.dataset.id = c.id;
    $(box).append(b);
  }

  // A switch also changes the picture when one of its own views is showing.
  function switches(box, items, affects, set) {
    for (const [id, name] of items) {
      const b = Object.assign(document.createElement('button'), { type: 'button', textContent: name });
      b.dataset.id = id;
      b.onclick = () => {
        const now = waiting || current();
        const { card } = parse(now);
        set(id);
        const next = now && camera(card);
        if (now && affects.some((c) => c.id === card) && next !== now) pick(next);
        else render();
      };
      $(box).append(b);
    }
  }
  switches('seat', SEATS, AHEAD, (id) => { seat = id; localStorage.setItem('flypad-remote-seat', id); });
  switches('format', FORMATS, AHEAD, (id) => { format = id; localStorage.setItem('flypad-remote-format', id); });
  switches('side', SIDES, CABIN, (id) => { side = id; });

  // ---------- connection ----------
  const status = (text) => window.parent !== window && window.parent.postMessage({ flypad: text }, location.origin);
  const byId = new Map(Object.entries(VARS).map(([key, [n, u]]) => [`S|${n}|${u}`, key]));
  const rest = () => send({ t: 'rest', on: hidden });
  function lost() {
    clearTimeout(timer);
    online = false;
    first = undefined;
    waiting = null;
    problem = '';
    for (const key of Object.keys(sim)) delete sim[key];
  }
  function connect() {
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(socket);
    socket.onopen = () => {
      if (hidden) rest();
      send({ t: 'sub', v: Object.values(VARS).map(([n, u]) => ({ id: `S|${n}|${u}`, k: 'S', n, u })) });
      send({ t: 'gd', e: CAMERA });
    };
    socket.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.t === 'v') {
        for (const [id, v] of m.v) if (byId.has(id)) sim[byId.get(id)] = v;
        if (!waiting) follow();
      }
      else if (m.t === 'gd' && m.e === CAMERA) {
        first = m.d.first;
        ids = known(m.d.ids);
        lens = m.d.lens;
        follow();
      }
      else if (m.t === 'r') { if (m.id === calls && waiting) answer(m.ok ? '' : String(m.v)); }
      else if (m.t === 'sim') {
        if (m.on) online = true;
        else lost();
        status('online'); // the page itself says when it waits for the simulator, and the monitors need it closed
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
  });
  connect();
  render();
})();
