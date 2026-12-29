// Opens real browser windows on a pretend desktop with two monitors' worth of room and checks that they come back
// after a restart of the program and of the "PC", where they lay before.
// Needs Xvfb, openbox and xdotool. Usage: PORT=8398 node windows.js <flypad-remote binary> <aircraft package copy> <work dir>
const { spawn, execFileSync, execSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, dir] = process.argv.slice(2);
const port = Number(process.env.PORT || 8398);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
fs.rmSync(dir, { recursive: true, force: true });
fs.mkdirSync(dir, { recursive: true });
const env = { ...process.env, DISPLAY: ':77', XDG_CONFIG_HOME: path.join(dir, 'cfg'), XDG_CACHE_HOME: path.join(dir, 'cache') };
const chrome = path.join(dir, 'chrome.sh');
fs.writeFileSync(chrome, `#!/bin/sh\necho "$@" >> ${dir}/starts.txt\nexec ${chromium.executablePath()} --no-sandbox --disable-gpu "$@" >/dev/null 2>&1\n`, { mode: 0o755 });
const base = `http://localhost:${port}`;
const cfg = (f) => fs.readFileSync(path.join(dir, 'cfg/FlyPadRemote', f), 'utf8');
const saved = () => JSON.parse(cfg('settings.json')).Windows;
const x = (...a) => execFileSync('xdotool', a.map(String), { env }).toString().trim();
const find = () => { try { return x('search', '--onlyvisible', '--name', 'HomePit').split('\n').filter(Boolean); } catch { return []; } };
const place = (id) => { const g = x('getwindowgeometry', '--shell', id); return ['X', 'Y', 'WIDTH', 'HEIGHT'].map((k) => Number(g.match(new RegExp(`^${k}=(-?\\d+)`, 'm'))[1])); };
const near = (a, b, text) => a.forEach((v, i) => assert.ok(Math.abs(v - b[i]) <= 40, `${text}: ${a} instead of ${b}`));
const until = async (test, text, ms = 20000) => { for (let t = 0; t < ms; t += 250) { const r = await test(); if (r) return r; await sleep(250); } throw new Error(text); };
const post = async (values, headers = {}) => { const r = await fetch(`${base}/setup/do`, { method: 'POST', headers: { origin: base, ...headers }, body: new URLSearchParams(values) }); return [r.status, await r.text()]; };
const start = async (...more) => { const p = spawn(bin, ['-package', pkg, '-port', port, '-autostart', '-browser', chrome, ...more], { env, stdio: ['ignore', 'inherit', 'inherit'] }); await until(() => fetch(`${base}/setup/version`).then((r) => r.ok, () => false), 'the program runs'); return p; };
const killBrowsers = () => { try { execSync(`pkill -f -- '--user-data-dir=${dir}'`); } catch { /* none */ } };

