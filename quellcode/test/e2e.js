// End-to-end check: PC program + pretend simulator + the real flyPad in a touch browser.
// Usage: node e2e.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
const { spawn, execFileSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, shots] = process.argv.slice(2);
const script = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js');
const layout = path.join(pkg, 'layout.json');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const size = () => JSON.parse(fs.readFileSync(layout)).content.find((c) => c.path.endsWith('ExtrasHost/index.js')).size;
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
const port = Number(process.env.PORT || 8390);

(async () => {
  execFileSync(bin, ['-package', pkg, '-uninstall'], { env });
  const before = [fs.readFileSync(script, 'utf8'), fs.readFileSync(layout, 'utf8')];
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  server.stdout.on('data', (d) => (out += d));
  server.stderr.on('data', (d) => (out += d));
  await sleep(700);
  let sim;
  const simLog = [];
  const pageErrors = [];
  const startSim = () => {
    sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), script]);
    sim.stdout.on('data', (d) => d.toString().trim().split('\n').forEach((l) => { try { simLog.push(JSON.parse(l)); } catch { simLog.push([l]); } }));
    sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
  };
  const browser = await chromium.launch();
  try {
    assert.equal(size(), fs.statSync(script).size, 'layout.json matches the patched file');
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    const base = `http://localhost:${port}`;
    const door = await fetch(`${base}/`);
    assert.equal(door.status, 200, 'the PIN page is not an error, some phone browsers would load it again and again');
    assert.match(await door.text(), /name="pin"/, 'no key, only the PIN page');
    assert.equal((await fetch(`${base}/config/`)).status, 403);
    assert.equal((await fetch(`${base}/setup`)).status, 200);
    const cookie = { headers: { cookie: `flypad=${key}` } };
    assert.equal((await fetch(`${base}/proxy?u=${encodeURIComponent('https://example.com/')}`, cookie)).status, 403, 'proxy only for known services');
    assert.equal((await fetch(`${base}/VFS/..%2f..%2f..%2fetc/passwd`, cookie)).status, 404);

    startSim();
    await sleep(500);
    const ctx = await browser.newContext({ viewport: { width: 1180, height: 820 }, hasTouch: true, isMobile: true, deviceScaleFactor: 2 });
    const page = await ctx.newPage();
    page.setDefaultTimeout(5000);
    const errors = pageErrors;
    page.on('pageerror', (e) => errors.push(e.stack));
    page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
    page.on('response', (r) => r.status() >= 400 && errors.push(`${r.status()} ${r.url()}`));
    await page.goto(`${base}/?k=${key}#pad`);
    const pad = page.frame({ url: /frame\.html/ }) || (await (await page.waitForSelector('#pad')).contentFrame());
    await pad.waitForSelector('a[href="/dashboard"]', { timeout: 15000 }).catch(async (e) => {
      console.error('DOM:', (await pad.evaluate(() => document.body.innerHTML)).slice(0, 600), await page.textContent('#note'));
      await page.screenshot({ path: path.join(shots, 'fail.png') });
      throw e;
    });
    await sleep(1500);
    await page.screenshot({ path: path.join(shots, 'dashboard.png') });
    assert.deepEqual(simLog.filter((l) => ['set', 'store', 'trigger'].includes(l[0])), [], 'the tablet changes nothing before the first tap');
    const visited = [];
    for (const p of ['ground', 'performance', 'dispatch', 'navigation', 'atc', 'checklists', 'presets', 'settings']) {
      await pad.tap(`a[href="/${p}"]`);
      await sleep(700);
      await page.screenshot({ path: path.join(shots, `${p}.png`) });
      assert.equal(await pad.locator('text=critical error').count(), 0, `${p} works`);
      const subs = await pad.$$eval('a[href]', (as, p) => [...new Set(as.map((a) => a.getAttribute('href')))].filter((h) => h.startsWith(`/${p}/`)), p);
      for (const h of subs) {
        if (!(await pad.locator(`a[href="${h}"]`).count())) {
          await pad.tap(`a[href="/${p}"]`); // settings pages hide their own menu
          await sleep(150);
        }
        const errorsBefore = errors.length;
        await pad.tap(`a[href="${h}"]`);
        await sleep(400);
        const crashed = await pad.locator('text=critical error').count();
        visited.push([h, crashed ? 'CRASH' : 'ok', ...errors.slice(errorsBefore).filter((e) => !/50\d/.test(e)).map((e) => e.split('\n').slice(0, 2).join(' ').slice(0, 200))]);
        await page.screenshot({ path: path.join(shots, `${h.slice(1).replace(/\//g, '-')}.png`), scale: 'css' });
        if (crashed) await pad.locator('text=Reset Display').tap();
        if (crashed) await sleep(300);
        if (crashed) await pad.tap(`a[href="/${p}"]`);
      }
    }
    console.log(visited.map((v) => v.join('  ')).join('\n'));
    assert(!visited.some((v) => v[1] === 'CRASH'), 'all sub-pages work');
    fs.writeFileSync(path.join(shots, 'simlog.json'), simLog.map((l) => JSON.stringify(l)).join('\n'));
    fs.writeFileSync(path.join(shots, 'errors.txt'), errors.join('\n'));
    fs.writeFileSync(path.join(shots, 'subs.txt'), (await pad.evaluate(() => [...window.__flypad.subscribed.keys()])).sort().join('\n'));
    assert(!JSON.stringify(await pad.evaluate(() => window.__flypad.store())).includes('geheim'), 'login token stays on the PC');

    // value from the simulator reaches the tablet
    sim.stdin.write('var L:A32NX_ELEC_DC_2_BUS_IS_POWERED\t0\n');
    await pad.waitForFunction(() => window.__flypad.values.get('S|L:A32NX_ELEC_DC_2_BUS_IS_POWERED|bool') === 0, null, { timeout: 5000 });
    // setting changed in the cockpit reaches the tablet
    sim.stdin.write('event FBW_NXDATASTORE_UPDATE\t["EFB_BRIGHTNESS","42"]\n');
    await sleep(300);
    assert.equal(await pad.evaluate(() => window.GetStoredData('A32NX_EFB_BRIGHTNESS')), '42');
    assert.equal(await pad.evaluate(() => { Coherent.on('SendAirport', () => {}); return Coherent.call('LOAD_AIRPORT', 'A      EDDF'); }), true);
    await sleep(200);
    assert.equal(await pad.evaluate(() => Facilities.getMagVar(50.033, 8.57)), 3.2);
    assert.match(await pad.evaluate(() => Coherent.call('EVIL_CALL').catch((e) => e)), /not allowed/);

    // simulator restart
    sim.kill();
    await sleep(500);
    assert.match(await page.textContent('#note'), /Warte auf den Simulator/);
    startSim();
    await sleep(1200);
    assert.equal(await page.textContent('#note'), '');
    console.log('OK', { errors: errors.length, simMessages: simLog.length });
  } catch (e) {
    console.error([...new Set(pageErrors)].slice(0, 20).join('\n').slice(0, 4000));
    throw e;
  } finally {
    await browser.close();
    sim && sim.kill();
    server.kill();
    await sleep(200);
    execFileSync(bin, ['-package', pkg, '-uninstall'], { env });
    assert.equal(fs.readFileSync(script, 'utf8'), before[0], 'uninstall restores the file');
    assert.equal(fs.readFileSync(layout, 'utf8'), before[1], 'uninstall restores layout.json');
    fs.writeFileSync(path.join(shots, 'server.txt'), out);
  }
})().catch((e) => { console.error(e); process.exit(1); });
