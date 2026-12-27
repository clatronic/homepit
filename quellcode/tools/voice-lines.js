// Lists every fixed text the copilot can say, as JSON: [{ lang, key, text }]. Usage: node voice-lines.js <checklists.json5>
const fs = require('fs');
require('../test/de.js');
const FLOW = require('../web/copilot-flow.js');
const VOICE = require('../web/voice.js');
const lists = new Function(`return (${fs.readFileSync(process.argv[2], 'utf8')}\n)`)().checklists;
const out = new Map();
const add = (lang, text) => {
  for (const s of VOICE.sentences(VOICE.speakable(text, lang))) {
    const key = VOICE.plain(s);
    if (!out.has(`${lang}|${key}`)) out.set(`${lang}|${key}`, { lang, key, text: s });
  }
};
// English: calls, checklists, live answers and the pieces for numbers
for (const c of FLOW.calls) add('en', c.en);
for (const l of lists) {
  const name = l.name.replace(/[<>]/g, '');
  add('en', `${name} checklist.`);
  add('en', `${name} checklist complete.`);
  for (const i of l.items) {
    add('en', i.item);
    if (i.result) add('en', /_|AS RQRD/.test(i.result) ? 'CHECKED' : i.result);
  }
}
for (const t of ['SKIPPED', 'SET', 'RELEASED', 'ENG ON', 'OFF', 'ON', 'SPLIT', 'STBY', 'TA', 'TA/RA', 'CRANK', 'NORM', 'IGN', 'LO', 'MED', 'MAX', 'STD', 'TOGA', 'FLEX', 'DH', 'MDA', 'KG', 'FT', 'UP', 'DN', 'V1', 'VR', 'V2', 'CONF 1+F', 'CONF 0', 'CONF 2', 'CONF 3', 'CONF 4', 'thousand', 'hundred', 'decimal']) add('en', t);
for (let n = 0; n < 10; n++) add('en', String(n));
for (let n = 100; n <= 180; n++) add('en', String(n));
for (let n = 960; n <= 1050; n++) add('en', String(n));
// German: explanations, reminders, warnings
for (const p of FLOW.phases) {
  for (const t of [p.intro, p.short, `${p.name}.`]) if (t) add('de', t);
  if (p.list) add('de', `Alles erledigt. Bereit für die Checkliste ${FLOW.listNames[p.list] || p.list}.`);
  for (const i of p.items) add('de', `${i.do}. ${i.why}`);
}
for (const w of FLOW.watch) add('de', w.say);
for (const [, title, why] of FLOW.warnings) add('de', `Achtung: ${title}. ${why}`);
for (const m of [...Object.values(FLOW.vertical), ...Object.values(FLOW.lateral)]) if (m[1] && !m[0].includes('*')) add('de', `Oben auf dem PFD steht jetzt ${m[0]}. ${m[1]}`);
for (const t of ['Ich bin bereit.', 'Ich bin wieder da.', 'Das stimmt noch nicht.', 'Ich habe gerade keine Daten vom Simulator.']) add('de', t);
for (const c of FLOW.calls) add('de', c.de);
for (const l of lists) {
  add('de', `Checkliste ${FLOW.listNames[l.name] || l.name}.`);
  for (const i of l.items) {
    const e = (FLOW.entries.find(([p]) => p.test(i.item)) || [null, {}])[1];
    for (const t of [e.de || i.item, e.deResult, typeof e.bad === 'string' && e.bad, FLOW.results[i.result]]) if (t) add('de', t);
  }
}
for (const t of ['Checkliste vollständig.', 'übersprungen', 'geprüft', ...Object.values(FLOW.results)]) add('de', t);
console.log(JSON.stringify([...out.values()], null, 1));
