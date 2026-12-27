/* HomePit, simulator side. Runs inside the A32NX ExtrasHost instrument (CoherentGT, roughly Safari 11 JS).
 * SPDX-License-Identifier: GPL-3.0 */
(function () {
  'use strict';
  if (window.__flypadRemote) return;
  window.__flypadRemote = true;

  var URL_ = 'ws://localhost:__PORT__/agent?t=__TOKEN__';
  var PREFIX = 'A32NX_';
  var SECRET = /NAVIGRAPH|TOKEN|PASSWORD|SECRET/i;
  // Values that move are read about 30 times a second, values at rest about 8 times.
  var POLL_MS = 33;
  var IDLE_TICKS = 4;
  var HOT_TICKS = 30;
  // What the cockpit displays exchange among themselves: flight plan and traffic for the ND, and the buttons that
  // only a display itself keeps track of (chronometer, standby instrument).
  var TOPICS = /^A32NX_(EFIS_|TCAS_)/;
  var BUTTONS = /^A32NX_(EFIS_[LR]_CHRONO|ISIS)_/;
  // Only these simulator calls may be made from the tablet.
  var CALLS = { GET_METAR_BY_IDENT: 1, LOAD_AIRPORT: 1, COMM_BUS_WASM_CALLBACK: 1 };
  // Events with two values, needed for lights, the fuel mode selector and the wipers on the overhead panel.
  var KEYS = /^(WING_LIGHTS_SET|NAV_LIGHTS_SET|LOGO_LIGHTS_SET|CABIN_LIGHTS_SET|LIGHT_POTENTIOMETER_SET|FUELSYSTEM_JUNCTION_SET|ELECTRICAL_CIRCUIT_POWER_SETTING_SET)$/;

  var ws = null;
  // A page that was away for a while sees by this whether it is still the same flight.
  var BORN = String(Math.random()).slice(2) + Date.now();
  var active = false;
  var vars = {};
  var tick = 0;
  var topics = {};
  var listeners = {};
  var events = {};

  function send(m) {
    if (ws && ws.readyState === 1) ws.send(JSON.stringify(m));
  }

  function listener(name) {
    if (!listeners[name]) listeners[name] = RegisterViewListener(name, undefined, true);
    return listeners[name];
  }

  function read(v) {
    if (v.k === 'G') return SimVar.GetGlobalVarValue(v.n, v.u);
    if (v.k === 'M') return SimVar.GetGameVarValue(v.n, v.u);
    return SimVar.GetSimVarValue(v.n, v.u);
  }

  function poll() {
    if (!active || !ws || ws.readyState !== 1) return;
    var out = [];
    tick++;
    for (var id in vars) {
      var v = vars[id];
      if (tick < v.next) continue;
      var raw;
      var value;
      try {
        raw = read(v);
        value = typeof raw === 'object' ? JSON.stringify(raw) : raw;
      } catch (e) {
        v.next = tick + 30;
        continue;
      }
      if (value !== undefined && value !== v.last && !(value !== value && v.last !== v.last)) {
        v.last = value;
        v.hot = tick + HOT_TICKS;
        out.push([id, raw]);
      }
      v.next = tick + (tick < v.hot ? 1 : IDLE_TICKS);
    }
    if (out.length) send({ t: 'v', v: out });
  }

  function sendStore() {
    var all = {};
    var found = [];
    try {
      found = (typeof SearchStoredData === 'function' ? SearchStoredData(PREFIX) : GetDataStorage().searchData(PREFIX)) || [];
    } catch (e) {
      console.error('[HomePit] settings could not be read', e);
    }
    for (var i = 0; i < found.length; i++) {
      if (!SECRET.test(found[i].key)) all[found[i].key] = found[i].data;
    }
    // The flyPad recognises MSFS 2020 or 2024 by this value.
    if (window.InputBar) all.__INPUTBAR_A = window.InputBar.MENU_BUTTON_A;
    send({ t: 'store', all: all });
  }

  function onEvent(l, e) {
    var key = l + '|' + e;
    if (events[key]) return;
    events[key] = true;
    var cb = function () {
      var args = Array.prototype.slice.call(arguments);
      if (e === 'SendAirport' && args[0]) {
        // The tablet cannot compute magnetic variation itself, so it travels with the airport.
        try {
          args[0].__magVar = Facilities.getMagVar(args[0].lat, args[0].lon);
        } catch (err) { /* the tablet falls back to the variation at the aircraft */ }
      }
      if (e === 'FBW_NXDATASTORE_UPDATE' && SECRET.test(args[0])) return;
      send({ t: 'ev', l: l, e: e, a: args });
    };
    if (l) listener(l).on(e, cb);
    else Coherent.on(e, cb);
  }

  function handle(m) {
    switch (m.t) {
      case 'active':
        active = m.on;
        if (!active) routeWanted = false;
        break;
      case 'sub':
        for (var i = 0; i < m.v.length; i++) {
          m.v[i].next = tick;
          m.v[i].hot = 0;
          vars[m.v[i].id] = m.v[i];
        }
        break;
      case 'unsub':
        for (var j = 0; j < m.v.length; j++) delete vars[m.v[j]];
        break;
      case 'set':
        SimVar.SetSimVarValue(m.n, m.u, m.v);
        break;
      case 'ss':
        if (SECRET.test(m.key) || m.key.indexOf(PREFIX) !== 0) break;
        // A default written by the tablet on its own must never replace a setting the pilot already has.
        var current = GetStoredData(m.key);
        if (!m.user && current) {
          send({ t: 'ev', l: '', e: 'FBW_NXDATASTORE_UPDATE', a: [m.key.substr(PREFIX.length), current] });
          break;
        }
        SetStoredData(m.key, m.val);
        break;
      case 'reg':
        listener(m.l);
        break;
      case 'on':
        onEvent(m.l, m.e);
        break;
      case 'trig': {
        var target = listener(m.l);
        target.triggerToAllSubscribers.apply(target, [m.e].concat(m.a));
        break;
      }
      case 'landed':
        landings = landings.filter(function (l) { return l.id !== m.id; });
        break;
      case 'airport':
        sendRunways(m.icao);
        break;
      case 'start':
        startPlan = m.plan;
        if (m.run) runStart(false);
        break;
      case 'call':
        if (m.n === ROUTE) {
          wantRoute();
          send({ t: 'r', id: m.id, ok: true, v: null });
          break;
        }
        if (m.n === WEATHER) {
          setWeather(m.a && m.a[0]);
          send({ t: 'r', id: m.id, ok: true, v: null });
          break;
        }
        if (m.n === CAMERA) {
          setCamera(m.a && m.a[0], function (problem) { send({ t: 'r', id: m.id, ok: !problem, v: problem || null }); });
          break;
        }
        if (m.n === 'TRIGGER_KEY_EVENT' ? !KEYS.test(m.a[0]) : !CALLS[m.n]) {
          send({ t: 'r', id: m.id, ok: false, v: 'not allowed: ' + m.n });
          break;
        }
        Coherent.call.apply(Coherent, [m.n].concat(m.a)).then(
          function (v) { send({ t: 'r', id: m.id, ok: true, v: v === undefined ? null : v }); },
          function (e) { send({ t: 'r', id: m.id, ok: false, v: String(e) }); }
        );
        break;
    }
  }

  function connect() {
    var sock;
    startPlan = null;
    var retried = false;
    function retry() {
      if (retried) return;
      retried = true;
      if (ws === sock) ws = null;
      active = false;
      setTimeout(connect, 5000);
    }
    try {
      sock = new WebSocket(URL_);
    } catch (e) {
      retry();
      return;
    }
    ws = sock;
    sock.onopen = function () {
      vars = {};
      send({ t: 'hello', version: 1, id: BORN });
      sendStore();
      listener('JS_LISTENER_FACILITY');
      listener('JS_LISTENER_KEYEVENT');
      onEvent('', 'FBW_NXDATASTORE_UPDATE');
      for (var topic in topics) ws.send(topics[topic]);
      sendLandings();
    };
    sock.onmessage = function (msg) {
      try {
        handle(JSON.parse(msg.data));
      } catch (e) {
        console.error('[HomePit]', e);
      }
    };
    sock.onerror = retry;
    sock.onclose = retry;
  }

  // The map asks for the whole route. The displays only exchange the part near the aircraft, so the full flight plan is
  // requested from the FMS the same way the aircraft's own instruments do it. It is only read, never changed.
  var ROUTE = 'FLYPAD_ROUTE';
  var BUS = 'wt.eb.evt';
  var ORDER = ['origin', 'departureRunwayTransition', 'departure', 'departureEnrouteTransition', 'enroute', 'arrivalEnrouteTransition',
    'arrival', 'arrivalRunwayTransition', 'approachVia', 'approach', 'destination'];
  var generic = null;
  var genericReady = false;
  var route = null;
  var routeWanted = false;
  var routeStale = true;
  var routeTimer = null;
  var lastBusPackage;

  function round(n) {
    return Math.round(n * 1e5) / 1e5;
  }

  function point(p) {
    return p ? [round(p.lat), round(p.long)] : null;
  }

  function slimLeg(leg) {
    if (leg.isDiscontinuity) return { gap: 1 };
    var def = leg.definition || {};
    var calc = leg.calculated || {};
    var path = [];
    for (var i = 0; i < (calc.path || []).length; i++) {
      var v = calc.path[i];
      if (v.type === 0) path.push([point(v.startPoint), point(v.endPoint)]);
      else if (v.type === 1) path.push([point(v.startPoint), point(v.endPoint), point(v.centrePoint), round(v.sweepAngle)]);
    }
    var last = path[path.length - 1];
    var alt = leg.pilotEnteredAltitudeConstraint || def;
    var speed = leg.pilotEnteredSpeedConstraint || def;
    return {
      n: leg.ident,
      p: def.waypoint && def.waypoint.location ? point(def.waypoint.location) : last ? last[1] : null,
      d: calc.distanceWithTransitions,
      path: path,
      alt: alt.altitudeDescriptor ? [alt.altitudeDescriptor, alt.altitude1, alt.altitude2] : undefined,
      spd: speed.speed || undefined
    };
  }

  function publishRoute() {
    var text = JSON.stringify({ t: 'gd', e: ROUTE, d: route });
    if (topics[ROUTE] === text) return;
    topics[ROUTE] = text;
    if (ws && ws.readyState === 1) ws.send(text);
  }

  function readPlan(plan) {
    routeStale = false;
    if (!plan || !plan.originAirport) {
      route = { legs: [] };
    } else {
      var legs = [];
      for (var i = 0; i < ORDER.length; i++) {
        var segment = plan.segments[ORDER[i] + 'Segment'];
        for (var j = 0; segment && j < segment.allLegs.length; j++) legs.push(slimLeg(segment.allLegs[j]));
      }
      route = {
        from: plan.originAirport, to: plan.destinationAirport, fromRwy: plan.originRunway, toRwy: plan.destinationRunway,
        cruise: (plan.performanceData && plan.performanceData.cruiseFlightLevel) || null, active: plan.activeLegIndex, legs: legs
      };
    }
    publishRoute();
  }

  function askRoute() {
    routeTimer = null;
    if (!routeWanted || !genericReady) return;
    // With this flyPad setting every answer would also rewrite the simulator's own flight plan, so only listen then.
    if (GetStoredData(PREFIX + 'FP_SYNC') === 'SAVE') return;
    generic.send(BUS, { busId: -1, packagedId: Math.floor(Math.random() * 1000000000), data: [{ topic: 'flightPlanManager.syncRequest', isCached: false }] });
  }

  function onBus(p) {
    if (!p || !p.data || p.packagedId === lastBusPackage) return;
    lastBusPackage = p.packagedId;
    for (var i = 0; i < p.data.length; i++) {
      var topic = p.data[i].topic;
      if (typeof topic !== 'string' || topic.indexOf('flightPlan') !== 0 || topic === 'flightPlanManager.syncRequest') continue;
      var d = p.data[i].data;
      if (topic === 'flightPlanManager.syncResponse') {
        if (d && d.plans) readPlan(d.plans[0]);
      } else if (topic === 'flightPlan.setActiveLegIndex') {
        if (d && d.planIndex === 0 && !d.forAlternate && route) {
          route.active = d.activeLegIndex;
          publishRoute();
        }
      } else if (/^flightPlan(Manager\.|\.(setSegment|leg))/.test(topic) && (!d || !d.planIndex || d.targetPlanIndex === 0) && !(d && d.forAlternate)) {
        // One change often causes many of these, and the FMS needs a moment to work out the new path.
        routeStale = true;
        clearTimeout(routeTimer);
        routeTimer = setTimeout(askRoute, 3000);
      }
    }
  }

  function wantRoute() {
    routeWanted = true;
    if (routeStale && !routeTimer) askRoute();
  }

  // Weather goes through the interface of the simulator's own weather panel (fs-base-ui, JS/Services/Weather.js). Only the
  // temporary weather of this flight is changed, never a saved preset.
  var WEATHER = 'FLYPAD_WEATHER';
  var LIVE_NAME = /WEATHER_LIVE/i;
  var RAMP_STEPS = 12;
  var RAMP_MS = 5000;
  var weather = null;
  var weatherRun = 0;
  var weatherDone = null;

  function num(v, min, max) {
    v = Number(v);
    return v === v ? Math.min(max, Math.max(min, v)) : min;
  }

  function sayWeather(state, wish, text) {
    var body = JSON.stringify({ t: 'gd', e: WEATHER, d: { state: state, wish: wish && wish.label, text: text } });
    topics[WEATHER] = body;
    if (ws && ws.readyState === 1) ws.send(body);
  }

  function closeWeather() {
    if (!weather) return;
    try { weather.unregister(); } catch (e) { /* already gone */ }
    weather = null;
  }

  // The simulator sends the current preset only right after the registration, so every change registers anew.
  function readWeather(run, done) {
    var list = null;
    var preset = null;
    var ended = false;
    closeWeather();
    var l = weather = RegisterViewListener('JS_LISTENER_WEATHER', function () {
      l.trigger('ASK_WEATHER_LIST');
      l.trigger('ASK_UPDATE_PRESET');
    });
    function finish() {
      if (ended || run !== weatherRun) return;
      ended = true;
      done(l, list, preset);
    }
    function check() { if (list && preset) finish(); }
    l.on('SetWeatherList', function (v) { if (v && v.length) list = v; check(); });
    l.on('UpdatePreset', function (v) { if (v && v.oSettings) preset = v; check(); });
    setTimeout(finish, 4000);
  }

  // Every value comes with the unit the pilot has chosen in the simulator, and with its limits.
  function put(dv, v, kind) {
    if (!dv || typeof dv !== 'object') return;
    var u = String(dv.unit || '').toLowerCase();
    if (kind === 'temp') v = /kelvin|^k$/.test(u) ? v + 273.15 : /fahr|f$/.test(u) ? v * 1.8 + 32 : v;
    else if (kind === 'press') v = /inhg|inch/.test(u) ? v * 0.02953 : /hpa|bar/.test(u) ? v : /pa/.test(u) ? v * 100 : v;
    else if (kind === 'metres') v = /f(ee)?t|foot/.test(u) ? v * 3.28084 : v;
    else if (kind === 'depth') v = /cm|centi/.test(u) ? v * 100 : /in/.test(u) ? v * 39.37 : /f(ee)?t|foot/.test(u) ? v * 3.28084 : v;
    else if (kind === 'knots') v = /km|kph/.test(u) ? v * 1.852 : /m\/s|mps|meter/.test(u) ? v * 0.514444 : /mph|mile/.test(u) ? v * 1.150779 : v;
    else if (kind === 'rain') v = /in/.test(u) ? v / 25.4 : v;
    else if (kind === 'ratio' && (/%|percent/.test(u) || dv.clamp_max === 100)) v *= 100;
    if (typeof dv.clamp_min === 'number' && typeof dv.clamp_max === 'number' && dv.clamp_max > dv.clamp_min) v = num(v, dv.clamp_min, dv.clamp_max);
    dv.value = v;
  }

  function metres(dv) {
    return !dv ? 0 : /f(ee)?t|foot/i.test(dv.unit || '') ? dv.value / 3.28084 : dv.value;
  }

  // Wind grows with height and turns a little to the right, as it does in reality.
  function windAt(w, altitude) {
    var up = num(altitude, 0, 11000) / 11000;
    return { speed: w.wind + (w.aloft - w.wind) * up, dir: w.dir + 25 * up };
  }

  function between(a, b, f) {
    var turn = ((b.dir - a.dir) % 360 + 540) % 360 - 180;
    return { speed: a.speed + (b.speed - a.speed) * f, dir: a.dir + turn * f };
  }

  function fillWeather(preset, w, start, part) {
    var p = JSON.parse(JSON.stringify(preset));
    var s = p.oSettings;
    var i;
    // Heights count from the ground below the aircraft. The simulator's own "above ground" seems to be the mean ground of
    // the area: in a valley the fog would lie high above the airport.
    s.bIsAltitudeAMGL = false;
    put(s.dvMSLGLTemperature, w.temp, 'temp');
    put(s.dvMSLPressure, w.press, 'press');
    put(s.dvPrecipitation, w.rain, 'rain');
    put(s.dvSnowCover, w.snow, 'depth');
    put(s.dvThunderstormRatio, w.storm, 'ratio');
    if (s.dvPollution) {
      var low = s.dvPollution.clamp_min || 0;
      s.dvPollution.value = low + ((s.dvPollution.clamp_max > low ? s.dvPollution.clamp_max : low + 1) - low) * w.haze;
    }
    for (i = 0; i < (p.tCloudLayers || []).length; i++) {
      var c = p.tCloudLayers[i];
      var want = w.clouds[i];
      if (want) {
        put(c.dvAltitudeBot, want[0] + w.ground, 'metres');
        put(c.dvAltitudeTop, want[1] + w.ground, 'metres');
      }
      put(c.dvCoverageRatio, want ? want[2] : 0, 'ratio');
      put(c.dvDensityMultiplier, want ? want[3] : 0, 'ratio');
      put(c.dvCloudScatteringRatio, want ? want[4] : 0, 'ratio');
    }
    var limits = p.oConfig || {};
    for (i = 0; i < (p.tWindLayers || []).length; i++) {
      var l = p.tWindLayers[i];
      var height = metres(l.dvAltitude);
      var now = between(start || windAt(w, height), windAt(w, height), part);
      var rad = ((now.dir % 360 + 360) % 360) * Math.PI / 180;
      put(l.dvSpeed, now.speed, 'knots');
      if (l.dvAngleRad) l.dvAngleRad.value = rad;
      var g = l.gustWaveData;
      if (!g) continue;
      // Gusts belong to the air near the ground.
      var gust = height < 1500 && w.wind > 0 ? w.gust / w.wind : 1;
      if (g.dvAngleRad) g.dvAngleRad.value = rad;
      if (g.dvIntervalS) put(g.dvIntervalS, 15, '');
      put(g.dvSpeedMultiplier, num(gust, limits.fMinGustSpeedRatio || 1, limits.fMaxGustSpeedRatio || 3), '');
    }
    return p;
  }

  function cleanWish(m) {
    var clouds = [];
    for (var i = 0; m.clouds && i < m.clouds.length && i < 3; i++) {
      var c = m.clouds[i];
      var bottom = num(c[0], -1000, 15000);
      clouds.push([bottom, num(c[1], bottom + 30, 18000), num(c[2], 0, 1), num(c[3], 0, 1), num(c[4], 0, 1)]);
    }
    var wind = num(m.wind, 0, 35);
    return {
      label: m.label, live: m.live === true, clouds: clouds, wind: wind, gust: num(m.gust, wind, 45), aloft: num(m.aloft, wind, 90), dir: num(m.dir, 0, 360),
      temp: num(m.temp, -30, 45), rain: num(m.rain, 0, 30), snow: num(m.snow, 0, 0.3), storm: num(m.storm, 0, 0.7), haze: num(m.haze, 0, 1)
    };
  }

  // done hears once how it went: nothing for success, 'ramp' while the wind is still changing, otherwise the problem.
  function setWeather(m, done) {
    if (!m || typeof m !== 'object') return;
    if (weatherDone) weatherDone('replaced');
    weatherDone = done || null;
    function tellStart(text) {
      var tell = weatherDone;
      weatherDone = null;
      if (tell) tell(text);
    }
    var w = cleanWish(m);
    var run = ++weatherRun;
    var start = null;
    function fail(text) {
      if (run !== weatherRun) return;
      closeWeather();
      sayWeather('error', w, text);
      tellStart(text);
    }
    // The pilot has set the altimeter already, so the air pressure stays as it is.
    var press = SimVar.GetSimVarValue('SEA LEVEL PRESSURE', 'millibars');
    w.press = press > 900 && press < 1080 ? press : 1013.25;
    w.ground = num(SimVar.GetSimVarValue('GROUND ALTITUDE', 'meters'), -500, 6000);
    var flying = !SimVar.GetSimVarValue('SIM ON GROUND', 'bool');
    if (flying) start = { speed: SimVar.GetSimVarValue('AMBIENT WIND VELOCITY', 'knots'), dir: SimVar.GetSimVarValue('AMBIENT WIND DIRECTION', 'degrees') };
    sayWeather('busy', w);

    function write(l, preset, step) {
      var part = flying ? step / RAMP_STEPS : 1;
      l.call('UpdateTempWeatherPreset', fillWeather(preset, w, start, part)).then(function () {
        if (run !== weatherRun) return;
        if (part >= 1) {
          closeWeather();
          sayWeather('ok', w);
          tellStart();
          return;
        }
        // In flight a sudden change of wind would upset the aircraft, so it comes over a minute.
        if (step === 1) { sayWeather('ramp', w); tellStart('ramp'); }
        setTimeout(function () { if (run === weatherRun) write(l, preset, step + 1); }, RAMP_MS);
      }, function (e) { fail('refused: ' + e); });
    }

    function go(second) {
      readWeather(run, function (l, list, preset) {
        var live = { index: 0 };
        var other = null;
        for (var i = 0; list && i < list.length; i++) {
          if (list[i].live) live = list[i];
          else if (!other && !list[i].locked) other = list[i];
        }
        if (!list && !preset) { fail('silent'); return; }
        if (w.live) {
          l.trigger('CUSTOM_WEATHER_PRESET_CHANGED', live.index);
          setTimeout(function () { if (run === weatherRun) { closeWeather(); sayWeather('ok', w); tellStart(); } }, 500);
          return;
        }
        if (preset && preset.index !== live.index && !LIVE_NAME.test(preset.sPresetName || '')) { write(l, preset, 1); return; }
        // Live weather cannot be changed. One of the simulator's presets has to take over first.
        if (second || !other) { fail('live'); return; }
        l.trigger('CUSTOM_WEATHER_PRESET_CHANGED', other.index);
        setTimeout(function () { if (run === weatherRun) go(true); }, 1500);
      });
    }
    try { go(false); } catch (e) { fail('error: ' + e); }
  }

  // The view without cockpit. HomePit adds cameras to cameras.cfg; they are the instrument views from number CAMERA_FIRST
  // on, counted from 0. -1 means that they could not be added.
  var CAMERA = 'FLYPAD_CAMERA';
  var CAMERA_FIRST = Number('__CAMERA__');
  var CAMERA_IDS = '__CAMERAS__'.split(',');
  var cameraRun = 0;
  var ZOOM = 'COCKPIT CAMERA ZOOM';
  var zoomDue = false; // zoomBefore still has to be written back
  var zoomBefore = 0; // the pilot's own zoom in the cockpit, while another camera is on
  topics[CAMERA] = JSON.stringify({ t: 'gd', e: CAMERA, d: { first: CAMERA_FIRST, ids: CAMERA_IDS, lens: Number('__LENS__') } });

  function setCamera(name, done) {
    var TYPE = 'CAMERA VIEW TYPE AND INDEX:0';
    var INDEX = 'CAMERA VIEW TYPE AND INDEX:1';
    // Outside means from the pilot's seat, if the aircraft can vanish for that, and otherwise from in front of the nose.
    var from = /^(?:free(mid|fo)?-multi|seat(mid|fo)?-free|near-.)$/.exec(name);
    if (from) {
      from = from[1] || from[2] || '';
      name = CAMERA_IDS.indexOf('seat' + from + '-free') < 0 ? 'free' + from + '-multi' : 'seat' + from + '-free';
    }
    var place = CAMERA_IDS.indexOf(name);
    if (place < 0 && name !== 'cockpit') { done('unknown'); return; }
    if (place >= 0 && !(CAMERA_FIRST >= 0)) { done('missing'); return; }
    // 1 is the pilot's view, 2 are the instrument views.
    var type = place < 0 ? 1 : 2;
    var index = place < 0 ? 0 : CAMERA_FIRST + place;
    var run = ++cameraRun;
    // Menus, loading and replay have cameras of their own.
    if (SimVar.GetSimVarValue('CAMERA STATE', 'Enum') > 10) { done('busy'); return; }

    // Writing the zoom does not change the picture of an instrument view. Coming from another camera does: the picture then
    // starts at 50 %, the camera's own zoom, for which the angles between several monitors were worked out.
    function neighbour() {
      var kind = name.replace(/(mid|fo)(?=-|$)/, '');
      for (var i = 0; i < CAMERA_IDS.length; i++) if (i !== place && CAMERA_IDS[i].replace(/(mid|fo)(?=-|$)/, '') === kind) return CAMERA_FIRST + i;
      return CAMERA_FIRST + (place ? place - 1 : 1);
    }
    var kindNow = SimVar.GetSimVarValue(TYPE, 'Enum');
    var on = type === 2 && kindNow === 2 && SimVar.GetSimVarValue(INDEX, 'Number') === index;
    if (type === 2 && kindNow === 1 && !zoomDue) zoomBefore = SimVar.GetSimVarValue(ZOOM, 'Percentage');
    if (type === 1 && zoomBefore > 0) zoomDue = true;

    function step(wait, next) {
      setTimeout(function () { if (run === cameraRun) next(); else done('replaced'); }, wait);
    }
    // The simulator resets the index when the kind of view changes, so the values go one after the other.
    function attempt(again) {
      SimVar.SetSimVarValue('CAMERA STATE', 'Enum', 2);
      step(150, function () {
        // The simulator does not leave an instrument view for the cockpit if the pilot's view last had the same number, it jumps
        // back at once. Our last camera has a number that no view of the pilot has.
        if (type === 1 && CAMERA_FIRST >= 0 && SimVar.GetSimVarValue(TYPE, 'Enum') === 2 && SimVar.GetSimVarValue(INDEX, 'Number') < CAMERA_FIRST) {
          SimVar.SetSimVarValue(INDEX, 'Number', CAMERA_FIRST + CAMERA_IDS.length - 1);
          step(200, turn);
        } else turn();
      });
      function turn() {
        SimVar.SetSimVarValue(TYPE, 'Enum', type);
        step(150, function () {
          if (on) SimVar.SetSimVarValue(INDEX, 'Number', neighbour());
          step(on ? 200 : 0, choose);
        });
      }
      function choose() {
        SimVar.SetSimVarValue(INDEX, 'Number', index);
        step(700, function () {
          if (SimVar.GetSimVarValue('CAMERA STATE', 'Enum') === 2 && SimVar.GetSimVarValue(TYPE, 'Enum') === type && SimVar.GetSimVarValue(INDEX, 'Number') === index) {
            if (type === 1 && zoomBefore > 0) SimVar.SetSimVarValue(ZOOM, 'Percentage', zoomBefore);
            if (type === 1) zoomBefore = 0;
            zoomDue = false;
            done();
          } else if (again) attempt(false);
          else { zoomDue = false; done('refused'); }
        });
      }
    }
    attempt(true);
  }

  // The cockpit start: the view and the weather that the pilot has saved, with one tap or by itself on a new flight.
  // start.go keeps the plan. This side knows when a flight is new, because a new flight loads the instruments again.
  var START = 'FLYPAD_START';
  var CALM = 3; // seconds in the cockpit before the simulator counts as ready
  var LATE = 60; // so long after that the PC program may still show up. Later on nothing may change by itself.
  var startPlan = null;
  var startRun = 0;
  var start = { state: 'idle' };
  var fresh = true;
  var calm = 0;

  function sayStart() {
    topics[START] = JSON.stringify({ t: 'gd', e: START, d: start });
    if (ws && ws.readyState === 1) ws.send(topics[START]);
  }
  topics[START] = JSON.stringify({ t: 'gd', e: START, d: start });

  // The wind goes with the runway in the FMS. As long as there is none, it goes with the nose of the aircraft.
  function startWind(w) {
    var plan = route || {};
    var ground = SimVar.GetSimVarValue('SIM ON GROUND', 'bool');
    var end = w.ref === 'nose' ? null : w.ref === 'to' || (w.ref !== 'from' && !ground) ? plan.toRwy : plan.fromRwy;
    var number = /(\d\d)[LCRT]?$/.exec(end || '');
    var heading = number ? Number(number[1]) * 10 + SimVar.GetSimVarValue('MAGVAR', 'degrees') : SimVar.GetSimVarValue('PLANE HEADING DEGREES TRUE', 'degrees');
    return { dir: ((Math.round((heading + w.rel) / 10) * 10 + 359) % 360 + 360) % 360 + 1, nose: !number && w.ref !== 'nose' };
  }

  function runStart(auto) {
    var plan = startPlan;
    if (!plan) return;
    var run = ++startRun;
    fresh = false;
    start = { state: plan.camera || plan.weather ? 'busy' : 'done', auto: auto, camera: plan.camera ? 'busy' : '', weather: plan.weather ? 'busy' : '' };
    sayStart();
    function done(part, result) {
      if (run !== startRun) return;
      start[part] = result || 'ok';
      if (start.camera !== 'busy' && start.weather !== 'busy') start.state = 'done';
      sayStart();
    }

    if (plan.camera) {
      setCamera(plan.camera, function (problem) {
        done('camera', problem === 'busy' ? 'away' : problem); // here busy means still at it
        if (!auto || problem || plan.camera === 'cockpit') return;
        // Right after loading the simulator may go back to the pilot's seat once more.
        var mine = cameraRun;
        setTimeout(function () {
          if (run !== startRun || mine !== cameraRun || SimVar.GetSimVarValue('CAMERA STATE', 'Enum') !== 2) return;
          if (SimVar.GetSimVarValue('CAMERA VIEW TYPE AND INDEX:0', 'Enum') === 1) setCamera(plan.camera, function (p) { done('camera', p); });
        }, 4000);
      });
    }

    if (!plan.weather) return;
    function weatherNow(again) {
      if (run !== startRun) return;
      var w = JSON.parse(JSON.stringify(plan.weather));
      if (!w.live) {
        var wind = startWind(w);
        w.dir = wind.dir;
        start.nose = wind.nose;
      }
      w.label = { id: w.id, name: w.name, level: w.level, live: w.live, dir: w.dir, plan: plan.weather };
      setWeather(w, function (problem) {
        // Right after loading the weather panel may not answer yet.
        if (problem === 'silent' && again) setTimeout(function () { weatherNow(false); }, 8000);
        else done('weather', problem);
      });
    }
    if (plan.weather.live || plan.weather.ref === 'nose') { weatherNow(auto); return; }
    wantRoute();
    var waited = 0;
    (function wait() {
      if ((route && !routeStale) || ++waited > 6) {
        if (!active) routeWanted = false;
        weatherNow(auto);
      } else setTimeout(wait, 500);
    })();
  }

  function watchFlight() {
    var game = null;
    try { game = window.parent.document.body.getAttribute('gamestate'); } catch (e) { /* the camera alone has to do */ }
    var camera = SimVar.GetSimVarValue('CAMERA STATE', 'Enum');
    // Some flights keep the instruments. The main menu, loading, "Ready to fly" and the world map tell those.
    if (game === 'mainmenu' || game === 'loading' || game === 'briefing' || camera === 12) {
      if (!fresh) {
        startRun++;
        start = { state: 'idle' };
        sayStart();
      }
      fresh = true;
      calm = 0;
      return;
    }
    if (!fresh) return;
    if (camera !== 2) {
      calm = 0;
      return;
    }
    calm++;
    if (calm < CALM) return;
    if (startPlan) {
      fresh = false;
      if (startPlan.auto) runStart(true);
    } else if (calm > LATE) fresh = false;
  }

  // The landing recorder. It writes down the approach below 3,000 feet and the touchdown for the page "Landung", also when no
  // page is open. Far from the ground it looks once a second, the many readings only come in the last seconds.
  var LOW = 3000;
  var f32 = new Float32Array(1);
  var u32 = new Uint32Array(f32.buffer);
  var flight = null; // the approach that is being recorded
  var idle = 0;
  var landings = []; // finished, until the PC program has them
  var airportWanted = null;

  function sv(name, unit) {
    return SimVar.GetSimVarValue(name, unit);
  }

  function arinc(name) {
    var raw = sv(name, 'number');
    var state = Math.floor(raw / 4294967296);
    u32[0] = raw % 4294967296;
    return state === 2 || state === 3 ? f32[0] : null;
  }

  function cut(n, digits) {
    var f = Math.pow(10, digits);
    return typeof n === 'number' && n === n ? Math.round(n * f) / f : null;
  }

  var COLS = ['t', 'lat', 'lon', 'alt', 'agl', 'cas', 'tgt', 'vs', 'pitch', 'roll', 'hdg', 'gs', 'ap', 'tla', 'gear', 'flaps'];
  function row(t, now) {
    return [
      cut(t, 2), cut(now.lat, 7), cut(now.lon, 7), cut(sv('PLANE ALTITUDE', 'feet'), 1), cut(now.agl, 1),
      cut(arinc('L:A32NX_ADIRS_ADR_1_COMPUTED_AIRSPEED'), 1), cut(arinc('L:A32NX_FMGC_1_PFD_SELECTED_SPEED'), 1), Math.round(now.vs),
      // The simulator counts nose down and left wing down as positive.
      cut(-sv('PLANE PITCH DEGREES', 'degrees'), 2), cut(-sv('PLANE BANK DEGREES', 'degrees'), 1), cut(sv('PLANE HEADING DEGREES TRUE', 'degrees'), 1), cut(now.gs, 1),
      sv('L:A32NX_FMGC_1_AP_ENGAGED', 'bool') || sv('L:A32NX_FMGC_2_AP_ENGAGED', 'bool') ? 1 : 0,
      cut(Math.max(sv('L:A32NX_AUTOTHRUST_TLA:1', 'number'), sv('L:A32NX_AUTOTHRUST_TLA:2', 'number')), 1),
      sv('L:A32NX_GEAR_LEFT_POSITION', 'number') > 0.99 && sv('L:A32NX_GEAR_RIGHT_POSITION', 'number') > 0.99 ? 1 : 0, sv('L:A32NX_FLAPS_HANDLE_INDEX', 'number')
    ];
  }

  function sendLandings() {
    for (var i = 0; i < landings.length; i++) send({ t: 'landing', d: landings[i] });
  }

  function finishLanding(f, again) {
    flight = null;
    // Too short for an approach: the flight started on the runway or right above it.
    if (f.contacts[0].t < 15) return;
    landings.push({ id: String(Date.now()), cols: COLS, s: f.rows, contacts: f.contacts, wind: f.wind, weight: f.weight, glide: f.glide, go: again });
    if (landings.length > 5) landings.shift();
    sendLandings();
  }

  function record() {
    if (!flight && ++idle < 30) return;
    idle = 0;
    // A new flight, the menu or a replay is no landing.
    if (fresh || sv('CAMERA STATE', 'Enum') > 10) { flight = null; return; }
    var ground = !!sv('SIM ON GROUND', 'bool');
    var now = { agl: sv('PLANE ALT ABOVE GROUND MINUS CG', 'feet'), vs: sv('VELOCITY WORLD Y', 'feet per second') * 60 };
    if (!flight) {
      if (ground || now.agl > LOW || now.agl < 200 || now.vs > -200) return;
      flight = { t: 0, clock: null, rows: [], contacts: [], climb: 0, next: 0 };
    }
    var f = flight;
    // The simulator's own clock stands still in a pause. The pilot may also change the time of day.
    var clock = sv('E:ABSOLUTE TIME', 'seconds');
    var dt = f.clock === null ? 0 : clock - f.clock;
    f.clock = clock;
    if (dt === 0 && f.rows.length) return;
    if (!(dt > 0 && dt < 5)) dt = 0;
    f.t += dt;
    now.lat = sv('PLANE LATITUDE', 'degrees');
    now.lon = sv('PLANE LONGITUDE', 'degrees');
    now.gs = sv('GROUND VELOCITY', 'knots');
    var last = f.last;
    f.last = now;
    if (last && Math.abs(now.lat - last.lat) + Math.abs(now.lon - last.lon) > 0.05) { flight = null; return; } // moved by hand
    var hit = f.contacts[f.contacts.length - 1];

    if (ground && !f.ground) {
      // Before the wheels touch, the sink rate is still the real one. The simulator keeps one of its own as well, a moment later.
      if (f.contacts.length > 9) f.contacts.pop();
      hit = { t: cut(f.t, 2), lat: cut(now.lat, 7), lon: cut(now.lon, 7), vs: Math.round(last ? last.vs : now.vs), sim: null, g: 0, hop: 0 };
      f.contacts.push(hit);
      if (f.contacts.length === 1) {
        f.wind = [cut(sv('AMBIENT WIND DIRECTION', 'degrees'), 0), cut(sv('AMBIENT WIND VELOCITY', 'knots'), 1)];
        f.weight = Math.round(sv('TOTAL WEIGHT', 'kilograms'));
        f.rows.push(row(f.t, now));
      }
    }
    f.ground = ground;

    if (hit) {
      var since = f.t - hit.t;
      if (since <= 1) hit.g = Math.max(hit.g, cut(sv('G FORCE', 'gforce'), 2));
      if (since >= 0.15 && hit.sim === null) hit.sim = Math.round(Math.abs(sv('PLANE TOUCHDOWN NORMAL VELOCITY', 'feet per second')) * 60);
      if (!ground) {
        hit.hop = Math.max(hit.hop, cut(now.agl, 1));
        if (now.agl > 50) { finishLanding(f, true); return; }
      } else if (now.gs < 40 || f.t - f.contacts[0].t > 90) { finishLanding(f, false); return; }
    } else {
      // After a go-around only the next approach counts.
      f.climb = now.vs > 400 ? f.climb + dt : 0;
      if (now.agl > LOW + 500 || f.climb > 8) { flight = null; return; }
      if (f.glide === undefined && now.agl < 1500) f.glide = cut(sv('NAV RAW GLIDE SLOPE:3', 'degrees'), 2);
    }
    if (f.t < f.next) return;
    f.next = f.t + (hit ? (f.t - f.contacts[0].t < 4 ? 0.1 : 1) : now.agl > 500 ? 1 : now.agl > 120 ? 0.5 : 0.06);
    f.rows.push(row(f.t, now));
    while (f.rows.length > 1 && f.t - f.rows[0][0] > 600) f.rows.shift();
  }

  // The runways as they lie in this simulator, so that the distance to the centre line is right.
  function sendRunways(ident) {
    if (airportWanted === null) {
      Coherent.on('SendAirport', function (a) {
        if (!a || !airportWanted || String(a.icao).substr(7).trim() !== airportWanted) return;
        var list = [];
        for (var i = 0; i < (a.runways || []).length; i++) {
          var r = a.runways[i];
          list.push({ n: r.designation, d: [r.designatorCharPrimary, r.designatorCharSecondary], lat: r.latitude, lon: r.longitude, dir: r.direction, l: r.length, w: r.width, s: [r.primaryThresholdLength, r.secondaryThresholdLength] });
        }
        send({ t: 'runways', icao: airportWanted, v: list });
        airportWanted = '';
      });
    }
    airportWanted = ident;
    Coherent.call('LOAD_AIRPORT', 'A      ' + (ident + '     ').substr(0, 5));
  }

  function watchDisplays() {
    var lastPackage;
    if (typeof RegisterGenericDataListener === 'function') {
      generic = RegisterGenericDataListener(function () {
        genericReady = true;
        generic.onDataReceived(BUS, onBus);
        generic.onDataReceived('EB_EVENTS', function (p) {
          if (!p || !p.data || p.packagedId === lastPackage) return;
          lastPackage = p.packagedId;
          for (var i = 0; i < p.data.length; i++) {
            var topic = p.data[i].topic;
            if (!TOPICS.test(topic)) continue;
            var text = JSON.stringify({ t: 'gd', e: topic, d: p.data[i].data });
            if (topics[topic] === text) continue;
            topics[topic] = text;
            if (ws && ws.readyState === 1) ws.send(text);
          }
        });
      });
    }
    Coherent.on('OnInteractionEvent', function (target, args) {
      if (args && BUTTONS.test(args[0])) send({ t: 'h', a: [args[0]] });
    });
  }

  try {
    watchDisplays();
  } catch (e) {
    console.error('[HomePit] displays', e);
  }
  setInterval(poll, POLL_MS);
  setInterval(watchFlight, 1000);
  setInterval(record, POLL_MS);
  // The FMS may still be starting and not answer yet.
  setInterval(function () { if (routeWanted && active && routeStale && !routeTimer) askRoute(); }, 10000);
  connect();
})();
