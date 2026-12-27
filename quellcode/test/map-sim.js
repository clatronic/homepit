// Pretend simulator for the map: flies Frankfurt to Palma and answers the flight plan request in the format of
// FlyByWire's FlightPlanManager (2020.15.0). Usage: node map-sim.js <patched index.js>
const fs = require('fs');
const vm = require('vm');
const readline = require('readline');
const log = (...a) => console.log(JSON.stringify(a));
const handlers = {};
const on = (e, cb) => ((handlers[e] ||= []).push(cb), { clear() {} });
const vars = { 'PLANE LATITUDE': 47.05, 'PLANE LONGITUDE': 6.93, 'PLANE HEADING DEGREES TRUE': 205, 'GROUND VELOCITY': 452, 'INDICATED ALTITUDE': 35000, 'VERTICAL SPEED': 0, 'SIM ON GROUND': 0, 'E:ZULU TIME': 45000 };
const store = {};
const loc = (lat, long) => ({ lat, long });
const line = (a, b) => ({ type: 0, startPoint: loc(...a), endPoint: loc(...b) });
const W = { EDDF: [50.0333, 8.5706], ANEKI: [49.3167, 8.4833], HERBI: [48.6, 7.95], LUMEL: [47.6, 7.3], MILPA: [46.4, 6.5], RETNO: [44.6, 5.3], DIVKO: [42.4, 4.2], LORES: [40.35, 3.2], POLLE: [39.95, 3.05], LEPA24R: [39.5607, 2.7595] };
const leg = (ident, from, path, more = {}) => ({
  uuid: ident, ident, flags: 0, annotation: '', isDiscontinuity: false, definition: { type: 'TF', waypoint: { ident, databaseId: `W${ident}`, location: loc(...W[ident]) }, ...more }, effectiveType: 'TF',
  calculated: { path, distanceWithTransitions: more.dist, distance: more.dist }, cruiseWindEntries: [],
});
const straight = (from, to, more) => leg(to, from, [line(W[from], W[to])], more);
const seg = (...allLegs) => ({ allLegs });
const plan = (active = 4) => ({
  activeLegIndex: active, fixInfo: [], performanceData: { cruiseFlightLevel: 350 }, originAirport: 'EDDF', originRunway: 'EDDF25C', destinationAirport: 'LEPA', destinationRunway: 'LEPA24R',
  segments: {
    originSegment: seg(leg('EDDF', null, [])), departureRunwayTransitionSegment: seg(), departureSegment: seg(straight('EDDF', 'ANEKI', { altitudeDescriptor: '+', altitude1: 5000 })), departureEnrouteTransitionSegment: seg(),
    enrouteSegment: seg(straight('ANEKI', 'HERBI'), straight('HERBI', 'LUMEL'), straight('LUMEL', 'MILPA'), straight('MILPA', 'RETNO'), straight('RETNO', 'DIVKO')),
    arrivalEnrouteTransitionSegment: seg(), arrivalSegment: seg(straight('DIVKO', 'LORES', { altitudeDescriptor: 'B', altitude1: 14000, altitude2: 10000, speed: 250 })), arrivalRunwayTransitionSegment: seg(), approachViaSegment: seg(),
    approachSegment: seg({ isDiscontinuity: true }, leg('POLLE', null, [], { altitudeDescriptor: '-', altitude1: 4000 }), leg('LEPA24R', 'POLLE', [line(W.POLLE, [39.75, 2.95]), { type: 1, startPoint: loc(39.75, 2.95), endPoint: loc(39.6776, 3.0439), centrePoint: loc(39.75, 3.0439), sweepAngle: -90 }, line([39.6776, 3.0439], W.LEPA24R)])),
    destinationSegment: seg(), missedApproachSegment: seg(leg('MILPA', null, [line(W.LEPA24R, W.MILPA)])),
  },
});
let current = plan();
const bus = (key, data) => handlers[`generic:${key}`]?.forEach((cb) => cb({ busId: 1, packagedId: Math.random(), data: Object.entries(data).map(([topic, d]) => ({ topic, data: d })) }));
const vectors = () => {
  const legs = Object.entries(current.segments).filter(([k]) => k !== 'missedApproachSegment').flatMap(([, s]) => s.allLegs);
  return legs.slice(current.activeLegIndex).flatMap((l) => l.calculated?.path || []);
};
const show = (nav = true) => bus('EB_EVENTS', {
  A32NX_EFIS_VECTORS_L_ACTIVE: nav ? vectors() : null, A32NX_EFIS_VECTORS_L_DASHED: nav ? null : vectors(),
  A32NX_EFIS_L_SYMBOLS: [{ databaseId: 'W      (T/D)', ident: '(T/D)', location: loc(42.0, 4.0), type: 0, typePwp: 4 }],
});
const ctx = {
  console, setTimeout, clearTimeout, setInterval, WebSocket, JSON,
  SimVar: { GetSimVarValue: (n) => vars[n] ?? 0, GetGlobalVarValue: () => 0, GetGameVarValue: () => 0, SetSimVarValue: (...a) => log('set', ...a) },
  Coherent: { on, call: (...a) => (log('call', ...a), Promise.resolve()) },
  RegisterViewListener: () => ({ on, triggerToAllSubscribers: (...a) => log('trigger', ...a) }),
  GetStoredData: (k) => store[k] ?? '', SetStoredData: (...a) => log('store', ...a), SearchStoredData: () => [],
  RegisterGenericDataListener: (ready) => {
    setTimeout(() => { ready(); setTimeout(show, 300); }, 0);
    return {
      onDataReceived: (key, cb) => on(`generic:${key}`, cb),
      send: (key, p) => {
        log('bus', key, ...p.data.map((d) => d.topic));
        if (p.data[0].topic === 'flightPlanManager.syncRequest') setTimeout(() => bus('wt.eb.evt', { 'flightPlanManager.syncResponse': { syncClientID: 5, plans: { 0: current, 1: plan(1) } }, 'SYNC_flightPlanManager.syncResponse': { syncClientID: 5, plans: {} } }), 50);
      },
    };
  },
};
ctx.window = ctx;
const src = fs.readFileSync(process.argv[2], 'utf8');
vm.runInNewContext(src.slice(src.indexOf('/* FLYPAD-REMOTE-BEGIN */')), ctx);
const commands = {
  var: ([name, value]) => (vars[name] = value),
  store: ([name, value]) => (store[name] = value),
  nav: (yes) => show(yes),
  // The aircraft passes a waypoint.
  sequence: (n) => { current.activeLegIndex = n; bus('wt.eb.evt', { 'flightPlan.setActiveLegIndex': { planIndex: 0, forAlternate: false, activeLegIndex: n } }); show(); },
  // Another plan than the active one changes. The map must not care.
  other: () => bus('wt.eb.evt', { 'flightPlan.setSegment': { planIndex: 3, forAlternate: false } }),
  // The pilot deletes RETNO: many events at once, then the new path.
  edit: () => {
    current.segments.enrouteSegment.allLegs.splice(3, 2, straight('MILPA', 'DIVKO'));
    for (let i = 0; i < 6; i++) bus('wt.eb.evt', { 'flightPlan.setSegment': { planIndex: 0, forAlternate: false, segmentIndex: 4 } });
    show();
  },
};
readline.createInterface({ input: process.stdin }).on('line', (l) => { const [name, arg] = JSON.parse(l); commands[name](arg); });
