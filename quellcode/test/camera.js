// Checks the view page: PC program + pretend simulator + browser.
// Usage: PORT=8396 node camera.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const open = require('./bar.js');
const [bin, dir] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8396);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const pkg = path.join(dir, 'package');
const host = 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js';
const camera = 'SimObjects/AirPlanes/FlyByWire_A320_NEO/cameras.cfg';
const files = { [host]: '// original\n', [host.replace('ExtrasHost/index.js', 'EFB/efb.js')]: '// original\n', [camera]: '[CAMERADEFINITION.0]\nSubCategory = "Pilot"\n[CAMERADEFINITION.1]\nSubCategory = "Instrument"\n[CAMERADEFINITION.2]\nSubCategory = "Instrument"\n' };
const gltf = '{"scenes":[{"nodes":[0,1]}],"nodes":[{"name":"a"},{"name":"b"}]}'; // so that the aircraft can vanish for the camera on the seat
for (const n of ['A320_NEO', 'A320_NEO_INTERIOR']) Object.assign(files, { [path.join(path.dirname(camera), `model/${n}.xml`)]: '<ModelInfo><Behaviors></Behaviors></ModelInfo>', [path.join(path.dirname(camera), `model/${n}_LOD00.gltf`)]: gltf });
for (const [f, text] of Object.entries(files)) {
  fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
  fs.writeFileSync(path.join(pkg, f), text);
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: Object.entries(files).map(([f, t]) => ({ path: f, size: t.length, date: 1 })) }));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(dir, 'cfg') };

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  const base = `http://localhost:${port}`;
  const keyFile = path.join(dir, 'cfg/FlyPadRemote/key.txt');
  let sim;
  const browser = await chromium.launch();
  try {
    while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(100);
    const key = fs.readFileSync(keyFile, 'utf8').trim();
    const errors = [];
    const start = async (viewport) => {
      const page = await (await browser.newContext({ viewport, deviceScaleFactor: 2, hasTouch: true })).newPage();
      page.setDefaultTimeout(9000);
      page.on('pageerror', (e) => errors.push(e.stack));
      await page.goto(`${base}/?k=${key}#cam`);
      return [page, await (await page.waitForSelector('iframe[data-view="cam"]')).contentFrame()];
    };
    const [shell, page] = await start({ width: 1180, height: 820 });
    const hint = (t, p = page) => p.waitForFunction((x) => document.getElementById('hint').textContent.includes(x), t);
    const pressed = () => page.$$eval('.card[aria-pressed=true]', (l) => l.map((b) => b.dataset.id).join());
    const lines = [];
    await hint('Warte auf den Simulator');
    assert(await page.isDisabled('[data-id=glass]'));
    sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), path.join(pkg, host)]);
    let buffer = '';
    sim.stdout.on('data', (d) => { buffer += d; const l = buffer.split('\n'); buffer = l.pop(); lines.push(...l.map((x) => JSON.parse(x))); });
    sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
    const put = (name, v) => sim.stdin.write(`var ${name}\t${v}\n`);
    const sets = () => lines.splice(0).filter((l) => l[0] === 'set' && l[1] !== 'COCKPIT CAMERA ZOOM').map((l) => [l[1].replace('CAMERA VIEW TYPE AND INDEX', 'VIEW'), l[3]]);
    await hint('Gerade: Cockpit');
    assert.equal(await pressed(), 'cockpit');

    await page.tap('[data-id=glass]');
    await hint('Gerade: Draußen mit Scheibe, Widescreen');
    assert.deepEqual(sets(), [['CAMERA STATE', 2], ['VIEW:0', 2], ['VIEW:1', 2]]);
    assert.equal(await pressed(), 'glass');
    await shell.screenshot({ path: path.join(dir, 'sicht.png') });
    await page.tap('[data-id=free]');
    await hint('Gerade: Draußen ganz frei');
    assert.deepEqual(sets().pop(), ['VIEW:1', 3]);
    await page.tap('[data-id=cockpit]');
    await hint('Gerade: Cockpit');
    assert.deepEqual(sets(), [['CAMERA STATE', 2], ['VIEW:0', 1], ['VIEW:1', 0]]);

    // the other shape of monitor: the same view changes over at once, the cockpit stays as it is
    await page.tap('#format [data-id=std]');
    await sleep(300);
    assert.deepEqual(sets(), []);
    await page.tap('[data-id=glass]');
    await hint('Gerade: Draußen mit Scheibe, 16:9');
    assert.deepEqual(sets().pop(), ['VIEW:1', 4]);
    await page.tap('#format [data-id=wide]');
    await hint('Gerade: Draußen mit Scheibe, Widescreen');
    assert.deepEqual(sets().pop(), ['VIEW:1', 2]);

    // cabin windows
    await page.tap('[data-id=tail]');
    await hint('Gerade: Hinter dem Flügel, links');
    assert.deepEqual(sets().pop(), ['VIEW:1', 8]);
    await shell.screenshot({ path: path.join(dir, 'sicht-kabine.png') });
    await page.tap('#side [data-id=right]');
    await hint('Gerade: Hinter dem Flügel, rechts');
    assert.deepEqual(sets().pop(), ['VIEW:1', 11]);
    assert.equal(await pressed(), 'tail');
    // from the middle: the switch changes the view that is showing, the cabin stays
    await page.tap('#seat [data-id=mid]');
    await sleep(300);
    assert.deepEqual(sets(), []);
    await page.tap('[data-id=glass]');
    await hint('Gerade: Draußen mit Scheibe, Mitte, Widescreen');
    assert.deepEqual(sets().pop(), ['VIEW:1', 12]);
    await shell.screenshot({ path: path.join(dir, 'sicht-mitte.png') });
    await page.tap('#format [data-id=std]');
    await hint('Gerade: Draußen mit Scheibe, Mitte, 16:9');
    assert.deepEqual(sets().pop(), ['VIEW:1', 14]);
    await page.tap('[data-id=cockpit]');
    await hint('Gerade: Cockpit, Mitte');
    assert.deepEqual(sets().pop(), ['VIEW:1', 16]);
    assert.equal(await pressed(), 'cockpit');
    await page.tap('#seat [data-id=capt]');
    await page.waitForFunction(() => document.getElementById('hint').textContent === 'Gerade: Cockpit');
    assert.deepEqual(sets().slice(-2), [['VIEW:0', 1], ['VIEW:1', 0]]);
    await page.tap('#seat [data-id=mid]');
    await hint('Gerade: Cockpit, Mitte');
    // several monitors: the cockpit has a camera of its own, too
    await page.tap('#format [data-id=multi]');
    await hint('Gerade: Cockpit, Mitte, Mehrere Monitore');
    assert.deepEqual(sets().pop(), ['VIEW:1', 22]);
    await page.tap('[data-id=free]');
    await hint('Gerade: Draußen ganz frei, Mitte, Mehrere Monitore');
    assert.deepEqual(sets().pop(), ['VIEW:1', 27]);
    await page.tap('[data-id=cockpit]');
    await hint('Gerade: Cockpit, Mitte, Mehrere Monitore');
    await page.tap('#seat [data-id=capt]');
    await hint('Gerade: Cockpit, Mehrere Monitore');
    assert.deepEqual(sets().pop(), ['VIEW:1', 19]);
    // instrument views start at their own zoom, and the pilot's own comes back in the cockpit
    const zooms = () => lines.filter((l) => l[1] === 'COCKPIT CAMERA ZOOM').map((l) => l[3]);
    const plain = () => page.waitForFunction(() => document.getElementById('hint').textContent === 'Gerade: Cockpit');
    await page.tap('#format [data-id=std]');
    await plain();
    sets();
    put('COCKPIT CAMERA ZOOM', 62);
    await page.tap('#format [data-id=multi]');
    await hint('Gerade: Cockpit, Mehrere Monitore');
    await page.tap('#format [data-id=std]');
    await plain();
    assert.deepEqual(zooms(), [62]);
    await page.waitForFunction(() => { const s = window.flypadView(); return s.view === 'cockpit' && s.zoom === 62; });
    // to and fro so fast that the zoom has not been written back yet
    await page.tap('#format [data-id=multi]');
    await hint('Gerade: Cockpit, Mehrere Monitore');
    await page.tap('#format [data-id=std]');
    await sleep(450);
    await page.tap('#format [data-id=multi]');
    await sleep(1300);
    await page.tap('#format [data-id=std]');
    await page.waitForFunction(() => { const s = window.flypadView(); return s.view === 'cockpit' && s.zoom === 62; });
    await page.tap('#format [data-id=multi]');
    await hint('Gerade: Cockpit, Mehrere Monitore');
    // straight ahead on several monitors means from the pilot's seat
    await page.tap('[data-id=free]');
    await hint('Gerade: Draußen ganz frei, Mehrere Monitore');
    assert.equal(await pressed(), 'free');
    assert.deepEqual(sets().pop(), ['VIEW:1', 26]);
    // the same camera again, after turning the mouse wheel: only the way over another camera brings the picture back
    put('COCKPIT CAMERA ZOOM', 90);
    await page.waitForFunction(() => window.flypadView().zoom === 90);
    await page.tap('[data-id=free]');
    await page.waitForFunction(() => window.flypadView().zoom === 50);
    await sleep(1200);
    assert.deepEqual(sets().filter((s) => s[0] === 'VIEW:1').map((s) => s[1]), [27, 26]);
    // chosen elsewhere: the switches follow
    put('CAMERA VIEW TYPE AND INDEX:1', 5);
    await hint('Gerade: Draußen ganz frei, 16:9');
    assert.equal(await page.getAttribute('#format [data-id=std]', 'aria-pressed'), 'true');
    assert.equal(await pressed(), 'free');
    assert.equal(await page.getAttribute('#seat [data-id=capt]', 'aria-pressed'), 'true');

    // the first instrument view (Ctrl+1) only lets go by way of another one
    put('CAMERA VIEW TYPE AND INDEX:1', 0);
    await hint('Gerade: eine andere Kamera');
    sets();
    await page.tap('[data-id=cockpit]');
    await hint('Gerade: Cockpit');
    assert.deepEqual(sets(), [['CAMERA STATE', 2], ['VIEW:1', 28], ['VIEW:0', 1], ['VIEW:1', 0]]);

    // the pilot changes the camera at the PC, or taps twice quickly
    put('CAMERA STATE', 3);
    await hint('Gerade: eine andere Kamera');
    assert.equal(await pressed(), '');
    await page.tap('[data-id=glass]');
    await sleep(200);
    await page.tap('[data-id=free]');
    await hint('Gerade: Draußen ganz frei');
    await sleep(1200);
    assert.equal(await pressed(), 'free', 'the last tap wins');

    // the simulator does not follow
    put('CAMERA LOCKED', 1);
    await page.tap('[data-id=cockpit]');
    await hint('hat nicht umgeschaltet');
    assert.equal(await pressed(), 'free', 'the page shows the real camera');
    put('CAMERA LOCKED', 0);
    put('CAMERA STATE', 12);
    await page.tap('[data-id=cockpit]');
    await hint('wenn du im Flugzeug sitzt');
    put('CAMERA STATE', 2);
    await page.tap('[data-id=cockpit]');
    await hint('Gerade: Cockpit');

    const [phone, small] = await start({ width: 390, height: 844 });
    await hint('Gerade: Cockpit', small);
    assert(await small.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'fits a phone');
    await phone.screenshot({ path: path.join(dir, 'sicht-handy.png') });
    await small.tap('#format [data-id=multi]');
    await hint('Gerade: Cockpit, Mehrere Monitore', small);
    await small.evaluate(() => scrollTo(0, 9999));
    await phone.screenshot({ path: path.join(dir, 'sicht-handy-unten.png') });
    const [wide] = await start({ width: 1024, height: 600 });
    await sleep(500);
    await wide.screenshot({ path: path.join(dir, 'sicht-quer.png') });

    // the bar leads there, too
    await open(shell, 'Overhead');
    await open(shell, 'Blick');
    assert.equal(new URL(shell.url()).hash, '#cam');
    await shell.evaluate(() => { location.hash = '#map'; });
    await shell.waitForFunction(() => document.querySelector('#views [aria-pressed=true]')?.textContent === 'Karte');
    await shell.goBack();
    await shell.waitForFunction(() => document.querySelector('#views [aria-pressed=true]')?.textContent === 'Blick');

    sim.kill();
    await hint('Warte auf den Simulator');
    assert(await page.isDisabled('[data-id=glass]'));

    // the simulator still runs with an extension from before this page
    const file = path.join(pkg, host);
    fs.writeFileSync(file, fs.readFileSync(file, 'utf8').replace("var CAMERA = 'FLYPAD_CAMERA'", "var CAMERA = 'NOT_YET'"));
    sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), file], { stdio: ['pipe', 'ignore', 'inherit'] });
    await page.waitForFunction(() => !document.querySelector('[data-id=glass]').disabled);
    await page.tap('[data-id=glass]');
    await hint('alten Erweiterung');
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    if (sim) sim.kill();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
