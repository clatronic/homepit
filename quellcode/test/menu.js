// Checks that the menu is the same on the PC and on another device, and that only the PC gets what lets others in.
// Usage: PORT=8399 node menu.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
require('./de.js');
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8399);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const dir = path.join(shots, 'cfg/FlyPadRemote');
fs.mkdirSync(dir, { recursive: true });

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env: { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') }, stdio: 'ignore' });
  let browser;
  try {
    const here = `http://localhost:${port}`, there = `http://127.0.0.1:${port}`; // only localhost is the PC itself
    while (!fs.existsSync(path.join(dir, 'pin.txt')) || !await fetch(here).catch(() => null)) await sleep(200);
    const key = fs.readFileSync(path.join(dir, 'key.txt'), 'utf8').trim(), pin = fs.readFileSync(path.join(dir, 'pin.txt'), 'utf8').trim();
    browser = await chromium.launch();
    const seen = {};
    for (const [name, base] of [['pc', here], ['tablet', there]]) {
      const c = await browser.newContext({ viewport: { width: 1180, height: 820 } });
      await c.addInitScript(() => { for (const k of ['SpeechRecognition', 'webkitSpeechRecognition']) if (window[k]) window[k].available = async () => 'unavailable'; });
      const page = await c.newPage();
      const errors = [];
      page.on('pageerror', (e) => errors.push(e.message));
      await page.goto(`${base}/?k=${key}`);
      await page.waitForSelector('.tiles [data-view=set]');
      await page.screenshot({ path: path.join(shots, `${name}-menu.png`) });
      const address = await page.textContent('.link strong');
      assert.match(address, new RegExp(`^http://[\\d.]+:${port}$`), 'address with IP and port');
      const all = await page.content();
      assert.equal(all.replace(/\s/g, '').includes(pin), false, 'the PIN shows only when asked for');
      const tiles = await page.locator('.tiles button[data-view]').allTextContents();
      const bar = await page.locator('#groups button').evaluateAll((l) => l.map((b) => b.ariaLabel || b.textContent));
      await page.click('.tiles button[data-view=set]');
      const set = page.frameLocator('iframe[title=Einstellungen]');
      await set.locator('main').waitFor();
      const rows = await set.locator('main h2').allTextContents();
      const text = await set.locator('body').innerText();
      assert.match(text, /Adresse, PIN und QR-Code stehen am PC auf der Übersicht/);
      assert(!text.replace(/\s/g, '').includes(pin));
      await set.locator('[data-show=connect]').click(); // leads to the steps, with the PIN only on the PC
      const steps = (await page.locator('#connect').innerText()).replace(/\s/g, '');
      assert(steps.includes(address));
      assert.equal(steps.includes(pin), name === 'pc');
      assert.equal(await page.locator('#connect img').count(), name === 'pc' ? 1 : 0);
      await page.click('.tiles button[data-view=set]');
      await page.waitForSelector('iframe[title=Einstellungen]:not(.off)');
      assert.equal(await set.locator('[name=folder], [name=pin], [data-do=signout], #report').count(), name === 'pc' ? 4 : 0);
      await page.screenshot({ path: path.join(shots, `${name}-settings.png`) });
      seen[name] = { tiles, bar, rows: rows.filter((r) => !/Problem melden|Nur am PC/.test(r)), address };
      // a switch works on both
      const file = () => JSON.parse(fs.readFileSync(path.join(dir, 'settings.json'), 'utf8')).Headset || false;
      const before = fs.existsSync(path.join(dir, 'settings.json')) && file();
      await set.locator('[data-do=headset]').click();
      for (let i = 0; i < 30 && file() === before; i++) await sleep(100);
      assert.equal(file(), !before);
      const act = (what) => page.evaluate((v) => fetch('/setup/do', { method: 'POST', body: new URLSearchParams(v) }).then((r) => r.status), what);
      if (name === 'tablet') for (const v of [{ do: 'pin', pin: '111111' }, { do: 'signout' }, { do: 'folder', folder: '/tmp' }]) assert.equal(await act(v), 403, v.do);
      if (name === 'tablet') for (const p of ['/setup/report', '/setup/menu', '/setup/quit']) assert.notEqual((await page.request.get(base + p)).status(), 200, p);
      assert.deepEqual(errors, []);
      await page.close();
    }
    assert.deepEqual(seen.tablet, seen.pc, 'both menus are the same');
    // without the key nothing
    for (const p of ['/setup', '/setup/connect', '/setup/version']) assert.equal((await fetch(there + p)).status, 403, p);
    assert.equal((await fetch(`${there}/setup/do`, { method: 'POST', headers: { origin: there }, body: new URLSearchParams({ do: 'autostart', on: 1 }) })).status, 403);
    const menu = (headers) => fetch(`${here}/setup/menu`, { method: 'POST', headers, body: JSON.stringify({ View: 'win', On: { W: 1920, H: 1080, Scale: 1 } }) });
    assert.equal((await menu({})).status, 403);
    assert.equal((await menu({ 'X-FlyPad-Key': key, origin: here })).status, 403, 'not from a web page');
    assert.equal((await menu({ 'X-FlyPad-Key': key })).status, 200);
    console.log('menu OK', JSON.stringify(seen.pc.bar), seen.pc.rows.join(' | '));
  } finally {
    await browser?.close();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exitCode = 1; });
