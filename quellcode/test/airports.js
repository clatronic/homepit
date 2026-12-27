// End-to-end check of airports, radio aids and taxiways on the map. Runs in about 20 seconds.
// Usage: PORT=8396 node airports.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, dir] = process.argv.slice(2);
const port = Number(process.env.PORT || 8396);
const sc = port + 1000;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const pkg = path.join(dir, 'package');
const host = 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js';
const files = [host, host.replace('ExtrasHost/index.js', 'EFB/efb.js')];
for (const f of files) {
  fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
  fs.writeFileSync(path.join(pkg, f), '// original\n');
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: files.map((f) => ({ path: f, size: 12, date: 1 })) }));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(dir, 'cfg'), FLYPAD_SIMCONNECT: `localhost:${sc}` };

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'inherit' });
  await sleep(600);
  const sim = spawn('node', [path.join(__dirname, 'map-sim.js'), path.join(pkg, host)]);
  sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
  const tell = (...a) => sim.stdin.write(`${JSON.stringify(a)}\n`);
  let asked = [];
  let fake;
  const startSC = () => {
    fake = spawn('node', [path.join(__dirname, 'fake-simconnect.js'), sc]);
    fake.stdout.on('data', (d) => asked.push(...d.toString().trim().split('\n')));
    fake.stderr.on('data', (d) => console.error('simconnect:', d.toString()));
  };
  const browser = await chromium.launch();
  try {
    const base = `http://localhost:${port}`;
    const key = fs.readFileSync(path.join(dir, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    assert.equal((await fetch(`${base}/taxi/EDDF`)).status, 403, 'only with access');
    const errors = [];
    const open = async (options) => {
      const page = await (await browser.newContext({ hasTouch: true, deviceScaleFactor: 2, ...options })).newPage();
      page.setDefaultTimeout(15000);
      page.on('pageerror', (e) => errors.push(e.stack));
      await page.goto(`${base}/_app/map.html?k=${key}`);
      await page.waitForFunction(() => window.__map && window.__map.progress && window.__map.airports.length);
      return page;
    };
    const page = await open({ viewport: { width: 1180, height: 820 } });
    const shot = async (name, p = page) => { await sleep(400); await p.screenshot({ path: path.join(dir, `${name}.png`) }); };
    const state = () => page.evaluate(() => window.__map);
    const zoomTo = async (wanted) => {
      for (let i = 0; i < 60; i++) {
        const { scale } = await state();
        if (Math.abs(Math.log(wanted / scale)) < 0.05) return;
        await page.mouse.move(400, 400);
        await page.mouse.wheel(0, -400 * Math.max(-1, Math.min(1, Math.log(wanted / scale))));
        await sleep(40);
      }
      throw new Error('zoom');
    };
    // The closer, the more airports. Departure and destination show at every scale.
    tell('var', ['PLANE LATITUDE', 50.03]);
    tell('var', ['PLANE LONGITUDE', 8.55]);
    await page.waitForFunction(() => Math.abs(window.__map.cx - 8.55) < 0.01);
    await zoomTo(14);
    let s = await state();
    assert.deepEqual(s.airports.sort(), ['EDDF', 'LEPA']);
    await zoomTo(45);
    s = await state();
    assert.ok(s.airports.includes('EDDM') && !s.airports.includes('EDFE'), 'large airports first');
    await shot('weit');
    await zoomTo(150);
    await shot('region');
    await zoomTo(700);
    s = await state();
    assert.ok(s.airports.includes('EDFE'));
    await shot('nah');
    await zoomTo(3000);
    await shot('flughafen');
    assert.equal((await state()).sheets, 0);

    // a tap opens the card, a tap beside it closes it
    const tapAirport = async (id, p = page) => {
      const h = (await p.evaluate(() => window.__map)).hits.find((x) => x.a.id === id);
      const b = await p.locator('#canvas').boundingBox();
      await p.mouse.click(b.x + h.x, b.y + h.y);
    };
    await tapAirport('EDDF');
    assert.equal(await page.textContent('#card-title'), 'EDDF · FRA');
    assert.match(await page.textContent('#card-place'), /Höhe 364 ft/);
    assert.match(await page.textContent('#card-runways'), /07C \/ 25C4\.000 m × 60 m/);
    assert.match(await page.textContent('#card-freqs'), /ATIS118,030/);

    // without SimConnect the map says so and tries again by itself
    await page.click('#card-chart');
    await page.waitForFunction(() => /antwortet gerade nicht/.test(document.getElementById('chart-note').textContent));
    startSC();
    await page.waitForFunction(() => window.__map.sheets === 1);
    assert.equal(await page.textContent('#chart-note'), '');
    assert.equal(await page.locator('#card').isVisible(), false);
    await shot('rollkarte');
    await tapAirport('EDDF');
    await shot('rollkarte-karte');
    await page.click('#card-close');
    assert.equal(await page.locator('#card').isVisible(), false);
    await zoomTo(110000);
    await page.click('#follow');
    tell('var', ['PLANE LATITUDE', 50.0385]);
    tell('var', ['PLANE LONGITUDE', 8.5421]);
    await sleep(900);
    assert.equal((await state()).sheets, 1, 'also at a stand far from the middle of the airport');
    await shot('rollkarte-flugzeug');
    assert.deepEqual(asked, ['ready', 'EDDF'], 'one request is enough');

    // the program remembers the airport for other devices
    const phone = await open({ viewport: { width: 390, height: 844 } });
    for (let i = 0; i < 12; i++) await phone.click('#plus');
    await phone.waitForFunction(() => window.__map.sheets === 1);
    await shot('handy', phone);
    await tapAirport('EDDF', phone);
    await shot('handy-karte', phone);
    assert.deepEqual(asked, ['ready', 'EDDF']);

    // an airport the simulator does not know
    const get = async (id) => (await fetch(`${base}/taxi/${id}`, { headers: { Cookie: `flypad=${key}` } })).status;
    assert.equal(await get('LEPA'), 404);
    assert.equal(await get('..%2f'), 400);
    // painting stays quick while the map is moved
    const ms = await page.evaluate(async () => {
      const c = document.getElementById('canvas');
      const go = (type, x) => c.dispatchEvent(new PointerEvent(type, { pointerId: 1, clientX: x, clientY: 300, bubbles: true }));
      c.setPointerCapture = () => {};
      go('pointerdown', 300);
      const from = performance.now();
      for (let i = 0; i < 60; i++) { go('pointermove', 300 + i); await new Promise(requestAnimationFrame); }
      go('pointerup', 360);
      return (performance.now() - from) / 60;
    });
    console.log(`${ms.toFixed(1)} ms per frame`);
    assert.deepEqual(errors, []);
    console.log('OK');
  } finally {
    await browser.close();
    sim.kill();
    server.kill();
    if (fake) fake.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
