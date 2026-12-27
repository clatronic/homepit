// Checks the management of the monitors with five of them: PC program + browser, with made-up monitors.
// Usage: PORT=8397 node five.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, dir] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8397);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const home = path.join(dir, 'five');
fs.rmSync(home, { recursive: true, force: true });
const cfg = path.join(home, 'Microsoft Flight Simulator/UserCfg.opt');
fs.mkdirSync(path.dirname(cfg), { recursive: true });
fs.writeFileSync(cfg, '{Video\r\n\tMonitor 0\r\n\tWindowed 1\r\n\tPosX 0\r\n\tPosY 0\r\n}\r\n');
const displays = [0, -1920, 1920, -3840, 3840].map((X, i) => ({ Name: `\\\\.\\DISPLAY${i + 1}`, X, Y: 0, W: 1920, H: 1080, Inch: 27, Main: !i }));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(home, 'cfg'), APPDATA: home, LOCALAPPDATA: home, FLYPAD_DISPLAYS: JSON.stringify(displays), FLYPAD_SIM_RUNNING: path.join(home, 'running') };

(async () => {
  const server = spawn(bin, ['-no-browser', '-port', port], { env, stdio: 'ignore' });
  const base = `http://localhost:${port}`;
  const keyFile = path.join(home, 'cfg/FlyPadRemote/key.txt');
  const browser = await chromium.launch();
  try {
    while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(100);
    const key = fs.readFileSync(keyFile, 'utf8').trim();
    const errors = [];
    for (const [name, viewport] of [['pc', { width: 1180, height: 820 }], ['handy', { width: 390, height: 844 }]]) {
      const shell = await (await browser.newContext({ viewport, deviceScaleFactor: 2 })).newPage();
      shell.setDefaultTimeout(9000);
      shell.on('pageerror', (e) => errors.push(e.stack));
      await shell.goto(`${base}/?k=${key}#cam`);
      const page = await (await shell.waitForSelector('iframe[data-view="cam"]')).contentFrame();
      await page.waitForFunction(() => document.getElementById('manage')?.onclick);
      await page.click('#manage');
      await page.waitForSelector('#plan circle');
      if (name === 'pc') {
        const card = (title) => page.locator('.spot:visible', { has: page.locator(`h2:text-is("${title}")`) });
        assert.equal(await page.locator('.spot:visible').count(), 5, 'two more places, because there are monitors for them');
        assert.equal(await card('Ganz links').locator('input:visible').count(), 0, 'nothing to say about a monitor that is not there');
        await page.click('#setups button:nth-child(2)'); await sleep(400);
        for (const [title, i] of [['Links', 1], ['Mitte', 0], ['Rechts', 2], ['Ganz links', 3], ['Ganz rechts', 4]]) {
          await card(title).locator('select').first().selectOption(displays[i].Name);
          await sleep(400);
        }
        assert.equal(await card('Ganz links').locator('input').first().inputValue(), '27');
        await page.click('#apply');
        await page.waitForFunction(() => document.getElementById('say').textContent.includes('Fertig'));
        assert.equal((fs.readFileSync(cfg, 'utf8').match(/CameraDegRotationAdd/g) || []).length, 4);
        assert.match(await page.textContent('#numbers'), /Winkel ganz links[\d,]+° eingestellt/);
        // the preview's own arithmetic is the same as the PC's
        const far = () => page.evaluate(() => [...document.querySelectorAll('#plan .soft')].map((e) => e.textContent).join());
        await page.evaluate(() => { const e = document.getElementById('closer'); e.value = 40; e.dispatchEvent(new Event('input')); });
        const quick = await far();
        await page.evaluate(() => document.getElementById('closer').dispatchEvent(new Event('change'))); await sleep(500);
        assert.equal(await far(), quick);
        assert.equal(quick.split(',').length, 8, quick);
        // two take each other's place, then the outermost goes
        await card('Links').locator('select').first().selectOption(displays[3].Name); await sleep(400);
        assert.equal(await card('Ganz links').locator('select').first().inputValue(), displays[1].Name);
        await page.click('#plain-zoom'); await sleep(400);
      }
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'fits');
      await page.locator('.desk').screenshot({ path: path.join(dir, `fuenf-plan-${name}.png`) });
      await page.locator('.look').first().screenshot({ path: path.join(dir, `fuenf-vorschau-${name}.png`) });
      await page.locator('#spots').screenshot({ path: path.join(dir, `fuenf-plaetze-${name}.png`) });
      if (name === 'handy') {
        await page.locator('.spot:visible').last().locator('select').first().selectOption('-'); await sleep(400);
        assert.equal((await page.textContent('#plan')).match(/°/g).length, 3);
      }
    }
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
