// End-to-end check of the failures page with the original flyPad as the cockpit side.
// Usage: PORT=8392 node failures.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
const { spawn, execFileSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, shots] = process.argv.slice(2);
const port = Number(process.env.PORT || 8392);
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const inst = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX');
const files = [path.join(inst, 'ExtrasHost/index.js'), path.join(inst, 'EFB/efb.js'), path.join(pkg, 'layout.json')];
fs.mkdirSync(shots, { recursive: true });

// Pretends to be the simulator for both instruments. Runs in the cockpit page.
function simulator() {
  const vars = {
    'E:SIMULATION TIME': 1000, 'FUELSYSTEM VALVE SWITCH:1': 1, 'FUELSYSTEM VALVE SWITCH:2': 1, 'L:A32NX_ENGINE_STATE:1': 1, 'L:A32NX_ENGINE_STATE:2': 1,
    'TURB ENG IGNITION SWITCH EX1:1': 1, 'L:A32NX_IS_READY': 1, 'L:A32NX_ELEC_DC_2_BUS_IS_POWERED': 1, 'A:EMPTY WEIGHT': 42500, 'FUEL WEIGHT PER GALLON': 3.04,
    'PLANE ALT ABOVE GROUND MINUS CG': 3000, 'AIRSPEED INDICATED': 0,
  };
  const sets = [];
  const wasm = [];
  const handlers = {};
  const store = { A32NX_EFB_UI_THEME: '"blue"', A32NX_EFB_LANGUAGE: 'de' };
  const on = (e, cb) => ((handlers[e] ||= new Set()).add(cb), { clear: () => handlers[e].delete(cb) });
  const fire = (e, ...a) => setTimeout(() => (handlers[e] || []).forEach((cb) => cb(...a)), 0);
  const get = (n, u) => vars[n] ?? (/^string$/i.test(u) ? '' : /^latlonalt/i.test(u) ? { lat: 50, long: 8, alt: 0 } : 0);
  window.__sim = { vars, sets, wasm, freeze: false };
  setInterval(() => (vars['E:SIMULATION TIME'] += window.__sim.freeze ? 0 : 0.1), 100);
  const ids = [];
  const idOf = (n) => (ids.includes(n) ? ids.indexOf(n) : ids.push(n) - 1);
  const byId = (i) => get(ids[i], '');
  window.SimVar = {
    GetSimVarValue: get, GetGlobalVarValue: get, GetGameVarValue: get,
    SetSimVarValue: write,
    GetRegisteredId: idOf, GetSimVarValueFastReg: byId, GetSimVarValueFastRegString: byId, GetSimVarValueFast: get, IsReady: () => true,
  };
  function write(n, u, v) {
    sets.push([n, v]);
    const toggle = /^K:TOGGLE_ENGINE(\d)_FAILURE$/.exec(n);
    if (window.__sim.held && /^K:(FUELSYSTEM_VALVE|TURBINE_IGNITION)/.test(n)) return Promise.resolve(); // real switches hold their positions
    if (toggle) setTimeout(() => { const f = vars[`ENG FAILED:${toggle[1]}`] = vars[`ENG FAILED:${toggle[1]}`] ? 0 : 1; if (f) vars[`L:A32NX_ENGINE_STATE:${toggle[1]}`] = 4; }, 300);
    else if (n === 'K:FUELSYSTEM_VALVE_CLOSE') setTimeout(() => { vars[`FUELSYSTEM VALVE SWITCH:${v}`] = 0; vars[`L:A32NX_ENGINE_STATE:${v}`] = 4; }, 300);
    else if (n === 'K:FUELSYSTEM_VALVE_OPEN') { vars[`FUELSYSTEM VALVE SWITCH:${v}`] = 1; setTimeout(() => { if (!vars[`ENG FAILED:${v}`]) vars[`L:A32NX_ENGINE_STATE:${v}`] = 1; }, 2500); }
    else if (n === 'K:TURBINE_IGNITION_SWITCH_SET1') vars['TURB ENG IGNITION SWITCH EX1:1'] = v;
    else if (!n.startsWith('K:')) vars[n] = v;
    return Promise.resolve();
  }
  // The original flyPad replaces the functions above by its own, which use these.
  window.simvar = new Proxy({}, { get: (_, p) => (n) => (typeof n === 'number' ? get(ids[n], /String/.test(p) ? 'string' : '') : get(n, 'latlonalt')) });
  window.Coherent = {
    on, off: () => {}, trigger: () => {},
    call: (n, ...a) => { if (n.startsWith('setValue')) return write(typeof a[0] === 'number' ? ids[a[0]] : a[0], '', a[1]); if (n === 'COMM_BUS_WASM_CALLBACK' && a[0] === 'FBW_FAILURE_UPDATE') wasm.push(JSON.parse(a[1])); return Promise.resolve({}); },
  };
  window.engine = window.Coherent;
  window.RegisterViewListener = (l, ready) => { if (ready) setTimeout(ready, 0); return { on, off() {}, triggerToAllSubscribers: fire, unregister() {}, call: () => Promise.resolve() }; };
  window.RegisterCommBusListener = window.RegisterViewListener.bind(null, '');
  window.RegisterGenericDataListener = (ready) => { if (ready) setTimeout(ready, 0); return { onDataReceived() {}, send() {}, on() {}, off() {}, unregister() {} }; };
  window.GetStoredData = (k) => store[k] ?? '';
  window.SetStoredData = (k, v) => (store[k] = v);
  window.DeleteStoredData = (k) => delete store[k];
  window.SearchStoredData = (p) => Object.keys(store).filter((k) => k.startsWith(p)).map((key) => ({ key, data: store[key] }));
  window.InputBar = { MENU_BUTTON_A: 'MENU_VALID' };
  window.LaunchFlowEvent = () => {};
  window.GameState = { ingame: 3 };
  window.RunwayDesignator = {};
  window.Avionics = { Utils: { DEG2RAD: Math.PI / 180, RAD2DEG: 180 / Math.PI } };
  window.Facilities = { getMagVar: () => 3 };
  window.LatLongAlt = class {};
  window.LatLong = class {};
  window.SvgMapConfig = class { load() {} };
  window.Utils = { Clamp: (v, a, b) => Math.min(Math.max(v, a), b) };
  window.BaseInstrument = class extends HTMLElement { connectedCallback() {} onInteractionEvent() {} onGameStateChanged() {} onFlightStart() {} Update() {} getGameState() { return 3; } };
  window.registerInstrument = (n, c) => customElements.define(n, c);
}

