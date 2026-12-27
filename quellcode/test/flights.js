// End-to-end check of the real flights page with pretend services.
// Usage: PORT=8394 node flights.js <source folder> <screenshot dir>
const { spawn, execFileSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const http = require('http');
const path = require('path');
const { chromium } = require('playwright');
const [src, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8394);
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
fs.rmSync(shots, { recursive: true, force: true });
fs.mkdirSync(shots, { recursive: true });

// A package with just the files the program extends
const pkg = path.join(shots, 'pkg');
const files = ['html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js', 'html_ui/Pages/VCockpit/Instruments/A32NX/EFB/efb.js'];
for (const f of files) {
  fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
  fs.writeFileSync(path.join(pkg, f), '//\n');
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: files.map((f) => ({ path: f, size: 3, date: 1 })) }));

const now = Math.floor(Date.now() / 1000);
const calls = [];
let mode = 'ok';
const stamp = (t) => ({ utc: new Date(t * 1000).toISOString().slice(0, 16).replace('T', ' ') + 'Z', local: '' });
const services = http.createServer((req, res) => {
  const u = new URL(req.url, 'http://x');
  let body = '';
  req.on('data', (d) => (body += d)).on('end', () => {
    calls.push({ path: u.pathname, q: Object.fromEntries(u.searchParams), auth: req.headers.authorization, key: req.headers['x-rapidapi-key'], body });
    const json = (v, code = 200) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(v)); };
    if (u.pathname === '/token') return body.includes('client_secret=richtig') ? json({ access_token: 'T1', expires_in: 1800 }) : json({ error: 'invalid_client' }, 401);
    if (mode === 'limit') { res.writeHead(429, { 'x-rate-limit-retry-after-seconds': '600' }); return res.end(); }
    if (u.pathname === '/flights/arrival') {
      const t = Number(u.searchParams.get('begin')) + 36000;
      if (u.searchParams.get('airport') === 'EDLW') { res.writeHead(404); return res.end(); }
      return json([
        { icao24: '3c65c1', firstSeen: t - 7000, lastSeen: t, estDepartureAirport: 'LEBL', estArrivalAirport: 'EDDF', callsign: 'DLH4AB  ' },
        { icao24: '3c65c2', firstSeen: t - 3600, lastSeen: t + 900, estDepartureAirport: null, estArrivalAirport: 'EDDF', callsign: 'DLH9XY  ' },
        { icao24: 'abcdef', firstSeen: t - 30000, lastSeen: t + 1200, estDepartureAirport: 'KJFK', estArrivalAirport: 'EDDF', callsign: 'DLH401  ' },
      ]);
    }
    if (u.pathname === '/tracks/all') {
      const t = Number(u.searchParams.get('time')) - 3500;
      const path = [];
      for (let i = 0; i <= 50; i++) path.push([t + i * 140, 41.3 + 8.7 * i / 50 + Math.sin(i / 8) * 0.4, 2.08 + 6.48 * i / 50, Math.min(i * 1100, 11277, (50 - i) * 900), 20, false]);
      return json({ icao24: '3c65c1', callsign: 'DLH4AB', startTime: t, endTime: t + 7000, path });
    }
    if (u.pathname === '/flights/airports/icao/EDDF') {
      const flight = (o) => ({ status: 'Expected', codeshareStatus: 'IsOperator', isCargo: false, ...o });
      return json({
        arrivals: [flight({ number: 'EW 9500', callSign: 'EWG9500', airline: { name: 'Eurowings', icao: 'EWG' }, aircraft: { model: 'Airbus A320', reg: 'D-AEWA' }, departure: { airport: { icao: 'LIRF', iata: 'FCO', name: 'Rome' }, scheduledTime: stamp(now - 7200), quality: ['Basic'] }, arrival: { scheduledTime: stamp(now), quality: ['Basic'] } })],
        departures: [
          flight({ number: 'LH 1132', callSign: 'DLH5KC', airline: { name: 'Lufthansa', icao: 'DLH' }, aircraft: { model: 'Airbus A320 NEO', reg: 'D-AINZ' }, departure: { scheduledTime: stamp(now + 3600), revisedTime: stamp(now + 4200), gate: 'A22', runway: '18', quality: ['Live'] }, arrival: { airport: { icao: 'LEBL', iata: 'BCN', name: 'Barcelona' }, scheduledTime: stamp(now + 11000), quality: ['Basic'] } }),
          flight({ number: 'LH 400', status: 'Canceled', airline: { name: 'Lufthansa' }, aircraft: { model: 'Boeing 747-8' }, departure: { scheduledTime: stamp(now + 100), quality: [] }, arrival: { airport: { icao: 'KJFK', iata: 'JFK', name: 'New York' }, quality: [] } }),
        ],
      });
    }
    json({}, 500);
  });
});

