// Pretend simulator for the weather page and the start page. It behaves like the weather panel's interface: the current preset comes only
// right after a registration, live weather cannot be changed, values carry units and limits.
// Usage: node weather-sim.js <patched index.js> [us|silent|refuse|air|stubborn ...]
const fs = require('fs');
const vm = require('vm');
const readline = require('readline');
const modes = process.argv.slice(3);
const us = modes.includes('us');
const log = (...a) => console.log(JSON.stringify(a));
const vars = { 'E:ZULU TIME': 45000, 'E:LOCAL TIME': 48600, 'E:ZULU DAY OF YEAR': 172, 'PLANE LATITUDE': 50.03, 'PLANE LONGITUDE': 8.57, 'PLANE HEADING DEGREES TRUE': 73, MAGVAR: 3, 'GROUND ALTITUDE': 580, 'SIM ON GROUND': modes.includes('air') ? 0 : 1, 'AMBIENT WIND VELOCITY': 40, 'AMBIENT WIND DIRECTION': 350, 'AMBIENT TEMPERATURE': 9, 'SEA LEVEL PRESSURE': 1004, 'AMBIENT PRECIP STATE': 2,
  'CAMERA STATE': 2, 'CAMERA VIEW TYPE AND INDEX:0': 1, 'CAMERA VIEW TYPE AND INDEX:1': 0, GAMESTATE: null, ROUTE: null };
const dv = (value, unit, clamp_min, clamp_max) => ({ __Type: 'RangeDataValue', value, unit, clamp_min, clamp_max });
const length = (m, max = 18288) => (us ? dv(m * 3.28084, 'ft', 0, max * 3.28084) : dv(m, 'm', 0, max));
const list = [{ index: 0, name: 'TT:MENU.WEATHER_LIVE', live: true }, { index: 1, name: 'Clear', live: false }, { index: 2, name: 'Storm', live: false }];
let current = 0;
let temporary = null;
const presetData = () => temporary || {
  __Type: 'WeatherPresetData', index: current, sPresetName: list[current].name,
  tCloudLayers: [0, 1, 2].map(() => ({ __Type: 'CloudLayerData', dvAltitudeBot: length(1000), dvAltitudeTop: length(2000), dvCoverageRatio: dv(50, '%', 0, 100), dvDensityMultiplier: dv(1, '', 0, 5), dvCloudScatteringRatio: dv(50, '%', 0, 100) })),
  tWindLayers: [0, 3000, 11000].map((h) => ({ __Type: 'WindLayerData', dvAltitude: length(h), dvAngleRad: dv(0, 'radians', 0, 6.2832), dvSpeed: dv(3, 'knots', 0, 150), gustWaveData: { dvAngleRad: dv(0, 'radians', 0, 6.2832), dvIntervalS: dv(5, 's', 0, 60), dvSpeedMultiplier: dv(1, '', 1, 10) } })),
  oSettings: { bIsAltitudeAMGL: false, dvMSLPressure: us ? dv(29.92, 'inHg', 28, 32) : dv(1013, 'hPa', 940, 1080), dvMSLGLTemperature: us ? dv(59, '°F', -130, 130) : dv(15, '°C', -90, 55), dvPrecipitation: dv(0, 'mm/h', 0, 30), dvSnowCover: us ? dv(0, 'in', 0, 30) : dv(0, 'cm', 0, 75), dvPollution: dv(0, '', 0, 1), dvThunderstormRatio: dv(0, '%', 0, 100) },
  oConfig: { fMaxGustSpeedRatio: 3, fMinGustSpeedRatio: 1 },
};
let registered = 0;
class Listener {
  constructor(ready) {
    this.h = {};
    registered++;
    if (modes.includes('silent')) return;
    setTimeout(() => { ready?.(); this.emit('UpdatePreset', presetData()); }, 30);
  }
  emit(e, v) { this.h[e]?.(JSON.parse(JSON.stringify(v))); }
  on(e, cb) { this.h[e] = cb; }
  off() {}
  unregister() { registered--; this.h = {}; }
  triggerToAllSubscribers() {}
  trigger(e, a) {
    if (e === 'ASK_WEATHER_LIST') setTimeout(() => this.emit('SetWeatherList', list), 20);
    if (e === 'CUSTOM_WEATHER_PRESET_CHANGED') { log('choose', a); if (!modes.includes('stubborn')) { current = a; temporary = null; } }
  }
  call(n, p) {
    if (n !== 'UpdateTempWeatherPreset') return Promise.reject(n);
    log('temp', p);
    if (modes.includes('refuse')) return Promise.reject('no');
    temporary = { ...p, index: current };
    return Promise.resolve(p);
  }
}
const ctx = {
  console, setTimeout, clearTimeout, setInterval, WebSocket, JSON,
  SimVar: { GetSimVarValue: (n) => vars[n] ?? 0, GetGlobalVarValue: () => 0, GetGameVarValue: () => 0, SetSimVarValue: (n, u, v) => {
    log('set', n, v);
    vars[n] = v;
    if (n === 'CAMERA VIEW TYPE AND INDEX:0') vars['CAMERA VIEW TYPE AND INDEX:1'] = 0;
  } },
  parent: { document: { body: { getAttribute: () => vars.GAMESTATE } } },
  RegisterGenericDataListener: (ready) => {
    const on = {};
    setTimeout(ready, 0);
    return { onDataReceived: (key, cb) => { on[key] = cb; }, send: (key) => vars.ROUTE && setTimeout(() => on[key]({ packagedId: Math.random(), data: [{ topic: 'flightPlanManager.syncResponse', data: { plans: [{ originAirport: 'EDDF', destinationAirport: 'EDDM', originRunway: vars.ROUTE[0], destinationRunway: vars.ROUTE[1], segments: {} }] } }] }), 20) };
  },
  Coherent: { on() {}, call: () => Promise.resolve() },
  RegisterViewListener: (l, ready) => (l === 'JS_LISTENER_WEATHER' ? new Listener(ready) : { on() {}, triggerToAllSubscribers() {} }),
  GetStoredData: () => '', SetStoredData() {}, SearchStoredData: () => [],
};
ctx.window = ctx;
const src = fs.readFileSync(process.argv[2], 'utf8').replace('RAMP_MS = 5000', 'RAMP_MS = 120');
vm.runInNewContext(src.slice(src.indexOf('/* FLYPAD-REMOTE-BEGIN */')), ctx);
readline.createInterface({ input: process.stdin }).on('line', (l) => { const [n, v] = JSON.parse(l); if (n === 'count') log('count', registered); else vars[n] = v; });
