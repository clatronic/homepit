// The buttons of the instructor must lead to an answer without the AI, in every language.
'use strict';
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const web = path.join(__dirname, '..', 'web');
const read = (f) => fs.readFileSync(path.join(web, f), 'utf8');
const buttons = { 'Was soll ich jetzt tun?': 'next', 'Warum sinkt er nicht?': 'descend', 'Warum steigt er nicht?': 'climb', 'Bin ich zu hoch?': 'profile', 'Was bedeutet die Anzeige oben auf dem PFD?': 'mode', 'Was passiert gerade?': 'status', 'Wie war meine Landung?': 'landing' };
globalThis.decimal = globalThis.grouped = String;
const T = (s, ...v) => (typeof s === 'string' ? s : s.reduce((a, b, i) => a + v[i - 1] + b));
const load = new Function('LANG', 'T', 'require', 'module', `const said = (x) => x;\n${read('coach-data.js')}\nreturn COACH;`);
const need = (f) => { globalThis.T = T; globalThis.said = (x) => x; globalThis.LANG = 'de'; return require(path.join(web, f)); };
let bad = 0;
for (const l of ['de', 'en', 'fr', 'es', 'pt', 'it', 'ru', 'zh', 'ja']) {
  const words = l === 'de' ? {} : JSON.parse(fs.readFileSync(path.join(web, '..', 'sprache', `${l}.json`), 'utf8'));
  const coach = load(l, T, need, undefined);
  for (const [q, topic] of Object.entries(buttons)) {
    const text = l === 'de' ? q : words[q];
    assert(text, `${l} ${q}`);
    const got = coach.topicOf(text);
    if (got !== topic) { bad++; console.log(l, text, 'is', got, 'instead of', topic); }
  }
  for (const [q, t] of { en: [['Why is it not ascending?', 'climb'], ['Why is it not descending?', 'descend']], es: [['¿Por qué no puede ascender?', 'climb'], ['¿Por qué no desciende?', 'descend']], pt: [['Por que ele não ascende?', 'climb'], ['Por que ele não desce?', 'descend']], it: [['Perché non ascende?', 'climb'], ['Perché non scende?', 'descend'], ['Perché non discende?', 'descend']] }[l] || []) assert.equal(coach.topicOf(q), t, q);
  for (const [q, t] of { fr: [['Pourquoi ne capture-t-il pas le plan de descente ?', 'approach'], ['Quand commence la descente ?', 'descend'], ['Pourquoi est-il si rapide ?', 'speed']],
    es: [['¿Por qué no captura la senda de planeo?', 'approach'], ['¿Cuándo empieza el descenso?', 'descend']], pt: [['Por que ele não captura a rampa de planeio?', 'approach']],
    it: [['Perché non aggancia il sentiero di discesa?', 'approach'], ['Quando inizia la discesa?', 'descend']], ru: [['Почему он поворачивает?', 'turn'], ['Почему он не захватывает глиссаду?', 'approach']],
    zh: [['为什么左转？', 'turn']], ja: [['なぜ左に曲がるのですか？', 'turn']] }[l] || []) assert.equal(coach.topicOf(q), t, q);
  if (l === 'en') for (const [q, t] of [['What should I do right now?', 'next'], ['Why does he turn right?', 'turn'], ['Is the A/THR on?', 'thrust']]) assert.equal(coach.topicOf(q), t, q);
}
assert.equal(bad, 0);