(async () => {
  execFileSync(bin, ['-package', pkg, '-uninstall'], { env });
  const before = files.map((f) => fs.readFileSync(f, 'utf8'));
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  await sleep(1200);
  const browser = await chromium.launch();
  const errors = [];
  try {
    const sizes = JSON.parse(fs.readFileSync(files[2])).content;
    for (const f of files.slice(0, 2)) assert.equal(sizes.find((c) => f.endsWith(c.path)).size, fs.statSync(f).size, 'layout.json matches the patched file');

    const cockpit = await browser.newPage({ viewport: { width: 1430, height: 1000 } });
    cockpit.setDefaultTimeout(6000);
    cockpit.on('console', (m) => m.type() === 'error' && !/ERR_|fetch/.test(m.text()) && errors.push(m.text().slice(0, 300)));
    cockpit.on('pageerror', (e) => errors.push(e.stack.slice(0, 300)));
    const agent = fs.readFileSync(files[0], 'utf8');
    const agentFile = path.resolve(shots, 'agent.js');
    fs.writeFileSync(agentFile, agent.slice(agent.indexOf('/* FLYPAD-REMOTE-BEGIN */')));
    const config = {};
    for (const f of fs.readdirSync(path.join(pkg, 'config'), { recursive: true })) if (f.endsWith('.json5')) config[`/VFS/config/${f}`] = fs.readFileSync(path.join(pkg, 'config', f), 'utf8');
    const html = path.resolve(shots, 'cockpit.html');
    fs.writeFileSync(html, `<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="file://${path.resolve(inst, 'EFB/efb.css')}"><body style="margin:0"><a32nx-efb><div id="MSFS_REACT_MOUNT"></div></a32nx-efb>
<script>(${simulator})(); window.fetch = (u) => { const text = ${JSON.stringify(config).replace(/</g, '\\u003c')}[String(u)]; return Promise.resolve({ ok: text !== undefined, text: () => Promise.resolve(text ?? '{}'), json: () => Promise.resolve(JSON.parse(text ?? '{}')) }); };</script><script src="${agentFile}"></script><script src="${path.resolve(files[1])}"></script>
<script>setInterval(() => document.querySelector('a32nx-efb').Update(), 50)</script>`);
    await cockpit.goto(`file://${html}`);
    await sleep(1500);
    await cockpit.evaluate(() => document.getElementById('MSFS_REACT_MOUNT').firstElementChild.click());
    const sim = (fn, arg) => cockpit.evaluate(fn, arg);
    const lastWasm = () => sim(() => window.__sim.wasm[window.__sim.wasm.length - 1]);
    const sets = () => sim(() => window.__sim.sets.splice(0));

    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8').trim();
    const ctx = await browser.newContext({ viewport: { width: 1180, height: 820 }, hasTouch: true, deviceScaleFactor: 2 });
    const open = async () => {
      const shell = await ctx.newPage();
      shell.on('pageerror', (e) => errors.push(e.stack.slice(0, 300)));
      shell.setDefaultTimeout(6000);
      await shell.goto(`http://localhost:${port}/?k=${key}#fail`);
      const view = await (await shell.waitForSelector('iframe[src="/_app/failures.html"]')).contentFrame();
      await view.waitForSelector('#scenarios button');
      return [shell, view];
    };
    const [shell, page] = await open();
    const list = await page.$$eval('#systems button', (b) => b.length);
    assert(list > 80, `all systems of the installed aircraft are listed (${list})`);
    const pick = async (...names) => { for (const n of names) await page.tap(`#scenarios button:has-text("${n}")`); };
    const active = () => page.$$eval('#active li', (l) => l.map((x) => x.firstElementChild ? x.firstElementChild.textContent : x.textContent));
    await sets();
    await shell.screenshot({ path: path.join(shots, 'ausfaelle.png') });

    // one failure, seen by the aircraft, the cockpit flyPad and a second browser
    await pick('ELAC 1 und 2 fallen aus');
    await page.tap('#go');
    await page.waitForSelector('#active li');
    assert.deepEqual(await active(), ['ELAC 1', 'ELAC 2']);
    await sleep(200);
    assert.deepEqual(await lastWasm(), [27000, 27001]);
    const [shell2, second] = await open();
    await second.waitForSelector('#active li');
    await shell2.close();

    // a failure set in the cockpit flyPad is not lost and shows up here
    await cockpit.click('a[href="/failures"]');
    await cockpit.click('a[href="/failures/compact"]');
    await cockpit.click('button:has-text("SEC 3")');
    await page.waitForSelector('#active li:nth-child(3)');
    await cockpit.screenshot({ path: path.join(shots, 'cockpit.png') });
    assert.match(await cockpit.getAttribute('button:has-text("ELAC 1")', 'class'), /red/, 'the cockpit shows what the browser set');
    await page.tap('[aria-label="Beheben: ELAC 1"]');
    await sleep(500);
    assert.deepEqual(await lastWasm(), [27001, 27004]);

    // engine failure and restart
    await sets();
    await pick('Triebwerk 1 fällt aus');
    await page.tap('#go');
    await page.waitForSelector('text=Triebwerk 1 ausgefallen');
    assert.deepEqual(await sets(), [['K:TOGGLE_ENGINE1_FAILURE', 0]]);
    await sleep(1500);
    assert((await active()).includes('Triebwerk 1 ausgefallen'));
    await shell.screenshot({ path: path.join(shots, 'aktiv.png') });
    await page.tap('[aria-label="Wieder anlassen: Triebwerk 1 ausgefallen"]');
    await page.waitForSelector('text=Triebwerk 1 startet neu');
    await page.waitForSelector('text=Triebwerk 1 startet neu', { state: 'detached', timeout: 15000 });
    assert.deepEqual(await sets(), [['K:TOGGLE_ENGINE1_FAILURE', 0], ['K:TURBINE_IGNITION_SWITCH_SET1', 2], ['K:TURBINE_IGNITION_SWITCH_SET2', 2], ['K:FUELSYSTEM_VALVE_CLOSE', 1], ['K:FUELSYSTEM_VALVE_OPEN', 1], ['K:TURBINE_IGNITION_SWITCH_SET1', 1], ['K:TURBINE_IGNITION_SWITCH_SET2', 1]]);

    // the pilot restarts the engine in the cockpit
    await pick('Triebwerk 2 fällt aus');
    await page.tap('#go');
    await sleep(1200);
    await sim(() => window.SimVar.SetSimVarValue('K:FUELSYSTEM_VALVE_CLOSE', 'number', 2));
    await sleep(900);
    assert((await active()).includes('Triebwerk 2 ausgefallen'));
    await sim(() => window.SimVar.SetSimVarValue('K:FUELSYSTEM_VALVE_OPEN', 'number', 2));
    await sleep(1200);
    assert(!(await active()).includes('Triebwerk 2 ausgefallen'));
    assert.equal(await sim(() => window.__sim.vars['ENG FAILED:2']), 0);
    await sleep(2500);

    // a real cockpit whose switches hold their positions: it fails all the same, and the page says what the pilot has to do
    await sim(() => { window.__sim.held = true; });
    await sets();
    await pick('Triebwerk 1 fällt aus');
    await page.tap('#go');
    await page.waitForSelector('text=Triebwerk 1 ausgefallen');
    await sleep(600);
    assert.equal(await sim(() => window.__sim.vars['L:A32NX_ENGINE_STATE:1']), 4);
    await page.tap('[aria-label="Wieder anlassen: Triebwerk 1 ausgefallen"]');
    await page.waitForSelector('text=Triebwerk 1 von Hand starten');
    assert.equal(await sim(() => window.__sim.vars['ENG FAILED:1']), 0);
    assert.equal((await sets()).filter((x) => /TOGGLE/.test(x[0])).length, 2, 'the event only turns the failure around, so once each');
    await shell.screenshot({ path: path.join(shots, 'von-hand.png') });
    await sim(() => { window.__sim.held = false; window.__sim.vars['L:A32NX_ENGINE_STATE:1'] = 1; });
    await page.waitForSelector('text=Triebwerk 1 von Hand starten', { state: 'detached' });

    // fire burns until a bottle was discharged
    await pick('Feuer Triebwerk 1');
    await page.tap('#go');
    await sleep(500);
    assert.equal(await sim(() => Number(window.__sim.vars['L:A32NX_FIRE_TEST_ENG1'])), 1);
    // Releasing the TEST button on the overhead must not put the fire out.
    await sim(() => { window.__sim.vars['L:A32NX_FIRE_TEST_ENG1'] = 0; });
    await sleep(700);
    assert.equal(await sim(() => Number(window.__sim.vars['L:A32NX_FIRE_TEST_ENG1'])), 1);
    await sim(() => { window.__sim.vars['L:A32NX_FIRE_ENG1_AGENT1_Discharge'] = 1; });
    await sleep(4000);
    assert.equal(await sim(() => Number(window.__sim.vars['L:A32NX_FIRE_TEST_ENG1'])), 1);
    await sleep(5500);
    assert.equal(await sim(() => Number(window.__sim.vars['L:A32NX_FIRE_TEST_ENG1'])), 0);

    // armed: at a height while descending, after a time, and not while paused
    const arm = async (name, when, value) => { await pick(name); await page.selectOption('#when', when); await page.fill('#value', String(value)); await page.tap('#go'); };
    await arm('Schneller Druckverlust', 'down', 2500);
    await arm('Bugfahrwerk klemmt', 'speed', 140);
    await arm('Hydraulik Grün leckt', 'time', 1);
    await page.waitForSelector('#armed li:nth-child(3)');
    await shell.screenshot({ path: path.join(shots, 'vorgemerkt.png') });
    assert(!(await lastWasm()).includes(21019));
    await sim(() => { window.__sim.vars['PLANE ALT ABOVE GROUND MINUS CG'] = 2400; });
    await sleep(600);
    assert((await lastWasm()).includes(21019) && !(await lastWasm()).includes(32020));
    await page.tap('#armed li:nth-child(1) button');
    await sleep(300);
    await sim(() => { window.__sim.vars['AIRSPEED INDICATED'] = 150; });
    await sleep(600);
    assert(!(await lastWasm()).includes(32020), 'cancelled');
    await sim(() => { window.__sim.freeze = true; });
    await sleep(1000);
    const skip = async (n) => { for (let i = 0; i < n; i++) { await sim(() => { window.__sim.vars['E:SIMULATION TIME'] += 4; }); await sleep(260); } };
    assert(!(await lastWasm()).includes(29000));
    await skip(16);
    assert((await lastWasm()).includes(29000));

    // everything back to normal
    await sim(() => { window.__sim.freeze = false; });
    await page.tap('#reset');
    await sleep(600);
    assert.deepEqual(await lastWasm(), []);
    assert.equal(await page.isVisible('#now'), false);

    // exercises: wait for V1 to be entered, start after it, one engine only
    const v = (o) => sim((x) => Object.assign(window.__sim.vars, x), o);
    const drill = (d) => page.tap(`#drills [data-key="${d}"]`);
    await v({ 'AIRSPEED INDICATED': 0 });
    await drill('v1cut');
    await page.waitForSelector('text=Trag noch V1 im MCDU ein');
    await v({ 'L:AIRLINER_V1_SPEED': 140 });
    await page.waitForSelector('text=Trag noch V1 im MCDU ein', { state: 'detached' });
    await shell.screenshot({ path: path.join(shots, 'uebungen.png') });
    await sets();
    await v({ 'AIRSPEED INDICATED': 141 });
    await sleep(500);
    assert.deepEqual(await sets(), []);
    await v({ 'AIRSPEED INDICATED': 144 });
    await sleep(700);
    assert.equal((await sets()).filter((x) => /TOGGLE_ENGINE/.test(x[0])).length, 1);
    await page.tap('#reset');
    await sleep(7500);

    // in cruise, only while level and high
    await sim(() => { window.__random = Math.random; Math.random = () => 0; }); // shortest waiting time
    await drill('gear');
    await drill('decompression');
    await sleep(300);
    assert.equal(await page.$$eval('#armed li', (l) => l.length), 1, 'one exercise at a time');
    await sim(() => { window.__sim.freeze = true; });
    await v({ 'INDICATED ALTITUDE': 30000, 'VERTICAL SPEED': 1500 });
    await skip(10);
    assert(!(await lastWasm()).includes(21019), 'not while climbing');
    await v({ 'VERTICAL SPEED': 0 });
    await skip(10);
    assert((await lastWasm()).includes(21019));
    await page.tap('#reset');

    await sim(() => { Math.random = window.__random; });
    // bird strike: bang, engine out, a consequence later. Clearing everything also cancels what is still to come.
    const bangs = () => shell.evaluate(() => bang.played());
    await sleep(7500); // engines are running again
    const gone = async () => (await sets()).filter((x) => /TOGGLE_ENGINE/.test(x[0])).map((x) => Number(x[0].match(/\d/)[0]));
    await sim(() => { window.__random = Math.random; Math.random = () => 0; window.__sim.freeze = false; });
    await gone();
    await pick('Vogelschlag Triebwerk 2');
    await page.selectOption('#when', 'now');
    await page.tap('#go');
    await sleep(700);
    assert.equal(await bangs(), 1);
    assert.equal(await shell.evaluate(() => bang.running()), true, 'the browser may play sound');
    assert.deepEqual(await gone(), [], 'the engine runs on for a moment');
    await page.waitForSelector('text=Triebwerk 2 ausgefallen');
    assert.deepEqual(await gone(), [2]);
    assert.deepEqual(await active(), ['Triebwerk 2 ausgefallen']);
    await sleep(500);
    await shell.screenshot({ path: path.join(shots, 'vogelschlag.png') });
    await sim(() => { window.__sim.freeze = true; });
    await skip(4);
    assert((await active()).includes('Feuer Triebwerk 2'), 'fire follows');
    await page.tap('#reset');
    await sim(() => { window.__sim.freeze = false; });
    await sleep(8500);
    await sim(() => { window.__sim.freeze = true; });
    assert.deepEqual(await active(), []);
    await gone();
    await v({ 'PLANE ALT ABOVE GROUND MINUS CG': 2000 });
    await drill('birdboth');
    await sleep(400);
    await v({ 'PLANE ALT ABOVE GROUND MINUS CG': 2850 });
    await sleep(500);
    await skip(2);
    assert.deepEqual(await gone(), [1, 2]);
    assert((await bangs()) >= 2);
    await page.tap('#reset');
    await sim(() => { window.__sim.freeze = false; });
    await sleep(8500);
    await sim(() => { window.__sim.freeze = true; });
    await sim(() => { Math.random = window.__random; });

    // a surprise does not tell what it is
    await drill('surprise');
    await page.waitForSelector('#armed li');
    assert.match(await page.textContent('#armed'), /Übung: Überraschung/);
    const told = await page.evaluate(() => new Promise((r) => {
      const ws = new WebSocket(`ws://${location.host}/ws`);
      ws.onopen = () => {
        ws.send(JSON.stringify({ t: 'on', l: '', e: 'FLYPAD_REMOTE_FAILURE_STATE' }));
        ws.send(JSON.stringify({ t: 'trig', l: 'JS_LISTENER_SIMVARS', e: 'FLYPAD_REMOTE_FAILURE_CMD', a: ['{"c":"state"}'] }));
      };
      ws.onmessage = (e) => { const m = JSON.parse(e.data); if (m.t === 'ev' && m.e.endsWith('STATE')) r(JSON.parse(m.a[0]).armed); };
    }));
    assert.deepEqual(Object.keys(told[0]), ['id', 'drill']);
    await page.tap('#reset');
    await page.waitForSelector('#now', { state: 'hidden' });
    await sim(() => { window.__sim.freeze = false; });

    // nonsense is ignored
    await page.evaluate(() => new Promise((r) => {
      const ws = new WebSocket(`ws://${location.host}/ws`);
      ws.onopen = () => {
        for (const m of [{ c: 'start', actions: ['fbw:1', 'engine:3', 'fire:toString', 'x'] }, { c: 'arm', actions: ['engine:1'], kind: 'constructor', value: 5 }]) ws.send(JSON.stringify({ t: 'trig', l: 'JS_LISTENER_SIMVARS', e: 'FLYPAD_REMOTE_FAILURE_CMD', a: [JSON.stringify(m)] }));
        setTimeout(r, 500);
      };
    }));
    assert.equal(await page.isVisible('#now'), false);

    // phone
    await shell.setViewportSize({ width: 390, height: 844 });
    await sleep(400);
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no sideways scrolling');
    await shell.screenshot({ path: path.join(shots, 'handy.png') });

    // the browser copy of the flyPad must not run the simulator part
    await shell.goto(`http://localhost:${port}/#pad`);
    await sleep(2500);
    assert.equal(await shell.frames().find((f) => f.url().includes('frame.html')).evaluate(() => !!window.__flypadFailures), false);
    console.log('OK', { systems: list, errors: [...new Set(errors)] });
  } catch (e) {
    console.error([...new Set(errors)].slice(0, 10).join('\n'));
    throw e;
  } finally {
    await browser.close();
    server.kill();
    await sleep(200);
    execFileSync(bin, ['-package', pkg, '-uninstall'], { env });
    files.forEach((f, i) => assert.equal(fs.readFileSync(f, 'utf8'), before[i], `uninstall restores ${path.basename(f)}`));
  }
})().catch((e) => { console.error(e); process.exit(1); });
