/* HomePit, failures. Runs inside the cockpit flyPad (EFB instrument, CoherentGT, roughly Safari 11 JS).
 * The cockpit flyPad owns the list of active failures, so everything goes through its own functions and
 * the cockpit and the browser always show the same.
 * SPDX-License-Identifier: GPL-3.0 */
(function () {
  'use strict';
  // The same file also runs in the browser copy of the flyPad. There it must stay quiet.
  if (window.__flypad || window.__flypadFailures) return;
  window.__flypadFailures = true;

  var COMMAND = 'FLYPAD_REMOTE_FAILURE_CMD';
  var STATE = 'FLYPAD_REMOTE_FAILURE_STATE';
  var TICK_MS = 250;
  var AGENT_SECONDS = 8; // time until a discharged fire bottle puts the fire out
  // FlyByWire has no failure entry for these. The variables are the ones its warning computer reads.
  var FIRES = {
    ENG1: { alarm: 'L:A32NX_FIRE_TEST_ENG1', agents: ['L:A32NX_FIRE_ENG1_AGENT1_Discharge', 'L:A32NX_FIRE_ENG1_AGENT2_Discharge'] },
    ENG2: { alarm: 'L:A32NX_FIRE_TEST_ENG2', agents: ['L:A32NX_FIRE_ENG2_AGENT1_Discharge', 'L:A32NX_FIRE_ENG2_AGENT2_Discharge'] },
    APU: { alarm: 'L:A32NX_FIRE_TEST_APU', agents: ['L:A32NX_FIRE_APU_AGENT1_Discharge'] },
    CARGO: { alarm: 'L:A32NX_FIRE_TEST_CARGO', agents: ['L:A32NX_CARGOSMOKE_FWD_DISCHARGED'] },
  };
  // A bird strike is a bang followed by ordinary failures: { after: seconds, do: action }.
  var BANG = 'FLYPAD_REMOTE_BANG';
  var BIRDS = {
    '1': [{ after: 0, do: BANG }, { after: 1.5, do: 'engine:1' }],
    '2': [{ after: 0, do: BANG }, { after: 1.5, do: 'engine:2' }],
    both: [{ after: 0, do: BANG }, { after: 1, do: BANG }, { after: 1.5, do: 'engine:1' }, { after: 4, do: 'engine:2' }],
  };
  // What a single damaged engine may bring along: a fire alarm, or a leak in the hydraulics its pump feeds, or nothing.
  var BIRD_EXTRAS = { '1': ['fire:ENG1', 'fbw:29000', ''], '2': ['fire:ENG2', 'fbw:29002', ''] };
  var LIMITS = { time: [1, 7200], random: [60, 7200], speed: [30, 400], up: [10, 41000], down: [10, 41000] };

  // Ready-made exercises. Several entries in "pick" mean one of them is chosen by chance.
  // "v1" is relative to the V1 the pilot entered in the MCDU. "cruise" waits for level flight above FL200.
  var DRILLS = {
    v1cut: { pick: [['engine:1'], ['engine:2']], kind: 'v1', value: 3 },
    abort: { pick: [['engine:1'], ['engine:2']], kind: 'v1', value: -20 },
    fire: { pick: [['fire:ENG1'], ['fire:ENG2']], kind: 'up', value: 500 },
    power: { pick: [['fbw:24020', 'fbw:24021']], kind: 'up', value: 3000 },
    decompression: { pick: [['fbw:21019']], kind: 'cruise', value: 180 },
    dual: { pick: [['engine:1', 'engine:2']], kind: 'cruise', value: 180 },
    hydraulics: { pick: [['fbw:29000', 'fbw:29002']], kind: 'down', value: 8000 },
    gear: { pick: [['fbw:32020']], kind: 'down', value: 5000 },
    birdtakeoff: { pick: [['bird:1'], ['bird:2']], kind: 'up', value: 300 },
    birdboth: { pick: [['bird:both']], kind: 'up', value: 2800 },
    birdapproach: { pick: [['bird:1'], ['bird:2']], kind: 'down', value: 1000 },
  };

  var bus = RegisterViewListener('JS_LISTENER_SIMVARS', undefined, true);
  var fires = {}; // burning because of us: { before: agent values at the start, out: seconds since an agent was used }
  var engines = {}; // failed because of us
  var wanted = {}; // engine failure of the simulator that is being switched: { on, wait, tries }
  var restarts = {}; // engine is being started again: { step, wait, shown }
  var byHand = {}; // engine that the pilot has to start, because switches of a real cockpit hold their positions
  var mode = 1; // position of the mode selector before we moved it
  var later = []; // consequences of a bird strike still to come
  var armed = [];
  var nextId = 1;
  var lastTime = null;
  var lastState = '';

  function get(name, unit) {
    return SimVar.GetSimVarValue(name, unit);
  }
  function set(name, unit, value) {
    var done = SimVar.SetSimVarValue(name, unit, value);
    if (done && done.catch) done.catch(function (e) { console.error('[HomePit] ' + name, e); });
  }

  // Position of the engine master switch.
  function fuelOn(id) {
    return !!get('FUELSYSTEM VALVE SWITCH:' + id, 'bool');
  }

  // A switch takes a moment of real time to show, also while the simulator runs faster. While it is paused nothing shows.
  function atMost(dt) {
    return Math.min(dt, TICK_MS / 1000);
  }

  function broken(id) {
    return !!get('ENG FAILED:' + id, 'bool');
  }

  // The simulator only has an event that changes the failure to the opposite, and shows the result a moment later.
  function setBroken(id, on) {
    wanted[id] = { on: on, wait: wanted[id] ? wanted[id].wait : 0, tries: 0 };
    switchBroken(0);
  }

  function switchBroken(dt) {
    for (var id in wanted) {
      var w = wanted[id];
      w.wait -= atMost(dt);
      if (w.wait > 0) continue;
      if (broken(id) === w.on || w.tries >= 5) {
        delete wanted[id];
        continue;
      }
      set('K:TOGGLE_ENGINE' + id + '_FAILURE', 'number', 0);
      w.tries++;
      w.wait = 1;
    }
  }

  // The list lives in a React context right at the top of the flyPad.
  function orchestrator() {
    var mount = document.getElementById('MSFS_REACT_MOUNT');
    var root = mount && mount._reactRootContainer;
    root = root && (root._internalRoot || root);
    var stack = [root && root.current];
    for (var n = 0; stack.length && n < 400; n++) {
      var fiber = stack.pop();
      if (!fiber) continue;
      var value = fiber.memoizedProps && fiber.memoizedProps.value;
      if (value && value.allFailures && value.activeFailures && typeof value.activate === 'function') return value;
      stack.push(fiber.sibling, fiber.child);
    }
    return null;
  }

  function known(action) {
    var part = String(action).split(':');
    if (part[0] === 'engine') return part[1] === '1' || part[1] === '2';
    if (part[0] === 'bird') return BIRDS.hasOwnProperty(part[1]);
    if (part[0] === 'fire') return FIRES.hasOwnProperty(part[1]);
    if (part[0] !== 'fbw') return false;
    var o = orchestrator();
    return !!o && o.allFailures.some(function (f) { return String(f.identifier) === part[1]; });
  }

  function start(action) {
    var part = action.split(':');
    var id = part[1];
    if (part[0] === 'fbw') {
      orchestrator().activate(Number(id));
    } else if (part[0] === 'fire') {
      if (!fires[id]) fires[id] = { before: FIRES[id].agents.map(function (a) { return get(a, 'bool') ? 1 : 0; }), out: 0 };
      set(FIRES[id].alarm, 'bool', 1);
    } else if (part[0] === 'bird') {
      BIRDS[id].forEach(function (x) { later.push({ left: x.after, do: x.do }); });
      var extra = BIRD_EXTRAS[id] && BIRD_EXTRAS[id][Math.floor(Math.random() * 3)];
      if (extra && known(extra)) later.push({ left: 15 + Math.random() * 15, do: extra });
    } else {
      if (!fuelOn(id) || engines[id]) return; // not running, nothing to fail
      delete restarts[id];
      delete byHand[id];
      engines[id] = 'on';
      // Not by closing the fuel valve: ENG MASTER switches of a real cockpit open it again at once.
      setBroken(id, true);
    }
  }

  function stop(action) {
    var part = action.split(':');
    var id = part[1];
    if (part[0] === 'fbw') {
      orchestrator().deactivate(Number(id));
    } else if (part[0] === 'fire') {
      delete fires[id];
      set(FIRES[id].alarm, 'bool', 0);
    } else if (part[0] === 'engine' && engines[id]) {
      delete engines[id];
      setBroken(id, false);
      // Start it like a pilot would: mode selector to IGN/START, fuel off and on, selector back.
      if (!Object.keys(restarts).length) mode = get('TURB ENG IGNITION SWITCH EX1:1', 'number');
      restarts[id] = { step: 0, wait: 0, shown: 0 };
      modeSelector(2);
    }
  }

  function modeSelector(position) {
    set('K:TURBINE_IGNITION_SWITCH_SET1', 'number', position);
    set('K:TURBINE_IGNITION_SWITCH_SET2', 'number', position);
  }

  function restartEngines(dt) {
    for (var id in restarts) {
      var r = restarts[id];
      r.wait += dt;
      r.shown += atMost(dt);
      if (r.shown < 2) continue;
      var running = r.step === 2 && get('L:A32NX_ENGINE_STATE:' + id, 'number') === 1;
      // Every step has to show, otherwise a real switch holds its position. Without air or in vain it takes too long.
      var held = r.step === 0 ? get('TURB ENG IGNITION SWITCH EX1:1', 'number') !== 2 : r.step === 1 ? fuelOn(id) : !fuelOn(id);
      if (running || held || r.wait > 120) {
        if (!running) byHand[id] = true;
        delete restarts[id];
        if (!Object.keys(restarts).length && mode !== 2) modeSelector(mode);
      } else if (r.step < 2) {
        set(r.step ? 'K:FUELSYSTEM_VALVE_OPEN' : 'K:FUELSYSTEM_VALVE_CLOSE', 'number', Number(id));
        r.step++;
        r.wait = r.shown = 0;
      }
    }
    for (var e in byHand) if (get('L:A32NX_ENGINE_STATE:' + e, 'number') === 1) delete byHand[e];
  }

  function fightFires(dt) {
    for (var id in fires) {
      var f = fires[id];
      var used = FIRES[id].agents.some(function (a, i) { return get(a, 'bool') && !f.before[i]; });
      if (used) f.out += dt;
      if (f.out >= AGENT_SECONDS) stop('fire:' + id);
      // Releasing a TEST button on the overhead clears the same variable, but the fire is still burning.
      else if (!get(FIRES[id].alarm, 'bool')) set(FIRES[id].alarm, 'bool', 1);
    }
  }

  function followUp(dt) {
    var due = [];
    later = later.filter(function (x) {
      x.left -= dt;
      if (x.left <= 0) due.push(x.do);
      return x.left > 0;
    });
    due.forEach(function (x) {
      if (x === BANG) bus.triggerToAllSubscribers(BANG, 1);
      else start(x);
    });
  }

  function measure(kind) {
    return kind === 'speed' || kind === 'v1' ? get('AIRSPEED INDICATED', 'knots') : get('PLANE ALT ABOVE GROUND MINUS CG', 'feet');
  }

  // The value that triggers, or 0 while it is not known yet.
  function target(a) {
    if (a.kind !== 'v1') return a.value;
    var v1 = get('L:AIRLINER_V1_SPEED', 'knots');
    return v1 > 0 ? v1 + a.value : 0;
  }

  // Counts level flight in cruise, but starts after a time nobody knows.
  function inCruise(a, dt) {
    if (get('INDICATED ALTITUDE', 'feet') > 20000 && Math.abs(get('VERTICAL SPEED', 'feet per minute')) < 300) a.wait -= dt;
    return a.wait <= 0;
  }

  function arm(actions, kind, value, drill, hidden) {
    var a = { id: nextId++, actions: actions, kind: kind, value: value, drill: drill, hidden: hidden };
    if (kind === 'time') a.left = value;
    else if (kind === 'random') a.left = 10 + Math.random() * (value - 10);
    else if (kind === 'cruise') a.wait = 30 + Math.random() * value;
    else a.last = measure(kind);
    armed.push(a);
  }

  function armDrill(name) {
    var usable = Object.keys(DRILLS).filter(function (d) { return DRILLS[d].pick.every(function (p) { return p.every(known); }); });
    var hidden = name === 'surprise';
    if (hidden) {
      // Only what can still happen on this flight.
      var ground = get('SIM ON GROUND', 'bool');
      var height = measure('up');
      usable = usable.filter(function (d) {
        var k = DRILLS[d];
        return k.kind === 'cruise' || (k.kind === 'down' ? ground || height > k.value : k.kind === 'v1' ? ground : height < k.value);
      });
      name = usable[Math.floor(Math.random() * usable.length)];
    }
    if (usable.indexOf(name) < 0) return;
    armed = armed.filter(function (a) { return !a.drill; }); // one exercise at a time
    var d = DRILLS[name];
    arm(d.pick[Math.floor(Math.random() * d.pick.length)], d.kind, d.value, name, hidden);
  }

  function checkArmed(dt) {
    for (var i = armed.length - 1; i >= 0; i--) {
      var a = armed[i];
      var fire;
      if (a.left !== undefined) {
        a.left -= dt;
        fire = a.left <= 0;
      } else if (a.kind === 'cruise') {
        fire = inCruise(a, dt);
      } else {
        // Only passing the value counts. Otherwise "below 500 ft" would fire while still parked.
        var now = measure(a.kind);
        var at = target(a);
        fire = at > 0 && (a.kind === 'down' ? a.last > at && now <= at : a.last < at && now >= at);
        a.last = now;
      }
      if (fire) {
        armed.splice(i, 1);
        a.actions.filter(known).forEach(start);
      }
    }
  }

  function publish(force) {
    var o = orchestrator();
    var active = o ? Array.from(o.activeFailures).map(function (id) { return 'fbw:' + id; }) : [];
    for (var e in engines) active.push('engine:' + e);
    for (var f in FIRES) if (fires[f]) active.push('fire:' + f);
    var state = JSON.stringify({
      v: 1,
      list: o ? o.allFailures.map(function (x) { return [x.ata, x.identifier, x.name]; }) : null,
      active: active,
      restarting: Object.keys(restarts),
      byHand: Object.keys(byHand),
      stopped: ['1', '2'].filter(function (id) { return !fuelOn(id); }),
      // A surprise stays one, also for whoever looks at the page.
      armed: armed.map(function (a) {
        if (a.hidden) return { id: a.id, drill: 'surprise' };
        return a.drill ? { id: a.id, drill: a.drill } : { id: a.id, actions: a.actions, kind: a.kind, value: a.value };
      }),
      v1: Math.round(get('L:AIRLINER_V1_SPEED', 'knots')) || 0,
    });
    if (!force && state === lastState) return;
    lastState = state;
    bus.triggerToAllSubscribers(STATE, state);
  }

  function command(text) {
    var m = JSON.parse(text);
    var actions = (m.actions || []).filter(known);
    if (m.c === 'start') {
      actions.forEach(start);
    } else if (m.c === 'stop') {
      actions.forEach(stop);
    } else if (m.c === 'arm') {
      var limit = LIMITS.hasOwnProperty(m.kind) && LIMITS[m.kind];
      if (!limit || !actions.length || !(m.value >= limit[0] && m.value <= limit[1]) || armed.length >= 20) return publish(true);
      arm(actions, m.kind, m.value);
    } else if (m.c === 'drill') {
      armDrill(m.drill);
    } else if (m.c === 'disarm') {
      armed = armed.filter(function (x) { return x.id !== m.id; });
    } else if (m.c === 'reset') {
      armed = [];
      later = [];
      for (var f in fires) stop('fire:' + f);
      for (var e in engines) stop('engine:' + e);
      var o = orchestrator();
      if (o) Array.from(o.activeFailures).forEach(function (id) { o.deactivate(id); });
    }
    publish(true);
  }

  function tick() {
    // Simulation time stands still while the simulator is paused, and so do the timers here.
    var time = get('E:SIMULATION TIME', 'seconds');
    var dt = lastTime === null ? 0 : Math.min(Math.max(time - lastTime, 0), 5);
    lastTime = time;
    switchBroken(dt);
    ['1', '2'].forEach(function (id) {
      // It may have failed before this page was loaded.
      if (!engines[id] && !wanted[id] && broken(id)) engines[id] = 'on';
      if (!engines[id]) return;
      if (!fuelOn(id)) engines[id] = 'off';
      else if (engines[id] === 'off') { // the pilot starts it again with ENG MASTER, so it is no longer failed
        delete engines[id];
        setBroken(id, false);
      }
    });
    restartEngines(dt);
    fightFires(dt);
    checkArmed(dt);
    followUp(dt);
    publish(false);
  }

  function safely(fn) {
    return function (x) {
      try {
        fn(x);
      } catch (e) {
        console.error('[HomePit] failures', e);
      }
    };
  }

  Coherent.on(COMMAND, safely(command));
  setInterval(safely(tick), TICK_MS);
})();
