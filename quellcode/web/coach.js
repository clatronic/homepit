/* HomePit, flight instructor: takes a question by voice or keyboard, adds the flight data and speaks the answer. It never moves a switch.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
(() => {
  const $ = (id) => document.getElementById(id);
  const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text) e.textContent = text; return e; };
  const now = () => Date.now() / 1000;
  const me = Math.random().toString(36).slice(2, 12);
  const post = (path, body) => fetch(`/coach/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  const store = { voice: true, ear: false };
  try { Object.assign(store, JSON.parse(localStorage.getItem('flypad-coach'))); } catch { /* first start */ }
  const save = () => localStorage.setItem('flypad-coach', JSON.stringify(store));

  // --- Flight data ----------------------------------------------------------------------------------------------------
  const v = {};
  const topics = {};
  const names = new Map(Object.entries(COACH.vars).map(([key, [n, u]]) => [`S|${n}|${u}`, key]));
  const crew = { id: 'prep', flown: false };
  let online = false;
  let warnings = [];
  let events = []; // { t, text }
  let samples = []; // { t, text }
  let before = {};
  let socket;

  function report(state) {
    online = state === 'online';
    if (window.parent !== window) window.parent.postMessage({ flypad: state }, location.origin);
  }
  let lostAt = -Infinity; // as in copilot.js
  let flight = ''; // its number, see sim/agent.js
  function pause() {
    for (const o of [v, topics, before]) for (const k of Object.keys(o)) delete o[k];
    since = 0;
  }
  // The values of the new flight are there already, only what belonged to the old one goes.
  function forget() {
    events = [];
    samples = [];
    warnings = [];
    Object.assign(crew, { id: 'prep', flown: false });
  }
  function connect() {
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(socket);
    socket.onopen = () => {
      socket.send(JSON.stringify({ t: 'sub', v: [...names.keys()].map((id) => ({ id, k: 'S', n: id.split('|')[1], u: id.split('|')[2] })) }));
      for (const e of ['A32NX_EFIS_L_SYMBOLS', 'FLYPAD_ROUTE']) socket.send(JSON.stringify({ t: 'gd', e }));
    };
    socket.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.t === 'v') {
        for (const [id, value] of m.v) {
          const key = names.get(id);
          if (!key) continue;
          const number = value === null ? undefined : Number(value);
          v[key] = COACH.arinc.includes(key) ? COACH.word(number) : number;
        }
        remember();
      } else if (m.t === 'gd') topics[m.e] = m.d;
      // The aircraft only hands out its whole route when somebody asks, once per flight. The map does the same.
      else if (m.t === 'ready') socket.send(JSON.stringify({ t: 'call', id: 1, n: 'FLYPAD_ROUTE', a: [] }));
      else if (m.t === 'sim') {
        if (!m.on) {
          if (online) lostAt = now();
          pause();
        } else {
          // Another flight has another number. An extension from before 0.36 has none, there only the time can tell.
          const gap = now() - lostAt;
          if (m.flight && flight ? m.flight !== flight : gap > 600 && gap < Infinity) forget();
          flight = m.flight || '';
          lostAt = -Infinity;
        }
        report(m.on ? 'online' : 'offline');
      }
    };
    socket.onclose = () => {
      if (online) lostAt = now();
      pause();
      report('disconnected');
      setTimeout(connect, 2000);
    };
  }

  // Runs with the incoming values, not with a timer, because browsers slow down timers of pages in the background.
  let looked = 0;
  let since = 0;
  function remember(force) {
    const t = now();
    if ((t - looked < 0.5 && !force) || v.gnd === undefined) return;
    looked = t;
    if (!since) since = t;
    for (const [name, value] of COACH.watched(v)) {
      if (value === undefined) continue;
      const last = before[name];
      if (last && last.value === value) continue;
      before[name] = { value };
      if (!last || t - since < 3) continue; // the first values trickle in one by one
      // A turning knob passes many values. Only where it came from and where it stopped matters.
      const recent = events[events.length - 1];
      if (recent && recent.name === name && t - recent.t < 5) Object.assign(recent, { t, to: value });
      else events.push({ t, name, from: last.value, to: value });
    }
    if (COACH.altitude(v) !== undefined && v.cas !== undefined && (!samples.length || t - samples[samples.length - 1].t >= 20)) samples.push({ t, text: COACH.sample(v) });
    events = events.filter((e) => t - e.t < 600 && e.from !== e.to).slice(-20);
    samples = samples.filter((s) => t - s.t < 125);
  }
  watchAlerts((a) => {
    if (!a.online) return; // they are not gone, only unknown
    const t = now();
    for (const title of a.titles) if (!warnings.includes(title)) events.push({ t, name: T`Neue Meldung`, from: '', to: title });
    warnings = a.titles;
  });
  const ago = (t) => { const s = Math.round(now() - t); return s < 90 ? T`vor ${Math.max(2, s)} Sekunden` : T`vor ${Math.round(s / 60)} Minuten`; };

  function distance(a, b) {
    const r = Math.PI / 180;
    const h = Math.sin(((b.lat - a.lat) * r) / 2) ** 2 + Math.cos(a.lat * r) * Math.cos(b.lat * r) * Math.sin(((b.long - a.long) * r) / 2) ** 2;
    return 6880.13 * Math.asin(Math.min(1, Math.sqrt(h)));
  }
  function context() {
    remember(true);
    const here = { lat: v.lat_, long: v.lon_ };
    const placed = v.lat_ !== undefined && v.lon_ !== undefined;
    const top = (topics.A32NX_EFIS_L_SYMBOLS || []).find((s) => s.location && s.typePwp & 4);
    const plan = topics.FLYPAD_ROUTE;
    const legs = ((plan && plan.legs) || []).slice(Math.max(0, (plan && plan.active) || 0)).filter((l) => l.p);
    const last = legs[legs.length - 1];
    const off = [...events].reverse().find((e) => e.name === 'Autopilot' && e.to === 'aus');
    return {
      warnings,
      tod: placed && top ? distance(here, top.location) : undefined,
      route: placed && last ? { next: legs[0].n, to: last.n, rest: distance(here, { lat: last.p[0], long: last.p[1] }) } : undefined,
      apOff: off && ago(off.t),
      log: [...events.map((e) => ({ t: e.t, text: `${ago(e.t)}: ${e.name}${e.from ? T` von ${e.from} auf` : ''} ${e.to}` })), ...samples.map((s) => ({ t: s.t, text: `${ago(s.t)}: ${s.text}` }))].sort((a, b) => a.t - b.t).map((e) => e.text),
      ...(v.fwc === undefined || v.gnd === undefined ? {} : COACH.progress(v, crew)),
    };
  }

  // --- Voice out ------------------------------------------------------------------------------------------------------
  const synth = window.speechSynthesis;
  let unlocked = false; // browsers stay silent until the first tap on the page
  let utterances = [];
  const SPOKEN = [[/OP CLB/g, 'Open Climb'], [/OP DES/g, 'Open Descent'], [/G\/S/g, 'Glideslope'], [/V\/S/g, 'Vertical Speed'], [/A\/THR/g, 'Autothrust'], [/THR/g, 'Thrust'], [/LVR/g, 'Lever'], [/\bCLB\b|\bCL\b/g, 'Climb'], [/\bDES\b/g, 'Descent'], [/T\/D/g, 'Top of Descent'], [/ALT CST/g, 'Altitude Constraint'], [/\bALT\b/g, 'Altitude'], [/\bHDG\b/g, 'Heading'], [/\bNAV\b/g, LANG === 'de' ? 'Näv' : 'Nav'], [/\bLOC\b/g, 'Localizer'], [/\bAPPR\b/g, 'Approach'], [/\bPROG\b/g, 'Prog'], [/F-PLN/g, 'Flight Plan'], [/\bSTD\b/g, 'Standard'], [/\*/g, ''],
    ...(LANG === 'ru' ? [['фт/мин', 'футов в минуту'], ['фт', 'футов'], ['уз', 'узлов'], ['NM', 'миль'], ['м', 'метров'], ['мин', 'минут'], ['с(?= назад)', 'секунд']].map(([a, b]) => [new RegExp(`(\\d) ${a}(?![\\wа-яё/])`, 'g'), `$1 ${b}`]) : [])];
  function speak(text) {
    if (!synth || !store.voice || !unlocked || !text.trim()) return;
    const u = new SpeechSynthesisUtterance(SPOKEN.reduce((s, [a, b]) => s.replace(a, b), text));
    const voices = synth.getVoices().filter((o) => o.lang.toLowerCase().startsWith(LANG));
    u.lang = LOCALE;
    u.voice = voices.find((o) => o.localService && o.default) || voices.find((o) => o.localService) || voices[0] || null;
    u.rate = 1.05;
    utterances.push(u); // some browsers drop an utterance nobody holds on to
    u.onend = u.onerror = () => { utterances = utterances.filter((o) => o !== u); };
    synth.speak(u);
  }
  function hush() {
    utterances = [];
    if (synth) synth.cancel();
  }
  document.addEventListener('click', () => {
    if (unlocked || !synth) return;
    unlocked = true;
    synth.speak(new SpeechSynthesisUtterance('')); // Safari only allows later speech after one inside a tap
    paintHead();
  }, true);

  // The answer arrives in pieces. Whole sentences are spoken at once, the rest waits.
  let pending = { id: 0, said: 0, text: '' };
  function speakSentences(done) {
    const rest = pending.text.slice(pending.said);
    const end = done ? rest.length : Math.max(0, ...[...rest.matchAll(/[\p{Ll})“”»%][.!?](?=\s)|[。！？]/gu)].map((m) => m.index + m[0].length));
    if (!end) return;
    pending.said += end;
    speak(rest.slice(0, end));
  }

  // --- Voice in -------------------------------------------------------------------------------------------------------
  const Recognition = window.SpeechRecognition || window.webkitSpeechRecognition;
  const canHear = !!Recognition && window.isSecureContext;
  const wantsEar = () => canHear && local && store.ear;
  let hearing = null; // the running recognition
  let forWhom = me;
  let ai = ''; // name of the AI, empty without one
  let ear = false; // a page on the PC is ready to listen for the other devices
  let local = false;
  let remoteUntil = 0;

  const TROUBLE = {
    'not-allowed': T`Der Browser darf das Mikrofon nicht benutzen. Erlaube es über das Symbol in der Adresszeile.`,
    'service-not-allowed': T`Dieser Browser lässt die Spracherkennung nicht zu. Nimm Chrome oder Edge.`,
    'audio-capture': T`Ich finde kein Mikrofon.`,
    network: T`Die Spracherkennung ist nicht erreichbar.`,
    'no-speech': T`Ich habe nichts gehört. Versuche es noch einmal.`,
  };
  let hintTimer;
  function hint(text, keep) {
    $('hint').textContent = text;
    clearTimeout(hintTimer);
    if (text && !keep) hintTimer = setTimeout(() => { $('hint').textContent = ''; }, 9000);
  }
  function tellHeard(state, text) {
    if (forWhom !== me) post('heard', { by: forWhom, state, text }).catch(() => {});
  }

  // Newer Chrome and Edge can recognise speech on the PC itself. Until the language is installed the maker's service does it.
  let onDevice = false;
  async function lookForLocal(install) {
    const where = { langs: [LOCALE], processLocally: true };
    try {
      const state = await Recognition.available(where);
      onDevice = state === 'available';
      if (install && state === 'downloadable') onDevice = await Recognition.install(where);
    } catch { onDevice = false; }
  }

  function listen(by) {
    if (hearing) return;
    forWhom = by;
    hush();
    const r = new Recognition();
    hearing = r;
    let text = '';
    let problem = '';
    r.lang = LOCALE;
    r.interimResults = true;
    if (onDevice) r.processLocally = true;
    r.onresult = (e) => {
      text = [...e.results].map((x) => x[0].transcript).join(' ').trim();
      hint(`„${text}“`, true);
      tellHeard('hearing', text);
    };
    r.onerror = (e) => { if (e.error !== 'aborted') problem = TROUBLE[e.error] || T`Die Spracherkennung meldet: ${e.error}`; };
    r.onend = () => {
      if (hearing !== r) return;
      hearing = null;
      paintTalk();
      if (text) {
        hint('');
        tellHeard('done', text);
        ask(text, by);
      } else {
        hint(problem || TROUBLE['no-speech']);
        tellHeard('failed', problem || TROUBLE['no-speech']);
      }
    };
    try {
      r.start();
      hint(T`Ich höre zu …`, true);
      tellHeard('hearing', '');
    } catch (e) {
      hearing = null;
      hint(T`Das Mikrofon lässt sich gerade nicht öffnen.`);
      tellHeard('failed', T`Das Mikrofon am PC lässt sich gerade nicht öffnen.`);
    }
    paintTalk();
    if (!onDevice) lookForLocal(true);
  }

  function talk() {
    hush();
    if (hearing) hearing.stop();
    else if (canHear) listen(me);
    else if (ear) {
      remoteUntil = now() + 15;
      hint(T`Sprich jetzt in das Mikrofon am PC …`, true);
      post('listen', { by: me }).catch(() => hint(T`Keine Verbindung zum PC.`));
      paintTalk();
      setTimeout(() => { if (remoteUntil && now() >= remoteUntil) remoteOver(T`Vom PC kam keine Antwort. Ist der Fluglehrer dort noch offen?`); }, 15500);
    } else {
      $('q').focus();
      hint(local ? T`Dieser Browser versteht keine Sprache. Öffne die Seite am PC in Chrome oder Edge.` : T`Tippe auf das Mikrofon deiner Tastatur und sprich. Oder nutze das Mikrofon am PC, siehe Einstellungen.`, true);
    }
  }
  function remoteOver(text) {
    remoteUntil = 0;
    hint(text || '');
    paintTalk();
  }

  async function ask(question, by = me) {
    question = question.trim();
    if (!question) return;
    // Speech recognition leaves out capitals and question marks.
    question = question[0].toUpperCase() + question.slice(1);
    if (/^(wa|wie|wo|wer|we[ns]|bin|ist|sind|soll|muss|kann|darf|hat|habe)\S*\s/i.test(question) && !/[.!?]$/.test(question)) question += '?';
    const ctx = context();
    // The last landing matters right after it, or when somebody asks for it.
    const last = await fetch('/landings/last').then((r) => (r.ok ? r.json() : null)).catch(() => null);
    if (last && (COACH.topicOf(question) === 'landing' || Date.now() - Number(last.id) < 1800000)) ctx.landing = last;
    post('ask', { by, q: question, data: v.gnd === undefined ? T`Keine Verbindung zum Simulator.` : COACH.facts(v, ctx), rules: COACH.answer(question, v, ctx) })
      .then((r) => { if (!r.ok) throw new Error(r.status); }).catch(() => hint(T`Die Frage ist nicht am PC angekommen. Läuft HomePit dort noch?`));
  }

  // --- What the instructor sees -----------------------------------------------------------------------------------------
  const make = (tag, attributes, text) => {
    const e = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const [k, x] of Object.entries(attributes)) e.setAttribute(k, x);
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const PLANE = 'M-46-1C-46-6-40-8-31-8H16C30-8 40-5 46 1 41 6 32 7 18 7H-24C-34 7-46 4-46-1ZM-44-5-53-27H-43L-27-7ZM-10 2H8L-8 13H-17ZM-47-3H-37L-46-8H-55Z';
  let drawn = '';
  function drawPanel() {
    const see = v.gnd === undefined ? null : COACH.panel(v);
    const box = $('sky');
    const [W, H] = [box.clientWidth, box.clientHeight];
    const state = JSON.stringify([see, W, H]);
    if (state === drawn) return;
    drawn = state;
    const fma = $('fma');
    fma.textContent = '';
    for (const [top, below, off] of see ? see.fma : [['–', ''], ['–', ''], ['–', ''], ['–', '']]) {
      const cell = el('div', off ? 'off' : '');
      cell.append(el('b', '', top || '–'), el('small', '', below || '\u00a0'));
      fma.append(cell);
    }
    const values = $('values');
    values.textContent = '';
    for (const [name, value, below] of see ? see.values : [[T`Tempo`, '–', ''], [T`Höhe`, '–', ''], [T`Steigen`, '–', '']]) {
      const cell = el('div');
      const dd = el('dd', '', value);
      dd.append(el('small', '', below));
      cell.append(el('dt', '', name), dd);
      values.append(cell);
    }

    box.textContent = '';
    if (!W || !H) return;
    box.setAttribute('viewBox', `0 0 ${W} ${H}`);
    const defs = make('defs', {});
    const fill = make('linearGradient', { id: 'air', x1: 0, y1: 0, x2: 0, y2: 1 });
    fill.append(make('stop', { offset: 0, 'stop-color': '#0a1a33' }), make('stop', { offset: 1, 'stop-color': '#2f6690' }));
    defs.append(fill);
    const ground = H - Math.min(46, H * 0.16);
    box.append(defs, make('rect', { width: W, height: H, fill: 'url(#air)' }));
    box.append(make('path', { d: `M0 ${ground - 16}C${W * 0.2} ${ground - 38} ${W * 0.34} ${ground - 6} ${W * 0.55} ${ground - 18}S${W * 0.86} ${ground - 34} ${W} ${ground - 12}V${H}H0Z`, fill: '#1d4a5c' }));
    box.append(make('path', { d: `M0 ${ground + 4}C${W * 0.3} ${ground - 10} ${W * 0.6} ${ground + 10} ${W} ${ground - 2}V${H}H0Z`, fill: '#12303a' }));
    if (!see || see.alt === undefined) return;
    // Heights are to scale from the ground to a little above the higher of the two.
    const span = Math.max(see.alt, see.fcu || 0, 3000) * 1.12;
    const y = (feet) => ground - (Math.max(0, feet) / span) * (ground - 34);
    const at = see.ground ? ground - 12 : Math.min(y(see.alt), ground - 26);
    if (see.fcu) {
      const line = y(see.fcu);
      const low = Math.abs(line - at) < 34 ? at + 34 : line - 9; // keep the label clear of the aircraft
      box.append(make('path', { d: `M0 ${line}H${W}`, stroke: '#58d3ff', 'stroke-width': 2, 'stroke-dasharray': '9 7' }));
      box.append(make('text', { x: W - 14, y: Math.max(20, low), 'text-anchor': 'end', fill: '#8fe2ff' }, `FCU ${see.fcuText}`));
    }
    const tilt = see.ground ? 0 : Math.max(-14, Math.min(14, -(see.vs || 0) / 160));
    const plane = make('g', { transform: `translate(${W * 0.36} ${at}) rotate(${tilt})` });
    plane.append(make('path', { d: PLANE, fill: '#f3f7fb' }), make('path', { d: 'M-46 0C-20 4 20 4 46 1 41 6 32 7 18 7H-24C-34 7-46 4-46 0Z', fill: '#a9bccd' }), make('path', { d: 'M-10 2H8L-8 13H-17Z', fill: '#7e95aa' }));
    box.append(plane);
  }
  drawPanel();
  setInterval(drawPanel, 250);
  // A hint or the keyboard takes room away. The newest answer stays in view.
  new ResizeObserver(() => { $('log').scrollTop = $('log').scrollHeight; }).observe($('log'));
  new ResizeObserver(drawPanel).observe($('sky'));

  // --- Conversation ---------------------------------------------------------------------------------------------------
  let log = [];
  let source;
  function follow() {
    if (source) source.close();
    source = new EventSource(`/coach/events${wantsEar() ? '?ear=1' : ''}`);
    source.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.t === 'hello') {
        log = m.log;
        const first = m.local !== local;
        local = m.local;
        if (first && wantsEar()) follow();
      } else if (m.t === 'status') {
        ai = m.ai;
        ear = m.ear;
      } else if (m.t === 'clear') {
        log = [];
        hush();
      } else if (m.t === 'question') {
        log.push(m.x);
        hush();
        if (m.x.by === me) remoteOver();
        pending = { id: m.x.id, said: 0, text: '' };
      } else if (m.t === 'delta') {
        const x = log.find((o) => o.id === m.id);
        if (x) x.a += m.d;
        if (pending.id === m.id) pending.text += m.d;
        if (m.by === me) speakSentences(false);
      } else if (m.t === 'answer') {
        log = log.map((o) => (o.id === m.x.id ? m.x : o));
        if (m.x.by === me && pending.id === m.x.id && !(m.x.note === 'Unterbrochen.')) {
          if (!pending.said) pending.text = answerOf(m.x);
          speakSentences(true);
        }
      } else if (m.t === 'listen') {
        if (wantsEar()) listen(m.by);
        return;
      } else if (m.t === 'heard') {
        if (m.by !== me || !remoteUntil) return;
        remoteUntil = now() + 15;
        if (m.state === 'failed') remoteOver(m.text);
        else hint(m.text ? `„${m.text}“` : T`Sprich jetzt in das Mikrofon am PC …`, true);
        return;
      }
      paint();
    };
  }

  // An answer without the AI may be a text of the PC.
  const answerOf = (x) => (x.source === 'rules' ? said(x.a) : x.a);
  function entry(x, latest) {
    const box = el('article', latest ? 'now' : 'old');
    box.append(el('p', 'q', x.q));
    const waiting = !x.source;
    box.append(el('p', `a${waiting ? ' wait' : ''}`, answerOf(x) || (waiting ? T`Ich schaue auf die Instrumente ` : '')));
    if (x.note && x.note !== x.a) box.append(el('p', 'note', said(x.note)));
    if (latest && x.source) box.append(el('p', 'source', x.source === 'ai' ? T`Antwort von ${x.ai}${x.cost ? T`, etwa ${decimal((x.cost * 100).toFixed(1))} US-Cent` : ''}` : T`Sofort-Antwort aus den Flugdaten, ohne KI`));
    return box;
  }
  function paint() {
    const main = $('log');
    main.textContent = '';
    if (!log.length) {
      const box = el('div', 'empty');
      box.append(el('strong', '', T`Frag mich, was du wissen willst.`), el('span', '', T`Ich sehe deine Instrumente und erkläre dir, was das Flugzeug gerade tut und warum. Schalter bewege ich nicht.`));
      main.append(box);
    }
    log.forEach((x, i) => main.append(entry(x, i === log.length - 1)));
    main.scrollTop = main.scrollHeight;
    paintHead();
    paintTalk();
  }
  function paintHead() {
    $('mode').textContent = ai ? T`Mit KI: ${ai}` : T`Ohne KI: häufige Fragen`;
    $('voice').textContent = !synth ? T`Kann hier nicht sprechen` : !store.voice ? T`Stimme: aus` : unlocked ? T`Stimme: an` : T`Stimme einschalten`;
    $('voice').className = synth && (!store.voice || !unlocked) ? 'off' : '';
    const key = `${ai}${ear}${local}${store.ear}`;
    if ($('settings').dataset.key !== key) {
      $('settings').dataset.key = key;
      paintSettings();
    }
  }
  function paintTalk() {
    const on = !!hearing || remoteUntil > 0;
    $('talk').classList.toggle('on', on);
    $('talk').lastElementChild.textContent = on ? T`Ich höre …` : T`Fragen`;
  }

  function paintSettings() {
    const box = $('settings');
    box.textContent = '';
    box.append(el('h2', '', T`Mikrofon`));
    if (local && canHear) {
      box.append(el('p', '', T`Handy und Tablet dürfen hier aus Sicherheitsgründen nicht selbst zuhören. Dafür kann dieser PC sein Mikrofon leihen: Du tippst am Handy auf Fragen und sprichst in dein Headset. Lass diese Seite dafür offen.`));
      const b = el('button', '', store.ear ? T`PC hört für andere Geräte zu: an` : T`PC hört für andere Geräte zu: aus`);
      b.type = 'button';
      b.onclick = async () => {
        if (!store.ear) {
          try {
            (await navigator.mediaDevices.getUserMedia({ audio: true })).getTracks().forEach((t) => t.stop());
          } catch {
            hint(TROUBLE['not-allowed']);
            return;
          }
        }
        store.ear = !store.ear;
        save();
        follow();
      };
      const row = el('p');
      row.append(b);
      box.append(row, el('p', '', T`Kann der Browser Deutsch nicht selbst erkennen, schickt er die Aufnahme dafür an seinen Hersteller, also Google oder Microsoft. Das Mikrofon ist nur nach einem Tipp auf Fragen offen.`));
    } else if (ear) box.append(el('p', '', T`Der PC hört für dieses Gerät zu. Tippe auf Fragen und sprich in das Mikrofon am PC.`));
    else box.append(el('p', '', T`Am einfachsten sprichst du über das Mikrofon deiner Bildschirmtastatur. Oder öffne am PC in Chrome oder Edge ${local ? T`diese Seite` : `http://localhost:${location.port || 8390}`}, dort „Üben“, „Fluglehrer“, „Einstellungen“, und schalte „PC hört für andere Geräte zu“ ein.`));

    box.append(el('h2', '', T`KI für freie Fragen`));
    if (!local || location.hostname !== 'localhost') {
      box.append(el('p', '', ai ? T`Es antwortet ${ai}. Ändern kannst du das am PC: Klick auf das Symbol von HomePit neben der Uhr, dann „Üben“, „Fluglehrer“, „Einstellungen“.` : T`Ohne KI beantworte ich die häufigsten Fragen sofort und kostenlos. Eine KI für freie Fragen wählst du am PC: Klick auf das Symbol von HomePit neben der Uhr, dann „Üben“, „Fluglehrer“, „Einstellungen“.`));
      return;
    }
    const area = el('div');
    box.append(area);
    paintAI(area);
  }

  // --- Choosing the AI ------------------------------------------------------------------------------------------------
  const KINDS = {
    none: { name: T`Ohne KI`, tag: T`kostenlos`, text: T`Die häufigsten Fragen beantworte ich sofort aus den Flugdaten. An eine KI geht dabei nichts.` },
    ollama: { name: 'Ollama', tag: T`eigener Rechner`, address: 'localhost', text: T`Die KI läuft auf diesem PC oder auf einem anderen Rechner in deinem Netzwerk. Auf einem anderen Rechner schaltest du sie in den Einstellungen von Ollama für das Netzwerk frei. Läuft sie auf dem Simulator-PC, teilt sie sich die Grafikkarte mit dem Simulator.` },
    own: { name: T`Eigene KI`, tag: T`freie Adresse`, address: '192.168.1.20:1234', key: T`Schlüssel, falls nötig`, text: T`Für LM Studio, llama.cpp, vLLM und jeden anderen Dienst, der die Schnittstelle von OpenAI versteht, im Netzwerk oder im Internet. Fehlt in der Adresse ein Pfad, nehme ich /v1.` },
    claude: { name: 'Claude', tag: 'Anthropic', key: 'sk-ant-…', page: 'platform.claude.com/settings/keys', text: T`Kostet pro Frage etwa ein bis zwei US-Cent aus vorab gekauftem Guthaben, meist unabhängig von einem Claude-Abo.` },
    openai: { name: 'OpenAI', tag: 'GPT', key: T`Schlüssel`, page: 'platform.openai.com/api-keys' },
    gemini: { name: 'Gemini', tag: 'Google', key: T`Schlüssel`, page: 'aistudio.google.com/apikey' },
    mistral: { name: 'Mistral', tag: T`aus Frankreich`, key: T`Schlüssel`, page: 'console.mistral.ai' },
    openrouter: { name: 'OpenRouter', tag: T`viele Modelle`, key: T`Schlüssel`, page: 'openrouter.ai/keys' },
  };
  let setup = null; // what the PC has stored, without the keys
  let chosen = '';
  async function paintAI(area) {
    if (!setup) setup = await (await post('ai', {})).json();
    const active = setup.active || 'none';
    if (!chosen) chosen = active;
    area.textContent = '';
    const tiles = el('div', 'tiles');
    tiles.setAttribute('role', 'radiogroup');
    tiles.setAttribute('aria-label', T`KI auswählen`);
    for (const [id, k] of Object.entries(KINDS)) {
      const b = el('button', id === chosen ? 'chosen' : '');
      b.type = 'button';
      b.setAttribute('role', 'radio');
      b.setAttribute('aria-checked', id === chosen);
      b.append(el('b', '', k.name), el('small', id === active ? 'active' : '', id === active ? T`aktiv` : k.tag));
      b.onclick = () => {
        chosen = id;
        paintAI(area).then(() => area.querySelector('.chosen').focus());
      };
      tiles.append(b);
    }
    area.append(tiles);

    const kind = KINDS[chosen];
    const known = setup.kinds[chosen] || {};
    const online = !!kind.page;
    const p = el('p', '', `${kind.text || T`Die Kosten richten sich nach dem Modell und stehen beim Anbieter.`}${online ? T` Jede Frage geht mit den aktuellen Flugdaten an ${kind.name === 'Gemini' ? 'Google' : kind.name}. Der Schlüssel bleibt auf diesem PC. Du bekommst ihn auf ` : ''}`);
    if (online) {
      const a = el('a', '', kind.page.split('/')[0]);
      Object.assign(a, { href: `https://${kind.page}`, target: '_blank', rel: 'noreferrer' });
      p.append(a, '.');
    }
    area.append(p);
    const error = el('p', 'error');
    error.setAttribute('role', 'alert');
    const send = async (path, body, button) => {
      error.textContent = '';
      if (button) button.disabled = true;
      try {
        const r = await post(path, body);
        if (r.ok) return await r.json();
        error.textContent = said(await r.text());
      } catch {
        error.textContent = T`Keine Verbindung zum Programm auf dem PC.`;
      } finally {
        if (button) button.disabled = false;
      }
      return null;
    };
    const use = async (body, button) => {
      const done = await send('ai', body, button);
      if (!done) return;
      setup = done;
      paintSettings(); // the status event may have drawn everything anew in the meantime
    };

    const form = el('form', 'ai');
    const field = (label, input) => {
      const l = el('label', '', label);
      l.append(input);
      form.append(l);
      return input;
    };
    const text = (values) => Object.assign(el('input'), { autocomplete: 'off', spellcheck: false }, values);
    const address = kind.address && field(T`Adresse`, text({ value: known.url || (chosen === 'ollama' ? 'localhost' : ''), placeholder: kind.address, inputMode: 'url' }));
    const key = kind.key && field(T`Schlüssel`, text({ type: 'password', placeholder: known.key ? T`gespeichert` : kind.key }));
    const entered = () => ({ provider: chosen, url: address ? address.value : '', key: key ? key.value : '' });
    if (chosen === 'none') {
      if (active !== 'none') form.append(el('button', 'main', T`KI ausschalten`));
      if (Object.values(setup.kinds).some((k) => k.key)) {
        const b = el('button', '', T`Alle Schlüssel löschen`);
        b.type = 'button';
        b.onclick = () => use({ provider: 'forget' }, b);
        form.append(b);
      }
      form.onsubmit = (e) => { e.preventDefault(); use({ provider: 'none' }, form.querySelector('.main')); };
    } else if (chosen === 'claude') {
      form.append(el('button', 'main', active === 'claude' ? T`Speichern` : T`Claude benutzen`));
      form.onsubmit = (e) => { e.preventDefault(); use(entered(), form.querySelector('.main')); };
    } else {
      // Two steps: connect, then pick one of the models that are really there.
      let model;
      const button = el('button', 'main', T`Verbinden`);
      const restart = () => { if (model) { model.parentNode.remove(); model = null; button.textContent = T`Verbinden`; } };
      for (const input of [address, key]) if (input) input.oninput = restart;
      if (known.model) {
        model = field(T`Modell`, text({ value: known.model, readOnly: true }));
        button.textContent = active === chosen ? T`Modell wechseln` : T`${kind.name} benutzen`;
        if (active !== chosen) {
          const other = el('button', '', T`Anderes Modell`);
          other.type = 'button';
          other.onclick = () => { restart(); other.remove(); form.requestSubmit(); };
          form.append(button, other);
        }
      }
      if (!button.parentNode) form.append(button);
      form.onsubmit = async (e) => {
        e.preventDefault();
        if (model && !(model.readOnly && active === chosen)) {
          use({ ...entered(), model: model.value }, button);
          return;
        }
        restart();
        button.textContent = T`Verbinde …`;
        const list = await send('models', entered(), button);
        button.textContent = T`Verbinden`;
        if (!list) return;
        if (list.models && !list.models.length) {
          error.textContent = chosen === 'ollama' ? T`Verbunden, aber dort ist noch kein Modell geladen. In Ollama lädst du eines herunter, danach hier noch einmal verbinden.` : T`Verbunden, aber dort gibt es kein passendes Modell.`;
          return;
        }
        if (list.models) {
          model = el('select');
          for (const m of list.models) model.append(Object.assign(el('option', '', m), { value: m }));
          if (list.models.includes(known.model)) model.value = known.model;
        } else model = text({ placeholder: T`Name des Modells`, value: known.model || '' });
        field(T`Modell`, model);
        button.textContent = T`${kind.name} benutzen`;
        form.append(button);
        model.focus();
      };
    }
    if (form.children.length) area.append(form);
    area.append(error);
  }

  $('gear').onclick = () => {
    const box = $('settings');
    box.hidden = !box.hidden;
    $('gear').setAttribute('aria-expanded', !box.hidden);
  };
  let wasUnlocked = false;
  $('voice').addEventListener('pointerdown', () => { wasUnlocked = unlocked; });
  $('voice').onclick = () => {
    if (store.voice && !wasUnlocked) speak(T`Ich bin bereit.`);
    else {
      store.voice = !store.voice;
      save();
      if (store.voice) speak(T`Ich bin wieder da.`);
      else hush();
    }
    wasUnlocked = true;
    paintHead();
  };
  $('talk').onclick = talk;
  $('form').onsubmit = (e) => {
    e.preventDefault();
    hint('');
    ask($('q').value);
    $('q').value = '';
  };
  for (const text of [T`Was soll ich jetzt tun?`, T`Warum sinkt er nicht?`, T`Warum steigt er nicht?`, T`Bin ich zu hoch?`, T`Was bedeutet die Anzeige oben auf dem PFD?`, T`Was passiert gerade?`, T`Wie war meine Landung?`]) {
    const b = el('button', '', text);
    b.type = 'button';
    b.onclick = () => ask(text);
    $('chips').append(b);
  }
  if (canHear) lookForLocal(false);
  paint();
  connect();
  follow();
})();
