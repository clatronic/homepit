// End-to-end check of the weather page: PC program + pretend simulator + browser.
// Usage: PORT=8397 node weather.js <flypad-remote binary> <scratch dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, dir] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8397);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const pkg = path.join(dir, 'package');
const host = 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js';
const files = [host, host.replace('ExtrasHost/index.js', 'EFB/efb.js')];
for (const f of files) {
  fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
  fs.writeFileSync(path.join(pkg, f), '// original\n');
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: files.map((f) => ({ path: f, size: 12, date: 1 })) }));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(dir, 'cfg') };
const near = (a, b, what, by = 0.02) => assert(Math.abs(a - b) <= by * Math.max(1, Math.abs(b)), `${what}: ${a} instead of ${b}`);

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  let sim;
  let log = [];
  const start = async (...modes) => {
    if (sim) { sim.kill(); await sleep(300); }
    log = [];
    sim = spawn('node', [path.join(__dirname, 'weather-sim.js'), path.join(pkg, host), ...modes]);
    sim.stdout.on('data', (d) => { buffer += d; const lines = buffer.split('\n'); buffer = lines.pop(); log.push(...lines.map((l) => JSON.parse(l))); });
    sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
  };
  let buffer = '';
  const temps = () => log.filter((l) => l[0] === 'temp').map((l) => l[1]);
  const browser = await chromium.launch();
  try {
    await sleep(700);
    const key = fs.readFileSync(path.join(dir, 'cfg/FlyPadRemote/key.txt'), 'utf8').trim();
    const errors = [];
    const open = async (options, scale = 2) => {
      const page = await (await browser.newContext({ deviceScaleFactor: scale, hasTouch: true, ...options })).newPage();
      page.setDefaultTimeout(9000);
      page.on('pageerror', (e) => errors.push(e.stack));
      await page.goto(`http://localhost:${port}/?k=${key}#wx`);
      return [page, await (await page.waitForSelector('iframe[data-view="wx"]')).contentFrame()];
    };
    const [shell, page] = await open({ viewport: { width: 1180, height: 820 } });
    await page.waitForSelector('text=Warte auf den Simulator');
    assert(await page.isDisabled('#go'));
    await start();
    const hint = (t) => page.waitForFunction((x) => document.getElementById('hint').textContent.includes(x), t);
    const card = (id) => page.tap(`[data-id="${id}"]`);
    const count = async () => { log = log.filter((l) => l[0] !== 'count'); sim.stdin.write('["count"]\n'); await sleep(150); return log.find((l) => l[0] === 'count')[1]; };
    await page.waitForFunction(() => document.getElementById('nowWind').textContent.includes('40 kt'));
    assert(await page.isDisabled('#go'), 'nothing chosen yet');

    // rain that only the rate knows about, as measured in the real simulator
    const falling = async (state, rate, temp, text) => {
      for (const v of [['AMBIENT PRECIP STATE', state], ['AMBIENT PRECIP RATE', rate], ['AMBIENT TEMPERATURE', temp]]) sim.stdin.write(`${JSON.stringify(v)}\n`);
      await page.waitForFunction((t) => document.getElementById('nowRain').textContent === t, text);
    };
    await falling(2, 2.41, 9, 'Regen');
    await falling(2, 2.41, -4, 'Schnee');
    await falling(4, 0, 9, 'Regen');
    await falling(8, 1, 1, 'Schnee');
    await falling(2, 0, 9, 'keiner');

    // the time of day: Frankfurt at the end of June, two hours ahead of UTC
    for (const v of [['E:ZULU TIME', 45000], ['E:LOCAL TIME', 52200], ['E:ZULU DAY OF YEAR', 172], ['PLANE LATITUDE', 50.03], ['PLANE LONGITUDE', 8.57]]) sim.stdin.write(`${JSON.stringify(v)}\n`);
    await page.waitForFunction(() => document.getElementById('nowTime').textContent === '14:30 am Flugzeug, 12:30 UTC');
    const shown = await page.$$eval('#hours small', (l) => l.map((e) => { const [h, m] = e.textContent.split(':').map(Number); return h * 60 + m; }));
    [5 * 60 + 45, 13 * 60 + 28, 21 * 60 + 8, 21 * 60 + 58, 60 + 28].forEach((m, i) => assert(Math.abs(shown[i] - m) <= 6, `sun ${i}: ${shown[i]} instead of ${m}`)); // sunrise 5:15, sunset 21:38
    const sets = () => log.filter((l) => l[0] === 'set' && l[1].startsWith('K:ZULU')).map((l) => l[2]);
    await page.tap('#hours button:nth-child(2)');
    await page.waitForSelector('text=Stelle die Uhr');
    for (let i = 0; sets().length < 2 && i < 40; i++) await sleep(50);
    assert.equal(sets()[0] * 60 + sets()[1], shown[1] - 120);
    sim.stdin.write(`${JSON.stringify(['E:ZULU TIME', (shown[1] - 120) * 60 + 3])}\n${JSON.stringify(['E:LOCAL TIME', shown[1] * 60 + 3])}\n`);
    await page.waitForSelector('text=Die Uhr steht jetzt auf 13:');
    await page.fill('#exact', '01:05'); // the day before in UTC
    await page.tap('#setTime');
    for (let i = 0; sets().length < 4 && i < 40; i++) await sleep(50);
    assert.deepEqual(sets().slice(2), [23, 5]);
    await page.waitForSelector('text=hat die Uhrzeit nicht angenommen');

    // from live weather: a preset takes over first, then our values, on the ground at once
    await card('rain');
    await shell.screenshot({ path: path.join(dir, 'wetter.png') });
    await page.tap('#go');
    await hint('Zuletzt eingestellt: Regentag, normal');
    assert.deepEqual(log.filter((l) => l[0] === 'choose'), [['choose', 1]]);
    assert.equal(temps().length, 1);
    let p = temps()[0];
    near(p.oSettings.dvMSLGLTemperature.value, 11, 'temperature');
    near(p.oSettings.dvMSLPressure.value, 1004, 'the air pressure stays');
    near(p.oSettings.dvPrecipitation.value, 3, 'rain');
    near(p.tCloudLayers[0].dvAltitudeBot.value, 549 + 580, 'cloud base above the airport');
    assert.equal(p.oSettings.bIsAltitudeAMGL, false);
    near(p.tCloudLayers[0].dvCoverageRatio.value, 95, 'cover in percent');
    assert.equal(p.tCloudLayers[1].dvCoverageRatio.value, 0);
    near(p.tWindLayers[0].dvSpeed.value, 13, 'surface wind');
    near(p.tWindLayers[0].dvAngleRad.value, 70 * Math.PI / 180, 'wind from ahead');
    near(p.tWindLayers[0].gustWaveData.dvSpeedMultiplier.value, 20 / 13, 'gusts');
    near(p.tWindLayers[2].dvSpeed.value, 50, 'wind aloft');
    assert.equal(p.tWindLayers[2].gustWaveData.dvSpeedMultiplier.value, 1, 'no gusts aloft');
    assert.equal(await count(), 0, 'the interface is released again');

    // stronger and from the side, no second change of preset
    await card('cross');
    await page.tap('#level button:text("Kräftig")');
    assert.match(await page.textContent('#detail'), /Wind 160° mit 24 kt, Böen 32 · 24 kt Seitenwind von rechts/);
    await page.tap('#from button:text("von links")');
    await page.tap('#less');
    assert.match(await page.textContent('#detail'), /Wind 330°/);
    await page.tap('#go');
    await hint('Zuletzt eingestellt: Seitenwind üben, kräftig');
    p = temps()[1];
    near(p.tWindLayers[0].dvAngleRad.value, 330 * Math.PI / 180, 'wind from the left');
    assert.equal(p.oSettings.dvPrecipitation.value, 0, 'the rain ends');
    assert.equal(log.filter((l) => l[0] === 'choose').length, 1);

    // another device sees it, a phone has room for everything
    const [phone, small] = await open({ viewport: { width: 390, height: 760 }, isMobile: true });
    await small.waitForSelector('text=Zuletzt eingestellt: Seitenwind üben, kräftig');
    await small.tap('[data-id="fog"]');
    assert(await small.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing sticks out');
    await phone.screenshot({ path: path.join(dir, 'wetter-handy.png') });
    await phone.close();

    // all presets in all strengths stay within what the pilot was promised
    for (const level of ['Leicht', 'Normal', 'Kräftig']) {
      await page.tap(`#level button:text("${level}")`);
      if (level !== 'Normal') await shell.screenshot({ path: path.join(dir, `wetter-${level}.png`) });
      for (const id of await page.$$eval('.card', (c) => c.map((b) => b.dataset.id))) {
        const before = temps().length;
        await card(id);
        await page.tap('#go');
        for (let i = 0; temps().length === before && i < 60; i++) await sleep(25);
        await hint(`, ${level.toLowerCase()}`);
        await page.waitForFunction(() => !document.getElementById('go').disabled);
        assert(!/undefined|NaN|null/.test(JSON.stringify(temps().at(-1)) + await page.textContent('#detail')), id);
      }
    }
    await page.tap('#live');
    await hint('Zuletzt eingestellt: Live-Wetter');
    assert.deepEqual(log.filter((l) => l[0] === 'choose').at(-1), ['choose', 0]);

    // US units, in flight: the wind changes step by step
    await start('us', 'air');
    await page.waitForFunction(() => !document.getElementById('live').disabled);
    await page.tap('#level button:text("Normal")');
    await card('snow');
    await page.tap('#go');
    await hint('über eine Minute');
    await hint('Zuletzt eingestellt: Schneefall');
    assert.equal(temps().length, 12);
    const speeds = temps().map((t) => t.tWindLayers[0].dvSpeed.value);
    assert(speeds.every((v, i) => !i || v < speeds[i - 1]) && speeds[0] > 36, `no jump: ${speeds}`);
    p = temps()[11];
    near(p.oSettings.dvMSLGLTemperature.value, 26.6, 'Fahrenheit');
    near(p.oSettings.dvMSLPressure.value, 29.65, 'inHg');
    near(p.oSettings.dvSnowCover.value, 1.97, 'inches');
    near(p.tCloudLayers[0].dvAltitudeBot.value, 1500 + 580 * 3.28084, 'feet');

    // honest about failures
    for (const [mode, text] of [['refuse', 'nicht angenommen'], ['stubborn', 'Live-Wetter ließ sich nicht abschalten'], ['silent', 'antwortet nicht']]) {
      await start(mode);
      await page.waitForFunction(() => !document.getElementById('go').disabled);
      await page.tap('#go');
      await hint(text);
    }
    await shell.screenshot({ path: path.join(dir, 'fehler.png') });
    const [land, lp] = await open({ viewport: { width: 844, height: 390 }, isMobile: true });
    await lp.waitForSelector('.card');
    await sleep(400);
    await land.screenshot({ path: path.join(dir, 'wetter-quer.png') });
    assert.deepEqual(errors, []);
    console.log('weather: ok');
  } finally {
    await browser.close();
    if (sim) sim.kill();
    server.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
