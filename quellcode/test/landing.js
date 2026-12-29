// Checks the landing report: recorder in the pretend simulator, runway from the database and from the simulator, page, instructor.
// Usage: PORT=8397 node landing.js <flypad-remote binary> <aircraft package copy> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const open = require('./bar.js');
require('./de.js');
const L = require('../web/landing-data.js');
const COACH = require('../web/coach-data.js');
const [bin, pkg, out] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8397);
const base = `http://localhost:${port}`;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const home = path.join(out, 'landing');
fs.rmSync(home, { recursive: true, force: true });
fs.mkdirSync(home, { recursive: true });

// the arithmetic and the advice
const titles = (o) => L.analyse(L.example(o)).tips.map((t) => t.title);
const first = (o) => titles(o)[0];
assert.equal(first({}), 'Saubere Landung');
assert.equal(first({ rate: 620, flare: 12 }), 'Kaum abgefangen');
assert.equal(first({ rate: 400, idle: 80 }), 'Schub zu früh weg');
assert.equal(first({ rate: 400, fast: -9 }), 'Zu langsam zum Abfangen');
assert.equal(first({ ap: -5 }), 'Automatische Landung');
assert.equal(first({ rate: 40, flare: 45 }), 'Spät aufgesetzt');
assert.equal(first({ side: 8 }), '8 Meter rechts der Mitte');
assert.equal(first({ hop: 4 }), 'Kleiner Hüpfer');
assert.equal(first({ flapsAt: 300 }), 'Anflug spät stabil');
assert(L.analyse(L.example({ flapsAt: 300 })).m.why.id === 'flaps');
const bare = { ...L.example(), runway: null };
assert(L.analyse(bare).tips.length && L.facts(bare) && L.answer(bare), 'works without a runway');
for (const q of ['Wie war meine Landung?', 'Bin ich gut gelandet?', 'Habe ich hart aufgesetzt?']) assert.equal(COACH.topicOf(q), 'landing');
for (const [q, t] of [['Warum fängt er den Anflug nicht?', 'approach'], ['Warum sinkt er nicht?', 'descend'], ['Welche Klappen brauche ich für die Landung?', null]]) assert.equal(COACH.topicOf(q), t);
assert.match(COACH.answer('Wie war meine Landung?', {}, { landing: L.example() }), /194 Fuß pro Minute, 3 Meter links/);
assert.match(COACH.answer('Wie war meine Landung?', {}, {}), /noch keine Landung/);

