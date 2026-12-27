/* HomePit, tablet side: stands in for the simulator's JavaScript API so the original flyPad runs in a browser.
 * SPDX-License-Identifier: GPL-3.0 */
(function () {
  'use strict';
  const { T } = window; // the aircraft's own scripts may take this name later
  const PREFIX = 'A32NX_';
  const SECRET = /NAVIGRAPH|TOKEN|PASSWORD|SECRET/i;
  // display.html shows a cockpit display. It only mirrors, so nothing it does may reach the aircraft.
  const DISPLAY = window.__display || null;
  const enc = (k, n, u) => `${k}|${n}|${u}`;

  // Values that must differ between the tablet and the cockpit.
  const PINNED_VARS = DISPLAY ? {
    // Every display runs its self test when it starts. The one in the cockpit has already done that.
    'L:A32NX_COLD_AND_DARK_SPAWN': 0,
  } : {
    'IS CAMERA RAY INTERSECT WITH NODE:1': 1, // otherwise text fields lose focus when the pilot looks away
  };
  const PINNED_STORE = {
    A32NX_EFB_AUTO_OSK: '0', // the tablet has its own keyboard
    A32NX_SENTRY_CONSENT: 'Refused', // no crash reports to FlyByWire from this unofficial setup
    A32NX_SENTRY_SESSION_ID: '',
    A32NX_A32NX_SENTRY_SESSION_ID: '',
  };
  // The cockpit flyPad already does these on its own. From here they only count after a tap.
  const USER_ONLY = ['L:A32NX_LIGHTING_PRESET_LOAD', 'K:TUG_DISABLE'];
  const NEVER = ['L:A32NX_EFB_BRIGHTNESS'];

  const isLocal = (key) => key in PINNED_STORE || SECRET.test(key);

  let ws = null;
  let store = {};
  const values = new Map();
  const subscribed = new Map();
  const ids = [];
  const idOf = new Map();
  const handlers = new Map();
  const pending = new Map();
  const magVars = [];
  let nextCall = 1;
  let lastTap = 0;
  let simOnline = false;
  let onReady;
  const ready = new Promise((r) => (onReady = r));

  for (const type of ['pointerdown', 'touchstart', 'keydown', 'mousedown']) {
    window.addEventListener(type, () => (lastTap = Date.now()), true);
  }
  // Until the first tap the tablet only watches. While starting, the flyPad writes all its settings to the aircraft,
  // which the cockpit flyPad has already done.
  const userActive = () => !DISPLAY && Date.now() - lastTap < 3000;

  const status = (text) => window.parent.postMessage({ flypad: text }, location.origin);

  function send(m) {
    // Subscriptions are sent again after a reconnect, everything else is dropped while offline.
    if (ws && ws.readyState === 1) ws.send(JSON.stringify(m));
  }

  let subBatch = [];
  function subscribe(k, n, u) {
    const id = enc(k, n, u);
    if (subscribed.has(id)) return id;
    const v = { id, k, n, u };
    subscribed.set(id, v);
    if (!subBatch.length) {
      queueMicrotask(() => {
        send({ t: 'sub', v: subBatch });
        subBatch = [];
      });
    }
    subBatch.push(v);
    return id;
  }

  function fallback(unit) {
    const u = String(unit).toLowerCase();
    if (u === 'string') return '';
    if (u.startsWith('latlonalt')) return { lat: 0, long: 0, alt: 0 };
    if (u === 'xyz') return { x: 0, y: 0, z: 0 };
    return 0;
  }

  function get(k, n, u) {
    if (n in PINNED_VARS) return PINNED_VARS[n];
    const id = subscribe(k, n, u);
    return values.has(id) ? values.get(id) : fallback(u);
  }

  const wished = new Map();
  const reported = new Map();
  function set(n, u, v) {
    if (DISPLAY) return Promise.resolve();
    if (v === undefined || v === null || !lastTap || NEVER.includes(n)) return Promise.resolve();
    if (USER_ONLY.includes(n) && !userActive()) return Promise.resolve();
    if (typeof v === 'boolean') v = v ? 1 : 0;
    const id = enc('S', n, u);
    if (subscribed.has(id)) {
      // Shown at once. The aircraft may refuse it so quickly that nobody reports a change, then the last report counts again.
      const mine = { v };
      values.set(id, v);
      wished.set(id, mine);
      setTimeout(() => { if (wished.get(id) === mine && reported.has(id)) values.set(id, reported.get(id)); }, 1000);
    }
    send({ t: 'set', n, u, v });
    return Promise.resolve();
  }

  const regId = (n, u) => {
    const key = enc('S', n, u);
    if (!idOf.has(key)) {
      idOf.set(key, ids.length);
      ids.push([n, u]);
    }
    return idOf.get(key);
  };

  window.SimVar = {
    GetSimVarValue: (n, u) => get('S', n, u),
    GetGlobalVarValue: (n, u) => get('G', n, u),
    GetGameVarValue: (n, u) => get('M', n, u),
    SetSimVarValue: set,
    GetSimVarValueFastReg: (id) => byId(id),
    GetSimVarValueFastRegString: (id) => byId(id),
    GetSimVarValueFast: (n, u) => get('S', n, u),
    GetRegisteredId: regId,
    IsReady: () => true,
  };
  const byId = (id) => get('S', ids[id][0], ids[id][1]);
  window.simvar = new Proxy({}, {
    get: (_, p) => (String(p).startsWith('getValueReg') ? byId : String(p).startsWith('getValue') ? (n) => get('S', n, 'latlonalt') : undefined),
  });

  function emit(l, e, args) {
    for (const cb of [...(handlers.get(`${l}|${e}`) || [])]) {
      try {
        cb(...args);
      } catch (err) {
        console.error(err);
      }
    }
  }
  function on(l, e, cb) {
    const key = `${l}|${e}`;
    if (!handlers.has(key)) {
      handlers.set(key, new Set());
      if (!e.startsWith('FBW_POP_')) send({ t: 'on', l, e });
    }
    handlers.get(key).add(cb);
    return { clear: () => handlers.get(key).delete(cb) };
  }

  window.Coherent = {
    on: (e, cb) => on('', e, cb),
    off: (e, cb) => (cb ? handlers.get(`|${e}`)?.delete(cb) : handlers.get(`|${e}`)?.clear()),
    trigger: () => undefined,
    call: (n, ...a) => {
      if (DISPLAY) return Promise.resolve();
      if (n.startsWith('setValueReg')) return set(ids[a[0]][0], ids[a[0]][1], a[1]);
      if (n === 'OPEN_WEB_BROWSER') {
        window.open(a[0], '_blank');
        return Promise.resolve();
      }
      // The cockpit flyPad owns the list of active failures. A second list from here would overwrite it.
      if (n === 'COMM_BUS_WASM_CALLBACK' && a[0] === 'FBW_FAILURE_UPDATE') return Promise.resolve();
      const id = nextCall++;
      send({ t: 'call', id, n, a });
      return new Promise((resolve, reject) => {
        pending.set(id, [resolve, reject]);
        setTimeout(() => pending.delete(id) && reject(new Error(`${n}: no answer from the simulator`)), 15000);
      });
    },
  };
  window.engine = window.Coherent;

  window.RegisterViewListener = (name, ready) => {
    send({ t: 'reg', l: name });
    if (ready) setTimeout(ready, 0);
    const own = [];
    return {
      on: (e, cb) => own.push([e, cb, on(name, e, cb)]),
      off: (e, cb) => own.filter((o) => o[0] === e && (!cb || o[1] === cb)).forEach((o) => o[2].clear()),
      triggerToAllSubscribers: (e, ...a) => {
        if (DISPLAY || !lastTap || (e === 'FBW_NXDATASTORE_UPDATE' && isLocal(PREFIX + a[0]))) return;
        send({ t: 'trig', l: name, e, a });
      },
      unregister: () => own.forEach((o) => o[2].clear()),
      // Built-in simulator charts are drawn by the simulator itself and cannot be shown in a browser.
      call: (n) => (n === 'CREATE_CHART_VIEW' ? new Promise(() => {}) : Promise.reject(new Error(`${n} is not available on the tablet`))),
    };
  };
  // Flight plan and traffic for the ND. Each package holds the topics the cockpit displays were sent.
  const generic = [];
  const topics = new Map();
  const deliver = (data) => {
    packageId++;
    for (const cb of generic) cb({ packagedId: packageId, data });
  };
  let packageId = 0;
  window.RegisterGenericDataListener = (ready) => {
    if (ready) setTimeout(ready, 0);
    if (DISPLAY) {
      return { onDataReceived: (key, cb) => key === 'EB_EVENTS' && generic.push(cb), send() {}, on() {}, off() {}, unregister() {}, triggerToAllSubscribers() {} };
    }
    // For the flyPad, generic data only carries the failure list, which stays with the cockpit flyPad.
    return { onDataReceived() {}, send() {}, on() {}, off() {}, unregister() {}, triggerToAllSubscribers() {} };
  };
  window.RegisterCommBusListener = window.RegisterViewListener.bind(null, 'JS_LISTENER_COMM_BUS');
  window.LaunchFlowEvent = () => {};

  window.GetStoredData = (key) => {
    if (key in PINNED_STORE) return PINNED_STORE[key];
    if (SECRET.test(key)) return localStorage.getItem(key) || '';
    return store[key] ?? '';
  };
  window.SetStoredData = (key, val) => {
    if (key in PINNED_STORE) return val;
    if (SECRET.test(key)) {
      localStorage.setItem(key, val);
      return val;
    }
    store[key] = val;
    if (lastTap && !DISPLAY) send({ t: 'ss', key, val: String(val), user: userActive() });
    return val;
  };
  window.DeleteStoredData = (key) => window.SetStoredData(key, '');
  window.SearchStoredData = (prefix) => Object.keys(store).filter((k) => k.startsWith(prefix)).map((key) => ({ key, data: store[key] }));
  window.GetDataStorage = () => ({ getData: window.GetStoredData, setData: window.SetStoredData, searchData: window.SearchStoredData, deleteData: window.DeleteStoredData });

  const DEG = Math.PI / 180;
  const pos = (a, b) => (typeof a === 'object' ? [a.lat, a.long ?? a.lon, b.lat, b.long ?? b.lon] : [a, b]);
  window.Avionics = {
    Utils: {
      lerpAngle: (from, to, t) => {
        const d = (((to - from) % 360) + 540) % 360 - 180;
        return from + d * t;
      },
      DEG2RAD: DEG,
      RAD2DEG: 1 / DEG,
      diffAngle: (a, b) => {
        let d = b - a;
        while (d > 180) d -= 360;
        while (d <= -180) d += 360;
        return d;
      },
      computeGreatCircleHeading: (a, b) => {
        const [la, lo, lb, lp] = pos(a, b).map((x) => x * DEG);
        const h = Math.atan2(Math.sin(lp - lo) * Math.cos(lb), Math.cos(la) * Math.sin(lb) - Math.sin(la) * Math.cos(lb) * Math.cos(lp - lo));
        return (h / DEG + 360) % 360;
      },
      computeGreatCircleDistance: (a, b) => {
        const [la, lo, lb, lp] = pos(a, b).map((x) => x * DEG);
        const h = Math.sin((lb - la) / 2) ** 2 + Math.cos(la) * Math.cos(lb) * Math.sin((lp - lo) / 2) ** 2;
        return 2 * 3440.065 * Math.asin(Math.sqrt(h));
      },
    },
  };
  window.Facilities = {
    getMagVar: (lat, lon) => {
      const hit = magVars.find((m) => Math.abs(m[0] - lat) < 0.01 && Math.abs(m[1] - lon) < 0.01);
      return hit ? hit[2] : get('S', 'MAGVAR', 'degrees');
    },
  };
  window.InputBar = { get MENU_BUTTON_A() { return store.__INPUTBAR_A || 'MENU_VALID'; } };
  window.GameState = { mainmenu: 0, loading: 1, briefing: 2, ingame: 3 };
  window.RunwayDesignator = {};
  window.LatLongAlt = class { constructor(lat, long, alt) { Object.assign(this, { lat, long, alt }); } };
  window.LatLong = class { constructor(lat, long) { Object.assign(this, { lat, long }); } };
  // The satellite map comes from the simulator. Without it the pushback page works on a plain background.
  window.SvgMapConfig = class { load() {} };
  customElements.define('bing-map', class extends HTMLElement { setParams() {} });
  window.Utils = { Clamp: (v, min, max) => Math.min(Math.max(v, min), max) };
  window.BaseInstrument = class extends HTMLElement {
    connectedCallback() {}
    onInteractionEvent() {}
    onGameStateChanged() {}
    onFlightStart() {}
    Update() {
      const now = performance.now();
      this.deltaTime = this._last ? now - this._last : 0;
      this._last = now;
    }
    getGameState() { return 3; }
  };
  // Defining the element starts the flyPad, because frame.html already contains it.
  window.registerInstrument = (name, cls) => {
    if (DISPLAY) {
      const el = document.createElement(name);
      el.setAttribute('url', `${DISPLAY.name}.html?Index=${DISPLAY.index}`);
      const content = document.createElement('div');
      content.id = DISPLAY.react ? 'MSFS_REACT_MOUNT' : `${DISPLAY.name}_CONTENT`;
      content.appendChild(document.createElement('h1'));
      el.appendChild(content);
      document.querySelector('vcockpit-panel').appendChild(el);
      window.__instrument = el;
    }
    customElements.define(name, cls);
  };

  // The flyPad drags charts and maps with mouse events, which a touch screen does not send while dragging.
  let drag = null;
  const mouse = (type, t, target) =>
    target.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, view: window, button: 0, buttons: type === 'mouseup' ? 0 : 1, clientX: t.clientX, clientY: t.clientY, screenX: t.clientX, screenY: t.clientY }));
  function scrolls(el) {
    for (; el && el !== document.body; el = el.parentElement) {
      if (el.matches('input, .rc-slider, .leaflet-container')) return true;
      if (/auto|scroll/.test(getComputedStyle(el).overflowY) && el.scrollHeight > el.clientHeight) return true;
    }
    return false;
  }
  window.addEventListener('touchstart', (e) => {
    drag = e.touches.length === 1 && !scrolls(e.target) ? { target: e.target, start: e.touches[0], moving: false } : null;
  }, { passive: true });
  window.addEventListener('touchmove', (e) => {
    if (!drag) return;
    const t = e.touches[0];
    if (!drag.moving) {
      if (Math.hypot(t.clientX - drag.start.clientX, t.clientY - drag.start.clientY) < 8) return;
      drag.moving = true;
      mouse('mousedown', drag.start, drag.target);
    }
    e.preventDefault();
    mouse('mousemove', t, drag.target);
  }, { passive: false });
  for (const type of ['touchend', 'touchcancel']) {
    window.addEventListener(type, (e) => {
      if (drag && drag.moving) mouse('mouseup', e.changedTouches[0], drag.target);
      drag = null;
    });
  }

  // Web requests the simulator allows but a browser blocks (CORS) go through the PC program.
  function route(url) {
    const u = new URL(url, location.href);
    if (u.origin === location.origin || !/^https?:$/.test(u.protocol)) {
      if (u.pathname === '/Data/a32nx_hashes.json') return 'data:application/json,{}';
      return url;
    }
    return `/proxy?u=${encodeURIComponent(u.href)}`;
  }
  // Images addressed the way only the simulator understands.
  const realSetAttribute = HTMLImageElement.prototype.setAttribute;
  HTMLImageElement.prototype.setAttribute = function (name, value) {
    return realSetAttribute.call(this, name, name === 'src' ? String(value).replace(/^coui:\/\/html_ui/i, '') : value);
  };
  const realFetch = window.fetch.bind(window);
  // The simulator hands over local files at once and the flyPad's checklist loader relies on that,
  // so the content is read completely before the answer is passed on.
  const readFully = async (url) => {
    const res = await realFetch(url);
    const text = await res.text();
    return { ok: res.ok, status: res.status, headers: res.headers, text: () => Promise.resolve(text), json: () => Promise.resolve(text).then(JSON.parse) };
  };
  window.fetch = (input, init) => {
    if (typeof input !== 'string' && !(input instanceof URL)) return realFetch(input, init);
    const url = String(input);
    return url.startsWith('/VFS/config/') ? readFully(url) : realFetch(route(url), init);
  };
  const realOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url, ...rest) {
    return realOpen.call(this, method, route(String(url)), ...rest);
  };

  function handle(m) {
    switch (m.t) {
      case 'v':
        for (const [id, v] of m.v) { values.set(id, v); reported.set(id, v); }
        break;
      case 'store':
        store = m.all;
        break;
      case 'sim':
        simOnline = m.on;
        if (!m.on && topics.size) { // route and traffic of the flight that is over. Those of the next one come before it says on.
          const gone = [...topics.keys()].map((topic) => ({ topic, data: [] }));
          topics.clear();
          deliver(gone);
        }
        status(m.on ? 'online' : 'offline');
        break;
      case 'ready':
        onReady();
        break;
      case 'ev':
        if (m.e === 'FBW_NXDATASTORE_UPDATE') {
          if (isLocal(PREFIX + m.a[0])) break;
          store[PREFIX + m.a[0]] = m.a[1];
        }
        if (m.e === 'SendAirport' && m.a[0] && m.a[0].__magVar !== undefined) {
          magVars.unshift([m.a[0].lat, m.a[0].lon, m.a[0].__magVar]);
          magVars.length = Math.min(magVars.length, 50);
        }
        emit(m.l, m.e, m.a);
        break;
      case 'gd':
        topics.set(m.e, m.d);
        deliver([{ topic: m.e, data: m.d }]);
        break;
      case 'h':
        if (window.__instrument) window.__instrument.onInteractionEvent(m.a);
        break;
      case 'r': {
        const p = pending.get(m.id);
        pending.delete(m.id);
        if (p) p[m.ok ? 0 : 1](m.v);
        break;
      }
    }
  }

  let resting = false; // a display covered by another view needs no values
  function connect() {
    ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(ws);
    ws.onopen = () => {
      if (resting) send({ t: 'rest', on: true });
      if (subscribed.size) send({ t: 'sub', v: [...subscribed.values()] });
      for (const key of handlers.keys()) {
        const i = key.indexOf('|');
        send({ t: 'on', l: key.slice(0, i), e: key.slice(i + 1) });
      }
      for (const e of (DISPLAY && DISPLAY.topics) || []) send({ t: 'gd', e });
    };
    ws.onmessage = (msg) => handle(JSON.parse(msg.data));
    ws.onclose = () => {
      status('disconnected');
      setTimeout(connect, 2000);
    };
  }
  connect();

  // The flyPad reads some values exactly once, so they have to be here before it starts.
  const once = [];
  function preload(source) {
    const re = /Get(SimVar|GlobalVar|GameVar)Value\(\s*["']([^"'$]+)["']\s*,\s*["']([^"']+)["']/g;
    let m;
    while ((m = re.exec(source))) once.push(subscribe({ SimVar: 'S', GlobalVar: 'G', GameVar: 'M' }[m[1]], m[2], m[3]));
  }

  let covered = false;
  let onCover = (on) => { covered = on; };
  window.addEventListener('message', (e) => {
    if (e.origin === location.origin && e.data && 'hidden' in e.data) onCover(e.data.hidden);
  });

  async function startDisplay() {
    // Some values are read only every few seconds, so all of them have to be here before the display starts.
    // The first time, the list of values is not known yet: run once in the dark, note the list and start again.
    const listKey = `flypad-remote-values-${DISPLAY.name}${DISPLAY.index}`;
    const known = JSON.parse(localStorage.getItem(listKey) || 'null') || (/[?&]again=1/.test(location.search) ? [] : null);
    for (const [k, n, u] of known || []) subscribe(k, n, u);
    const noteValues = () => localStorage.setItem(listKey, JSON.stringify([...subscribed.values()].map((v) => [v.k, v.n, v.u])));
    await ready;
    for (let i = 0; known && i < 60 && [...subscribed.keys()].some((id) => !values.has(id)); i++) await new Promise((r) => setTimeout(r, 50));
    const base = `/Pages/VCockpit/Instruments/A32NX/${DISPLAY.name}/${DISPLAY.name.toLowerCase()}`;
    const css = document.createElement('link');
    css.rel = 'stylesheet';
    css.href = `${base}.css`;
    document.head.appendChild(css);
    const js = document.createElement('script');
    js.src = `${base}.js`;
    js.onerror = () => status(`error: ${T`Diese Anzeige gibt es in deiner A32NX-Version nicht.`}`);
    js.onload = () => {
      let hidden = covered;
      // It only rests once it has started, because it reads some values just once at the beginning.
      const rest = () => {
        if (!document.body.classList.contains('on') || resting === hidden) return;
        resting = hidden;
        send({ t: 'rest', on: resting });
      };
      onCover = (on) => { hidden = on; rest(); };
      let next = 0;
      const frame = (now) => {
        requestAnimationFrame(frame);
        // A display in the background keeps running slowly, so its timers still match the cockpit.
        if (now < next) return;
        next = hidden ? now + 500 : 0;
        window.__instrument.Update();
      };
      requestAnimationFrame(frame);
      if (!known) {
        setTimeout(() => {
          try {
            noteValues();
          } catch { /* the browser stores nothing: the address remembers that this was the second start */ }
          location.replace(`${location.pathname}${location.search}&again=1`);
        }, 1000);
        return;
      }
      setInterval(noteValues, 10000);
      // The aircraft repeats these every few seconds too, because a display may miss them while it starts.
      const repeat = () => topics.size && deliver([...topics].map(([topic, data]) => ({ topic, data })));
      setTimeout(repeat, 200);
      setInterval(repeat, 2500);
      setTimeout(() => { document.body.classList.add('on'); rest(); }, 400);
    };
    document.body.appendChild(js);
  }

  async function start() {
    if (DISPLAY) return startDisplay();
    const base = '/Pages/VCockpit/Instruments/A32NX/EFB/efb';
    const source = await (await realFetch(`${base}.js`)).text();
    preload(source);
    await ready;
    for (let i = 0; i < 40 && once.some((id) => !values.has(id)); i++) await new Promise((r) => setTimeout(r, 50));

    const css = document.createElement('link');
    css.rel = 'stylesheet';
    css.href = `${base}.css`;
    document.head.appendChild(css);
    const js = document.createElement('script');
    js.src = `${base}.js`;
    js.onload = () => {
      const root = document.getElementById('MSFS_REACT_MOUNT');
      setInterval(() => root.parentElement.Update(), 50);
      // Switch on right away instead of showing a black screen that has to be tapped first.
      setTimeout(() => root.firstElementChild && root.firstElementChild.click(), 300);
    };
    document.body.appendChild(js);
  }
  window.__flypad = { values, subscribed, store: () => store, online: () => simOnline };
  window.addEventListener('DOMContentLoaded', () => start().catch((e) => status(`error: ${e.message}`)));
})();
