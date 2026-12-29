/* HomePit, failures page. The work is done by sim/failures.js inside the cockpit flyPad.
 * SPDX-License-Identifier: GPL-3.0 */
(() => {
  'use strict';
  const COMMAND = 'FLYPAD_REMOTE_FAILURE_CMD';
  const STATE = 'FLYPAD_REMOTE_FAILURE_STATE';
  const EXTRA = {
    'engine:1': T`Triebwerk 1 ausgefallen`, 'engine:2': T`Triebwerk 2 ausgefallen`,
    'fire:ENG1': T`Feuer Triebwerk 1`, 'fire:ENG2': T`Feuer Triebwerk 2`, 'fire:APU': T`Feuer APU`, 'fire:CARGO': T`Rauch im Frachtraum`,
    'bird:1': T`Vogelschlag Triebwerk 1`, 'bird:2': T`Vogelschlag Triebwerk 2`, 'bird:both': T`Vogelschlag in beide Triebwerke`,
  };
  const SCENARIOS = [
    [T`Triebwerk 1 fällt aus`, T`Kein Schub, ENG MASTER bleibt auf ON`, ['engine:1']],
    [T`Triebwerk 2 fällt aus`, T`Kein Schub, ENG MASTER bleibt auf ON`, ['engine:2']],
    [T`Beide Triebwerke fallen aus`, T`Segelflug`, ['engine:1', 'engine:2']],
    [T`Vogelschlag Triebwerk 1`, T`Knall, Ausfall, vielleicht mehr`, ['bird:1']],
    [T`Vogelschlag Triebwerk 2`, T`Knall, Ausfall, vielleicht mehr`, ['bird:2']],
    [T`Vogelschlag in beide Triebwerke`, T`Kurz nacheinander kein Schub mehr`, ['bird:both']],
    [T`Feuer Triebwerk 1`, T`Löschen mit AGENT am Overhead`, ['fire:ENG1']],
    [T`Feuer Triebwerk 2`, T`Löschen mit AGENT am Overhead`, ['fire:ENG2']],
    [T`Feuer APU`, T`Löschen mit AGENT am Overhead`, ['fire:APU']],
    [T`Rauch im Frachtraum`, T`Löschen mit DISCH am Overhead`, ['fire:CARGO']],
    [T`Schneller Druckverlust`, T`Notabstieg`, ['fbw:21019']],
    [T`Beide Generatoren fallen aus`, T`Notstrom, wenn die APU aus ist`, ['fbw:24020', 'fbw:24021']],
    [T`Hydraulik Grün leckt`, T`Behälter läuft leer`, ['fbw:29000']],
    [T`Hydraulik Grün und Gelb lecken`, T`Nur Blau bleibt`, ['fbw:29000', 'fbw:29002']],
    [T`ELAC 1 und 2 fallen aus`, T`Alternate Law`, ['fbw:27000', 'fbw:27001']],
    [T`Bugfahrwerk klemmt`, T`Fährt nicht aus oder ein`, ['fbw:32020']],
    [T`PFD vom Captain fällt aus`, T`Weiter mit dem Reserve-Instrument oder dem PFD vom Copiloten`, ['fbw:31000']],
  ];
  const DRILLS = {
    surprise: [T`Überraschung`, T`Eine der Übungen, du erfährst nicht welche`],
    v1cut: [T`Triebwerksausfall kurz nach V1`, T`Startet 3 Knoten nach V1`],
    abort: [T`Startabbruch`, T`Triebwerksausfall 20 Knoten vor V1`],
    fire: [T`Triebwerksfeuer nach dem Abheben`, T`Startet 500 Fuß über Grund`],
    power: [T`Notstrom im Steigflug`, T`Beide Generatoren fallen in 3000 Fuß über Grund aus`],
    decompression: [T`Druckverlust im Reiseflug`, T`Irgendwann im Geradeausflug über FL200`],
    dual: [T`Beide Triebwerke aus im Reiseflug`, T`Irgendwann im Geradeausflug über FL200`],
    hydraulics: [T`Hydraulikverlust im Sinkflug`, T`Grün und Gelb lecken ab 8000 Fuß über Grund`],
    gear: [T`Bugfahrwerk klemmt im Anflug`, T`Startet 5000 Fuß über Grund`],
    birdtakeoff: [T`Vogelschlag nach dem Abheben`, T`Ein Triebwerk, 300 Fuß über Grund`],
    birdboth: [T`Vogelschlag wie am Hudson`, T`Beide Triebwerke, 2800 Fuß über Grund`],
    birdapproach: [T`Vogelschlag im Anflug`, T`Ein Triebwerk, 1000 Fuß über Grund`],
  };
  const NEEDS = { surprise: ['fbw:21019'], power: ['fbw:24020', 'fbw:24021'], decompression: ['fbw:21019'], hydraulics: ['fbw:29000', 'fbw:29002'], gear: ['fbw:32020'] };
  const ATA = { 21: T`Klima und Kabinendruck`, 22: T`Autoflight`, 24: T`Elektrik`, 26: T`Feuer`, 27: T`Flugsteuerung`, 28: T`Treibstoff`, 29: T`Hydraulik`, 31: T`Anzeigen`, 32: T`Fahrwerk und Bremsen`, 34: T`Navigation` };
  const KINDS = {
    time: { unit: T`Minuten`, value: 5, min: 1, max: 120, factor: 60, text: (v) => T`${v} Min. nach dem Vormerken` },
    random: { unit: T`Minuten Zeitfenster`, value: 20, min: 1, max: 120, factor: 60, text: (v) => T`irgendwann innerhalb von ${v} Min.` },
    speed: { unit: T`Knoten`, value: 140, min: 30, max: 400, factor: 1, text: (v) => T`beim Beschleunigen über ${v} Knoten` },
    up: { unit: T`Fuß über Grund`, value: 1500, min: 10, max: 41000, factor: 1, text: (v) => T`im Steigflug über ${v} Fuß über Grund` },
    down: { unit: T`Fuß über Grund`, value: 1500, min: 10, max: 41000, factor: 1, text: (v) => T`im Sinkflug unter ${v} Fuß über Grund` },
  };

  const $ = (id) => document.getElementById(id);
  const picked = new Set();
  let ws = null;
  let online = false;
  let state = null;
  let waiting = 0;

  const names = () => new Map((state && state.list ? state.list : []).map(([, id, name]) => [`fbw:${id}`, name]));
  const possible = (action) => action in EXTRA || names().has(action);
  // German where a scenario is exactly this one failure, otherwise the aircraft's own name.
  const single = new Map(SCENARIOS.filter((x) => x[2].length === 1).map((x) => [x[2][0], x[0]]));
  const label = (action) => EXTRA[action] || single.get(action) || names().get(action) || action;
  const send = (m) => ws && ws.readyState === 1 && ws.send(JSON.stringify(m));
  const command = (m) => send({ t: 'trig', l: 'JS_LISTENER_SIMVARS', e: COMMAND, a: [JSON.stringify(m)] });
  const status = (text) => window.parent !== window && window.parent.postMessage({ flypad: text }, location.origin);

  function el(tag, text, props) {
    const e = Object.assign(document.createElement(tag), props);
    if (text) e.textContent = text;
    return e;
  }

  // Asks until the cockpit flyPad answers. It is not there yet while a flight is loading.
  function ask() {
    clearTimeout(waiting);
    if (!online || state) return;
    command({ c: 'state' });
    waiting = setTimeout(() => { hint(T`Das flyPad im Cockpit antwortet nicht. Starte HomePit vor dem Simulator und lade dann einen Flug.`); ask(); }, 3000);
  }

  const hint = (text) => { $('hint').textContent = text; };

  function item(title, note, actions, key) {
    const b = el('button', title, { type: 'button', className: 'item' });
    if (note) b.append(el('small', note));
    b.setAttribute('aria-pressed', actions.every((a) => picked.has(a)));
    b.dataset.key = key;
    const on = actions.every((a) => state.active.includes(a));
    b.classList.toggle('on', on);
    const off = actions.some((a) => (a === 'bird:both' ? state.stopped.length > 0 : /^(engine|bird):/.test(a) && state.stopped.includes(a.split(':')[1])));
    b.disabled = on || off;
    if (off && !on) b.lastChild.textContent = T`Triebwerk läuft nicht`;
    if (on) {
      if (note) b.lastChild.textContent = T`Aktiv`;
      else b.append(el('small', T`Aktiv`));
    }
    b.onclick = () => {
      const all = actions.every((a) => picked.has(a));
      actions.forEach((a) => (all ? picked.delete(a) : picked.add(a)));
      render();
    };
    return b;
  }

  function row(text, note, action, run) {
    const li = el('li');
    const words = el('span', text);
    if (note) words.append(el('small', note));
    const b = el('button', action, { type: 'button', onclick: run });
    b.setAttribute('aria-label', `${action}: ${text}`);
    li.append(words, b);
    return li;
  }

  function render() {
    const focus = document.activeElement && document.activeElement.dataset.key;
    const ready = online && state;
    for (const a of picked) if (!ready || state.active.includes(a) || !possible(a)) picked.delete(a);
    $('drills').textContent = $('scenarios').textContent = $('systems').textContent = $('active').textContent = $('armed').textContent = '';
    $('now').hidden = !ready || !(state.active.length || state.armed.length || state.restarting.length || state.byHand.length);
    $('now').classList.toggle('waiting', !!ready && !state.active.length);
    if (ready) {
      $('now').querySelector('h2').textContent = state.active.length ? T`Gerade aktiv` : state.armed.length ? T`Vorgemerkt` : T`Wird behoben`;
      for (const a of state.active) $('active').append(row(label(a), '', a.startsWith('engine') ? T`Wieder anlassen` : T`Beheben`, () => command({ c: 'stop', actions: [a] })));
      for (const id of state.restarting) $('active').append(el('li', T`Triebwerk ${id} startet neu`));
      for (const id of state.byHand) {
        const text = el('span', T`Triebwerk ${id} von Hand starten`);
        text.append(el('small', T`Der Ausfall ist behoben. Stell ENG MODE auf IGN/START, dann ENG MASTER auf OFF und wieder auf ON. Am Boden braucht es dazu APU BLEED.`));
        const li = el('li');
        li.append(text);
        $('active').append(li);
      }
      for (const a of state.armed) {
        const cancel = () => command({ c: 'disarm', id: a.id });
        if (a.drill) {
          const v1 = (a.drill === 'v1cut' || a.drill === 'abort') && !state.v1;
          $('armed').append(row(T`Übung: ${DRILLS[a.drill][0]}`, v1 ? T`Trag noch V1 im MCDU ein, sonst startet die Übung nicht` : DRILLS[a.drill][1], T`Abbrechen`, cancel));
          continue;
        }
        const k = KINDS[a.kind];
        $('armed').append(row(a.actions.map(label).join(', '), k.text(a.value / k.factor), T`Abbrechen`, cancel));
      }
      for (const [drill, [title, note]] of Object.entries(DRILLS)) {
        if (!(NEEDS[drill] || []).every(possible)) continue;
        const planned = state.armed.find((a) => a.drill === drill);
        const b = el('button', title, { type: 'button', className: planned ? 'item planned' : 'item' });
        b.dataset.key = drill;
        b.setAttribute('aria-pressed', !!planned);
        b.append(el('small', planned ? T`Vorgemerkt, zum Abbrechen antippen` : note));
        b.onclick = () => command(planned ? { c: 'disarm', id: planned.id } : { c: 'drill', drill });
        $('drills').append(b);
      }
      for (const [title, note, actions] of SCENARIOS) if (actions.every(possible)) $('scenarios').append(item(title, note, actions, title));
      const query = $('search').value.trim().toLowerCase();
      const groups = new Map();
      for (const [ata, id, name] of state.list || []) {
        const chapter = ATA[ata] || T`Kapitel ${ata}`;
        if (query && !`${name} ${chapter}`.toLowerCase().includes(query)) continue;
        if (!groups.has(chapter)) groups.set(chapter, el('div', '', { className: 'grid' }));
        groups.get(chapter).append(item(name, '', [`fbw:${id}`], id));
      }
      for (const [chapter, grid] of groups) $('systems').append(el('h3', chapter), grid);
      if (query && !groups.size) $('systems').append(el('p', T`Kein System gefunden.`));
      hint(state.list ? '' : T`Die Liste der einzelnen Systeme ist in dieser A32NX-Version nicht lesbar. Triebwerke und Feuer gehen trotzdem.`);
    }
    if (focus) document.querySelector(`[data-key="${CSS.escape(focus)}"]`)?.focus({ preventScroll: true });
    bottom();
  }

  function bottom() {
    const n = picked.size;
    const broken = online && state ? state.active : [];
    $('fix').hidden = n > 0 || !broken.length;
    $('count').textContent = n === 0 ? (broken.length === 1 ? T`Gerade aktiv: ${label(broken[0])}` : broken.length ? T`${broken.length} Ausfälle gerade aktiv` : T`Nichts ausgewählt`) : n === 1 ? label([...picked][0]) : T`${n} Ausfälle ausgewählt`;
    $('go').disabled = n === 0;
    $('go').textContent = $('when').value === 'now' ? T`Auslösen` : T`Vormerken`;
  }

  $('when').onchange = () => {
    const k = KINDS[$('when').value];
    $('amount').hidden = !k;
    if (k) {
      Object.assign($('value'), { min: k.min, max: k.max, value: k.value, required: true });
      $('unit').textContent = k.unit;
    }
    $('value').disabled = !k;
    bottom();
  };
  $('value').disabled = true;
  $('fire').onsubmit = (e) => {
    e.preventDefault();
    const kind = $('when').value;
    const actions = [...picked];
    if (!actions.length) return;
    command(kind === 'now' ? { c: 'start', actions } : { c: 'arm', actions, kind, value: $('value').valueAsNumber * KINDS[kind].factor });
    picked.clear();
    render();
  };
  $('reset').onclick = $('fix').onclick = () => command({ c: 'reset' });
  $('search').oninput = () => render();

  function connect() {
    ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(ws);
    ws.onopen = () => send({ t: 'on', l: '', e: STATE });
    ws.onmessage = (event) => {
      const m = JSON.parse(event.data);
      if (m.t === 'sim') {
        online = m.on;
        state = null;
        status(online ? 'online' : 'offline');
        hint(online ? T`Lese den Zustand aus dem Cockpit …` : T`Warte auf den Simulator. Lade einen Flug mit dem FlyByWire A32NX.`);
        render();
        ask();
      } else if (m.t === 'ev' && m.e === STATE) {
        state = JSON.parse(m.a[0]);
        clearTimeout(waiting);
        render();
      }
    };
    ws.onclose = () => {
      online = false;
      state = null;
      status('disconnected');
      hint(T`Keine Verbindung zum PC. Läuft HomePit dort noch?`);
      render();
      setTimeout(connect, 2000);
    };
  }
  render();
  connect();
})();
