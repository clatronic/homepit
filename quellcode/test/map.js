// End-to-end check of the live map: PC program + pretend simulator + browser. Runs in about 25 seconds.
// Usage: PORT=8395 node map.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, dir] = process.argv.slice(2);
const port = Number(process.env.PORT || 8395);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
// The map needs nothing from the aircraft but the scripts that the PC program extends.
const pkg = path.join(dir, 'package');
const host = 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js';
const files = [host, host.replace('ExtrasHost/index.js', 'EFB/efb.js')];
for (const f of files) {
  fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
  fs.writeFileSync(path.join(pkg, f), '// original\n');
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: files.map((f) => ({ path: f, size: 12, date: 1 })) }));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(dir, 'cfg') };

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'inherit' });
  await sleep(600);
  let log = [];
  const startSim = () => {
    const s = spawn('node', [path.join(__dirname, 'map-sim.js'), path.join(pkg, host)]);
    s.stdout.on('data', (d) => log.push(...d.toString().trim().split('\n').map((l) => { try { return JSON.parse(l); } catch { return [l]; } })));
    s.stderr.on('data', (d) => console.error('sim:', d.toString()));
    return s;
  };
  let sim = startSim();
  const tell = (...a) => sim.stdin.write(`${JSON.stringify(a)}\n`);
  const requests = () => log.filter((l) => l[0] === 'bus').length;
  const browser = await chromium.launch();
  try {
    const base = `http://localhost:${port}`;
    const key = fs.readFileSync(path.join(dir, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    const errors = [];
    const open = async (options, url) => {
      const page = await (await browser.newContext(options)).newPage();
      page.setDefaultTimeout(9000);
      page.on('pageerror', (e) => errors.push(e.stack));
      await page.goto(url);
      return page;
    };
    await sleep(500);
    assert.equal(requests(), 0, 'nothing is requested while nobody looks at the map');
    const page = await open({ viewport: { width: 1180, height: 820 }, hasTouch: true, deviceScaleFactor: 2 }, `${base}/?k=${key}#map`);
    assert.equal(await page.textContent('#bar button[aria-pressed=true]'), 'Karte');
    const map = await (await page.waitForSelector('iframe[data-view="map"]')).contentFrame();
    const state = () => map.evaluate(() => window.__map);
    const until = (f, arg) => map.waitForFunction(f, arg);
    await until(() => window.__map && window.__map.points.length && window.__map.progress && window.__map.detail);
    assert.equal(await page.textContent('#note'), '');
    assert.equal(requests(), 1);

    // route
    let s = await state();
    assert.deepEqual(s.points.map((p) => p.n), ['LUMEL', 'MILPA', 'RETNO', 'DIVKO', 'LORES', 'POLLE', 'LEPA24R'].slice(1), 'only what is still ahead, without the missed approach');
    assert.equal(await map.textContent('#title'), 'EDDF → LEPA');
    // 41 + 119.6 + 140.6 + 131 + 24.9 (gap) + 30 NM, worked out by hand along the legs
    assert.ok(Math.abs(s.progress.total - 490) < 12, `distance ${s.progress.total}`);
    assert.ok(s.progress.at.every((d, i, a) => !i || d > a[i - 1]));
    assert.match(await map.textContent('#facts'), /Noch \d{3} NM.*Ankunft ca\. 13:\d\d UTC \(1:\d\d h\).*Nächster MILPA/);
    assert.deepEqual(await map.locator('#rows li small:first-of-type').allTextContents(), ['', '', '', '10000–14000 ft · 250 kt', '≤ 4000 ft', '']);
    assert.equal(await map.locator('#rows .gap').count(), 1);
    assert.ok(s.behind.flat().length > 3 && s.progress.flown.length >= 2, 'the flown part is known');
    assert.deepEqual(s.extra.map((e) => e.n), ['T/D']);
    await sleep(300);
    await page.screenshot({ path: path.join(dir, 'follow.png') });
    await map.click('#whole');
    await until(() => window.__map.mode === 'whole');
    await sleep(300);
    await page.screenshot({ path: path.join(dir, 'whole.png') });

    // the aircraft moves, the distance shrinks and the map follows
    await map.click('#follow');
    const before = s.progress.total;
    tell('var', ['PLANE LATITUDE', 46.7]);
    tell('var', ['PLANE LONGITUDE', 6.7]);
    await until(() => Math.abs(window.__map.cx - 6.7) < 0.01);
    s = await state();
    assert.ok(before - s.progress.total > 18 && before - s.progress.total < 28, `moved ${before - s.progress.total}`);

    // dragging lets go of the aircraft, the button brings it back
    const box = await page.locator('iframe[data-view="map"]').boundingBox();
    await page.mouse.move(box.x + 300, box.y + 400);
    await page.mouse.down();
    await page.mouse.move(box.x + 420, box.y + 430, { steps: 5 });
    await page.mouse.up();
    s = await state();
    assert.equal(s.mode, 'free');
    assert.ok(Math.abs((6.7 - s.cx) * s.scale - 120) < 2, 'the map stays under the finger');
    await page.mouse.wheel(0, -300);
    await until((z) => window.__map.scale > z * 1.3, s.scale);
    await map.click('#follow');
    await until(() => Math.abs(window.__map.cx - 6.7) < 0.01);

    // next waypoint: no new request needed
    tell('sequence', 6);
    await until(() => window.__map.points[0].n === 'DIVKO');
    tell('sequence', 5);
    await until(() => window.__map.points[0].n === 'RETNO');
    tell('sequence', 4);
    await until(() => window.__map.points[0].n === 'MILPA');
    assert.equal(requests(), 1);

    // not in NAV
    tell('nav', false);
    await until(() => !window.__map.managed);
    assert.match(await map.textContent('#hint'), /folgt gerade nicht/);
    tell('nav', true);
    await until(() => window.__map.managed);

    // the pilot changes the route: exactly one new request, and none for other plans
    tell('other');
    tell('edit');
    await until(() => !window.__map.points.some((p) => p.n === 'RETNO'));
    assert.equal(requests(), 2);

    // on the ground there is no arrival time
    tell('var', ['SIM ON GROUND', 1]);
    await until(() => !/Ankunft/.test(document.getElementById('facts').textContent));
    tell('var', ['SIM ON GROUND', 0]);

    // a phone joins late and gets everything from the PC program
    const phone = await open({ viewport: { width: 390, height: 844 }, hasTouch: true, deviceScaleFactor: 2 }, `${base}/_app/map.html?k=${key}`);
    await phone.waitForFunction(() => window.__map && window.__map.points.length && window.__map.progress);
    assert.equal(await phone.locator('#rows').isVisible(), false);
    await phone.click('#whole');
    await sleep(500);
    await phone.screenshot({ path: path.join(dir, 'phone.png') });
    await phone.click('#toggle');
    assert.equal(await phone.locator('#rows').isVisible(), true);
    assert.equal(requests(), 2);

    // the simulator restarts, this time with flight plan sync to the simulator: the map may only listen
    sim.kill();
    await until(() => !window.__map.points.length);
    log = [];
    sim = startSim();
    tell('store', ['A32NX_FP_SYNC', 'SAVE']);
    await until(() => window.__map.progress);
    await sleep(1500);
    assert.equal(requests(), 0);
    s = await state();
    assert.equal(s.points.length, 0);
    assert.ok(s.progress.total > 400, 'the line of the ND still shows the way');
    assert.deepEqual(log.filter((l) => l[0] !== 'bus'), [], 'the map never changes anything');
    assert.deepEqual(errors, []);
    console.log('OK');
  } finally {
    await browser.close();
    sim.kill();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