(async () => {
  const env = { ...process.env, XDG_CONFIG_HOME: path.join(home, 'cfg') };
  const keyFile = path.join(home, 'cfg/FlyPadRemote/key.txt');
  let server;
  const serve = async () => {
    server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
    while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(100);
  };
  let sim;
  const browser = await chromium.launch();
  try {
    await serve();
    const key = fs.readFileSync(keyFile, 'utf8').trim();
    const headers = { Cookie: `flypad=${key}` };
    const get = (p = '') => fetch(`${base}/landings/${p}`, { headers }).then((r) => (r.ok ? r.json() : r.status));
    const until = async (what, f, ms = 20000) => { const end = Date.now() + ms; let v; while (!(v = await f())) { assert(Date.now() < end, what); await sleep(100); } return v; };
    assert.equal((await fetch(`${base}/landings/`)).status, 403, 'only for devices with the PIN');
    assert.deepEqual(await get(), []);
    assert.equal(await get('last'), 404);
    assert.equal(await get('..%2f..%2fkey'), 404);

    const errors = [];
    const start = async (viewport, view = 'land') => {
      const c = await browser.newContext({ viewport, deviceScaleFactor: 2 });
      await c.addInitScript(() => { for (const k of ['SpeechRecognition', 'webkitSpeechRecognition']) if (window[k]) window[k].available = async () => 'unavailable'; });
      const page = await c.newPage();
      page.setDefaultTimeout(15000);
      page.on('pageerror', (e) => errors.push(e.stack));
      await page.goto(`${base}/?k=${key}#${view}`);
      return page;
    };
    const frameOf = async (shell, id) => (await shell.waitForSelector(`iframe[data-view="${id}"]`)).contentFrame();
    const shell = await start({ width: 1180, height: 820 });
    const page = await frameOf(shell, 'land');
    const has = (sel, t, p = page) => p.waitForFunction(([s, x]) => document.querySelector(s).textContent.includes(x), [sel, t]);
    await has('#hint', 'Noch keine Landung');
    await page.click('#example');
    await has('#hint', 'erfundenes Beispiel');
    await sleep(200);
    await shell.screenshot({ path: path.join(home, 'beispiel.png') });
    await page.click('#example');
    assert(await page.isHidden('#report'));

    // a landing, with a pause on the way. The simulator's runway lies 6 m further right than the one in the database.
    const log = [];
    sim = spawn('node', [path.join(__dirname, 'landing-sim.js'), path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js')]);
    let buffer = '';
    sim.stdout.on('data', (d) => { buffer += d; const l = buffer.split('\n'); buffer = l.pop(); log.push(...l.map((x) => JSON.parse(x))); });
    sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
    await sleep(5000); // the recorder waits until the flight has begun
    const fly = async (o) => { const n = log.filter((l) => l[0] === 'flown').length; sim.stdin.write(`${JSON.stringify(o)}\n`); await until('flown', () => log.filter((l) => l[0] === 'flown').length > n, 40000); };
    await fly({ shift: 6, after: true });
    const a = await until('kept with the runway of the simulator', async () => { const l = await get(); return l[0] && l[0].runway.sim && l[0]; });
    assert.equal(a.runway.icao + a.runway.name, 'EDDF07R');
    assert(Math.abs(a.rate - 194) < 12, `rate ${a.rate}`);
    assert(Math.abs(a.side + 9.4) < 0.7, `side ${a.side}`);
    assert(Math.abs(a.along - 386) < 12, `along ${a.along}`);
    assert(a.g > 1.2 && a.g < 1.4);
    assert.deepEqual(log.filter((l) => l[0] === 'set'), [], 'it only reads');
    assert.deepEqual(log.find((l) => l[0] === 'call'), ['call', 'LOAD_AIRPORT', 'A      EDDF ']);
    const full = await get(a.id);
    assert(JSON.stringify(full).length < 80000, `${JSON.stringify(full).length} bytes`);
    const { m } = L.analyse(full);
    assert(Math.abs(m.over.h - 38) < 4 && Math.abs(m.idle - 18) < 2 && Math.abs(m.manual - 600) < 25 && m.bounces === 0 && Math.abs(m.float - 4.8) < 0.4, JSON.stringify(m));
    await has('.rate', String(Math.round(a.rate)));
    await has('#where', 'Bahn 07R');

    // a hard one with a hop, while the PC program is away. It arrives later, and without an answer the database has to do.
    server.kill();
    await sleep(300);
    await fly({ rate: 560, flare: 14, hop: 5, side: 2, mute: true });
    await serve();
    await until('delivered later', async () => (await get()).length === 2);
    const [b] = await get();
    assert(b.rate > 540 && !b.runway.sim && b.runway.name === '07R', JSON.stringify(b));
    assert.equal(L.analyse(await get(b.id)).m.bounces, 1);
    await has('.feel', 'Hart');
    await fly({ side: 7.5, rate: 330, flare: 22, wind: [130, 14], idle: 24, fast: 3 });
    await fly({ rate: 150, side: 1.2 });
    await until('four', async () => (await get()).length === 4 && (await get())[0].runway.sim);
    await has('#tips', 'Saubere Landung');
    assert.equal(await page.locator('.bar').count(), 4);

    // curves answer to the finger, all with the same distance together
    const svg = page.locator('#charts svg').first();
    const box = await svg.boundingBox();
    await svg.hover({ position: { x: box.width / 2, y: 80 } });
    assert.match(await page.textContent('#charts .card:nth-child(1) .sub'), /NM davor: .* Fuß/);
    assert.match(await page.textContent('#charts .card:nth-child(4) .sub'), /Knoten/);
    await page.locator('#past .bar').nth(1).click();
    await has('.feel', 'Hart');
    await shell.screenshot({ path: path.join(home, 'hart.png') });
    await page.locator('#past .bar').nth(2).click();
    await has('#tips', 'Meter rechts der Mitte');
    await page.evaluate(() => scrollTo(0, 0));
    await sleep(200);
    await shell.screenshot({ path: path.join(home, 'landung.png') });
    await page.evaluate(() => scrollTo(0, 9999));
    await sleep(200);
    await shell.screenshot({ path: path.join(home, 'landung-unten.png') });
    for (const [name, viewport] of [['handy', { width: 390, height: 844 }], ['schmal', { width: 320, height: 568 }], ['quer', { width: 844, height: 390 }], ['gross', { width: 1920, height: 1080 }]]) {
      const other = await start(viewport);
      const f = await frameOf(other, 'land');
      await has('#tips', 'Saubere', f);
      assert(await f.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `fits: ${name}`);
      const cut = await f.evaluate(() => [...document.querySelectorAll('svg text')].filter((t) => { const r = t.getBoundingClientRect(); return r.left < -1 || r.right > innerWidth + 1; }).map((t) => t.textContent));
      assert.deepEqual(cut, [], name);
      await sleep(200);
      await other.screenshot({ path: path.join(home, `${name}.png`) });
      if (name === 'handy') for (const [i, y] of [[2, 700], [3, 1400], [4, 9999]]) { await f.evaluate((to) => scrollTo(0, to), y); await sleep(150); await other.screenshot({ path: path.join(home, `handy-${i}.png`) }); }
      await other.context().close();
    }

    // the instructor knows it, too
    await open(shell, 'Fluglehrer');
    const coach = await frameOf(shell, 'coach');
    await coach.click('#chips button:text-is("Wie war meine Landung?")');
    await has('#log', 'Saubere Landung', coach);
    await open(shell, 'Landung');

    // removing one takes two taps
    await page.click('#remove');
    assert.equal((await get()).length, 4);
    await page.click('#remove');
    await until('removed', async () => (await get()).length === 3);
    assert.equal((await fetch(`${base}/landings/${b.id}`, { method: 'DELETE', headers: { ...headers, Origin: 'http://example.com' } })).status, 403);
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    if (sim) sim.kill();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
