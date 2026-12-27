// Pretend simulator that flies made-up landings with its own fast clock, so that an approach of three minutes takes seconds.
// Usage: node landing-sim.js <patched index.js>, then one JSON line per landing on stdin (options of LANDING.example).
const fs = require('fs');
const vm = require('vm');
const path = require('path');
const readline = require('readline');
require('./de.js');
const L = require('../web/landing-data.js');
const log = (...a) => console.log(JSON.stringify(a));
const f32 = new Float32Array(1);
const u32 = new Uint32Array(f32.buffer);
const word = (v) => ((f32[0] = v), u32[0] + 3 * 2 ** 32);
const vars = { 'CAMERA STATE': 2, 'SIM ON GROUND': 1, 'E:ABSOLUTE TIME': 63933998400 };
const handlers = {};
const on = (e, cb) => { (handlers[e] ||= []).push(cb); return { clear() {} }; };
const ticks = [];
let runway = null;
let mute = false;
const ctx = {
  console, setTimeout, clearTimeout, WebSocket, JSON,
  setInterval: (f, ms) => (ms === 33 ? ticks.push(f) : setInterval(f, ms)),
  SimVar: { GetSimVarValue: (n) => vars[n] ?? 0, GetGlobalVarValue: () => 0, GetGameVarValue: () => 0, SetSimVarValue: () => log('set') },
  Coherent: { on, call: (n, icao) => {
    log('call', n, icao);
    // The middle of the runway, as the simulator gives it.
    if (n === 'LOAD_AIRPORT' && runway && !mute) setTimeout(() => handlers.SendAirport.forEach((cb) => cb({ icao, runways: [runway] })), 30);
    return Promise.resolve(true);
  } },
  RegisterViewListener: () => ({ on() {}, triggerToAllSubscribers() {} }), GetStoredData: () => '', SetStoredData() {}, SearchStoredData: () => [],
};
ctx.window = ctx;
const src = fs.readFileSync(process.argv[2], 'utf8');
vm.runInNewContext(src.slice(src.indexOf('/* FLYPAD-REMOTE-BEGIN */')), ctx);

let busy = Promise.resolve();
async function fly(o) {
  const f = L.example({ ...o, step: 0.033 });
  const { cols, s, contacts, wind, weight } = f.data;
  const r = f.runway;
  // shift moves the simulator's runway to the right of the database's.
  const rad = r.course * Math.PI / 180;
  const [mx, my] = [r.length / 2, o.shift || 0];
  const n = mx * Math.cos(rad) - my * Math.sin(rad);
  const e = mx * Math.sin(rad) + my * Math.cos(rad);
  mute = !!o.mute;
  runway = { designation: '7-25', designatorCharPrimary: 2, designatorCharSecondary: 1, direction: r.course, latitude: r.lat + n / 111229, longitude: r.lon + e / (111320 * Math.cos(r.lat * Math.PI / 180) * 1.00195), length: r.length, width: 45, primaryThresholdLength: 0, secondaryThresholdLength: 0 };
  Object.assign(vars, { 'TOTAL WEIGHT': weight, 'AMBIENT WIND DIRECTION': wind[0], 'AMBIENT WIND VELOCITY': wind[1], 'NAV RAW GLIDE SLOPE:3': 3 });
  const base = vars['E:ABSOLUTE TIME'] + 1;
  let i = 0;
  const step = (row, slow) => {
    const v = Object.fromEntries(cols.map((c, k) => [c, row[k]]));
    const hit = contacts.filter((c) => c.t <= v.t).at(-1);
    const near = hit && v.t - hit.t < 0.3;
    Object.assign(vars, {
      'E:ABSOLUTE TIME': base + v.t, 'PLANE LATITUDE': v.lat, 'PLANE LONGITUDE': v.lon, 'PLANE ALTITUDE': v.alt, 'PLANE ALT ABOVE GROUND MINUS CG': v.agl, 'SIM ON GROUND': v.agl <= 0 ? 1 : 0, 'VELOCITY WORLD Y': v.vs / 60,
      'PLANE PITCH DEGREES': -v.pitch, 'PLANE BANK DEGREES': -v.roll, 'PLANE HEADING DEGREES TRUE': v.hdg, 'GROUND VELOCITY': v.gs, 'G FORCE': near ? hit.g : 1,
      'L:A32NX_ADIRS_ADR_1_COMPUTED_AIRSPEED': word(v.cas), 'L:A32NX_FMGC_1_PFD_SELECTED_SPEED': word(v.tgt), 'L:A32NX_FMGC_1_AP_ENGAGED': v.ap, 'L:A32NX_AUTOTHRUST_TLA:1': v.tla, 'L:A32NX_AUTOTHRUST_TLA:2': v.tla,
      'L:A32NX_GEAR_LEFT_POSITION': v.gear, 'L:A32NX_GEAR_RIGHT_POSITION': v.gear, 'L:A32NX_FLAPS_HANDLE_INDEX': v.flaps, 'PLANE TOUCHDOWN NORMAL VELOCITY': hit ? hit.sim / 60 : 0,
    });
    for (const f of ticks) f();
    if (slow) for (let k = 0; k < 40; k++) for (const f of ticks) f(); // a pause: the clock stands still
  };
  while (i < s.length) {
    const end = Math.min(s.length, i + 200);
    for (; i < end; i++) step(s[i], i === 1000);
    await new Promise((r) => setTimeout(r, 1));
  }
  Object.assign(vars, { 'GROUND VELOCITY': 0, 'E:ABSOLUTE TIME': vars['E:ABSOLUTE TIME'] + 1 });
  for (let k = 0; k < 60; k++) for (const f of ticks) f();
  if (o.after) { // what is no landing: taking off again, and being put somewhere else
    for (let k = 0; k < 300; k++) { Object.assign(vars, { 'SIM ON GROUND': 0, 'PLANE ALT ABOVE GROUND MINUS CG': k * 10, 'VELOCITY WORLD Y': 30, 'E:ABSOLUTE TIME': vars['E:ABSOLUTE TIME'] + 0.3 }); for (const f of ticks) f(); }
    Object.assign(vars, { 'PLANE ALT ABOVE GROUND MINUS CG': 0, 'SIM ON GROUND': 1 });
    for (let k = 0; k < 60; k++) for (const f of ticks) f();
  }
  log('flown');
}
readline.createInterface({ input: process.stdin }).on('line', (l) => { busy = busy.then(() => fly(JSON.parse(l))); });
setInterval(() => busy.then(() => { vars['E:ABSOLUTE TIME'] += 0.033; for (const f of ticks) f(); }), 33);
