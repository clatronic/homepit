/* HomePit, overhead panel. Variables, events and light logic follow the A32NX cockpit model
 * (A320_NEO_INTERIOR.xml and its templates, release 2020.15.0). Every control sits where it is in the cockpit model;
 * the plates, lettering and breakers behind them are overhead-front-*.svg and overhead-rear-*.svg.
 * SPDX-License-Identifier: GPL-3.0 */
(function () {
  'use strict';

  // ---- connection -------------------------------------------------------------------------------------------------
  const values = new Map();
  const expected = new Map(); // what this page has just set, until the aircraft has had time to answer
  const subs = new Map();
  const held = new Map();
  const failedCalls = new Map();
  let ws = null;
  let online = false;
  let nextCall = 1;
  let batch = [];
  let drawing = false;

  const send = (m) => ws && ws.readyState === 1 && ws.send(JSON.stringify(m));
  const status = (text) => {
    online = text === 'online';
    document.body.classList.toggle('offline', !online);
    window.parent.postMessage({ flypad: text }, location.origin);
  };

  /** Current value of a simulator variable as a number. Asks for it on first use. */
  function v(n, u = 'number') {
    const id = `S|${n}|${u}`;
    if (!subs.has(id)) {
      const s = { id, k: 'S', n, u };
      subs.set(id, s);
      if (!batch.length) queueMicrotask(() => { send({ t: 'sub', v: batch }); batch = []; });
      batch.push(s);
    }
    return Number(expected.get(id)?.val ?? values.get(id) ?? 0);
  }
  const L = (n) => v(`L:${n}`);
  const A = (n, u = 'bool') => v(n, u);

  const set = (n, val, u = 'number') => { if (online) send({ t: 'set', n, u, v: val }); };
  // Show it at once. After a second only what the aircraft reports counts, in case it refused.
  const expect = (n, val, u = 'number') => {
    const id = `S|${n}|${u}`;
    const mine = { val };
    expected.set(id, mine);
    setTimeout(() => { if (expected.get(id) === mine) { expected.delete(id); draw(); } }, 1000);
    draw();
  };
  const setL = (n, val) => {
    if (!online) return;
    set(`L:${n}`, val);
    expect(`L:${n}`, val);
  };
  const toggleL = (n) => setL(n, L(n) ? 0 : 1);
  const K = (n, val = 0) => set(`K:${n}`, val);
  /** Event with two values, which the simulator only takes through its key event interface. */
  const K2 = (n, a, b) => {
    if (!online) return;
    const id = nextCall++;
    failedCalls.set(id, n);
    send({ t: 'call', id, n: 'TRIGGER_KEY_EVENT', a: [n, false, a, b, 0] });
  };

  // While another view covers this one, the simulator does not have to read all these values.
  let resting = false;
  function rest(on) {
    resting = on;
    send({ t: 'rest', on });
  }

  function connect() {
    ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(ws);
    ws.onopen = () => { if (resting) rest(true); if (subs.size) send({ t: 'sub', v: [...subs.values()] }); };
    ws.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.t === 'v') {
        for (const [id, val] of m.v) if (subs.has(id)) values.set(id, val);
        draw();
      } else if (m.t === 'sim') {
        status(m.on ? 'online' : 'offline');
        // A button held when the connection broke must not stay pressed in the aircraft.
        if (m.on) for (const [key, up] of held) { up(); held.delete(key); }
      } else if (m.t === 'r') {
        if (!m.ok) toast(T`${failedCalls.get(m.id)} wurde vom Simulator nicht angenommen: ${said(m.v)}`);
        failedCalls.delete(m.id);
      }
    };
    ws.onclose = () => { status('disconnected'); setTimeout(connect, 2000); };
  }

  // ---- power and light test ---------------------------------------------------------------------------------------
  const bus = (n) => L(`A32NX_ELEC_${n}_BUS_IS_POWERED`);
  const ac1 = () => bus('AC_1');
  const ac2 = () => bus('AC_2');
  const ess = () => bus('AC_ESS_SHED');
  const essInv = () => bus('AC_ESS_SHED') || bus('AC_STAT_INV');
  const always = () => 1;
  const lightTest = () => L('A32NX_OVHD_INTLT_ANN') === 0 && bus('DC_2');

  // ---- controls ---------------------------------------------------------------------------------------------------
  const updates = [];
  const el = (tag, cls, text) => {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  };
  let group = '';
  const root = document.getElementById('panel');
  /** Centre of each control in mm, measured in the cockpit model: x from the centre line, y from the rear edge. */
  const PLACE = {
    PA: [84.2, 672.5], 'COCKPIT DOOR VIDEO': [156.5, 672.6], 'ADIRS IR 1': [48.9, 736.7], 'ADIRS IR 2': [156.1, 736.8],
    'ADIRS IR 3': [101.9, 736.7], 'ON BAT': [101.5, 708], 'ADIRS IR 1 MODE': [47.3, 772.2], 'ADIRS IR 2 MODE': [155.9, 772.1],
    'ADIRS IR 3 MODE': [102, 772.1], 'ADIRS ADR 1': [49, 803.9], 'ADIRS ADR 2': [156, 804], 'ADIRS ADR 3': [103, 803.9],
    'FLT CTL ELAC 1': [87.5, 887.9], 'FLT CTL SEC 1': [122.1, 887.8], 'FLT CTL FAC 1': [155.4, 887.7], 'EVAC COMMAND': [80.4, 932.7],
    'EVAC HORN SHUT OFF': [121.8, 932], EVAC: [161.3, 932.7], 'EMER ELEC PWR EMER GEN TEST': [43.5, 981.8], 'EMER ELEC PWR GEN 1 LINE': [81.3, 981.9],
    'EMER ELEC PWR RAT & EMER GEN': [119.6, 981.9], 'EMER ELEC PWR MAN ON': [145.3, 980.6], 'GPWS TERR': [37.6, 1030], 'GPWS SYS': [71.3, 1029.1],
    'GPWS G/S MODE': [105, 1028.8], 'GPWS FLAP MODE': [134.2, 1028.2], 'GPWS LDG FLAP 3': [163.8, 1028], 'RCDR GND CTL': [78.9, 1066.4],
    'RCDR CVR TEST': [159.4, 1064.9], 'OXYGEN MASK MAN ON': [78.4, 1111.8], 'OXYGEN PASSENGER': [119.8, 1110.1], 'OXYGEN CREW SUPPLY': [161.9, 1110.1],
    'CALLS MECH': [37.3, 1151.3], 'CALLS ALL': [68.4, 1151.4], 'CALLS FWD': [99.9, 1151.3], 'CALLS AFT': [131.8, 1151.3],
    'CALLS EMER': [161.1, 1153.1], 'WIPER L': [146.2, 1195], 'WIPER L RAIN RPLNT': [79.2, 1188.7], 'FIRE TEST ENG1': [230.3, 751.5],
    'FIRE ENG1 AGENT 1': [229.7, 725.8], 'FIRE ENG1 AGENT 2': [352.8, 725.8], 'FIRE ENG1': [290.5, 743], 'FIRE ENG1 KAPPE ZU': [290.5, 720],
    'FIRE TEST APU': [451.1, 761.8], 'FIRE APU AGENT 1': [387.9, 763.5], 'FIRE APU': [420, 733], 'FIRE APU KAPPE ZU': [420, 710],
    'FIRE TEST ENG2': [612, 750], 'FIRE ENG2 AGENT 1': [487.8, 725.7], 'FIRE ENG2 AGENT 2': [611.6, 725.8], 'FIRE ENG2': [549.5, 743],
    'FIRE ENG2 KAPPE ZU': [549.5, 720], 'HYD GREEN ENG 1 PUMP': [288.4, 823.8], 'HYD BLUE RAT MAN ON': [352.5, 823.8], 'HYD BLUE ELEC PUMP': [420.2, 823.8],
    'HYD PTU': [487.2, 806.5], 'HYD YELLOW ENG 2 PUMP': [551.7, 823.8], 'HYD YELLOW ELEC PUMP': [598.8, 820.7], 'FUEL X FEED': [420.2, 857.4],
    'FUEL MODE SEL': [420.2, 885.6], 'FUEL L TK PUMP 1': [270.6, 885.2], 'FUEL L TK PUMP 2': [305.9, 885.2], 'FUEL CTR TK L XFR': [382.1, 885.2],
    'FUEL CTR TK R XFR': [460.4, 885.2], 'FUEL R TK PUMP 1': [533.5, 885.2], 'FUEL R TK PUMP 2': [571, 885.2], 'ELEC COMMERCIAL': [245.8, 924],
    'ELEC BAT 1 V': [350, 927.2], 'ELEC BAT 1': [397.2, 927.6], 'ELEC BAT 2 V': [466, 927.2], 'ELEC BAT 2': [420.2, 927.6],
    'ELEC AC ESS FEED': [510.9, 937.5], 'ELEC GALY & CAB': [245.4, 951.8], 'ELEC IDG 1': [245.7, 989.5], 'ELEC GEN 1': [291, 990],
    'ELEC APU GEN': [364.4, 990], 'ELEC BUS TIE': [420.3, 974.8], 'ELEC EXT PWR': [475.4, 990], 'ELEC GEN 2': [550.5, 990],
    'ELEC IDG 2': [595.4, 989.5], 'AIR COND COCKPIT': [352.6, 1041.6], 'AIR COND FWD CABIN': [420.2, 1041.6], 'AIR COND AFT CABIN': [487.4, 1041.6],
    'AIR COND HOT AIR': [586.2, 1040.8], 'AIR COND PACK FLOW': [251, 1041.6], 'AIR COND PACK 1': [240.1, 1073.8], 'AIR COND PACK 2': [602.9, 1073.8],
    'AIR COND X BLEED': [487.3, 1102.7], 'AIR COND ENG 1 BLEED': [291.2, 1101.9], 'AIR COND RAM AIR': [359.1, 1102.3], 'AIR COND APU BLEED': [420.9, 1101.9],
    'AIR COND ENG 2 BLEED': [550.5, 1101.9], 'ANTI ICE WING': [230.4, 1151.9], 'ANTI ICE ENG 1': [319.4, 1151.8], 'ANTI ICE ENG 2': [361.2, 1151.8],
    'ANTI ICE PROBE/ WINDOW HEAT': [420.4, 1151.8], 'CABIN PRESS LDG ELEV': [562.6, 1152.3], 'CABIN PRESS MAN V/S': [476.1, 1153.1], 'CABIN PRESS MAN V/S UP': [476.1, 1144.1],
    'CABIN PRESS MAN V/S DN': [476.1, 1162.1], 'CABIN PRESS MODE SEL': [514.8, 1152], 'CABIN PRESS DITCHING': [609.5, 1152], 'EXT LT STROBE': [228, 1199.4],
    'EXT LT BEACON': [270.2, 1199.4], 'EXT LT WING': [315.2, 1199], 'EXT LT NAV & LOGO': [365.1, 1199.4], 'EXT LT RWY TURN OFF': [231.6, 1237.5],
    'EXT LT LAND L': [275.2, 1237.7], 'EXT LT LAND R': [321.2, 1237.7], 'EXT LT NOSE': [365.4, 1237.5], 'APU MASTER SW': [420.3, 1204.5],
    'APU START': [420.2, 1236.5], 'INT LT DOME': [553.7, 1199.4], 'INT LT ANN LT': [600.1, 1199], 'INT LT ICE IND & STBY COMPASS': [514, 1199],
    'INT LT OVHD INTEG LT': [471, 1197.3], 'SIGNS SEAT BELTS': [469.4, 1237.5], 'SIGNS NO SMOKING': [508, 1237.5], 'SIGNS EMER EXIT LT': [592.6, 1238.2],
    'EMER EXIT OFF': [554.4, 1236.4], 'FLT CTL ELAC 2': [686.2, 938.2], 'FLT CTL SEC 2': [722, 938.2], 'FLT CTL SEC 3': [755.4, 938.2],
    'FLT CTL FAC 2': [790, 938.2], 'CARGO SMOKE FWD DISCH': [678.4, 1058.3], 'CARGO SMOKE FWD': [701.5, 1061.2], 'CARGO SMOKE TEST': [736.9, 1060.9],
    'CARGO SMOKE AFT': [776, 1062], 'CARGO SMOKE AFT DISCH': [800.3, 1058.8], 'CARGO VENT AFT ISOL VALVE': [799.8, 983.2], 'VENTILATION BLOWER': [677.7, 1107],
    'VENTILATION EXTRACT': [715, 1107], 'VENTILATION CAB FANS': [799.6, 1107], 'ENG MAN START ENG 1': [678.9, 1156.3], 'ENG MAN START ENG 2': [718.8, 1156.3],
    'ENG N1 MODE ENG 1': [763.4, 1156.3], 'ENG N1 MODE ENG 2': [801.5, 1156.4], 'WIPER R': [699.7, 1201.5], 'WIPER R RAIN RPLNT': [758.5, 1191.9],
    'READING LT CAPT': [141.9, 286.5], 'READING LT F/O': [781.6, 447.5], 'MAINTENANCE BLUE PUMP OVRD': [679.2, 106], 'MAINTENANCE LEAK MEAS G': [728, 106],
    'MAINTENANCE LEAK MEAS B': [762.9, 106], 'MAINTENANCE LEAK MEAS Y': [797, 106], 'MAINTENANCE FADEC 1 GND PWR': [762.9, 158.5], 'MAINTENANCE FADEC 2 GND PWR': [797, 158.5],
    'MAINTENANCE OXYGEN TMR RESET': [677.9, 50.5], 'MAINTENANCE SVCE INT OVRD': [719.5, 50.6], 'MAINTENANCE AVIONICS COMPT LT': [799.2, 50.6], 'MAINTENANCE APU AUTO EXTING TEST': [677.9, 158.9],
  };
  const place = (e, x, y, w, h) => {
    e.style.setProperty('--x', x);
    e.style.setProperty('--y', y);
    if (w) { e.style.setProperty('--w', w); e.style.setProperty('--h', h); }
    return e;
  };
  function item(id, control) {
    const at = PLACE[id];
    if (!at) throw new Error(`no place for ${id}`);
    return place(control, at[0], at[1]);
  }
  /** Drawing inside a control. Units are mm, the origin is the control's centre. */
  const art = (html, size = 40) => {
    const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    s.setAttribute('viewBox', `${-size / 2} ${-size / 2} ${size} ${size}`);
    s.setAttribute('aria-hidden', 'true');
    s.setAttribute('class', 'art');
    s.style.setProperty('--w', size);
    s.innerHTML = html;
    return s;
  };
  const name = (label) => `${group} ${label}`.replace(/\s+/g, ' ').trim();

  /** Cover: the first tap opens it, a tap within five seconds reaches the button. */
  function cover(button) {
    let timer = 0;
    button.classList.add('guard');
    button.append(el('i', 'cap'));
    return {
      get open() { return button.classList.contains('open'); },
      lift() { button.classList.add('open'); clearTimeout(timer); timer = setTimeout(() => this.shut(), 5000); },
      shut() { clearTimeout(timer); button.classList.remove('open'); },
    };
  }

  /** Square pushbutton with up to two legends: [text, colour, lit, own power supply]. */
  function korry(label, { up, lo, pw = always, act, guard, id, cls = '' }) {
    const b = el('button', `korry ${cls}`);
    b.type = 'button';
    b.dataset.id = id || name(label);
    const title = b.dataset.id;
    const lamps = [up, lo].map((d) => {
      const s = el('span', d ? `${d[1]}${d[0].length > 4 ? ' long' : ''}` : '', d ? d[0] : '');
      b.append(s);
      return d && { s, text: d[0], lit: d[2] || (() => 0), pw: d[3] || pw };
    }).filter(Boolean);
    const lid = guard && cover(b);
    if (act) {
      b.onclick = () => {
        if (lid && !lid.open) return lid.lift();
        if (lid) lid.shut();
        act();
      };
    } else {
      b.disabled = true;
    }
    updates.push(() => {
      const test = lightTest();
      const on = [];
      for (const l of lamps) {
        const lit = l.pw() ? l.lit() || test : 0;
        l.s.classList.toggle('on', !!lit);
        l.s.classList.toggle('blink', lit === 'blink');
        if (lit) on.push(l.text);
      }
      const text = `${title}: ${on.join(', ') || T`keine Anzeige`}${guard ? T`, mit Schutzkappe` : ''}`;
      if (b.getAttribute('aria-label') !== text) b.setAttribute('aria-label', text);
    });
    return item(b.dataset.id, b);
  }

  /** Button that acts for as long as it is held. */
  function hold(label, down, up, { guard, cls = '' } = {}) {
    const b = el('button', `round ${cls}`);
    const key = name(label);
    b.type = 'button';
    b.dataset.id = key;
    b.setAttribute('aria-label', key);
    const lid = guard && cover(b);
    const press = () => {
      if (!online || held.has(key)) return;
      if (lid && !lid.open) return lid.lift();
      held.set(key, up);
      b.classList.add('down');
      down();
    };
    const release = () => {
      if (!held.has(key)) return;
      b.classList.remove('down');
      if (lid) lid.shut();
      if (!online) return; // released again after reconnecting
      held.delete(key);
      up();
    };
    b.onpointerdown = (e) => { if (e.button === 0) { b.setPointerCapture(e.pointerId); press(); } };
    b.onpointerup = b.onpointercancel = b.onlostpointercapture = release;
    b.onkeydown = (e) => { if ((e.key === ' ' || e.key === 'Enter') && !e.repeat) press(); };
    b.onkeyup = b.onblur = release;
    b.oncontextmenu = (e) => e.preventDefault();
    return item(key, b);
  }
  const holdL = (label, n, o) => hold(label, () => setL(n, 1), () => setL(n, 0), o);
  const releaseAll = () => { for (const [key, up] of [...held]) if (online) { held.delete(key); up(); } document.querySelectorAll('.round.down').forEach((b) => b.classList.remove('down')); };

  const HANDLES = {
    stick: '<rect x="-3.4" y="-6" width="6.8" height="12" rx="3.2" fill="url(#lever)" stroke="#241e19" stroke-width=".5"/><circle r="2.1" cy="-1" fill="#a99c8f"/>',
    flat: '<path d="M-5 -6.5h10l1.5 11q0 2-1.5 2h-10q-1.5 0-1.5-2z" fill="url(#lever)" stroke="#241e19" stroke-width=".5"/><path d="M-5 3.6h10" stroke="#5a4f46" stroke-width=".7"/>',
    bar: '<rect x="-12.5" y="-7" width="25" height="14" rx="6.5" fill="url(#lever)" stroke="#241e19" stroke-width=".6"/><g fill="#8d7c70" stroke="#3a312b" stroke-width=".6"><circle cx="-7" r="2.1"/><circle r="2.1"/><circle cx="7" r="2.1"/></g><g fill="#e9e4df"><circle cx="-7" r=".8"/><circle r=".8"/><circle cx="7" r=".8"/></g>',
    cap: '<path d="M-5 -4h10v10h-10z" fill="#4a4039"/><circle cy="-2" r="6.2" fill="url(#lever)" stroke="#241e19" stroke-width=".6"/><circle cy="-2" r="3.6" fill="none" stroke="#5a4f46" stroke-width=".7"/>',
  };
  /** Toggle switch: --t runs from -1 (up) to 1 (down). */
  const toggleArt = (kind) => art(`<circle r="9.4" fill="url(#well)" stroke="#0a0c0d" stroke-width=".8"/><circle r="6.2" fill="#0d0a10"/><g class="stem"><path d="M-2.6 0h5.2l.6 11h-6.4z" fill="#2c2622"/></g><g class="handle">${HANDLES[kind]}</g>`);
  const KNOBS = {
    selector: '<circle r="14" fill="url(#skirt)" stroke="#39434a" stroke-width=".6"/><path d="M0-14.6L8.6-6.6V8.4L4.4 13H-4.4L-8.6 8.4V-6.6z" fill="url(#knob)" stroke="#707a7f" stroke-width=".5"/><path d="M-8.6-6.6L-5-5V9L-4.4 13M8.6-6.6L5-5V9L4.4 13" fill="none" stroke="#8a9397" stroke-width=".5"/><path d="M0-12.8V1" stroke="#15181a" stroke-width="2.4"/><path d="M0-12.2V.4" stroke="#fff" stroke-width="1"/>',
    small: '<circle r="11.8" fill="url(#skirt)" stroke="#39434a" stroke-width=".5"/><circle r="6.9" fill="url(#knob)" stroke="#6d777c" stroke-width="1.6" stroke-dasharray="2.2 1.4"/><path d="M0-11V-2" stroke="#15181a" stroke-width="1.5"/>',
    elevation: '<circle r="10.6" fill="url(#skirt)" stroke="#39434a" stroke-width=".5"/><path d="M0-10.4L5-6V7L3 9H-3L-5 7V-6z" fill="url(#knob)" stroke="#707a7f" stroke-width=".5"/><path d="M0-9.6V1" stroke="#15181a" stroke-width="1.8"/>',
  };
  const knobArt = (kind) => art(`<g class="turn">${KNOBS[kind]}</g>`);

  /** Toggle switch or rotary selector. Positions are [text, value]. A tap where the lettering is moves it there. */
  function select(label, positions, get, put, look) {
    const box = el('div', 'seg');
    const angles = typeof look === 'object' && look;
    box.setAttribute('role', 'radiogroup');
    box.setAttribute('aria-label', name(label));
    box.dataset.id = name(label);
    const picture = angles ? knobArt('selector') : toggleArt(look);
    box.append(picture);
    const buttons = positions.map(([text, value], i) => {
      const b = el('button', '', text);
      b.type = 'button';
      b.setAttribute('role', 'radio');
      b.onclick = () => { if (online) put(value); };
      if (angles) {
        const a = angles[i] * Math.PI / 180;
        place(b, Math.sin(a) * 15, -Math.cos(a) * 15, 17, 17);
      } else {
        const h = 36 / positions.length;
        place(b, 0, (i + 0.5) * h - 18, look === 'bar' ? 30 : 32, h);
      }
      box.append(b);
      return b;
    });
    updates.push(() => {
      const now = get();
      let at = -1;
      buttons.forEach((b, i) => {
        const here = positions[i][1] === now;
        if (here) at = i;
        b.setAttribute('aria-checked', String(here));
      });
      if (at < 0) return;
      if (angles) picture.style.setProperty('--a', `${angles[at]}deg`);
      else picture.style.setProperty('--t', positions.length === 2 ? at * 2 - 1 : at - 1);
    });
    return item(name(label), box);
  }
  const lever = (label, positions, get, put, look = 'stick') => select(label, positions, get, put, look);
  const selectL = (label, positions, n, look = 'stick') => select(label, positions, () => L(n), (x) => setL(n, x), look);

  /** Knob without steps: turn it by dragging around its centre. The hidden range input keeps it usable by keyboard. */
  function slider(label, min, max, step, get, put, show, [from, to, look]) {
    const box = el('div', 'dial');
    const input = el('input');
    const out = el('output');
    const picture = knobArt(look);
    Object.assign(input, { type: 'range', min, max, step });
    input.dataset.id = name(label);
    input.setAttribute('aria-label', name(label));
    let busy = 0;
    let waiting = null;
    let turning = null;
    const paint = () => {
      out.textContent = show(+input.value);
      picture.style.setProperty('--a', `${from + (input.value - min) / (max - min) * (to - from)}deg`);
    };
    input.oninput = () => {
      busy = Date.now() + 1000;
      paint();
      if (waiting === null) setTimeout(() => { put(waiting); waiting = null; }, 80);
      waiting = +input.value;
    };
    const angle = (e) => { const r = box.getBoundingClientRect(); return Math.atan2(e.clientY - r.top - r.height / 2, e.clientX - r.left - r.width / 2) * 180 / Math.PI; };
    box.onpointerdown = (e) => {
      if (!online || e.button) return;
      box.setPointerCapture(e.pointerId);
      turning = { a: angle(e), value: +input.value };
      box.classList.add('turning');
    };
    box.onpointermove = (e) => {
      if (!turning) return;
      const a = angle(e);
      turning.value += (((a - turning.a + 540) % 360) - 180) / (to - from) * (max - min);
      turning.value = Math.min(max, Math.max(min, turning.value));
      turning.a = a;
      input.value = turning.value;
      input.oninput();
    };
    box.onpointerup = box.onpointercancel = box.onlostpointercapture = () => { turning = null; box.classList.remove('turning'); };
    updates.push(() => {
      if (turning) return;
      if (Date.now() < busy) return setTimeout(draw, 1100);
      input.value = get();
      paint();
      input.setAttribute('aria-valuetext', out.textContent);
    });
    box.append(picture, input, out);
    return item(name(label), box);
  }

  function lcd(label, get) {
    const d = el('div', 'lcd');
    d.dataset.id = name(label);
    updates.push(() => { d.textContent = get(); });
    return item(name(label), d);
  }

  // ---- shared shapes ----------------------------------------------------------------------------------------------
  /** FAULT above, OFF below, where the variable is 1 in the normal position. */
  const faultOff = (label, pw, n, faultVar, lower = ['OFF', 'white'], guard) => korry(label, {
    pw, guard,
    up: faultVar && ['FAULT', 'amber', () => L(faultVar)],
    lo: [...lower, () => !L(n)],
    act: () => toggleL(n),
  });
  /** One legend that lights while the variable is 1. */
  const lightOn = (label, pw, n, text = 'ON', colour = 'blue', guard) => korry(label, { pw, guard, lo: [text, colour, () => L(n)], act: () => toggleL(n) });
  const fuelPump = (label, id, line, pw) => korry(label, {
    pw,
    up: ['FAULT', 'amber', () => A(`FUELSYSTEM PUMP SWITCH:${id}`, 'enum') === 1 && A(`FUELSYSTEM LINE FUEL PRESSURE:${line}`, 'psi') < 6],
    lo: ['OFF', 'white', () => A(`FUELSYSTEM PUMP SWITCH:${id}`, 'enum') === 0],
    act: () => K(A(`FUELSYSTEM PUMP SWITCH:${id}`, 'enum') === 0 ? 'FUELSYSTEM_PUMP_ON' : 'FUELSYSTEM_PUMP_OFF', id),
  });
  const valve = (id) => A(`FUELSYSTEM VALVE SWITCH:${id}`, 'enum');
  const flipValve = (id) => K(valve(id) ? 'FUELSYSTEM_VALVE_CLOSE' : 'FUELSYSTEM_VALVE_OPEN', id);
  const jetPump = (label, id, pw) => korry(label, { pw, up: ['FAULT', 'amber'], lo: ['OFF', 'white', () => !valve(id)], act: () => flipValve(id) });
  const flightComputer = (label, base, pw, fault) => korry(label, {
    pw,
    up: ['FAULT', 'amber', () => fault() && L(`${base}_PUSHBUTTON_PRESSED`)],
    lo: ['OFF', 'white', () => !L(`${base}_PUSHBUTTON_PRESSED`)],
    act: () => toggleL(`${base}_PUSHBUTTON_PRESSED`),
  });
  const elac = (i, pw) => flightComputer(`ELAC ${i}`, `A32NX_ELAC_${i}`, pw, () => !L(`A32NX_ELAC_${i}_DIGITAL_OP_VALIDATED`));
  const sec = (i, pw) => flightComputer(`SEC ${i}`, `A32NX_SEC_${i}`, pw, () => L(`A32NX_SEC_${i}_FAULT_LIGHT_ON`));
  const fac = (i, pw) => flightComputer(`FAC ${i}`, `A32NX_FAC_${i}`, pw, () => !L(`A32NX_FAC_${i}_HEALTHY`));
  const adirs = (kind, i, pw) => faultOff(`${kind} ${i}`, pw, `A32NX_OVHD_ADIRS_${kind}_${i}_PB_IS_ON`, `A32NX_OVHD_ADIRS_${kind}_${i}_PB_HAS_FAULT`);
  const temperature = (label, id) => slider(label, 0, 300, 5, () => L(`A32NX_OVHD_COND_${id}_SELECTOR_KNOB`), (x) => setL(`A32NX_OVHD_COND_${id}_SELECTOR_KNOB`, x), (x) => `${Math.round(18 + x * 0.04)} °C`, [-135, 135, 'selector']);
  const brightness = (label, pot) => slider(label, 0, 100, 1, () => A(`LIGHT POTENTIOMETER:${pot}`, 'percent'), (x) => K2('LIGHT_POTENTIOMETER_SET', pot, x), (x) => `${Math.round(x)} %`, [-145, 145, 'small']);
  const wiper = (label, circuit) => {
    const on = () => A(`CIRCUIT SWITCH ON:${circuit}`);
    return select(label, [['OFF', 0], ['SLOW', 75], ['FAST', 100]], () => {
      const power = Math.round(A(`CIRCUIT POWER SETTING:${circuit}`, 'percent'));
      return on() ? power : 0;
    }, (x) => {
      if (!!on() !== !!x) K('ELECTRICAL_CIRCUIT_TOGGLE', circuit);
      if (x) K2('ELECTRICAL_CIRCUIT_POWER_SETTING_SET', circuit, x);
    }, [-5, 55, 115]);
  };
  // The cockpit's own switches 1 NOSE, 2 LAND L, 3 LAND R. In the real simulator the key events move all three at once.
  const setLanding = (i, x) => {
    if (!online) return;
    set(`B:LIGHTING_LANDING_${i}_Set`, x);
    expect(`L:LIGHTING_LANDING_${i}`, x);
  };
  const landingLight = (label, i) => lever(label, [['ON', 0], ['OFF', 1], ['RETRACT', 2]], () => L(`LIGHTING_LANDING_${i}`), (x) => setLanding(i, x), 'bar');

  function fire(id, label, onFire, pw) {
    const guardVar = `A32NX_FIRE_GUARD_${id}`;
    const buttonVar = `A32NX_FIRE_BUTTON_${id}`;
    const b = el('button', 'fire');
    const big = el('span', '', 'FIRE');
    const small = el('small');
    const lid = el('i', 'cap');
    b.type = 'button';
    b.dataset.id = `FIRE ${id}`;
    b.append(big, small, lid);
    // The cover is the one in the cockpit, so it is visible on both sides.
    b.onclick = () => {
      if (!online) return;
      if (!L(guardVar)) setL(guardVar, 1);
      else toggleL(buttonVar);
    };
    updates.push(() => {
      const out = L(buttonVar);
      b.classList.toggle('lit', !!(pw() && (L(`A32NX_FIRE_TEST_${id}`) || onFire() || lightTest())));
      b.classList.toggle('open', !!L(guardVar));
      b.classList.toggle('out', !!out);
      small.textContent = out ? T`ausgelöst`.toLocaleUpperCase(LANG) : 'PUSH';
      b.setAttribute('aria-label', `FIRE ${label}: ${out ? T`ausgelöst` : L(guardVar) ? T`Kappe offen` : T`Kappe zu`}`);
    });
    const close = el('button', 'raised');
    close.type = 'button';
    close.dataset.id = `FIRE ${id} KAPPE ZU`;
    close.setAttribute('aria-label', T`FIRE ${label} Kappe schließen`);
    close.onclick = () => { if (online && !L(buttonVar)) setL(guardVar, 0); };
    updates.push(() => { close.style.visibility = L(guardVar) && !L(buttonVar) ? 'visible' : 'hidden'; });
    return [item(b.dataset.id, b), item(close.dataset.id, close)];
  }
  const agent = (id, i, pw) => {
    const discharged = `A32NX_FIRE_${id}_AGENT${i}_Discharge`;
    return korry(`AGENT ${id === 'APU' ? '' : i}`, {
      pw, id: `FIRE ${id} AGENT ${i}`,
      up: ['SQUIB', 'white', () => L(`A32NX_FIRE_TEST_${id}`) || L(`A32NX_FIRE_BUTTON_${id}`)],
      lo: ['DISCH', 'amber', () => L(`A32NX_FIRE_TEST_${id}`) || L(discharged)],
      act: () => { if (L(`A32NX_FIRE_BUTTON_${id}`)) setL(discharged, 1); },
    });
  };
  const fireTest = (id) => { const b = holdL(`TEST ${id}`, `A32NX_FIRE_TEST_${id}`, { cls: 'bare' }); return b; };

  // ---- layout -----------------------------------------------------------------------------------------------------
  /** Puts the controls of one panel in place. The title is part of their names. */
  function panel(title, rows) {
    group = title;
    for (const r of rows()) root.append(...r.flat());
  }

  const irModes = [['OFF', 0], ['NAV', 1], ['ATT', 2]];
  const onOff = [['ON', 1], ['OFF', 0]];

  const left = () => [
    panel('', () => [[
      korry('PA', {}),
      lightOff('COCKPIT DOOR VIDEO', ac1, 'A32NX_OVHD_COCKPITDOORVIDEO_TOGGLE'),
    ]]),
    panel('ADIRS', () => [
      [1, 2, 3].map((i) => adirs('IR', i, i === 2 ? ac2 : ac1)).concat(korry('', { id: 'ON BAT', cls: 'window', up: ['ON BAT', 'amber', () => L('A32NX_OVHD_ADIRS_ON_BAT_IS_ILLUMINATED')] })),
      ...[1, 2, 3].map((i) => [selectL(`IR ${i} MODE`, irModes, `A32NX_OVHD_ADIRS_IR_${i}_MODE_SELECTOR_KNOB`, [-60, 0, 60])]),
      [1, 2, 3].map((i) => adirs('ADR', i, i === 2 ? ac2 : ac1)),
    ]),
    panel('FLT CTL', () => [[elac(1, essInv), sec(1, essInv), fac(1, essInv)]]),
    panel('EVAC', () => [[
      korry('COMMAND', {
        pw: essInv, guard: true,
        up: ['EVAC', 'red', () => !L('A32NX_EVAC_COMMAND_TOGGLE') && 'blink'],
        lo: ['ON', 'white', () => !L('A32NX_EVAC_COMMAND_TOGGLE')],
        act: () => { setL('PUSH_OVHD_EVAC_HORN', 0); toggleL('A32NX_EVAC_COMMAND_TOGGLE'); },
      }),
      hold('HORN\nSHUT OFF', () => setL('PUSH_OVHD_EVAC_HORN', 1), () => {}),
      lever('', [['CAPT&PURS', 1], ['CAPT', 0]], () => L('A32NX_EVAC_CAPT_TOGGLE'), (x) => setL('A32NX_EVAC_CAPT_TOGGLE', x)),
    ]]),
    panel('EMER ELEC PWR', () => [[
      korry('EMER GEN TEST', { guard: true, cls: 'solid', act: () => setL('A32NX_EMERELECPWR_GEN_TEST', 1) }),
      korry('GEN 1 LINE', {
        pw: ess, up: ['SMOKE', 'amber', () => L('A32NX_OVHD_EMER_ELEC_GEN_1_LINE_PB_HAS_FAULT')],
        lo: ['OFF', 'white', () => !L('A32NX_OVHD_EMER_ELEC_GEN_1_LINE_PB_IS_ON')], act: () => toggleL('A32NX_OVHD_EMER_ELEC_GEN_1_LINE_PB_IS_ON'),
      }),
      korry('RAT & EMER GEN', { pw: () => bus('DC_ESS'), up: ['FAULT', 'red', () => L('A32NX_OVHD_EMER_ELEC_RAT_AND_EMER_GEN_HAS_FAULT')] }),
      holdL('MAN ON', 'A32NX_OVHD_EMER_ELEC_RAT_AND_EMER_GEN_IS_PRESSED', { guard: true, cls: 'key red' }),
    ]]),
    panel('GPWS', () => [[
      korry('TERR', { pw: ac1, up: ['FAULT', 'amber', () => L('A32NX_GPWS_TERR_FAULT') && !L('A32NX_GPWS_TERR_OFF')], lo: ['OFF', 'white', () => L('A32NX_GPWS_TERR_OFF')], act: () => toggleL('A32NX_GPWS_TERR_OFF') }),
      korry('SYS', { pw: ac1, up: ['FAULT', 'amber', () => L('A32NX_GPWS_SYS_FAULT') && !L('A32NX_GPWS_SYS_OFF')], lo: ['OFF', 'white', () => L('A32NX_GPWS_SYS_OFF')], act: () => toggleL('A32NX_GPWS_SYS_OFF') }),
      lightOn('G/S MODE', ac1, 'A32NX_GPWS_GS_OFF', 'OFF', 'white'),
      lightOn('FLAP MODE', ac1, 'A32NX_GPWS_FLAP_OFF', 'OFF', 'white'),
    ], [lightOn('LDG FLAP 3', ac1, 'A32NX_GPWS_FLAPS3', 'ON', 'white')]]),
    panel('RCDR', () => [[
      korry('GND CTL', {
        pw: ac1, lo: ['ON', 'blue', () => L('A32NX_RCDR_GROUND_CONTROL_ON')],
        act: () => {
          const allowed = bus('DC_ESS_SHED') && A('GENERAL ENG OIL PRESSURE:1', 'psi') < 18 && A('GENERAL ENG OIL PRESSURE:2', 'psi') < 18;
          if (L('A32NX_RCDR_GROUND_CONTROL_ON')) setL('A32NX_RCDR_GROUND_CONTROL_ON', 0);
          else if (allowed) setL('A32NX_RCDR_GROUND_CONTROL_ON', 1);
        },
      }),
      holdL('CVR TEST', 'A32NX_RCDR_TEST'),
    ]]),
    panel('OXYGEN', () => [[
      hold('MASK MAN ON', () => { setL('A32NX_OXYGEN_MASKS_DEPLOYED', 1); setL('A32NX_OXYGEN_PASSENGER_LIGHT_ON', 1); }, () => {}, { guard: true, cls: 'key red' }),
      korry('PASSENGER', { pw: ess, up: ['SYS ON', 'white', () => L('A32NX_OXYGEN_PASSENGER_LIGHT_ON')] }),
      lightOn('CREW SUPPLY', ess, 'PUSH_OVHD_OXYGEN_CREW', 'OFF', 'white'),
    ]]),
    panel('CALLS', () => [[
      ...['MECH', 'ALL', 'FWD', 'AFT'].map((n) => holdL(n, `PUSH_OVHD_CALLS_${n}`)),
      korry('EMER', {
        pw: essInv, guard: true,
        up: ['ON', 'white', () => L('A32NX_CALLS_EMER_ON') && 'blink'], lo: ['CALL', 'amber', () => L('A32NX_CALLS_EMER_ON') && 'blink'],
        act: () => toggleL('A32NX_CALLS_EMER_ON'),
      }),
    ]]),
    panel('WIPER L', () => [[wiper('', 77), holdL('RAIN RPLNT', 'A32NX_RAIN_REPELLENT_LEFT_ON')]]),
  ];

  const centre = () => [
    panel('FIRE', () => [
      [fireTest('ENG1'), agent('ENG1', 1, essInv), agent('ENG1', 2, ac2), fire('ENG1', 'ENG 1', () => A('ENG ON FIRE:1'), () => essInv() || ac2())],
      [fireTest('APU'), agent('APU', 1, essInv), fire('APU', 'APU', () => A('APU ON FIRE DETECTED'), () => essInv() || ac1())],
      [fireTest('ENG2'), agent('ENG2', 1, ac2), agent('ENG2', 2, essInv), fire('ENG2', 'ENG 2', () => A('ENG ON FIRE:2'), () => essInv() || ac2())],
    ]),
    panel('HYD', () => [[
      faultOff('GREEN\nENG 1 PUMP', ac1, 'A32NX_OVHD_HYD_ENG_1_PUMP_PB_IS_AUTO', 'A32NX_OVHD_HYD_ENG_1_PUMP_PB_HAS_FAULT'),
      holdL('BLUE\nRAT MAN ON', 'A32NX_OVHD_HYD_RAT_MAN_ON_IS_PRESSED', { guard: true, cls: 'key red' }),
      faultOff('BLUE\nELEC PUMP', ess, 'A32NX_OVHD_HYD_EPUMPB_PB_IS_AUTO', 'A32NX_OVHD_HYD_EPUMPB_PB_HAS_FAULT', undefined, true),
      faultOff('PTU', ac2, 'A32NX_OVHD_HYD_PTU_PB_IS_AUTO', 'A32NX_OVHD_HYD_PTU_PB_HAS_FAULT'),
      faultOff('YELLOW\nENG 2 PUMP', ac2, 'A32NX_OVHD_HYD_ENG_2_PUMP_PB_IS_AUTO', 'A32NX_OVHD_HYD_ENG_2_PUMP_PB_HAS_FAULT'),
      faultOff('YELLOW\nELEC PUMP', ac2, 'A32NX_OVHD_HYD_EPUMPY_PB_IS_AUTO', 'A32NX_OVHD_HYD_EPUMPY_PB_HAS_FAULT', ['ON', 'white']),
    ]]),
    panel('FUEL', () => [
      [korry('X FEED', { pw: ess, up: ['OPEN', 'green', () => A('FUELSYSTEM VALVE OPEN:3')], lo: ['ON', 'white', () => valve(3)], act: () => flipValve(3) }),
        korry('MODE SEL', {
          pw: ac1,
          up: ['FAULT', 'amber', () => {
            const [centreTank, leftTank, rightTank] = [1, 2, 3].map((i) => A(`FUELSYSTEM TANK WEIGHT:${i}`, 'pound'));
            return centreTank > 550 && (leftTank < 11000 || rightTank < 11000);
          }],
          lo: ['MAN', 'white', () => L('A32NX_OVHD_FUEL_MODESEL_MANUAL')],
          act: () => {
            const manual = L('A32NX_OVHD_FUEL_MODESEL_MANUAL') ? 0 : 1;
            setL('A32NX_OVHD_FUEL_MODESEL_MANUAL', manual);
            K2('FUELSYSTEM_JUNCTION_SET', 4, manual + 1);
            K2('FUELSYSTEM_JUNCTION_SET', 5, manual + 1);
          },
        })],
      [fuelPump('L TK\nPUMP 1', 2, 7, ess), fuelPump('L TK\nPUMP 2', 5, 9, ac2), jetPump('CTR TK\nL XFR', 9, ac2), jetPump('CTR TK\nR XFR', 10, ac1), fuelPump('R TK\nPUMP 1', 3, 8, ess), fuelPump('R TK\nPUMP 2', 6, 10, ac2)],
    ]),
    panel('ELEC', () => {
      const battery = (i) => {
        const n = `A32NX_OVHD_ELEC_BAT_${i}_PB_IS_AUTO`;
        return [lcd(`BAT ${i} V`, () => L(`A32NX_ELEC_BAT_${i}_POTENTIAL`).toFixed(1)), korry(`BAT ${i}`, {
          up: ['FAULT', 'amber', () => L(`A32NX_OVHD_ELEC_BAT_${i}_PB_HAS_FAULT`), essInv],
          lo: ['OFF', 'white', () => !L(n), () => bus('DC_BAT')], act: () => toggleL(n),
        })];
      };
      const generator = (i) => korry(`GEN ${i}`, {
        pw: essInv, up: ['FAULT', 'amber', () => L(`A32NX_OVHD_ELEC_ENG_GEN_${i}_PB_HAS_FAULT`)],
        lo: ['OFF', 'white', () => !A(`GENERAL ENG MASTER ALTERNATOR:${i}`)], act: () => K(`TOGGLE_ALTERNATOR${i}`),
      });
      const idg = (i) => korry(`IDG ${i}`, { pw: essInv, guard: true, cls: 'redrim', up: ['FAULT', 'amber', () => L(`A32NX_OVHD_ELEC_IDG_${i}_PB_HAS_FAULT`)], act: () => setL(`A32NX_OVHD_ELEC_IDG_${i}_PB_IS_RELEASED`, 1) });
      const extAvail = () => L('A32NX_EXT_PWR_AVAIL:1');
      const ext = 'A32NX_OVHD_ELEC_EXT_PWR_PB_IS_ON';
      return [
        [lightOff('COMMERCIAL', ac2, 'A32NX_OVHD_ELEC_COMMERCIAL_PB_IS_ON'), battery(1), battery(2),
          faultOff('AC ESS FEED', ac2, 'A32NX_OVHD_ELEC_AC_ESS_FEED_PB_IS_NORMAL', 'A32NX_OVHD_ELEC_AC_ESS_FEED_PB_HAS_FAULT', ['ALTN', 'white'])],
        [faultOff('GALY & CAB', ess, 'A32NX_OVHD_ELEC_GALY_AND_CAB_PB_IS_AUTO', 'A32NX_OVHD_ELEC_GALY_AND_CAB_PB_HAS_FAULT'),
          idg(1), generator(1),
          korry('APU GEN', { pw: essInv, up: ['FAULT', 'amber', () => L('A32NX_OVHD_ELEC_APU_GEN_PB_HAS_FAULT')], lo: ['OFF', 'white', () => !A('APU GENERATOR SWITCH:1')], act: () => K('APU_GENERATOR_SWITCH_TOGGLE', 1) }),
          lightOff('BUS TIE', essInv, 'A32NX_OVHD_ELEC_BUS_TIE_PB_IS_AUTO'),
          korry('EXT PWR', { up: ['AVAIL', 'green', () => extAvail() && !L(ext)], lo: ['ON', 'blue', () => extAvail() && L(ext), ac1], act: () => { if (extAvail()) toggleL(ext); } }),
          generator(2), idg(2)],
      ];
    }),
    panel('AIR COND', () => [
      [temperature('COCKPIT', 'CKPT'), temperature('FWD CABIN', 'FWD'), temperature('AFT CABIN', 'AFT'), faultOff('HOT AIR', essInv, 'A32NX_OVHD_COND_HOT_AIR_PB_IS_ON', 'A32NX_OVHD_COND_HOT_AIR_PB_HAS_FAULT')],
      [selectL('PACK FLOW', [['LO', 0], ['NORM', 1], ['HI', 2]], 'A32NX_KNOB_OVHD_AIRCOND_PACKFLOW_Position', [-60, 0, 60]),
        faultOff('PACK 1', ess, 'A32NX_OVHD_COND_PACK_1_PB_IS_ON', 'A32NX_OVHD_COND_PACK_1_PB_HAS_FAULT'),
        faultOff('PACK 2', essInv, 'A32NX_OVHD_COND_PACK_2_PB_IS_ON', 'A32NX_OVHD_COND_PACK_2_PB_HAS_FAULT'),
        selectL('X BLEED', [['SHUT', 0], ['AUTO', 1], ['OPEN', 2]], 'A32NX_KNOB_OVHD_AIRCOND_XBLEED_Position', [-60, 0, 60])],
      [faultOff('ENG 1 BLEED', ac1, 'A32NX_OVHD_PNEU_ENG_1_BLEED_PB_IS_AUTO', 'A32NX_OVHD_PNEU_ENG_1_BLEED_PB_HAS_FAULT'),
        lightOn('RAM AIR', ess, 'A32NX_AIRCOND_RAMAIR_TOGGLE', 'ON', 'white', true),
        korry('APU BLEED', { pw: ess, up: ['FAULT', 'amber', () => L('A32NX_OVHD_PNEU_APU_BLEED_PB_HAS_FAULT')], lo: ['ON', 'blue', () => L('A32NX_OVHD_PNEU_APU_BLEED_PB_IS_ON')], act: () => toggleL('A32NX_OVHD_PNEU_APU_BLEED_PB_IS_ON') }),
        faultOff('ENG 2 BLEED', ac2, 'A32NX_OVHD_PNEU_ENG_2_BLEED_PB_IS_AUTO', 'A32NX_OVHD_PNEU_ENG_2_BLEED_PB_HAS_FAULT')],
    ]),
      panel('ANTI ICE', () => {
        const engine = (i, pw) => korry(`ENG ${i}`, { pw, up: ['FAULT', 'amber'], lo: ['ON', 'blue', () => L(`A32NX_BUTTON_OVHD_ANTI_ICE_ENG_${i}_POSITION`)], act: () => toggleL(`A32NX_BUTTON_OVHD_ANTI_ICE_ENG_${i}_POSITION`) });
        return [[
          korry('WING', { pw: ess, up: ['FAULT', 'amber', () => L('A32NX_PNEU_WING_ANTI_ICE_HAS_FAULT')], lo: ['ON', 'blue', () => L('A32NX_PNEU_WING_ANTI_ICE_SYSTEM_SELECTED')], act: () => toggleL('A32NX_BUTTON_OVHD_ANTI_ICE_WING_POSITION') }),
          engine(1, ac1), engine(2, ac2),
          lightOn('PROBE/\nWINDOW HEAT', ac2, 'A32NX_MAN_PITOT_HEAT'),
        ]];
      }),
      panel('CABIN PRESS', () => [[
        slider('LDG ELEV', 0, 18, 0.1, () => L('XMLVAR_KNOB_OVHD_CABINPRESS_LDGELEV'), (x) => {
          const knob = x < 1 ? 0 : Math.max(2, x); // nothing between AUTO and -2000 ft
          setL('XMLVAR_KNOB_OVHD_CABINPRESS_LDGELEV', knob);
          setL('A32NX_OVHD_PRESS_LDG_ELEV_KNOB', Math.round((knob - 4) * 1000));
        }, (x) => (x < 1 ? 'AUTO' : `${Math.round((Math.max(2, x) - 4) * 10) * 100} ft`), [0, 360, 'elevation']),
        manualSpeed(),
        hold('MAN V/S UP', () => setL('A32NX_OVHD_PRESS_MAN_VS_CTL_SWITCH', 0), () => setL('A32NX_OVHD_PRESS_MAN_VS_CTL_SWITCH', 1), { cls: 'zone' }),
        hold('MAN V/S DN', () => setL('A32NX_OVHD_PRESS_MAN_VS_CTL_SWITCH', 2), () => setL('A32NX_OVHD_PRESS_MAN_VS_CTL_SWITCH', 1), { cls: 'zone' }),
        faultOff('MODE SEL', essInv, 'A32NX_OVHD_PRESS_MODE_SEL_PB_IS_AUTO', 'A32NX_OVHD_PRESS_MODE_SEL_PB_HAS_FAULT', ['MAN', 'white']),
        lightOn('DITCHING', essInv, 'A32NX_OVHD_PRESS_DITCHING_PB_IS_ON', 'ON', 'white', true),
      ]]),
      panel('EXT LT', () => [
        [lever('STROBE', [['ON', 0], ['AUTO', 1], ['OFF', 2]], () => L('LIGHTING_STROBE_0'), setStrobe, 'flat'),
          lever('BEACON', onOff, () => A('LIGHT BEACON'), (x) => K('BEACON_LIGHTS_SET', x), 'flat'),
          lever('WING', onOff, () => A('LIGHT WING:0'), (x) => { K2('WING_LIGHTS_SET', x, 0); K2('WING_LIGHTS_SET', x, 1); }),
          lever('NAV & LOGO', [['2', 2], ['1', 1], ['OFF', 0]], () => L('A32NX_LIGHTS_NAV_LOGO'), (x) => {
            setL('A32NX_LIGHTS_NAV_LOGO', x);
            K2('LOGO_LIGHTS_SET', x ? 1 : 0, 0);
            // Lights 1 to 3 belong to system 1, 4 to 6 to system 2.
            for (let i = 1; i <= 6; i++) K2('NAV_LIGHTS_SET', x === (i <= 3 ? 1 : 2) ? 1 : 0, i);
          }, 'flat')],
        [lever('RWY\nTURN OFF', onOff, () => A('LIGHT TAXI:2'), (x) => { if (!online) return; set('A:LIGHT TAXI:2', x, 'bool'); set('A:LIGHT TAXI:3', x, 'bool'); expect('LIGHT TAXI:2', x, 'bool'); }),
          landingLight('LAND L', 2), landingLight('LAND R', 3),
          lever('NOSE', [['T.O', 0], ['TAXI', 1], ['OFF', 2]], () => L('LIGHTING_LANDING_1'), (x) => setLanding(1, x))],
      ]),
      panel('APU', () => [
        [korry('MASTER SW', { pw: essInv, up: ['FAULT', 'amber', () => L('A32NX_OVHD_APU_MASTER_SW_PB_HAS_FAULT')], lo: ['ON', 'blue', () => L('A32NX_OVHD_APU_MASTER_SW_PB_IS_ON')], act: () => toggleL('A32NX_OVHD_APU_MASTER_SW_PB_IS_ON') })],
        [korry('START', { pw: essInv, up: ['AVAIL', 'green', () => L('A32NX_OVHD_APU_START_PB_IS_AVAILABLE')], lo: ['ON', 'blue', () => L('A32NX_OVHD_APU_START_PB_IS_ON')], act: () => { if (L('A32NX_OVHD_APU_MASTER_SW_PB_IS_ON')) setL('A32NX_OVHD_APU_START_PB_IS_ON', 1); } })],
      ]),
      panel('INT LT', () => [
        [lever('DOME', [['BRT', 100], ['DIM', 20], ['OFF', 0]], () => (A('LIGHT CABIN:1') ? (A('LIGHT POTENTIOMETER:7', 'percent') > 60 ? 100 : 20) : 0), (x) => { K2('CABIN_LIGHTS_SET', x ? 1 : 0, 0); K2('LIGHT_POTENTIOMETER_SET', 7, x); }, 'flat'),
          lever('ANN LT', [['TEST', 0], ['BRT', 1], ['DIM', 2]], () => L('A32NX_OVHD_INTLT_ANN'), (x) => setL('A32NX_OVHD_INTLT_ANN', x)),
          lever('ICE IND &\nSTBY COMPASS', onOff, () => L('A32NX_STBY_COMPASS_LIGHT_TOGGLE'), (x) => setL('A32NX_STBY_COMPASS_LIGHT_TOGGLE', x))],
        [brightness('OVHD INTEG LT', 86)],
      ]),
      panel('SIGNS', () => [
        [lever('SEAT BELTS', onOff, () => A('CABIN SEATBELTS ALERT SWITCH'), (x) => { if (!online || x === A('CABIN SEATBELTS ALERT SWITCH')) return; K('CABIN_SEATBELTS_ALERT_SWITCH_TOGGLE', 1); expect('CABIN SEATBELTS ALERT SWITCH', x, 'bool'); }),
          selectL('NO SMOKING', [['ON', 0], ['AUTO', 1], ['OFF', 2]], 'XMLVAR_SWITCH_OVHD_INTLT_NOSMOKING_Position')],
        [selectL('EMER EXIT LT', [['ON', 0], ['ARM', 1], ['OFF', 2]], 'XMLVAR_SWITCH_OVHD_INTLT_EMEREXIT_Position', 'cap'),
          korry('', { pw: essInv, id: 'EMER EXIT OFF', lo: ['OFF', 'white', () => L('XMLVAR_SWITCH_OVHD_INTLT_EMEREXIT_Position') === 2] })],
      ]),
  ];

  const right = () => [
    panel('FLT CTL', () => [[elac(2, ac2), sec(2, ac2), sec(3, ac2), fac(2, ac2)]]),
    panel('CARGO SMOKE', () => [[
      hold('FWD\nDISCH', () => setL('A32NX_CARGOSMOKE_FWD_DISCHARGED', 1), () => {}, { guard: true, cls: 'key red' }),
      korry('FWD', { pw: ess, up: ['SMOKE', 'red', () => L('A32NX_FIRE_TEST_CARGO')] }),
      holdL('TEST', 'A32NX_FIRE_TEST_CARGO'),
      korry('AFT', { pw: ess, up: ['SMOKE', 'red', () => L('A32NX_FIRE_TEST_CARGO')] }),
      hold('AFT\nDISCH', () => setL('A32NX_CARGOSMOKE_AFT_DISCHARGED', 1), () => {}, { guard: true, cls: 'key red' }),
    ]]),
    panel('CARGO VENT', () => [[korry('AFT ISOL VALVE', { up: ['FAULT', 'amber'], lo: ['OFF', 'white'] })]]),
    panel('VENTILATION', () => [[
      faultOff('BLOWER', essInv, 'A32NX_VENTILATION_BLOWER_TOGGLE', 'A32NX_VENTILATION_BLOWER_FAULT', ['OVRD', 'white']),
      faultOff('EXTRACT', essInv, 'A32NX_VENTILATION_EXTRACT_TOGGLE', 'A32NX_VENTILATION_EXTRACT_FAULT', ['OVRD', 'white']),
      lightOff('CAB FANS', ac1, 'A32NX_OVHD_VENT_CAB_FANS_PB_IS_ON'),
    ]]),
    panel('ENG MAN START', () => [[1, 2].map((i) => lightOn(`ENG ${i}`, essInv, `A32NX_ENGMANSTART${i}_TOGGLE`, 'ON', 'blue', true))]),
    panel('ENG N1 MODE', () => [[1, 2].map((i) => korry(`ENG ${i}`, { lo: ['ON', 'blue'], cls: 'guard' }))]),
    panel('WIPER R', () => [[wiper('', 80), holdL('RAIN RPLNT', 'A32NX_RAIN_REPELLENT_RIGHT_ON')]]),
    panel('READING LT', () => [[brightness('CAPT', 96)], [brightness('F/O', 97)]]),
    panel('MAINTENANCE', () => [
      [korry('BLUE PUMP\nOVRD', {
        pw: ac1, guard: true, lo: ['ON', 'white', () => L('A32NX_OVHD_HYD_EPUMPY_OVRD_IS_ON')],
        act: () => { setL('A32NX_OVHD_HYD_EPUMPY_OVRD_IS_PRESSED', 1); setTimeout(() => setL('A32NX_OVHD_HYD_EPUMPY_OVRD_IS_PRESSED', 0), 400); },
      }),
      ...['G', 'B', 'Y'].map((n) => lightOff(`LEAK\nMEAS ${n}`, ac2, `A32NX_OVHD_HYD_LEAK_MEASUREMENT_${n}_PB_IS_AUTO`, true))],
      [lightOn('FADEC 1\nGND PWR', ac1, 'A32NX_OVHD_FADEC_1', 'ON', 'blue', true), lightOn('FADEC 2\nGND PWR', ac2, 'A32NX_OVHD_FADEC_2', 'ON', 'blue', true),
        korry('OXYGEN\nTMR RESET', {
          pw: ess, up: ['FAULT', 'amber', () => L('A32NX_OXYGEN_TMR_RESET_FAULT')], lo: ['ON', 'white', () => L('A32NX_OXYGEN_TMR_RESET')],
          act: () => { toggleL('A32NX_OXYGEN_TMR_RESET'); toggleL('A32NX_OXYGEN_MASKS_DEPLOYED'); setL('A32NX_OXYGEN_PASSENGER_LIGHT_ON', 0); },
        })],
      [lightOn('SVCE INT OVRD', ac1, 'A32NX_SVGEINT_OVRD_ON', 'ON', 'white'), lightOn('AVIONICS COMPT LT', ac2, 'A32NX_AVIONICS_COMPLT_ON', 'ON', 'white'),
        korry('APU AUTO EXTING TEST', { pw: ac1, up: ['OK', 'green', () => L('A32NX_APU_AUTOEXITING_TEST_OK')], lo: ['ON', 'white', () => L('A32NX_APU_AUTOEXITING_TEST_ON')], act: () => toggleL('A32NX_APU_AUTOEXITING_TEST_ON') })],
    ]),
  ];

  function lightOff(label, pw, n, guard) { return faultOff(label, pw, n, undefined, undefined, guard); }

  function manualSpeed() {
    const box = el('div', 'seg');
    const picture = toggleArt('stick');
    box.append(picture);
    updates.push(() => picture.style.setProperty('--t', L('A32NX_OVHD_PRESS_MAN_VS_CTL_SWITCH') - 1));
    return item('CABIN PRESS MAN V/S', box);
  }

  let strobeTimer = 0;
  function setStrobe(x) {
    clearTimeout(strobeTimer);
    // The cockpit switch only follows if the lights go off first. FlyByWire's own presets do the same.
    set('L:STROBE_0_AUTO', 0);
    K('STROBES_OFF');
    if (x === 2) return;
    strobeTimer = setTimeout(() => { set('L:STROBE_0_AUTO', x === 1 ? 1 : 0); K('STROBES_ON'); }, 200);
  }

  // ---- drawing ----------------------------------------------------------------------------------------------------
  function draw() {
    if (drawing) return;
    drawing = true;
    requestAnimationFrame(() => {
      drawing = false;
      for (const u of updates) u();
      document.body.classList.toggle('dimmed', L('A32NX_OVHD_INTLT_ANN') === 2);
    });
  }
  let toastTimer = 0;
  const toastBox = el('div');
  toastBox.id = 'toast';
  toastBox.setAttribute('role', 'alert');
  function toast(text) {
    toastBox.textContent = text;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (toastBox.textContent = ''), 6000);
  }

  left(); centre(); right();

  // ---- view: the whole panel at first, larger on demand ---------------------------------------------------------------
  const W = 840;
  const H = 1272;
  const FRONT = 627; // the part in front of the pilots begins here, the breaker panel is above
  const view = document.getElementById('view');
  let u = 0; // px per mm
  let fitted = true;
  const fit = () => view.clientWidth / W;
  const biggest = Math.min(5, 7.5 / (devicePixelRatio || 1)); // a phone would run out of memory drawing it any larger
  /** Changes the scale and keeps the point under (px, py) of the window where it is. */
  function zoom(to, px = view.clientWidth / 2, py = view.clientHeight / 2) {
    const next = Math.min(biggest, Math.max(fit(), to));
    const left0 = Math.max(0, (view.clientWidth - W * u) / 2);
    const x = (view.scrollLeft + px - left0) / u;
    const y = (view.scrollTop + py) / u;
    u = next;
    fitted = u <= fit() * 1.01;
    root.style.setProperty('--u', `${u}px`);
    view.scrollLeft = x * u - px;
    view.scrollTop = y * u - py;
    buttons();
  }
  const show = (y) => view.scrollTo({ top: y * u, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  const tool = (label, text, act) => {
    const b = el('button', '', text);
    b.type = 'button';
    b.setAttribute('aria-label', label);
    b.onclick = act;
    tools.append(b);
    return b;
  };
  const tools = el('div');
  tools.id = 'tools';
  const whole = tool(T`Ganzes Panel zeigen`, T`Ganz`, () => { zoom(fit()); show(FRONT); });
  tool(T`Kleiner`, '−', () => zoom(u / 1.5));
  tool(T`Größer`, '+', () => zoom(u * 1.5));
  const rear = tool(T`Zwischen vorderem und hinterem Panel wechseln`, '', () => show(inFront() ? 0 : FRONT));
  const inFront = () => view.scrollTop / u > FRONT * 0.6;
  function buttons() {
    whole.disabled = fitted;
    rear.hidden = view.scrollHeight <= view.clientHeight;
    rear.textContent = inFront() ? T`Hinten` : T`Vorn`;
  }
  view.addEventListener('scroll', buttons, { passive: true });
  function size() {
    if (!view.clientWidth) return; // hidden by the shell
    if (!u) {
      u = fit();
      root.style.setProperty('--u', `${u}px`);
      view.scrollTop = FRONT * u;
      buttons();
    } else if (fitted || u < fit()) {
      const top = view.scrollTop / u;
      zoom(fit());
      view.scrollTop = top * u;
    }
  }
  new ResizeObserver(size).observe(view);

  // Too small to hit: the first tap enlarges that spot, the next one works the switch.
  const tooSmall = (touch) => u * 20 < (touch ? 24 : 14);
  let swallow = false;
  let start = null;
  view.addEventListener('pointerdown', (e) => {
    swallow = tooSmall(e.pointerType !== 'mouse');
    if (!swallow) return;
    start = [e.clientX, e.clientY];
    e.stopPropagation();
  }, true);
  view.addEventListener('click', (e) => {
    if (!swallow || !e.detail) return; // keyboard clicks have no detail
    swallow = false;
    e.stopPropagation();
    e.preventDefault();
    if (start && Math.hypot(e.clientX - start[0], e.clientY - start[1]) > 12) return;
    const y = e.clientY;
    const r = view.getBoundingClientRect();
    zoom(2.1, e.clientX - r.left, y - r.top);
    // Bring the spot to the middle.
    view.scrollLeft += e.clientX - r.left - r.width / 2;
    view.scrollTop += y - r.top - r.height / 2;
  }, true);

  let pinch = null;
  const spread = (t) => Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY);
  view.addEventListener('touchstart', (e) => { if (e.touches.length === 2) { pinch = { d: spread(e.touches), u }; releaseAll(); } }, { passive: true });
  view.addEventListener('touchmove', (e) => {
    if (!pinch || e.touches.length !== 2) return;
    e.preventDefault();
    const [a, b] = e.touches;
    zoom(pinch.u * spread(e.touches) / pinch.d, (a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2);
  }, { passive: false });
  view.addEventListener('touchend', () => { pinch = null; });
  view.addEventListener('wheel', (e) => { if (e.ctrlKey || e.metaKey) { e.preventDefault(); zoom(u * Math.exp(-e.deltaY / 300), e.clientX, e.clientY); } }, { passive: false });
  document.body.append(tools);
  document.body.append(toastBox);
  window.addEventListener('message', (e) => {
    if (e.origin !== location.origin || !e.data || !('hidden' in e.data)) return;
    if (e.data.hidden) releaseAll();
    rest(e.data.hidden);
  });
  document.addEventListener('visibilitychange', () => { if (document.hidden) releaseAll(); });
  window.addEventListener('pagehide', releaseAll);
  window.__overhead = { values, subs };
  status('disconnected');
  size();
  draw();
  connect();
})();
