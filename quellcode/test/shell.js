// Checks the frame around the views: the bar fits every screen, covered views rest, the warning line is honest and the screen stays on.
// Usage: PORT=8399 node shell.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const open = require('./bar.js');
const [bin, pkg, shots] = process.argv.slice(2);
const port = Number(process.env.PORT || 8399);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
fs.mkdirSync(shots, { recursive: true });
const fake = path.join(__dirname, 'fake-sim.js');
const base = `http://localhost:${port}`;

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  const keyFile = path.join(shots, 'cfg/FlyPadRemote/key.txt');
  while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(200);
  const key = fs.readFileSync(keyFile, 'utf8').trim();
  let sim;
  const startSim = () => { sim = spawn('node', [fake, path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js'), path.join(__dirname, 'flight.js')], { stdio: ['pipe', 'ignore', 'inherit'] }); };
  // The container's Chromium crashes when a page asks for speech recognition.
  const browser = await chromium.launch();
  const context = async (o) => {
    const c = await browser.newContext(o);
    await c.addInitScript(() => { for (const k of ['SpeechRecognition', 'webkitSpeechRecognition']) if (window[k]) window[k].available = async () => 'unavailable'; });
    return c;
  };
  try {
    // no simulator, no all-clear
    const ctx = await context({ viewport: { width: 1180, height: 820 }, hasTouch: true });
    const page = await ctx.newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    const received = new Map(); // values per connection since the last clear()
    page.on('websocket', (w) => { const n = received.size; received.set(n, 0); w.on('framereceived', (f) => { if (String(f.payload).startsWith('{"t":"v"')) received.set(n, received.get(n) + 1); }); });
    await page.goto(`${base}/?k=${key}#map`);
    await sleep(1500);
    assert.equal(await page.textContent('#alert'), 'Keine Daten vom Simulator');
    startSim();
    await page.waitForFunction(() => document.getElementById('alert').textContent === 'Keine Störungen');

    // covered views rest and wake up with fresh values
    const value = (view, expr) => page.locator(`iframe[data-view="${view}"]`).evaluate((f, e) => f.contentWindow.eval(e), expr);
    await open(page, 'PFD');
    await page.frameLocator('iframe[data-view="pfd1"]').locator('body.on').waitFor({ timeout: 15000 });
    assert(await value('pfd1', 'window.__flypad.values.size') > 50);
    for (const label of ['Overhead', 'Karte', 'Echte Flüge']) { await open(page, label); await sleep(900); }
    for (const k of received.keys()) received.set(k, 0);
    await sleep(1500);
    const busy = [...received.values()].filter((n) => n > 5).length;
    assert.equal(busy, 0, `nothing behind the flights page keeps reading: ${[...received.values()]}`);
    sim.stdin.write('var L:A32NX_ENGINE_STATE:1\t0\n');
    await page.waitForFunction(() => document.getElementById('alert').textContent.includes('TRIEBWERK 1 AUS'));
    sim.stdin.write('var L:A32NX_ENGINE_STATE:1\t1\n');
    const spdBefore = await value('pfd1', 'JSON.stringify([...window.__flypad.values])');
    await open(page, 'PFD');
    await sleep(800);
    assert.notEqual(await value('pfd1', 'JSON.stringify([...window.__flypad.values])'), spdBefore, 'the PFD is live again');

    // a restart of the simulator while views are covered
    sim.kill();
    await page.waitForFunction(() => document.getElementById('alert').textContent === 'Keine Daten vom Simulator');
    await page.waitForFunction(() => /Warte auf den Simulator/.test(document.getElementById('note').textContent));
    startSim();
    await page.waitForFunction(() => document.getElementById('note').textContent === '', null, { timeout: 12000 });
    await open(page, 'Karte');
    await sleep(600);
    for (const k of received.keys()) received.set(k, 0);
    await sleep(1200);
    assert([...received.values()].filter((n) => n > 5).length === 1, 'only the map reads after the restart');
    // a covered view that reconnects stays at rest
    const status = await (await fetch(`${base}/setup`)).text();
    assert.match(status, /Noch kein Gerät verbunden/); // this PC does not count
    assert.equal(await page.locator('iframe').count(), 4, 'opening a group starts nothing by itself');

    // home screen: the browser may load the manifest
    const cdp = await ctx.newCDPSession(page);
    assert.match((await cdp.send('Page.getAppManifest')).data, /fullscreen/);
    assert.equal((await fetch(`${base}/_app/manifest.json`)).status, 403, 'the manifest holds the key, so nobody else may read it');

    // the screen stays on: over http with the film, otherwise with the browser's own function
    const http = await context({ viewport: { width: 800, height: 1100 }, hasTouch: true });
    await http.addInitScript(() => { Object.defineProperty(Navigator.prototype, 'wakeLock', { value: undefined }); });
    const p2 = await http.newPage();
    p2.on('pageerror', (e) => errors.push(e.message));
    await p2.goto(`${base}/?k=${key}#real`);
    await p2.waitForFunction(() => document.getElementById('alert').textContent === 'Keine Störungen');
    await p2.frameLocator('iframe').locator('#airport').tap();
    await p2.waitForFunction(() => awake.playing(), null, { timeout: 4000 });
    await sleep(3000);
    assert(await p2.evaluate(() => awake.playing()), 'the film goes on');
    sim.kill();
    await p2.waitForFunction(() => !awake.playing(), null, { timeout: 4000 });
    startSim();
    await sleep(6500);

    // every button of every group can be reached
    for (const [name, width, height] of [['handy-quer', 844, 390], ['handy-quer-klein', 667, 320], ['handy-hoch', 390, 760], ['handy-schmal', 320, 568], ['tablet-quer', 1180, 820], ['tablet-hoch', 820, 1180], ['laptop', 1366, 650], ['monitor', 1920, 1080]]) {
      const c = await context({ viewport: { width, height }, hasTouch: true, deviceScaleFactor: 2 });
      const p = await c.newPage();
      await p.goto(`${width < 1300 ? base.replace('localhost', '127.0.0.1') : base}/?k=${key}#home`); // only localhost counts as the PC itself
      await p.waitForSelector('.tiles button');
      await sleep(300);
      await p.screenshot({ path: path.join(shots, `${name}-start.png`) });
      if (name === 'handy-hoch') { await p.click('[aria-label="Hilfe zu dieser Seite"]'); await p.screenshot({ path: path.join(shots, 'hilfe.png') }); await p.click('text=Verstanden'); }
      assert.equal(await p.evaluate(() => { const h = document.getElementById('home'); return h.scrollWidth > h.clientWidth; }), false, `${name}: nothing is cut off`);
      await p.click('.tiles [data-view=map]');
      await p.waitForSelector('#views button');
      for (const group of ['Blick', 'Einrichten', 'Üben', 'Flug', 'Bedienen', 'Anzeigen']) {
        await p.click(`#groups button:has(span:text-is("${group}"))`);
        const bad = await p.evaluate(() => [...document.querySelectorAll('#bar button')].filter((b) => { const r = b.getBoundingClientRect(); return r.left < -1 || r.top < -1 || r.right > innerWidth + 1 || r.bottom > innerHeight + 1 || b.scrollWidth > b.clientWidth + 1; }).map((b) => b.textContent));
        assert.deepEqual(bad, [], `${name}, ${group}`);
        if (group === 'Üben' || group === 'Anzeigen') { await sleep(700); await p.screenshot({ path: path.join(shots, `${name}-${group}.png`) }); }
      }
      await c.close();
    }
    assert.deepEqual(errors, []);
    console.log('OK');
  } catch (e) {
    console.error(e);
    process.exitCode = 1;
  } finally {
    await browser.close();
    if (sim) sim.kill();
    server.kill();
  }
})();