(async () => {
  await new Promise((r) => services.listen(0, '127.0.0.1', r));
  const at = `http://127.0.0.1:${services.address().port}`;
  const bin = path.join(shots, 'app');
  execFileSync('go', ['build', '-ldflags', `-X main.openSkyURL=${at} -X main.openSkyAuthURL=${at}/token -X main.aeroDataBoxURL=${at}`, '-o', bin, '.'], { cwd: src, stdio: 'inherit' });
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  await sleep(1000);
  const browser = await chromium.launch();
  const errors = [];
  try {
    const base = `http://localhost:${port}`;
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8').trim();
    const cookie = { cookie: `flypad=${key}` };
    assert.equal((await fetch(`${base}/flights/config`)).status, 403, 'no key, no access');
    assert.equal((await fetch(`${base}/flights/config`, { method: 'POST', headers: { ...cookie, origin: 'http://evil.example' }, body: '{"aerodatabox":"x"}' })).status, 403, 'other pages cannot change the keys');
    const find = async (q) => (await (await fetch(`${base}/flights/airports?q=${encodeURIComponent(q)}`, { headers: cookie })).json()).map((a) => a.icao);
    for (const [q, icao] of [['fra', 'EDDF'], ['EDDF', 'EDDF'], ['Frankfurt', 'EDDF'], ['münchen', 'EDDM'], ['Köln', 'EDDK'], ['Rome', 'LIRF'], ['Palma', 'LEPA'], ['Zürich', 'LSZH'], ['Istanbul', 'LTFM'], ['Mailand', 'LIMC'], ['Brüssel', 'EBBR'], ['Wien', 'LOWW'], ['xyzzy', undefined]]) assert.equal((await find(q))[0], icao, q);

    const ctx = await browser.newContext({ viewport: { width: 1180, height: 820 }, hasTouch: true, deviceScaleFactor: 2 });
    const shell = await ctx.newPage();
    shell.setDefaultTimeout(6000);
    ctx.on('weberror', (e) => errors.push(String(e.error().stack)));
    await shell.goto(`${base}/?k=${key}#real`);
    const page = await (await shell.waitForSelector('iframe[src="/_app/flights.html"]')).contentFrame();
    const text = (s) => page.textContent(s);
    const waitText = (s, t) => page.waitForFunction(([s, t]) => document.querySelector(s).textContent.includes(t), [s, t]);

    // yesterday, without any account
    await page.fill('#airport', 'frankf');
    await page.tap('#matches button:has-text("EDDF")');
    await page.waitForSelector('#flights button');
    assert.match(await text('#hint'), /2 von 3 Ankünften/);
    const first = calls.find((c) => c.path === '/flights/arrival');
    assert.equal(first.auth, undefined);
    assert(first.q.end - first.q.begin < 90001 && first.q.end < now, 'one finished day');
    assert.match(await text('#flights'), /Barcelona.*DLH4AB, Lufthansa.*A320neo.*D-AINA/);
    await shell.screenshot({ path: path.join(shots, 'liste.png') });
    await page.selectOption('#types', 'all');
    assert.equal(await page.locator('#flights button').count(), 3);
    await page.fill('#filter', 'new york');
    assert.equal(await page.locator('#flights button').count(), 1);
    await page.fill('#filter', '');

    // a flight without origin cannot be planned
    await page.tap('#flights button:has-text("DLH9XY")');
    assert.match(await text('#steps'), /fehlt der Start/);
    await page.tap('#back');

    await page.tap('#flights button:has-text("Barcelona")');
    await waitText('#facts', 'Größte Höhe');
    assert.match(await text('#title'), /Barcelona nach Frankfurt/);
    let q = Object.fromEntries(new URL(await page.getAttribute('.go.main', 'href')).searchParams);
    const dep = new Date((Number(first.q.begin) + 29000) * 1000);
    assert.deepEqual(q, { airline: 'DLH', fltnum: '4AB', callsign: 'DLH4AB', type: 'A20N', orig: 'LEBL', dest: 'EDDF', deph: String(dep.getUTCHours()), depm: String(dep.getUTCMinutes()), fl: '37000', navlog: '1' });
    assert(await page.isDisabled('#clock'), 'no simulator, no clock');

    // the simulator appears
    const got = [];
    const sim = new WebSocket(`ws://localhost:${port}/agent`);
    sim.onmessage = (m) => got.push(JSON.parse(m.data));
    await new Promise((r, j) => { sim.onopen = r; sim.onerror = j; });
    sim.send(JSON.stringify({ t: 'hello', version: 1 }));
    sim.send(JSON.stringify({ t: 'store', all: {} }));
    await page.waitForSelector('#clock:enabled');
    await page.tap('#clock');
    await sleep(300);
    const set = new Date(dep - 1800000);
    assert.deepEqual(got.filter((m) => m.t === 'set').map((m) => [m.n, m.v]), [['K:ZULU_HOURS_SET', set.getUTCHours()], ['K:ZULU_MINUTES_SET', set.getUTCMinutes()]]);
    await shell.screenshot({ path: path.join(shots, 'flug.png') });
    await page.tap('#back');

    // no flights, quota used up
    await page.fill('#airport', 'EDLW');
    await page.press('#airport', 'Enter');
    await waitText('#hint', 'keine Flüge von hier');
    mode = 'limit';
    await page.fill('#airport', 'EDDM');
    await page.press('#airport', 'Enter');
    await waitText('#hint', 'in etwa 11 Minuten');
    mode = 'ok';

    // today needs a key, which never comes back out
    await page.tap('#recent button:has-text("Frankfurt")');
    await page.tap('#days button:has-text("Heute")');
    await waitText('#hint', 'AeroDataBox');
    await page.fill('[name=aerodatabox]', 'GEHEIM');
    await page.tap('#aerodatabox button');
    await page.waitForSelector('#flights button:has-text("Rome")');
    assert.equal(calls.at(-1).key, 'GEHEIM');
    assert(!(await (await fetch(`${base}/flights/config`, { headers: cookie })).text()).includes('GEHEIM'));
    assert.equal(fs.statSync(path.join(shots, 'cfg/FlyPadRemote/flights.json')).mode & 0o777, 0o600);
    const before = calls.length;
    await page.tap('[data-dir=departure]');
    assert.equal(calls.length, before, 'both directions come with one request');
    assert.equal(await page.locator('#flights button').count(), 2);
    assert.match(await text('#flights'), /Gestrichen/);
    await page.tap('#flights button:has-text("Barcelona")');
    q = Object.fromEntries(new URL(await page.getAttribute('.go.main', 'href')).searchParams);
    assert.equal(q.fltnum, '1132');
    assert.equal(q.airline, 'DLH');
    assert.match(q.date, /^\d\d[A-Z]{3}\d\d$/);
    assert.match(await text('#steps'), /Gate A22/);
    await page.tap('#back');

    // OpenSky account: refused, then accepted
    for (const [secret, answer] of [['falsch', 'lehnt die Zugangsdaten ab'], ['richtig', '']]) {
      await page.tap('#days button:has-text("Vorgestern")');
      await page.fill('[name=openskyId]', 'pilot');
      await page.fill('[name=openskySecret]', secret);
      await page.tap('#opensky button');
      if (answer) await waitText('#hint', answer);
    }
    await page.tap('[data-dir=arrival]');
    await page.waitForSelector('#flights button');
    assert.equal(calls.filter((c) => c.path === '/flights/arrival').at(-1).auth, 'Bearer T1');

    const phone = await ctx.newPage();
    await phone.setViewportSize({ width: 390, height: 844 });
    await phone.goto(`${base}/_app/flights.html`);
    await phone.tap('#recent button:has-text("Frankfurt")');
    await phone.tap('#days button:has-text("Gestern")');
    await phone.waitForSelector('#flights button');
    assert(await phone.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing sticks out on a phone');
    await phone.screenshot({ path: path.join(shots, 'handy-liste.png') });
    await phone.tap('#flights button:has-text("Barcelona")');
    await phone.waitForSelector('#map svg');
    assert(await phone.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing sticks out on a phone');
    await phone.screenshot({ path: path.join(shots, 'handy-flug.png'), fullPage: true });
    assert.deepEqual(errors, []);
    sim.close();
    console.log('OK');
  } finally {
    await browser.close();
    server.kill();
    services.close();
  }
})().catch((e) => { console.error(e); process.exit(1); });
