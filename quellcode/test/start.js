// Checks the start page: PC program + pretend simulator + browser, with made-up monitors and simulator settings.
// Usage: PORT=8398 node start.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const open = require('./bar.js');
const [bin, dir] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8398);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const home = path.join(dir, 'start');
fs.rmSync(home, { recursive: true, force: true });
const pkg = path.join(home, 'package');
const host = 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js';
const camera = 'SimObjects/AirPlanes/FlyByWire_A320_NEO/cameras.cfg';
const files = { [host]: '// original\n', [host.replace('ExtrasHost/index.js', 'EFB/efb.js')]: '// original\n', [camera]: '[CAMERADEFINITION.0]\nSubCategory = "Pilot"\n[CAMERADEFINITION.1]\nSubCategory = "Instrument"\n[CAMERADEFINITION.2]\nSubCategory = "Instrument"\n' };
for (const [f, text] of Object.entries(files)) {
  fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
  fs.writeFileSync(path.join(pkg, f), text);
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: Object.entries(files).map(([f, t]) => ({ path: f, size: t.length, date: 1 })) }));
const cfg = path.join(home, 'Microsoft Flight Simulator/UserCfg.opt');
const original = `Version 66\r\n{Video\r\n\tMonitor 0\r\n\tWindowed 1\r\n\tPosX 0\r\n\tPosY 0\r\n\tVSync 1\r\n}\r\nInstalledPackagesPath "${home}"\r\n`;
fs.mkdirSync(path.dirname(cfg));
fs.writeFileSync(cfg, original);
const running = path.join(home, 'running');
const displays = [
  { Name: '\\\\.\\DISPLAY1', X: 0, Y: 0, W: 3440, H: 1440, Inch: 34, Main: true },
  { Name: '\\\\.\\DISPLAY2', X: -1920, Y: 0, W: 1920, H: 1080, Inch: 24 },
  { Name: '\\\\.\\DISPLAY3', X: 3440, Y: 0, W: 1920, H: 1080, Inch: 24 },
];
const env = { ...process.env, XDG_CONFIG_HOME: path.join(home, 'cfg'), APPDATA: home, LOCALAPPDATA: home, FLYPAD_DISPLAYS: JSON.stringify(displays), FLYPAD_SIM_RUNNING: running };

