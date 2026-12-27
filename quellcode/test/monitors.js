// Checks the management of the monitors on the view page: PC program + browser, with made-up monitors and simulator settings.
// Usage: PORT=8397 node monitors.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, dir] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8397);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const home = path.join(dir, 'monitors');
fs.rmSync(home, { recursive: true, force: true });
const pkg = path.join(home, 'package');
const host = 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js';
const camera = 'SimObjects/AirPlanes/FlyByWire_A320_NEO/cameras.cfg';
const files = { [host]: '// original\n', [host.replace('ExtrasHost/index.js', 'EFB/efb.js')]: '// original\n', [camera]: '[CAMERADEFINITION.0]\nSubCategory = "Instrument"\n' };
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
  { Name: '\\\\.\\DISPLAY3', X: 3440, Y: 0, W: 1920, H: 1080 },
];
const env = { ...process.env, XDG_CONFIG_HOME: path.join(home, 'cfg'), APPDATA: home, LOCALAPPDATA: home, FLYPAD_DISPLAYS: JSON.stringify(displays), FLYPAD_SIM_RUNNING: running };

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  const base = `http://localhost:${port}`;
  const keyFile = path.join(home, 'cfg/FlyPadRemote/key.txt');
  const browser = await chromium.launch();
  try {
    while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(100);
    const key = fs.readFileSync(keyFile, 'utf8').trim();
    assert.equal((await fetch(`${base}/monitors`)).status, 403, 'only for devices with the PIN');
    assert.equal((await fetch(`${base}/monitors`, { method: 'POST', body: '{"Do":"remove"}', headers: { Cookie: `flypad=${key}`, Origin: 'http://example.com' } })).status, 403, 'not for other web pages');
    const errors = [];
    const start = async (viewport) => {
      const page = await (await browser.newContext({ viewport, deviceScaleFactor: 2 })).newPage();
      page.setDefaultTimeout(9000);
      page.on('pageerror', (e) => errors.push(e.stack));
      page.on('dialog', (d) => d.accept());
      await page.goto(`${base}/?k=${key}#cam`);
      const frame = await (await page.waitForSelector('iframe[data-view="cam"]')).contentFrame();
      await frame.waitForFunction(() => document.getElementById('manage')?.onclick);
      await frame.click('#manage');
      await frame.waitForSelector('#plan circle');
      return [page, frame];
    };
    const [shell, page] = await start({ width: 1180, height: 820 });
    const has = (id, t, p = page) => p.waitForFunction(([i, x]) => document.getElementById(i).textContent.includes(x), [id, t]);
    const saved = () => JSON.parse(fs.readFileSync(path.join(home, 'cfg/FlyPadRemote/settings.json'))).Monitors;
    const spot = (n, sel) => page.locator('.spot:visible').nth(n).locator(sel);
    const settled = () => page.waitForTimeout(400);

    // The usual desk is the first setup: 34 inches and two of 24
    assert.deepEqual(await page.$$eval('#setups button', (l) => l.map((b) => b.textContent)), ['34 Zoll und zwei 24er', 'Drei gleiche']);
    await has('plan', '−67,8°');
    await has('ready', 'für „Links“ und „Mitte“ und „Rechts“');
    assert(await page.isDisabled('#apply'));
    assert(await page.isDisabled('#show'));
    await has('where-show', 'für „Links“ und „Mitte“ und „Rechts“');
    await spot(0, 'select').first().selectOption(displays[1].Name); await settled();
    await spot(1, 'select').first().selectOption(displays[0].Name); await settled();
    // chosen twice: the two change places
    await spot(2, 'select').first().selectOption(displays[1].Name); await settled();
    assert.equal(await spot(0, 'select').first().inputValue(), '-');
    await spot(0, 'select').first().selectOption(displays[2].Name); await settled();
    await spot(0, 'select').first().selectOption(displays[1].Name); await settled();
    assert.equal(await spot(2, 'select').first().inputValue(), displays[2].Name);
    await has('ready', 'legt die Fenster');
    await shell.screenshot({ path: path.join(dir, 'monitore.png') });

    // the preview: the view that suits the setup, then others
    await page.waitForFunction(() => document.getElementById('preview').dataset.view === 'free');
    assert.equal(await page.isVisible('#chair'), false);
    const cabin = () => page.evaluate(() => { // how much of the picture is grey
      const gl = document.getElementById('preview').getContext('webgl2');
      const { drawingBufferWidth: w, drawingBufferHeight: h } = gl;
      const p = new Uint8Array(w * h * 4); gl.readPixels(0, 0, w, h, gl.RGBA, gl.UNSIGNED_BYTE, p);
      return new Set(p.filter((_, i) => i % 4 === 0)).size > 20 ? p.reduce((n, v, i) => n + (i % 4 === 3 && v === 255), 0) / w / h : 0;
    });
    const share = await cabin();
    assert(share > 0.75 && share < 1, `three pictures with gaps: ${share}`);
    const shot = (name) => page.locator('.look').first().screenshot({ path: path.join(dir, `vorschau-${name}.png`) });
    await shot('frei');
    await page.click('#look button[value=glass]');
    await page.waitForFunction(() => document.getElementById('preview').dataset.view === 'glass'); await shot('scheibe');
    await page.click('#look button[value=cockpit]');
    await page.waitForFunction(() => document.getElementById('preview').dataset.view === 'cockpit'); await shot('cockpit');
    await page.click('#chair button:nth-child(2)');
    await page.waitForFunction(() => document.getElementById('preview').dataset.view === 'cockpitmid'); await shot('cockpit-mitte');
    assert(await page.isEnabled('#show'));

    // the simulator would overwrite the file while it runs
    fs.writeFileSync(running, '');
    await has('ready', 'Der Simulator läuft gerade');
    assert(await page.isDisabled('#show'));
    fs.rmSync(running);
    await page.waitForFunction(() => document.getElementById('apply').textContent === 'Im Simulator einrichten');
    await page.click('#apply');
    await has('say', 'Fertig');
    let now = fs.readFileSync(cfg, 'utf8');
    assert.match(now, /WindowCustom0\.PosX -1920\r\n[^}]*WindowCustom0\.CameraDegRotationAdd 0\.000000 -67\.8/);
    assert.match(now, /WindowCustom1\.PosX 3440\r\n[^}]*WindowCustom1\.CameraDegRotationAdd 0\.000000 67\.8/);
    await has('ready', '„Mehrere Monitore“ und „Captain“, dann „Draußen ganz frei“');
    await page.evaluate(() => scrollTo(0, 9999));
    await shell.screenshot({ path: path.join(dir, 'monitore-unten.png') });
    // the simulator shows left on the right monitor: the numbers change places, and back again
    const monitor = (n) => (fs.readFileSync(cfg, 'utf8').match(new RegExp(`WindowCustom${n}\\.Monitor (\\d)`)) || ['', ''])[1]; // empty while it is being written
    assert.equal(monitor(0) + monitor(1), '12');
    for (const want of ['21', '12']) {
      await page.click('#swap');
      for (let i = 0; monitor(0) + monitor(1) !== want; i++) { assert(i < 50, 'not swapped'); await sleep(100); }
      await page.waitForFunction(() => !document.getElementById('swap').disabled);
    }
    now = fs.readFileSync(cfg, 'utf8');

    // the page says what holds in the simulator
    const inSim = (v) => page.evaluate((x) => { window.flypadView = () => x; dispatchEvent(new Event('resize')); }, v);
    await has('numbers', '67,8° eingestellt'); await has('numbers', 'UserCfg.opt');
    assert(!await page.isVisible('#keep'));
    await inSim({ view: 'free-multi', zoom: 50, lens: 0.257 });
    await has('verdict', 'passen zusammen');
    await inSim({ view: 'freemid-multi', zoom: 0, lens: 0.257 }); // zoomed out all the way
    await has('numbers', '54° hoch'); await has('numbers', '92,8° passen');
    await has('verdict', 'Zoom im Simulator wurde verstellt');
    await page.locator('#facts').screenshot({ path: path.join(dir, 'im-simulator.png') });
    await page.click('#keep'); await settled();
    assert.equal(saved().Setups[0].Closer, -57);
    await has('plan', '92,8°'); await has('verdict', 'noch den alten Aufbau');
    await page.click('#plain-zoom'); await settled();
    await inSim({});
    // the simulator writes an angle of its own
    const before = fs.readFileSync(cfg, 'utf8');
    fs.writeFileSync(cfg, before.replace('67.800000', '106.000000'));
    await has('verdict', 'geändert');
    fs.writeFileSync(cfg, before);

    // the zoom: the preview follows while the slider moves, all monitors together
    const pixels = () => page.evaluate(() => document.getElementById('preview').toDataURL().length);
    const wide = await pixels();
    await page.evaluate(() => { const e = document.getElementById('closer'); e.value = 50; e.dispatchEvent(new Event('input')); });
    await has('closer-text', '50 % näher heran');
    assert.match(await page.textContent('#plan'), /−37,3°/, 'at once, without the PC');
    assert.notEqual(await pixels(), wide);
    await settled();
    assert.equal(saved().Setups[0].Closer, 50, 'the monitors follow while it moves');
    await page.evaluate(() => document.getElementById('closer').dispatchEvent(new Event('change'))); await settled();
    await has('plan', '37,3°');
    await shot('zoom');
    await page.click('#real-zoom'); await settled();
    assert.equal(saved().Setups[0].Closer, 27);
    await page.evaluate(() => { const e = document.getElementById('closer'); e.value = 50; e.dispatchEvent(new Event('change')); }); await settled();

    // noted while the simulator runs, done when it has ended
    fs.writeFileSync(running, '');
    await page.waitForFunction(() => document.getElementById('apply').textContent === 'Nach dem Beenden einrichten');
    await page.click('#apply'); await has('ready', 'Vorgemerkt');
    await page.click('#apply'); await has('ready', 'Merk den Aufbau vor');
    await page.click('#apply'); await has('ready', 'Vorgemerkt');
    assert.equal(fs.readFileSync(cfg, 'utf8'), before);
    fs.rmSync(running);
    await page.waitForFunction(() => document.getElementById('ready').textContent.startsWith('Dieser Aufbau ist eingerichtet'), null, { timeout: 15000 });
    now = fs.readFileSync(cfg, 'utf8');
    assert.match(now, /WindowCustom0\.CameraDegRotationAdd 0\.000000 -37\.3/);
    assert.match(now, /WindowCustom1\.CameraDegRotationAdd 0\.000000 37\.3/);
    assert.match(fs.readFileSync(path.join(pkg, camera), 'utf8'), /InitialZoom = 0\.132/);
    await page.click('#plain-zoom'); await settled();
    await has('plan', '−67,8°');

    // other sizes, a wrong number, two monitors, the whole cockpit
    await page.fill('#distance', '5'); await page.press('#distance', 'Enter');
    await has('say', 'zwischen 30 und 300');
    assert.equal(await page.inputValue('#distance'), '70');
    await page.click('#wider button:nth-child(2)');
    await page.waitForFunction(() => /−82,4°/.test(document.getElementById('plan').textContent));
    await page.waitForFunction(() => document.getElementById('preview').dataset.view === 'glassmid'); await shot('frontscheibe');
    await shell.screenshot({ path: path.join(dir, 'monitore-seite.png') });
    await page.click('#count button:nth-child(2)'); await settled();
    assert.equal(await page.isVisible('#where'), true);
    assert.equal(await page.locator('.spot:visible').count(), 2);
    await page.waitForFunction(() => document.getElementById('apply').textContent === 'Im Simulator einrichten');

    // a further setup of one's own, saved on the PC
    await page.click('#new'); await settled();
    await page.fill('#name', 'Wohnzimmer'); await page.press('#name', 'Tab'); await settled();
    assert.deepEqual(saved().Setups.map((s) => s.Name), ['34 Zoll und zwei 24er', 'Drei gleiche', 'Wohnzimmer']);
    assert.equal(saved().Active, 2);
    await page.click('#delete'); await settled();
    assert.equal(saved().Setups.length, 2);

    await page.click('#remove');
    await has('say', 'wieder wie vorher');
    assert.equal(fs.readFileSync(cfg, 'utf8'), original);
    await page.click('#back');
    assert(await page.isVisible('#ahead'));

    const [phone, small] = await start({ width: 390, height: 844 });
    await small.click('#count button:nth-child(3)'); await small.waitForTimeout(400);
    assert(await small.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'fits a phone');
    await phone.screenshot({ path: path.join(dir, 'monitore-handy.png') });
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