// What the lines of the E/WD are taken for.
{
  const FLOW = need('copilot-flow.js');
  const COACH = need('coach-data.js');
  const LANDING = need('landing-data.js');
  const title = (t) => (FLOW.warnings.find(([p]) => p.test(t)) || [])[1];
  for (const [t, want] of [['ELEC EMER CONFIG', 'Notstrom'], ['CONFIG PARK BRK ON', 'Startkonfiguration stimmt nicht'], ['SLATS NOT IN T.O CONFIG', 'Startkonfiguration stimmt nicht'], ['ELEC GEN 1 FAULT', 'Elektrik'],
    ['AUTO FLT A/THR OFF', 'Automatischer Schub aus'], ['AUTO FLT A/THR LIMITED', 'Automatischer Schub begrenzt'], ['AUTO FLT AP OFF', 'Autopilot aus'], ['AUTO FLT FAC 1 FAULT', 'Rechner der Flugautomatik'],
    ['BEIDE TRIEBWERKE AUS', 'Beide Triebwerke aus'], ['TRIEBWERK 2 AUS', 'Triebwerk ausgefallen'], ['ENG 1 FAIL', 'Triebwerk ausgefallen'],
    ['ENG THR LEVERS NOT SET', 'Schubhebel stehen nicht richtig'], ['SMOKE FWD CARGO SMOKE', 'Rauch im Frachtraum'], ['ENG 1 OIL LO PR', 'Triebwerk']]) assert.equal(title(t), want, t);
  // The own titles are translated, so they have to be found in every language.
  for (const l of ['en', 'fr', 'es', 'pt', 'it', 'ru', 'zh', 'ja']) {
    const words = JSON.parse(fs.readFileSync(path.join(web, '..', 'sprache', `${l}.json`), 'utf8'));
    const W = (s, ...v) => { const k = typeof s === 'string' ? s : s.reduce((a, b, i) => `${a}{${i - 1}}${b}`); assert(k in words || !/[a-z]/.test(k), k); return (words[k] ?? k).replace(/\{(\d)\}/g, (_, i) => v[i]); };
    globalThis.T = W;
    const flow = new Function('LANG', 'T', 'grouped', 'module', `${read('copilot-flow.js')}\nreturn FLOW;`)(l, W, String, undefined);
    for (const [k, i] of [[W(['BEIDE TRIEBWERKE AUS']), 'Beide Triebwerke aus'], [W(['TRIEBWERK ', ' AUS'], 1), 'Triebwerk ausgefallen'], [W(['TRIEBWERK ', ' AUS'], 2), 'Triebwerk ausgefallen']]) {
      assert.equal((flow.warnings.find(([p]) => p.test(k)) || [])[1], W([i]), `${l} ${k}`);
    }
  }
  globalThis.T = T;

  // A take-off that is given up, and a landing seen for the first time.
  const s = { id: 'takeoff', flown: true };
  const at = (v) => { s.id = FLOW.detect({ gnd: 1, agl: 0, vs: 0, cas: v.gs, flaps: 1, gear: 1, fm: 1, e1: 1, e2: 1, ...v }, s, () => false); return s.id; };
  assert.deepEqual([at({ fwc: 3, gs: 60 }), at({ fwc: 4, gs: 115 }), at({ fwc: 8, gs: 90 }), at({ fwc: 9, gs: 40 }), at({ fwc: 9, gs: 0, park: 1 }), at({ fwc: 9, gs: 2 }), at({ fwc: 9, gs: 12, park: 0 })],
    ['takeoff', 'takeoff', 'abort', 'abort', 'abort', 'abort', 'afterland']);
  at({ fwc: 4, gs: 140 });
  at({ fwc: 5, gnd: 0, gs: 150 });
  assert.equal(at({ fwc: 8, gs: 120 }), 'landing', 'it has flown since');
  assert.equal(FLOW.detect({ fwc: 9, gnd: 1, gs: 40, park: 0 }, { id: 'prep' }, () => false), 'afterland');
  const des = { fwc: 6, fm: 4, gnd: 0, agl: 2300, vs: -1500, flaps: 0, gear: 0 };
  assert.equal(FLOW.detect({ ...des, cas: 290 }, { id: 'descent' }, () => false), 'descent');
  assert.equal(FLOW.detect({ ...des, cas: 170, flaps: 2 }, { id: 'descent' }, () => false), 'landing');
  // One engine: the lever of the running one belongs into FLEX/MCT, and nobody asks for CL.
  const open = (id, v) => FLOW.phase(id).items.filter((i) => !(i.na && i.na(v)) && !(i.due && !i.due(v)) && !(i.ok && i.ok(v))).map((i) => i.id);
  const up = { gnd: 0, fwc: 6, agl: 1600, vs: 1000, gear: 0, flaps: 1, splr: 0, tla1: 0, tla2: 25 };
  for (const id of ['takeoff', 'climb', 'goaround']) {
    assert(open(id, { ...up, e1: 0, e2: 1 }).includes('mct') && !open(id, { ...up, e1: 0, e2: 1 }).includes('clb'), id);
    assert(!open(id, { ...up, e1: 0, e2: 1, tla2: 35 }).some((i) => /mct|clb/.test(i)), id);
    assert(!open(id, { ...up, e1: 1, e2: 1 }).includes('mct'), id);
    assert(open(id, { ...up, e1: 1, e2: 1, tla1: 35, tla2: 35 }).includes('clb'), id);
  }
  // Flaps only below the speed they stand.
  const down = { gnd: 0, agl: 2000, flaps: 0 };
  assert.deepEqual([250, 225, 190, undefined].map((cas) => open('approach', { ...down, cas }).filter((i) => /flaps/.test(i)).length), [0, 1, 2, 2]);
  assert.deepEqual([195, 170, undefined].map((cas) => open('landing', { ...down, flaps: 2, cas }).includes('flaps')), [false, true, true]);
  // The next flight can be prepared at once, but a page opened late still finds the parked aircraft.
  const off = { fwc: 10, gnd: 1, gs: 0, park: 1, e1: 0, e2: 0 };
  assert.equal(FLOW.detect(off, { id: 'prep', next: true }, () => false), 'prep');
  assert.notEqual(FLOW.detect(off, { id: 'prep' }, () => false), 'prep');
  const next = { id: 'secure', next: true };
  FLOW.detect({ ...off, fwc: 4 }, next, () => false);
  assert.equal(next.next, false);

  assert.deepEqual(FLOW.summary({ gnd: 0 }), [FLOW.noAir]);
  assert.equal(COACH.answer('Warum sinkt er nicht?', { gnd: 0, fcuAlt: 35000 }), FLOW.noAir);

  const toga = { gnd: 0, athr: 1, thrMode: 1, thrMsg: 0, tla1: 45, tla2: 45, cas: 150 };
  for (const q of ['Was macht der Schub?', 'Wie schnell sind wir?']) {
    assert.match(COACH.answer(q, toga), /jetzt richtig so/);
    assert.doesNotMatch(COACH.answer(q, { ...toga, thrMsg: 3 }), /jetzt richtig so/);
  }

  const land = (contacts, go) => {
    const x = LANDING.example({ rate: contacts[0].vs });
    const c = x.data.contacts[0];
    x.data.contacts = contacts.map((o, i) => ({ ...c, t: c.t + i, vs: -o.vs, sim: null, hop: o.hop }));
    x.data.go = go;
    return LANDING.analyse(x);
  };
  assert(!land([{ vs: 571, hop: 4 }, { vs: 384, hop: 0 }]).tips.some((t) => t.title === 'Hart nach dem Hüpfer'), 'the first one was the hard one');
  assert(land([{ vs: 150, hop: 4 }, { vs: 500, hop: 0 }]).tips.some((t) => t.title === 'Hart nach dem Hüpfer'));
  assert.equal(land([{ vs: 201, hop: 50.4 }], true).m.bounces, 0, 'touch and go');
}
console.log('fragen OK');
