// Runs the patched part of ExtrasHost/index.js against a pretend simulator. Usage: node fake-sim.js <index.js>
const fs = require('fs');
const vm = require('vm');
const readline = require('readline');
const vars = {
  'A:EMPTY WEIGHT': 42500, 'PLANE LATITUDE': 50.033, 'PLANE LONGITUDE': 8.57, 'E:ABSOLUTE TIME': 63800000000, 'E:TIME OF DAY': 1,
  'E:ZULU TIME': 45000, 'E:LOCAL TIME': 48600, 'ZULU TIME': 45000, 'LOCAL TIME': 48600, 'SIM ON GROUND': 1,
  'L:A32NX_ELEC_DC_2_BUS_IS_POWERED': 1, 'L:A32NX_ELEC_AC_1_BUS_IS_POWERED': 1, 'L:A32NX_IS_READY': 1,
  'FUEL TANK CENTER QUANTITY': 0, 'FUEL TANK LEFT MAIN QUANTITY': 900, 'FUEL TANK RIGHT MAIN QUANTITY': 900, 'FUEL WEIGHT PER GALLON': 3.04, 'MAGVAR': 3,
  'CAMERA STATE': 2, 'CAMERA VIEW TYPE AND INDEX:0': 1, 'CAMERA VIEW TYPE AND INDEX:1': 0,
};
// With flight.js as second argument the aircraft is in the air and the cockpit displays exchange their data.
const flight = process.argv[3] && require(require('path').resolve(process.argv[3]));
if (flight) {
  Object.assign(vars, flight.vars);
  const start = Date.now();
  setInterval(() => flight.tick(vars, (Date.now() - start) / 1000), 33);
  setInterval(() => handlers['generic:EB_EVENTS']?.forEach((cb) => cb({ packagedId: Math.random(), data: Object.entries(flight.generic).map(([topic, data]) => ({ topic, data })) })), 500);
}
const store = { A32NX_EFB_UI_THEME: '"blue"', A32NX_EFB_LANGUAGE: 'de', A32NX_NAVIGRAPH_REFRESH_TOKEN: 'geheim', A32NX_CONFIG_USING_METRIC_UNIT: 'true' };
let pilot = 0; // the number of the pilot's last view
const log = (...a) => console.log(JSON.stringify(a));
const handlers = {};
const on = (e, cb) => ((handlers[e] ||= []).push(cb), { clear() {} });
const ctx = {
  console, setTimeout, setInterval, WebSocket, JSON,
  SimVar: {
    GetSimVarValue: (n, u) => vars[n] ?? (/^string$/i.test(u) ? '' : 0), GetGlobalVarValue: (n) => vars[n] ?? 0, GetGameVarValue: (n) => vars[n] ?? 0,
    SetSimVarValue: (n, u, v) => {
      log('set', n, u, v);
      if (n.startsWith('CAMERA') && vars['CAMERA LOCKED']) return Promise.resolve();
      // measured in the simulator: it does not leave an instrument view for the pilot's with the number that one had last
      if (n === 'CAMERA VIEW TYPE AND INDEX:0' && v === 1 && vars[n] === 2 && vars['CAMERA VIEW TYPE AND INDEX:1'] === pilot) return Promise.resolve();
      if (n === 'CAMERA VIEW TYPE AND INDEX:0' && v === 2 && vars[n] === 1) pilot = vars['CAMERA VIEW TYPE AND INDEX:1'];
      vars[n] = v;
      if (n === 'CAMERA VIEW TYPE AND INDEX:0') vars['CAMERA VIEW TYPE AND INDEX:1'] = 0;
      if (n.startsWith('CAMERA VIEW')) vars['COCKPIT CAMERA ZOOM'] = 50;
      return Promise.resolve();
    },
  },
  Coherent: {
    on,
    call: (n, ...a) => {
      log('call', n, ...a);
      if (n === 'LOAD_AIRPORT') {
        setTimeout(() => handlers.SendAirport?.forEach((cb) => cb({ icao: a[0], lat: 50.033, lon: 8.57, runways: [{ designation: '07-25', designatorCharPrimary: 3, designatorCharSecondary: 3, direction: 69, length: 4000, primaryElevation: 100, secondaryElevation: 111, primaryThresholdLength: 0, secondaryThresholdLength: 0, elevation: 105 }] })), 20);
        return Promise.resolve(true);
      }
      return Promise.resolve({ metarString: 'EDDF 230020Z 24008KT 9999 FEW030 04/01 Q1018', icao: a[0] });
    },
  },
  RegisterViewListener: (l) => ({ on, off() {}, triggerToAllSubscribers: (...a) => log('trigger', l, ...a) }),
  GetStoredData: (k) => store[k] ?? '', SetStoredData: (k, v) => { log('store', k, v); store[k] = v; },
  SearchStoredData: (p) => Object.keys(store).filter((k) => k.startsWith(p)).map((key) => ({ key, data: store[key] })),
  RegisterGenericDataListener: (ready) => {
    setTimeout(ready, 0);
    return { onDataReceived: (key, cb) => on(`generic:${key}`, cb), send() {} };
  },
  InputBar: { MENU_BUTTON_A: 'MENU_VALID' },
  Facilities: { getMagVar: () => 3.2 },
};
ctx.window = ctx;
const src = fs.readFileSync(process.argv[2], 'utf8');
vm.runInNewContext(src.slice(src.indexOf('/* FLYPAD-REMOTE-BEGIN */')), ctx);
// "var NAME VALUE" and "event NAME JSON" on stdin change the pretend simulator.
readline.createInterface({ input: process.stdin }).on('line', (line) => {
  const [, kind, name, rest] = line.match(/^(\w+) (.+?)\t(.*)$/);
  if (kind === 'var') vars[name] = JSON.parse(rest);
  else handlers[name]?.forEach((cb) => cb(...JSON.parse(rest)));
});