(async () => {
  const desktop = [spawn('Xvfb', [':77', '-screen', '0', '3000x1100x24'], { stdio: 'ignore' })];
  await sleep(1000);
  desktop.push(spawn('openbox', [], { env, stdio: 'ignore' }));
  await sleep(700);
  let server = await start();
  const browser = await chromium.launch();
  try {
    // Only the settings page on this PC may change anything.
    assert.equal((await post({ do: 'add', view: 'ovh' }, { origin: 'http://evil.example' }))[0], 403);
    assert.equal((await fetch(`${base}/setup/do`, { method: 'POST' })).status, 403);
    assert.equal((await fetch(`${base}/setup/quit`, { method: 'POST' })).status, 403);
    assert.equal((await fetch(`http://127.0.0.1:${port}/setup/version`)).status, 403, 'other host names do not count');
    assert.equal((await post({ do: 'add', view: 'nonsense' }))[0], 400);

    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(5000);
    page.on('dialog', (d) => d.accept());
    await page.goto(`${base}/setup`);
    await page.selectOption('.add select', 'ovh');
    await page.click('button:text-is("Fenster hinzufügen")');
    const a = (await until(() => find().length === 1 && find(), 'the window opens'))[0];
    await until(() => saved()[0]?.W > 0, 'the place is known without moving it');
    x('windowactivate', '--sync', a); x('windowsize', a, 900, 700); x('windowmove', a, 1900, 150);
    await until(() => Math.abs(saved()[0].X - 1900) < 40 && Math.abs(saved()[0].W - 900) < 40, 'the new place is noted');
    const placeA = place(a);
    await page.selectOption('.add select', 'pfd');
    await page.click('button:text-is("Fenster hinzufügen")');
    const b = (await until(() => find().length === 2 && find(), 'the second window opens')).find((w) => w !== a);
    await sleep(2500);
    x('windowactivate', '--sync', b); x('windowsize', b, 500, 520); x('windowmove', b, 100, 60);
    await until(() => Math.abs(saved()[1].X - 100) < 40 && Math.abs(saved()[1].W - 500) < 40, 'the second place is noted');
    const placeB = place(b);
    await until(() => page.locator('.win b:has-text("offen")').count().then((n) => n === 2), 'both are shown as open');
    await page.screenshot({ path: path.join(dir, 'settings.png'), fullPage: true });
    execFileSync('import', ['-window', 'root', path.join(dir, 'desktop.png')], { env });

    // The program alone starts again: the windows stay and nothing opens twice.
    server.kill('SIGKILL');
    await sleep(3000);
    server = await start();
    await sleep(6000);
    assert.equal(find().length, 2, 'the windows stay');
    assert.equal(fs.readFileSync(path.join(dir, 'starts.txt'), 'utf8').trim().split('\n').length, 2, 'nothing was opened again');

    // The whole PC starts again.
    server.kill('SIGKILL'); killBrowsers(); await sleep(1500);
    execSync(`rm -f ${dir}/cache/FlyPadRemote/Fenster/*/Singleton*`); // Windows deletes its lock by itself
    assert.equal(find().length, 0);
    server = await start();
    await until(() => find().length === 2, 'both windows come back');
    await sleep(4000);
    const places = find().map(place).sort((p, q) => p[0] - q[0]);
    near(places[0], placeB, 'PFD'); near(places[1], placeA, 'Overhead');
    execFileSync('import', ['-window', 'root', path.join(dir, 'desktop-again.png')], { env });

    // Full screen from the settings page: the new window replaces the old one.
    await page.reload();
    await until(() => page.locator('.win b:has-text("offen")').count().then((n) => n === 2), 'open again');
    await page.locator('.win').first().getByLabel('Vollbild').check();
    await until(() => find().map(place).some((p) => p[2] === 3000 && p[3] === 1100), 'full screen');
    await until(() => find().length === 2, 'the old window closed itself');
    assert.equal(saved()[0].Full, true);

    // The bar can be switched on, and the window tells what is shown.
    await page.locator('.win').nth(1).getByLabel('Leiste').check();
    await until(() => saved()[1].View === 'pfd', 'with bar');
    await sleep(4000);
    assert.equal(find().length, 2);

    // Signing out: other devices need the PIN, the windows on the PC go on.
    const other = await browser.newContext();
    const tablet = await other.newPage();
    await tablet.goto(`${base}/?k=${cfg('key.txt')}#ewd`);
    await sleep(3000);
    await page.fill('#pin', '12345'); await page.click('button:text-is("Ändern")');
    await until(() => page.textContent('#say').then((t) => /sechs Ziffern/.test(t)), 'a short PIN is refused');
    await page.fill('#pin', '246810'); await page.click('button:text-is("Ändern")');
    await until(() => cfg('pin.txt').trim() === '246810', 'the new PIN is saved');
    await page.click('button:text-is("Alle abmelden")');
    await tablet.waitForSelector('#pin', { timeout: 15000 });
    await tablet.fill('#pin', '246810'); await tablet.click('button');
    await tablet.waitForSelector('#bar button', { timeout: 10000 });
    await sleep(5000);
    assert.equal(find().length, 2, 'the windows on the PC are back');
    await until(() => page.locator('.win b:has-text("offen")').count().then((n) => n === 2), 'they work with the new key');

    // Restart: the device that signed in stays signed in.
    server.kill('SIGKILL'); await sleep(1000); server = await start();
    await tablet.goto(base);
    await tablet.waitForSelector('#bar button', { timeout: 10000 });
    await until(() => page.locator('.win b:has-text("offen")').count().then((n) => n === 2), 'the windows report to the new start');

    // Folder, autostart and removing a window.
    await page.click('.more summary');
    await page.fill('#folder', '/nowhere'); await page.click('button:text-is("Übernehmen")');
    await until(() => page.textContent('#say').then((t) => /kein FlyByWire/.test(t)), 'a wrong folder is refused');
    await page.fill('#folder', pkg); await page.click('button:text-is("Übernehmen")');
    await until(() => JSON.parse(cfg('settings.json')).Folder === path.resolve(pkg), 'the folder is saved');
    await page.getByLabel('Verknüpfung auf dem Desktop').check();
    await page.waitForTimeout(700);
    assert(fs.existsSync(path.join(dir, 'cfg/FlyPadRemote/desktop')), 'desktop');
    await page.getByLabel('Mit Windows starten').check();
    await until(() => fs.existsSync(path.join(dir, 'cfg/FlyPadRemote/autostart')), 'autostart on');
    await page.locator('.win').first().getByText('Entfernen').click();
    await until(() => find().length === 1, 'the removed window closes');
    assert.equal(saved().length, 1);
    await page.getByLabel('Fenster beim Start öffnen').uncheck();
    await until(() => JSON.parse(cfg('settings.json')).Manual, 'windows on request only');

    // A second start does not disturb the first, and -quit ends it.
    execFileSync(bin, ['-package', pkg, '-port', port, '-no-browser'], { env, timeout: 5000 });
    assert.ok((await fetch(`${base}/setup/version`)).ok);
    execFileSync(bin, ['-port', port, '-quit'], { env, timeout: 5000 });
    await until(() => server.exitCode !== null, 'it ends');
    assert.equal(server.exitCode, 0);
    // Without an aircraft the program still runs and says so.
    server = spawn(bin, ['-port', port, '-autostart'], { env: { ...env, XDG_CONFIG_HOME: path.join(dir, 'cfg2') }, stdio: 'ignore' });
    await sleep(1000);
    assert.match(await (await fetch(`${base}/setup`)).text(), /nicht gefunden/);
    console.log('OK');
  } finally {
    await browser.close();
    server.kill('SIGKILL'); killBrowsers();
    desktop.forEach((p) => p.kill());
  }
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