(async () => {
  let server;
  const base = `http://localhost:${port}`;
  const keyFile = path.join(home, 'cfg/FlyPadRemote/key.txt');
  const serve = async () => {
    server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
    while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(100);
  };
  let sim;
  let log = [];
  const load = (vars = {}) => { // a new flight loads the instruments again
    if (sim) sim.kill();
    log = [];
    let buffer = '';
    sim = spawn('node', [path.join(__dirname, 'weather-sim.js'), path.join(pkg, host)]);
    sim.stdout.on('data', (d) => { buffer += d; const l = buffer.split('\n'); buffer = l.pop(); log.push(...l.map((x) => JSON.parse(x))); });
    sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
    put(vars);
  };
  const put = (vars) => { for (const e of Object.entries(vars)) sim.stdin.write(`${JSON.stringify(e)}\n`); };
  const views = () => log.filter((l) => l[0] === 'set' && l[1] === 'CAMERA VIEW TYPE AND INDEX:1').map((l) => l[2]);
  const temps = () => log.filter((l) => l[0] === 'temp').map((l) => l[1]);
  const wind = () => Math.round(temps().at(-1).tWindLayers[0].dvAngleRad.value * 180 / Math.PI);
  const until = async (what, f, ms = 12000) => { const end = Date.now() + ms; while (!f()) { assert(Date.now() < end, what); await sleep(50); } };
  const browser = await chromium.launch();
  try {
    await serve();
    const key = fs.readFileSync(keyFile, 'utf8').trim();
    const Cookie = `flypad=${key}`;
    const post = async (body, headers = {}) => fetch(`${base}/start`, { method: 'POST', body: JSON.stringify(body), headers: { Cookie, Origin: base, ...headers } });
    assert.equal((await fetch(`${base}/start`)).status, 403, 'only for devices with the PIN');
    assert.equal((await post({ Do: 'go' }, { Origin: 'http://example.com' })).status, 403, 'not for other web pages');
    assert((await (await post({ Do: 'save', Camera: 'nonsense' })).json()).Bad);
    assert((await (await post({ Do: 'save', Weather: { id: 'x', name: 'x', ref: 'auto', clouds: [[1]] } })).json()).Bad);

    const errors = [];
    const start = async (viewport, view = 'start') => {
      const page = await (await browser.newContext({ viewport, deviceScaleFactor: 2 })).newPage();
      page.setDefaultTimeout(12000);
      page.on('pageerror', (e) => errors.push(e.stack));
      await page.goto(`${base}/?k=${key}#${view}`);
      return page;
    };
    const frameOf = async (shell, id) => (await shell.waitForSelector(`iframe[data-view="${id}"]`)).contentFrame();
    const shell = await start({ width: 1180, height: 820 });
    const page = await frameOf(shell, 'start');
    const has = (sel, t, p = page) => p.waitForFunction(([s, x]) => document.querySelector(s).textContent.includes(x), [sel, t]);
    const state = (id) => `[data-id=${id}] .state`;
    await has('#hint', 'Warte auf den Simulator');
    await has('[data-id=camera] .value', 'Noch nichts gespeichert');
    assert(await page.isDisabled('#go'));

    // first flight: nothing saved, so nothing happens. The pilot sets up view and weather and keeps them.
    load({ GAMESTATE: 'ingame' });
    await has('#hint', 'tippe unten auf „Speichern“');
    await sleep(4500);
    assert.deepEqual(log, []);
    await open(shell, 'Blick');
    const cam = await frameOf(shell, 'cam');
    await has('#hint', 'Gerade: Cockpit', cam);
    await cam.click('#seat [data-id=mid]');
    await cam.click('#format [data-id=multi]');
    await cam.click('.card[data-id=cockpit]');
    await has('#hint', 'Gerade: Cockpit, Mitte, Mehrere Monitore', cam);
    await open(shell, 'Wetter');
    const wx = await frameOf(shell, 'wx');
    await wx.waitForFunction(() => !document.getElementById('live').disabled);
    await wx.click('[data-id=cross]');
    await wx.click('#go');
    await has('#hint', 'Zuletzt eingestellt: Seitenwind üben', wx);
    await open(shell, 'Gespeichert');
    await has('#nowText', 'Jetzt: Cockpit über alle Monitore, Mitte · Seitenwind üben, normal');
    await page.click('#save');
    await has('#hint', 'Gemerkt.');
    await has('#list', 'Mein Cockpit');
    await has('[data-id=weather] .value', 'Seitenwind üben, normal');
    await page.click('#auto');
    await page.waitForFunction(() => document.getElementById('auto').checked && !document.getElementById('auto').disabled);
    await sleep(4000);
    assert.equal(views().length, 1, 'switching it on changes nothing in a flight that is under way');

    // a new flight while it loads: nothing yet. Then in the cockpit by itself, without the page.
    await shell.goto('about:blank');
    load({ GAMESTATE: 'ingame', 'CAMERA STATE': 11 });
    await sleep(1500);
    put({ GAMESTATE: 'briefing', 'CAMERA STATE': 2 });
    await sleep(4500);
    assert.deepEqual(log, [], 'not before Ready to fly');
    put({ GAMESTATE: 'ingame', ROUTE: ['EDDF25C', 'EDDM08R'] });
    await until('by itself', () => temps().length === 1 && views().length === 1);
    assert.deepEqual(views(), [22]);
    assert.equal(wind(), 340, 'wind from the right of runway 25, true');
    // the simulator goes back to the pilot's seat once more
    put({ 'CAMERA VIEW TYPE AND INDEX:0': 1, 'CAMERA VIEW TYPE AND INDEX:1': 0 });
    await until('once more', () => views().length === 2);
    await sleep(1000);
    // later the pilot is free
    put({ 'CAMERA VIEW TYPE AND INDEX:0': 1, 'CAMERA VIEW TYPE AND INDEX:1': 0 });
    await sleep(6000);
    assert.equal(views().length, 2);

    // the PC program restarts in flight: nothing changes
    server.kill();
    await sleep(300);
    await serve();
    await sleep(9000);
    assert.deepEqual([views().length, temps().length], [2, 1]);

    // one tap, and the page tells how it went
    await shell.goto(`${base}/?k=${key}#start`);
    const again = await frameOf(shell, 'start');
    await again.waitForFunction(() => !document.getElementById('go').disabled);
    put({ ROUTE: null });
    await again.click('#go');
    await has('#hint', 'Dein Cockpit ist eingerichtet', again);
    await has(state('camera'), 'Eingestellt', again);
    assert.equal(views().length, 3);
    // the same instruments, but a flight from the world map
    put({ 'CAMERA STATE': 12 });
    await sleep(1500);
    put({ 'CAMERA STATE': 2 });
    await has('#hint', 'Neuer Flug: Dein Cockpit ist eingerichtet', again);
    // it is on already, so it is chosen by way of its neighbour, which brings back the camera's own zoom
    assert.equal(views().length, 5);
    assert.equal(views()[4], 22);
    assert.notEqual(views()[3], 22);
    await shell.screenshot({ path: path.join(dir, 'start.png') });

    // without weather, and with no runway in the FMS the page says what the wind goes by
    load({ GAMESTATE: 'ingame' });
    await has('#hint', 'Neuer Flug: Dein Cockpit ist eingerichtet', again);
    await has(state('weather'), 'Flugzeugnase', again);
    assert.equal(wind(), 160);
    await again.click('[data-id=weather] input');
    await has(state('weather'), 'Bleibt, wie es ist', again);
    const n = temps().length;
    await again.click('#go');
    await until('the view alone', () => views().length === 2);
    await sleep(2500);
    assert.equal(temps().length, n);
    await again.click('[data-id=weather] input');

    // busy cockpit: the page is honest
    put({ 'CAMERA STATE': 17 });
    await again.click('#go');
    await has('#hint', 'Nicht alles hat geklappt', again);
    await has(state('camera'), 'wenn du im Flugzeug sitzt', again);
    await shell.screenshot({ path: path.join(dir, 'start-fehler.png') });

    // the monitors, before the simulator starts
    sim.kill();
    sim = null;
    const monitors = (body) => fetch(`${base}/monitors`, { method: 'POST', body: JSON.stringify(body), headers: { Cookie, Origin: base } }).then((r) => r.json());
    const m = await monitors({ Do: 'none' });
    ['Middle', 'Left', 'Right'].forEach((p, i) => { m.Setups[0][p].On = displays[i].Name; });
    await monitors({ Do: 'save', Setups: m.Setups, Active: 0 });
    assert(!(await monitors({ Do: 'apply' })).Bad);
    await has(state('monitors'), 'Im Simulator eingerichtet', again);
    fs.writeFileSync(cfg, original); // the simulator forgot its windows
    fs.writeFileSync(running, '');
    await has(state('monitors'), 'Beende den Simulator', again);
    fs.rmSync(running);
    await has('#goText', 'Monitore vorbereiten', again);
    await again.click('#go');
    await has(state('monitors'), 'Im Simulator eingerichtet', again);
    assert.equal(new Set(fs.readFileSync(cfg, 'utf8').match(/WindowCustom\d/g)).size, 2);
    await has('#hint', 'Die Monitore sind bereit', again);

    load({ GAMESTATE: 'ingame', ROUTE: ['EDDF25C', 'EDDM08R'] });
    await has('#hint', 'Neuer Flug', again);
    await sleep(300);
    await shell.screenshot({ path: path.join(dir, 'start.png') });
    for (const [name, viewport] of [['handy', { width: 390, height: 844 }], ['quer', { width: 1024, height: 600 }]]) {
      const other = await start(viewport);
      const f = await frameOf(other, 'start');
      await has('#hint', 'Neuer Flug', f);
      assert(await f.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `fits: ${name}`);
      await sleep(300);
      await other.screenshot({ path: path.join(dir, `start-${name}.png`) });
      if (name === 'handy') { await f.evaluate(() => scrollTo(0, 9999)); await other.screenshot({ path: path.join(dir, 'start-handy-unten.png') }); }
    }

    // the simulator still runs with an extension from before this page
    const file = path.join(pkg, host);
    fs.writeFileSync(file, fs.readFileSync(file, 'utf8').replace("case 'start':", "case 'never':").replace("var START = 'FLYPAD_START'", "var START = 'NOT_YET'"));
    load({ GAMESTATE: 'ingame' });
    await again.waitForFunction(() => !document.getElementById('go').disabled && document.getElementById('hint').textContent === 'Alles bereit.');
    await again.click('#go');
    await has('#hint', 'alten Erweiterung', again);
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    if (sim) sim.kill();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
