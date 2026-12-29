// Checks the overview: favourites, the check before the flight, setups under a name with tablets, the report and the news of a version.
// Usage: PORT=8399 node homepit.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
require('./de.js');
const { spawn, execFileSync } = require('child_process');
const assert = require('assert');
const crypto = require('crypto');
const fs = require('fs');
const http = require('http');
const path = require('path');
const { chromium } = require('playwright');
const open = require('./bar.js');
const [, pkg, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8399);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
fs.mkdirSync(shots, { recursive: true });
const dir = path.join(shots, 'cfg/FlyPadRemote');
fs.rmSync(dir, { recursive: true, force: true });
fs.mkdirSync(dir, { recursive: true });
fs.writeFileSync(path.join(pkg, 'manifest.json'), JSON.stringify({ package_version: '0.1.0' }));
const running = path.join(shots, 'running');
fs.rmSync(running, { force: true });
const base = `http://localhost:${port}`;

(async () => {
  // a pretend program for the monitors, and a pretend place for new versions
  let look = { Choice: { view: 1 }, Text: 'Nur die Landschaft, Platz Captain' };
  let monitors = 'ok';
  let todo = '';
  const KEY = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ';
  const frames = http.createServer((q, s) => {
    if (q.url === `/${KEY}/look` && q.method === 'POST') { let b = ''; q.on('data', (d) => { b += d; }).on('end', () => { look = JSON.parse(b); s.end('{}'); }); return; }
    if (q.url === `/${KEY}/look`) { s.end(JSON.stringify(look)); return; }
    if (q.url === `/${KEY}/bereit`) { s.end(JSON.stringify({ Monitors: monitors, Say: todo })); return; }
    s.setHeader('content-type', 'text/html');
    s.end('<!doctype html><body>Blick');
  });
  await new Promise((r) => frames.listen(0, '127.0.0.1', r));
  fs.writeFileSync(path.join(dir, 'cockpitfenster.url'), `http://127.0.0.1:${frames.address().port}/${KEY}/`);
  const installer = Buffer.from('MZ pretend');
  const place = '/repos/a/b/releases';
  const files = { [`${place}/download/v99.0/homepit-setup.exe`]: installer };
  const web = http.createServer((q, s) => { if (files[q.url]) s.end(files[q.url]); else { s.statusCode = 404; s.end(); } });
  await new Promise((r) => web.listen(0, '127.0.0.1', r));
  const at = `http://127.0.0.1:${web.address().port}${place}`;
  files[`${place}/latest`] = JSON.stringify({ tag_name: 'v99.0', body: '**Deutsch:** Neu\r\n- Die Karte zeigt jetzt auch Flüsse\r\n- Das Wetter lädt schneller', assets: [{ name: 'homepit-setup.exe', state: 'uploaded', size: installer.length, digest: `sha256:${crypto.createHash('sha256').update(installer).digest('hex')}`, browser_download_url: `${at}/download/v99.0/homepit-setup.exe` }] });
  const bin = path.join(shots, 'homepit');
  execFileSync('go', ['build', '-ldflags', `-X main.updateURL=${at}/latest`, '-o', bin, '.'], { cwd: path.join(__dirname, '..') });

  let out = '';
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env: { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg'), FLYPAD_SIM_RUNNING: running } });
  server.stdout.on('data', (d) => { out += d; });
  server.stderr.on('data', (d) => { out += d; });
  const keyFile = path.join(dir, 'key.txt');
  while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(200);
  const key = fs.readFileSync(keyFile, 'utf8').trim();
  const pin = fs.readFileSync(path.join(dir, 'pin.txt'), 'utf8').trim();
  let sim;
  const startSim = () => { sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js'), path.join(__dirname, 'flight.js')], { stdio: ['pipe', 'ignore', 'inherit'] }); };
  const browser = await chromium.launch();
  const errors = [];
  const device = async (viewport, view, pc) => {
    const c = await browser.newContext({ viewport, hasTouch: !pc, isMobile: !pc, deviceScaleFactor: 2, acceptDownloads: true, ...(pc ? {} : { userAgent: 'Mozilla/5.0 (Linux; Android 14) Mobile', screen: viewport }) });
    await c.addInitScript(() => { for (const k of ['SpeechRecognition', 'webkitSpeechRecognition']) if (window[k]) window[k].available = async () => 'unavailable'; });
    const p = await c.newPage();
    p.setDefaultTimeout(12000);
    p.on('pageerror', (e) => errors.push(e.stack));
    await p.goto(`${pc ? base : base.replace('localhost', '127.0.0.1')}/?k=${key}#${view}`);
    await p.waitForSelector('.tiles button', { state: 'attached' });
    return p;
  };
  const check = (p, id, text) => p.waitForFunction(([i, t]) => document.querySelector(`[data-check=${i}]`)?.textContent.includes(t), [id, text]);
  try {
    const pc = await device({ width: 1366, height: 900 }, 'home', true);
    await check(pc, 'Sim', 'Nicht gestartet');
    await check(pc, 'Monitors', 'Eingerichtet');
    await check(pc, 'Devices', 'Noch keins');
    await pc.click('[data-check=Devices]'); // the steps for another device, a second tap on the address closes them
    await pc.waitForSelector('#connect .pin');
    await pc.screenshot({ path: path.join(shots, 'pc-kalt.png') });
    await pc.click('.link');
    assert.equal(await pc.locator('#connect').count(), 0);
    fs.writeFileSync(running, '');
    await check(pc, 'Sim', 'Läuft');
    await check(pc, 'Plane', 'Lade einen Flug');
    monitors = 'missing';
    await check(pc, 'Monitors', 'Passen nicht mehr');
    monitors = 'ok';
    startSim();
    await check(pc, 'Plane', 'Verbunden');

    // favourites: first what is used most, then what is pinned. Each device has its own.
    const tab = await device({ width: 820, height: 1180 }, 'home');
    const phone = await device({ width: 390, height: 844 }, 'home');
    assert.equal(await tab.textContent('#stars'), '', 'no empty shelf');
    await phone.screenshot({ path: path.join(shots, 'handy.png') });
    for (const v of ['map', 'pfd', 'map']) { await tab.evaluate((x) => show(x), v); await tab.evaluate(() => show('home')); }
    assert.deepEqual(await tab.$$eval('#stars [data-view]', (l) => l.map((e) => e.dataset.view)), ['map']);
    await tab.click('[data-star=cop]');
    await tab.click('[data-star=pfd]');
    assert.deepEqual(await tab.$$eval('#stars [data-view]', (l) => l.map((e) => e.dataset.view)), ['cop', 'pfd']);
    await tab.click('#stars [data-star=cop]');
    await tab.reload();
    await tab.waitForSelector('#stars [data-view=pfd]');
    assert.equal(await tab.locator('#stars [data-view]').count(), 1);
    assert.equal(await phone.locator('#stars [data-view]').count(), 0);

    // two setups with different pages on the tablets
    await open(tab, 'PFD');
    await open(phone, 'Copilot');
    await sleep(500);
    const post = (p, body) => p.evaluate((b) => fetch('/start', { method: 'POST', body: JSON.stringify(b) }).then((r) => r.json()), body);
    await open(pc, 'Gespeichert');
    let prep = await (await pc.waitForSelector('iframe[data-view=start]')).contentFrame();
    await prep.waitForFunction(() => document.getElementById('nowText').textContent.includes('Handy: Copilot'));
    assert.match(await prep.textContent('#nowText'), /Tablet: Fluglage/);
    await prep.fill('#name', 'Zu zweit');
    await prep.click('#save');
    await prep.waitForFunction(() => document.querySelector('#list [aria-pressed=true]')?.textContent === 'Zu zweit');
    look = { Choice: { view: 3 }, Text: 'Cockpit, Platz Mitte' };
    await open(tab, 'Karte');
    await open(phone, 'Wetter');
    await sleep(500);
    await prep.fill('#name', 'Abends allein');
    await prep.click('#save');
    await prep.waitForFunction(() => document.querySelectorAll('#list > div').length === 2);
    await sleep(300);
    await pc.screenshot({ path: path.join(shots, 'pc-aufbau.png') });
    assert((await post(pc, { Do: 'save', Name: 'x'.repeat(41) })).Bad);

    await open(pc, 'Karte');
    // one tap on the overview brings the first one back everywhere
    await pc.evaluate(() => show('home'));
    await pc.click('#lineups button:text-is("Zu zweit")');
    await pc.waitForFunction(() => document.getElementById('lineups').textContent.includes('ist eingestellt'));
    assert.equal(look.Choice.view, 1);
    await tab.waitForFunction(() => location.hash === '#pfd');
    // with nothing to do for the simulator the big button must not wait for it
    await prep.waitForFunction(() => document.getElementById('goText').textContent.endsWith('anwenden'));
    await phone.waitForFunction(() => location.hash === '#cop');
    await pc.screenshot({ path: path.join(shots, 'pc.png') });
    // the device that asks goes last
    await tab.evaluate(() => show('home'));
    await tab.waitForSelector('#lineups button');
    await tab.screenshot({ path: path.join(shots, 'tablet.png'), fullPage: true });
    await tab.click('#lineups button:text-is("Abends allein")');
    await tab.waitForFunction(() => location.hash === '#map');
    await phone.waitForFunction(() => location.hash === '#wx');
    assert.equal(look.Choice.view, 3);

    // what is left to do comes from the program for the monitors
    [monitors, todo] = ['undone', 'Schieb das Hauptfenster auf Monitor 2.'];
    await pc.waitForFunction(() => /Noch nicht ganz.*Schieb das Hauptfenster auf Monitor 2\./s.test(document.getElementById('ready').textContent), null, { timeout: 20000 });
    todo = '';
    await pc.waitForFunction(() => document.getElementById('ready').textContent.includes('führt dich ein Assistent durch'), null, { timeout: 20000 });
    monitors = 'ok';

    // another language reaches the tablet that is open, once and not over and over
    const language = (v) => pc.evaluate((value) => fetch('/setup/do', { method: 'POST', body: new URLSearchParams({ do: 'lang', value }) }), v);
    let loads = 0;
    const count = () => { loads++; };
    tab.on('domcontentloaded', count);
    for (const [v, word] of [['fr', 'Aperçu'], ['de', 'Übersicht'], ['fr', 'Aperçu'], ['de', 'Übersicht']]) {
      await language(v);
      await tab.waitForFunction((w) => document.body?.textContent.includes(w) && document.documentElement.lang !== '', word);
      await pc.waitForFunction((w) => document.body?.textContent.includes(w), word);
    }
    await sleep(3000);
    tab.off('domcontentloaded', count);
    assert.equal(loads, 4);

    // two quick taps: the last one counts
    await tab.evaluate(() => show('home'));
    await tab.click('#lineups button:text-is("Zu zweit")');
    await sleep(400);
    await tab.click('#lineups button:text-is("Abends allein")');
    await tab.waitForFunction(() => document.getElementById('lineups').textContent.includes('„Abends allein“ ist eingestellt'));
    await sleep(500);

    // undo: the last tap, and a deleted setup
    await open(pc, 'Gespeichert');
    prep = await (await pc.waitForSelector('iframe[data-view=start]')).contentFrame();
    await prep.waitForFunction(() => document.querySelector('#list [aria-pressed=true]')?.textContent === 'Abends allein');
    await prep.click('#undo');
    await prep.waitForFunction(() => document.querySelector('#list [aria-pressed=true]')?.textContent === 'Zu zweit');
    await sleep(3000);
    assert.equal(await pc.evaluate(() => location.hash), '#start', 'the device that asks stays where it is');
    assert.equal(look.Choice.view, 1);
    await prep.click('[aria-label="Zu zweit löschen"]');
    await prep.waitForFunction(() => document.querySelectorAll('#list > div').length === 1);
    await prep.click('#undo');
    await prep.waitForFunction(() => document.querySelectorAll('#list > div').length === 2);
    assert(await prep.isHidden('#undo'));
    const p2 = await device({ width: 390, height: 844 }, 'start');
    const f2 = await (await p2.waitForSelector('iframe[data-view=start]')).contentFrame();
    await f2.waitForSelector('#list button');
    assert(await f2.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await f2.evaluate(() => scrollTo(0, 9999));
    await sleep(300);
    await p2.screenshot({ path: path.join(shots, 'handy-aufbau.png') });

    // a PC that falls silent without closing the connection, as after pulling the plug
    await open(p2, 'Fluglage');
    const state = () => p2.textContent('#note');
    for (let i = 0; i < 40 && await state(); i++) await sleep(250);
    assert.equal(await state(), '');
    server.kill('SIGSTOP');
    for (let i = 0; i < 100 && !/Keine Verbindung/.test(await state()); i++) await sleep(250);
    assert.match(await state(), /Keine Verbindung zum PC/);
    assert.equal(await p2.evaluate(() => getComputedStyle(document.querySelector('#stage iframe:not(.off)')).opacity), '0.3', 'an old picture must not look like a new one');
    await p2.screenshot({ path: path.join(shots, 'verbindung-weg.png') });
    await pc.evaluate(() => show('home'));
    await pc.waitForFunction(() => document.getElementById('ready').textContent.includes('Keine Verbindung zum PC'));
    assert(!(await pc.textContent('#ready')).includes('du kannst fliegen'));
    server.kill('SIGCONT');
    for (let i = 0; i < 100 && await state(); i++) await sleep(250);
    assert.equal(await state(), '');
    assert.equal(await p2.evaluate(() => getComputedStyle(document.querySelector('#stage iframe:not(.off)')).opacity), '1');

    // the report has nothing private in it, and only this PC gets it
    assert.notEqual((await fetch(`${base.replace('localhost', '127.0.0.1')}/setup/report`)).status, 200);
    const set = await device({ width: 1280, height: 950 }, 'home', true);
    await set.goto(`${base}/setup`);
    await set.click('#report');
    await set.waitForSelector('#paper[open]');
    const text = await set.textContent('#paper pre');
    for (const secret of [key, pin, KEY, 'Zu zweit', require('os').hostname()]) assert(!text.includes(secret), 'nothing private');
    assert.match(text, /A32NX version: +\d/);
    await set.screenshot({ path: path.join(shots, 'bericht.png') });
    const [file] = await Promise.all([set.waitForEvent('download'), set.click('[data-paper=save]')]);
    assert.equal(fs.readFileSync(await file.path(), 'utf8').replace(/\r\n/g, '\n'), text);

    // a newer version: it is only said, never while the simulator runs, and installed after a tap
    for (let i = 0; i < 60 && !(await set.locator('.update').count()); i++) await sleep(500);
    await set.screenshot({ path: path.join(shots, 'einstellungen.png'), fullPage: true });
    assert.match(await set.textContent('.update'), /Version 99.0 ist da.*Flüsse/s);
    assert(!out.includes('Frage:'), 'no question while the simulator runs');
    await set.click('[data-do=update]');
    await set.waitForFunction(() => document.getElementById('say').textContent.includes('Beende zuerst den Simulator'));
    assert(!out.includes('Installiere'));
    fs.rmSync(running);
    await set.click('[data-do=update]');
    await set.waitForFunction(() => document.getElementById('say').textContent.includes('startet gleich neu'));
    assert.match(out, /Installiere homepit-setup-99.0.exe/);
    await set.goto(`${base}/?k=${key}#home`);
    await set.waitForSelector('#home .update');
    assert.equal(await phone.locator('#home .update').count(), 1, 'every device tells about it');
    assert.deepEqual(errors, []);

    // a new PIN shows by itself, and a device that is signed out gets to the page for the PIN
    await pc.evaluate(() => fetch('/setup/do', { method: 'POST', body: new URLSearchParams({ do: 'pin', pin: '654 321' }) }));
    await pc.evaluate(() => show('home'));
    await pc.click('.link');
    await pc.waitForFunction(() => document.getElementById('connect').textContent.replace(/\s/g, '').includes('654321'));
    await p2.evaluate(() => show('home'));
    await pc.evaluate(() => fetch('/setup/do', { method: 'POST', body: new URLSearchParams({ do: 'signout' }) }));
    await p2.waitForFunction(() => document.querySelector('input[name=pin]'), null, { timeout: 20000 });
    await sleep(3000);
    assert.equal(await pc.evaluate(() => fetch('/_app/icon.png', { method: 'HEAD', cache: 'no-store' }).then((r) => r.status)), 200, 'this PC stays signed in');
    console.log('OK');
  } catch (e) {
    console.error(e, errors, out.slice(-1500));
    process.exitCode = 1;
  } finally {
    await browser.close();
    if (sim) sim.kill();
    server.kill();
    frames.close();
    web.close();
    process.exit();
  }
})();
