/* HomePit, copilot: follows the flight, says what is next and why, and reads the checklists. It only reads values, never sets them.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  const now = () => performance.now() / 1000;

  // --- Settings -------------------------------------------------------------------------------------------------------
  const settings = { voice: true, headset: false, explain: true, list: 'en' };
  try { Object.assign(settings, JSON.parse(localStorage.getItem('flypad-copilot'))); } catch { /* first start */ }
  const save = () => localStorage.setItem('flypad-copilot', JSON.stringify(settings));

  // --- Values from the simulator --------------------------------------------------------------------------------------
  const raw = {}; // everything by variable name, for the conditions in the aircraft's checklist file
  const v = {};
  const shortNames = new Map(Object.entries(FLOW.vars).map(([key, [n, u]]) => [`S|${n}|${u}`, key]));
  let socket;
  let online = false;
  let lists = [];

  function subscribe() {
    const own = Object.values(FLOW.vars);
    const extra = lists.flatMap((l) => l.items.flatMap((i) => (i.condition || []).map((c) => [c.varName, 'Number'])));
    const v_ = [...own, ...extra].map(([n, u]) => ({ id: `S|${n}|${u}`, k: 'S', n, u }));
    if (socket && socket.readyState === 1) socket.send(JSON.stringify({ t: 'sub', v: v_ }));
  }
  function report(state) {
    online = state === 'online';
    document.body.classList.toggle('waiting', !online);
    if (window.parent !== window) window.parent.postMessage({ flypad: state }, location.origin);
  }
  let lostAt = -Infinity; // since when the PC does not answer. A short gap must not cost the pilot what is done already.
  let flight = ''; // its number, see sim/agent.js
  function pause() {
    for (const o of [raw, v]) for (const k of Object.keys(o)) delete o[k];
    stopList();
  }
  // The values of the new flight are there already, only what belonged to the old one goes.
  function forget() {
    newFlight();
    state.id = 'prep';
    state.said = null;
  }
  function connect() {
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(socket);
    socket.onopen = subscribe;
    socket.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.t === 'v') {
        for (const [id, value] of m.v) {
          const key = shortNames.get(id);
          const number = value === null ? undefined : Number(value);
          if (key) v[key] = FLOW.arinc.includes(key) ? FLOW.word(number) : number;
          else raw[id.split('|')[1]] = number;
        }
      } else if (m.t === 'sim') {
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

  // --- Voice ----------------------------------------------------------------------------------------------------------
  const synth = window.speechSynthesis;
  const RANK = { call: 3, alert: 2, check: 1, step: 0 };
  let unlocked = false; // browsers stay silent until the first tap on the page
  let queue = [];
  let speaking = null;

  function pick(lang) {
    const all = synth ? synth.getVoices().filter((o) => o.lang.toLowerCase().startsWith(lang)) : [];
    return all.find((o) => o.localService && o.default) || all.find((o) => o.localService) || all[0] || null;
  }
  // Speaks and resolves when finished: true, or false if something more urgent took over.
  function say(text, kind = 'step', lang = LANG) {
    if (!text) return Promise.resolve(true);
    if (!settings.voice || !unlocked) return wait(kind === 'check' ? 700 : 0).then(() => true);
    return new Promise((done) => {
      const rank = RANK[kind];
      // Newer steps replace older ones, urgent things push everything less urgent aside.
      queue = queue.filter((q) => {
        const keep = q.rank > rank || (q.rank === rank && kind !== 'step');
        if (!keep) q.done(false);
        return keep;
      });
      queue.push({ text: VOICE.speakable(text, lang), rank, lang, done });
      if (speaking && speaking.rank < rank) hush();
      next();
    });
  }
  function hush() {
    const s = speaking;
    speaking = null;
    clearTimeout(s && s.timer);
    if (s && s.stop) s.stop();
    else if (synth) synth.cancel();
    if (s) s.done(false);
  }
  function next() {
    if (speaking || !queue.length) return;
    const job = queue.shift();
    speaking = job;
    const end = () => {
      if (speaking !== job) return;
      speaking = null;
      clearTimeout(job.timer);
      job.done(true);
      next();
    };
    // The recorded voice first. Whatever it has no recording for, such as changing numbers in German, is left to the device.
    const device = () => {
      if (speaking !== job) return;
      job.stop = null;
      clearTimeout(job.timer);
      if (!synth) {
        job.timer = setTimeout(end, 700);
        return;
      }
      const u = new SpeechSynthesisUtterance(job.text);
      u.lang = job.lang === LANG ? LOCALE : 'en-GB';
      u.voice = pick(job.lang);
      u.rate = job.rank === RANK.call ? 1.15 : 1.05;
      u.onend = end;
      u.onerror = end;
      job.utterance = u; // some browsers drop an utterance nobody holds on to and never report its end
      job.timer = setTimeout(end, 4000 + job.text.length * 120);
      synth.speak(u);
    };
    if (!VOICE.has(job.text, job.lang)) return device();
    job.timer = setTimeout(end, 5000 + job.text.length * 250);
    job.stop = VOICE.play(job.text, job.lang, settings.headset, end, device);
  }
  function silence() {
    for (const q of queue.splice(0)) q.done(true);
    if (speaking) hush();
  }

  // --- The flight -----------------------------------------------------------------------------------------------------
  const state = { id: 'prep', flown: false, ticked: new Set(), read: new Set(), past: new Set(), said: null, since: 0, changed: 0 };
  let shown = null; // a phase the pilot looks at instead of the current one
  let open = null; // the step whose explanation is unfolded

  function newFlight() {
    for (const s of [state.ticked, state.read, state.past, modesTold]) s.clear();
    state.flown = state.abort = false;
  }
  const phase = () => FLOW.phase(state.id);
  const key = (p, item) => `${p.id}.${item.id}`;
  function status(p, item) {
    if (state.ticked.has(key(p, item))) return 'done';
    if (item.na && item.na(v)) return 'na';
    if (item.ok && item.ok(v)) return 'done';
    if (item.due && !item.due(v)) return 'later';
    return 'open';
  }
  const openItems = (p, withOptional) => p.items.filter((i) => (withOptional || !i.opt) && status(p, i) === 'open');
  const listOf = (p) => p.list && lists.find((l) => l.name === p.list);
  const complete = (id) => {
    const p = FLOW.phase(id);
    return !openItems(p).length && p.items.every((i) => status(p, i) !== 'later') && (!listOf(p) || state.read.has(p.list));
  };
  // Required steps first come first, optional ones only when nothing else is open.
  const nextItem = (p) => openItems(p)[0] || openItems(p, true)[0];

  function enter(id) {
    const order = FLOW.phases.map((p) => p.id);
    if (id === 'prep') newFlight();
    if (id === 'takeoff' || id === 'goaround') stopList(); // nobody reads on now, and it would keep the steps silent
    state.past.add(state.id);
    state.id = id;
    state.past.delete(id);
    // After a go-around the approach starts from the beginning.
    for (const p of FLOW.phases.slice(order.indexOf(id))) {
      state.read.delete(p.list);
      state.past.delete(p.id);
      for (const i of p.items) state.ticked.delete(key(p, i));
    }
    state.changed = now();
    state.said = null;
    shown = null;
    open = null;
    said = '';
    const p = phase();
    say(settings.explain ? p.intro : p.short || `${p.name}.`, 'step');
    state.introUntil = now() + 1.5;
  }

  const stepText = (item) => `${item.do}.${item.hint && item.hint(v) ? ` ${item.hint(v)}` : ''}`;
  function announce(t) {
    if (running || v.fwc === 4 || v.fwc === 8 || t < (state.introUntil || 0) || (speaking && speaking.rank === 0) || queue.length) return;
    const p = phase();
    const item = nextItem(p);
    const list = listOf(p);
    const what = item ? item.id : list && !state.read.has(p.list) ? 'list' : 'none';
    if (what !== state.pending) {
      state.pending = what;
      state.since = t;
    }
    // Several switches often move at once. Wait until the hands rest.
    if (what === state.said || t - state.since < 1.2) return;
    state.said = what;
    if (item) say(`${item.do}.${settings.explain && !p.quick ? ` ${item.why}` : ''}`);
    else if (what === 'list') say(T`Alles erledigt. Bereit für die Checkliste ${FLOW.listNames[p.list] || p.list}.`);
  }

  // Reminders and calls
  const active = new Map();
  const fired = new Map();
  let previous = null;
  // The program on the PC speaks the calls itself unless the pilot turned that off. Then this page must not say them too.
  let pcCalls = false;
  const askPc = () => fetch('/callouts').then((r) => r.json()).then((m) => { pcCalls = m.on; settings.headset = m.headset; }).catch(() => {});
  askPc();
  setInterval(askPc, 15000);
  function supervise(t) {
    for (const w of FLOW.watch) {
      if (!w.test(v)) active.delete(w.id);
      else {
        const a = active.get(w.id) || { since: t };
        active.set(w.id, a);
        if (!a.told && t - a.since >= w.hold) {
          a.told = true;
          say(w.say, 'alert');
        }
      }
    }
    const state_ = FLOW.calls.map((c) => !!c.test(v));
    if (previous) {
      state_.forEach((on, i) => {
        if (!on || previous[i] || t - (fired.get(i) ?? -99) < 60) return;
        fired.set(i, t);
        if (!pcCalls) say(FLOW.calls[i][german() ? 'de' : 'en'], 'call', german() ? LANG : 'en');
      });
    }
    previous = state_;
  }

  // Autopilot modes: explained once per flight, in quiet phases only.
  const modesTold = new Set();
  let modeSince = 0;
  let modeKey = '';
  const modes = () => (v.gnd || v.gnd === undefined ? [] : [FLOW.vertical[v.vert], FLOW.lateral[v.lat]].filter(Boolean));
  function explainModes(t) {
    const list = modes();
    const k = list.map((m) => m[0]).join();
    if (k !== modeKey) {
      modeKey = k;
      modeSince = t;
    }
    if (!settings.explain || v.fwc !== 6 || phase().quick || t - modeSince < 2 || speaking || queue.length || running) return;
    const m = list.find((o) => o[1] && !modesTold.has(o[0]) && !o[0].includes('*'));
    if (!m) return;
    modesTold.add(m[0]);
    say(T`Oben auf dem PFD steht jetzt ${m[0]}. ${m[1]}`);
  }

  // Warnings of the aircraft
  let warnings = { level: '', titles: [] };
  let untold = []; // [{ title, t }]
  let telling = 0;
  const explainWarning = (title) => FLOW.warnings.find(([p]) => p.test(title));
  watchAlerts((a) => {
    const t = now();
    for (const title of a.titles) if (!warnings.titles.includes(title)) untold.push({ title, t });
    untold = untold.filter((o) => a.titles.includes(o.title) && t - o.t < 2);
    warnings = a;
    render();
    if (untold.length && !telling) telling = setTimeout(tellWarning, 300);
  });
  // The line and the light of a warning arrive one after the other, in either order.
  function tellWarning() {
    telling = 0;
    if (!untold.length || !online || !(warnings.isNew || warnings.level === 'red') || (v.gnd && !v.e1 && !v.e2 && warnings.level !== 'red')) return;
    const { title } = untold[0];
    untold = [];
    const known = explainWarning(title);
    const busy = v.fwc >= 3 && v.fwc !== 6 && v.fwc < 9;
    if (known) say(T`Achtung: ${known[1]}.${busy || !settings.explain ? '' : ` ${known[2]}`}`, 'alert');
    else say(T`Achtung, neue Meldung auf dem E/WD: ${title}.`, 'alert');
  }

  // --- Checklists -----------------------------------------------------------------------------------------------------
  let running = null; // { list, index, results: [text], status: 'reading' | 'confirm' | 'wrong', message, answer }

  const COMPARE = { NE: (a, b) => a !== b, LT: (a, b) => a < b, LE: (a, b) => a <= b, EQ: (a, b) => a === b, GE: (a, b) => a >= b, GT: (a, b) => a > b };
  const entryOf = (item) => (FLOW.entries.find(([p]) => p.test(item.item)) || [null, {}])[1];
  function check(item, list) {
    const e = entryOf(item);
    if (e.ok) return e.ok(v, list.name);
    if (!item.condition || !item.condition.length) return undefined;
    return item.condition.every((c) => (COMPARE[c.comp || 'EQ'] || (() => false))(raw[c.varName], c.result));
  }
  const german = () => settings.list === 'de' && LANG !== 'en'; // or whatever language the pages have
  const question = (item) => (german() && entryOf(item).de) || item.item;
  function answer(item) {
    const e = entryOf(item);
    const live = e.value && e.value(v);
    if (live) return live;
    const blank = /_|AS RQRD/.test(item.result);
    if (german()) return e.deResult || (blank ? T`geprüft` : FLOW.results[item.result] || item.result);
    return blank ? 'CHECKED' : item.result;
  }
  async function readList(list) {
    stopList();
    silence();
    const run = { list, index: 0, results: [], status: 'reading' };
    running = run;
    shown = null;
    render();
    const lang = german() ? LANG : 'en';
    const alive = () => running === run;
    // A warning may cut in. Then the same line is read again.
    const speak = async (text, l = lang) => {
      while (alive() && !(await say(text, 'check', l))) await wait(300);
    };
    await speak(german() ? T`Checkliste ${FLOW.listNames[list.name] || list.name}.` : `${list.name.replace(/[<>]/g, '')} checklist.`);
    for (; alive() && run.index < list.items.length; run.index++) {
      const item = list.items[run.index];
      if (item.type === 'LINE' || item.type === 'SUBLISTHEADER') continue;
      run.status = 'reading';
      render();
      await speak(question(item));
      if (!alive()) return;
      let ok = check(item, list);
      if (ok === false) {
        const bad = entryOf(item).bad;
        run.message = typeof bad === 'function' ? bad(v, list.name) : bad || T`Das stimmt noch nicht.`;
        run.status = 'wrong';
        render();
        speak(run.message, LANG);
        run.answer = false;
        while (alive() && !run.answer && check(item, list) === false) await wait(200);
        ok = !run.answer || null;
      } else if (ok === undefined) {
        run.status = 'confirm';
        run.answer = false;
        render();
        while (alive() && !run.answer) await wait(100);
      }
      if (!alive()) return;
      run.results[run.index] = ok === null ? (german() ? T`übersprungen` : 'SKIPPED') : answer(item);
      run.status = 'reading';
      render();
      await speak(run.results[run.index]);
    }
    if (!alive()) return;
    state.read.add(list.name);
    await speak(german() ? T`Checkliste vollständig.` : `${list.name.replace(/[<>]/g, '')} checklist complete.`);
    if (alive()) running = null;
    render();
  }
  function stopList() {
    running = null;
    queue = queue.filter((q) => (q.rank === RANK.check ? (q.done(true), false) : true));
    if (speaking && speaking.rank === RANK.check) hush();
  }

  // The list comes from the installed aircraft. It is JSON5, which is plain JavaScript notation.
  async function loadLists() {
    const res = await fetch('/VFS/config/a32nx/a320-251n/checklists.json5');
    if (!res.ok) throw new Error(`checklists.json5: ${res.status}`);
    lists = new Function(`return (${await res.text()}\n)`)().checklists;
    subscribe();
  }

  // --- Page -----------------------------------------------------------------------------------------------------------
  const painted = {};
  function paint(id, html) {
    if (painted[id] === html) return false;
    painted[id] = html;
    $(id).innerHTML = html;
    return true;
  }
  const button = (action, label, cls = '') => `<button type="button" data-do="${action}" class="${cls}">${esc(label)}</button>`;
  const MARK = { done: '✓', open: '○', later: '·', na: '' };

  function phasesHtml() {
    return FLOW.phases.filter((p) => !['goaround', 'abort'].includes(p.id) || state.id === p.id || state.past.has(p.id))
      .map((p) => `<button type="button" data-do="show:${p.id}" class="${p.id === state.id ? 'current' : state.past.has(p.id) ? 'past' : ''}" aria-current="${p.id === (shown || state.id)}">${esc(p.name)}</button>`).join('');
  }
  function alertsHtml() {
    const out = [];
    if (warnings.titles.length) {
      const known = warnings.titles.map((title) => explainWarning(title)).filter((w, i, all) => w && all.indexOf(w) === i).slice(0, 2);
      out.push(`<div class="${warnings.level}"><strong>${esc(warnings.titles.slice(0, 3).join(' · '))}</strong>${known.map((w) => `<p>${esc(w[2])}</p>`).join('')}</div>`);
    }
    for (const w of FLOW.watch) if (active.get(w.id)?.told) out.push(`<div class="amber"><strong>${esc(w.say)}</strong></div>`);
    return out.join('');
  }
  function runningHtml() {
    const { list, index, status: s, message } = running;
    const item = list.items[index];
    if (!item) return '';
    const texts = { reading: T`Einen Moment, ich prüfe.`, confirm: T`Antwort: ${answer(item)}`, wrong: message };
    return `<h1>${esc(german() ? FLOW.listNames[list.name] || list.name : list.name)}</h1>
      <div class="big ${s === 'wrong' ? 'wrong' : ''}"><h2>${esc(question(item))}</h2><p class="response">${esc(running.results[index] || texts[s])}</p>
      <div class="actions">${s === 'confirm' ? button('answer', T`Bestätigen`, 'main') : ''}${s === 'wrong' ? button('answer', T`Trotzdem weiter`) : ''}${button('stop', T`Abbrechen`)}</div></div>`;
  }
  function runningRows() {
    return `<ul>${running.list.items.map((item, i) => {
      if (item.type === 'LINE') return '';
      const cls = i < running.index || running.results[i] ? 'done' : i === running.index ? 'now' : 'later';
      return `<li class="${cls}"><div><span class="mark">${cls === 'done' ? '✓' : '○'}</span><span class="text">${esc(question(item))}</span><span class="value">${esc(running.results[i] || '')}</span></div></li>`;
    }).join('')}</ul>`;
  }
  function nowHtml(p) {
    const current = p.id === state.id;
    const list = listOf(p);
    const item = current && nextItem(p);
    const title = `<h1>${esc(p.name)}</h1><p class="intro">${esc(p.intro)}</p>${current && p.id === 'secure' ? `<div class="actions" style="margin:0 0 20px">${button('again', T`Stattdessen nächsten Flug vorbereiten`)}</div>` : ''}`;
    if (!current) return `${title}<div class="actions" style="margin:0 0 20px">${button('follow', T`Zurück zum aktuellen Abschnitt`, 'main')}${list ? button('list', T`Checkliste lesen`) : ''}</div>`;
    if (item) {
      const hint = item.hint && item.hint(v);
      const value = item.value && item.value(v);
      return `${title}<div class="big"><h2>${esc(item.do)}</h2>${item.where ? `<p class="where">${esc(item.where)}</p>` : ''}${value ? `<p>${esc(value)}</p>` : ''}${hint ? `<p class="hint">${esc(hint)}</p>` : ''}
        <p>${esc(item.why)}</p><div class="actions">${item.ok ? button('tick', T`Überspringen`) : button('tick', T`Erledigt`, 'main')}${button('repeat', T`Noch mal sagen`)}</div></div>`;
    }
    if (list && !state.read.has(p.list)) {
      return `${title}<div class="big good"><h2>${T`Alles erledigt, bereit für die Checkliste`}</h2><p>${T`Ich lese vor und prüfe selbst, was das Flugzeug mir zeigt. Den Rest bestätigst du.`}</p>
        <div class="actions">${button('list', T`Checkliste lesen`, 'main')}${button('skiplist', T`Ohne Checkliste weiter`)}</div></div>`;
    }
    const later = p.items.some((i) => status(p, i) === 'later');
    return `${title}<div class="big good"><h2>${later ? T`Gerade ist nichts zu tun` : T`Alles erledigt`}</h2><p>${later ? T`Ich melde mich, sobald der nächste Schritt dran ist.` : T`Ich melde mich beim nächsten Flugabschnitt.`}</p></div>`;
  }
  function stepsHtml(p) {
    const current = p.id === state.id;
    const focus = current && nextItem(p);
    const list = modes();
    const rows = p.items.map((i) => {
      const s = current ? status(p, i) : state.past.has(p.id) ? 'done' : 'later';
      if (s === 'na') return '';
      const value = current && i.value && i.value(v);
      return `<li class="${s} ${focus === i ? 'now' : ''}"><button type="button" data-do="why:${i.id}" aria-expanded="${open === i.id}"><span class="mark">${MARK[s]}</span><span class="text">${esc(i.do)}${i.opt ? ` (${T`freiwillig`})` : ''}</span><span class="value">${esc(value || '')}</span>${open === i.id ? `<span class="why">${i.where ? `${esc(i.where)}. ` : ''}${esc(i.why)}</span>` : ''}</button></li>`;
    }).join('');
    return `<ul>${rows}</ul>${current && list.length ? `<p class="intro" style="margin-top:20px">${list.map((m) => `<strong>${esc(m[0])}</strong> ${esc(m[1])}`).join('<br>')}</p>` : ''}`;
  }
  function toolsHtml() {
    const voice = !settings.voice ? T`Stimme: aus` : unlocked ? T`Stimme: an` : T`Stimme einschalten`;
    return button('voice', voice, !settings.voice || !unlocked ? 'off' : '')
      + button('headset', settings.headset ? T`Stimmklang: wie im Headset` : T`Stimmklang: klar`)
      + button('status', T`Was passiert gerade?`)
      + button('explain', settings.explain ? T`Erklärungen: an` : T`Erklärungen: aus`)
      + (LANG === 'en' ? '' : button('lang', german() ? T`Checklisten-Sprache: Deutsch` : T`Checklisten-Sprache: Englisch`));
  }
  let said = '';
  function render() {
    const p = shown ? FLOW.phase(shown) : phase();
    if (paint('phases', phasesHtml())) {
      const el = document.querySelector('#phases [aria-current=true]');
      if (el) el.scrollIntoView({ block: 'nearest', inline: 'center' });
    }
    paint('alerts', alertsHtml() + (said ? `<div style="background:#1b2434">${said}</div>` : ''));
    const lost = lostAt > -Infinity; // without values every step would look undone
    paint('now', running ? runningHtml() : lost ? `<p class="intro">${T`Ich habe gerade keine Daten vom Simulator.`}</p>` : nowHtml(p));
    paint('steps', running ? runningRows() : lost ? '' : stepsHtml(p));
    paint('tools', toolsHtml());
  }

  const actions = {
    show: (id) => { shown = id === state.id ? null : id; open = null; document.querySelector('main').scrollTop = 0; },
    follow: () => { shown = null; },
    again: () => { state.flown = false; state.next = true; enter('prep'); },
    why: (id) => {
      open = open === id ? null : id;
      const item = (shown ? FLOW.phase(shown) : phase()).items.find((i) => i.id === id);
      if (open) say(`${item.do}. ${item.why}`);
    },
    tick: () => { const i = nextItem(phase()); if (i) state.ticked.add(key(phase(), i)); },
    repeat: () => { const i = nextItem(phase()); if (i) say(`${stepText(i)} ${i.why}`); },
    list: () => { const l = listOf(shown ? FLOW.phase(shown) : phase()); if (l) readList(l); },
    skiplist: () => state.read.add(phase().list),
    answer: () => { if (running) running.answer = true; },
    stop: () => stopList(),
    voice: (_, wasUnlocked) => {
      if (!wasUnlocked && settings.voice) say(T`Ich bin bereit.`);
      else {
        settings.voice = !settings.voice;
        if (settings.voice) say(T`Ich bin wieder da.`);
        else silence();
        save();
      }
    },
    status: () => {
      const text = online ? FLOW.summary(v) : [T`Ich habe gerade keine Daten vom Simulator.`];
      said = said ? '' : text.map(esc).join(' ');
      if (said) say(text.join(' '));
      clearTimeout(actions.timer);
      actions.timer = setTimeout(() => { said = ''; render(); }, 20000);
    },
    headset: () => {
      settings.headset = !settings.headset;
      fetch('/callouts', { method: 'POST', body: new URLSearchParams({ headset: settings.headset ? '1' : '0' }) }).catch(() => {}); // the calls from the PC follow
      save();
      if (settings.voice) say(FLOW.calls.find((c) => c.en === 'Rotate')[german() ? 'de' : 'en'], 'call', german() ? LANG : 'en');
    },
    explain: () => { settings.explain = !settings.explain; save(); },
    lang: () => { settings.list = german() ? 'en' : 'de'; save(); },
  };
  document.addEventListener('click', (e) => {
    const wasUnlocked = unlocked;
    if (!unlocked) {
      unlocked = true;
      state.said = null;
      VOICE.unlock(FLOW.calls.flatMap((c) => [[c.en, 'en'], [c.de, LANG]]));
      if (synth) synth.speak(new SpeechSynthesisUtterance('')); // Safari only allows later speech after one inside a tap
    }
    const b = e.target.closest('[data-do]');
    if (b) {
      const [name, arg] = b.dataset.do.split(':');
      actions[name](arg, wasUnlocked);
    }
    render();
  });

  setInterval(() => {
    if (online && v.fwc !== undefined && v.gnd !== undefined) {
      const t = now();
      const id = FLOW.detect(v, state, complete);
      // Short flickers between two phases must not trigger a speech. Take-off cannot wait.
      if (id === state.id) state.wanted = null;
      else if (state.wanted !== id) Object.assign(state, { wanted: id, wantedSince: t });
      if (id !== state.id && !(running && v.gnd && id !== 'takeoff') && (id === 'takeoff' || t - state.wantedSince > 0.8)) enter(id);
      supervise(t);
      announce(t);
      explainModes(t);
    }
    render();
  }, 100);
  render();
  connect();
  loadLists().catch((e) => console.error(e));
})();
