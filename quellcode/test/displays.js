// End-to-end check of the cockpit displays, the warning line, the PIN and the MCDU.
// Usage: PORT=8391 node displays.js <flypad-remote binary> <aircraft package copy> <screenshot dir> [built SimBridge MCDU page]
const { spawn, execFileSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const http = require('http');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, shots, mcduPage] = process.argv.slice(2);
const port = Number(process.env.PORT || 8391);
const script = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
fs.mkdirSync(shots, { recursive: true });

// Stands in for SimBridge: hands out its MCDU page and passes messages between all connections, like the real one.
function simBridge() {
  const { WebSocketServer } = require(path.join(mcduPage, '../../node_modules/ws'));
  const types = { '.html': 'text/html', '.js': 'text/javascript', '.png': 'image/png', '.ttf': 'font/ttf' };
  const server = http.createServer((req, res) => {
    const name = req.url.split('?')[0].replace('/interfaces/mcdu', '') || '/';
    const file = path.join(mcduPage, name === '/' ? 'index.html' : name);
    if (!fs.existsSync(file)) return res.writeHead(404).end();
    res.writeHead(200, { 'content-type': types[path.extname(file)] || 'application/octet-stream' }).end(fs.readFileSync(file));
  });
  const keys = [];
  const wss = new WebSocketServer({ server, path: '/interfaces/v1/mcdu' });
  const empty = Array(12).fill(['', '', '']);
  wss.on('connection', (c) => c.on('message', (d) => {
    const text = d.toString();
    if (text.startsWith('event:')) keys.push(text);
    if (text === 'requestUpdate') {
      const left = { lines: [['', '', ''], ['<FMGC', '', ''], ...empty.slice(2)], scratchpad: '{white}SELECT DESIRED SYSTEM{end}', title: 'MCDU MENU', titleLeft: '', page: '', arrows: [false, false, false, false] };
      c.send(`update:${JSON.stringify({ left, right: left })}`);
    }
  }));
  return new Promise((r) => server.listen(8380, '127.0.0.1', () => r({ keys, close: () => { wss.clients.forEach((c) => c.terminate()); server.close(); } })));
}

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  server.stdout.on('data', (d) => (out += d));
  server.stderr.on('data', (d) => (out += d));
  await sleep(800);
  const simLog = [];
  const sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), script, path.join(__dirname, 'flight.js')]);
  sim.stdout.on('data', (d) => d.toString().trim().split('\n').forEach((l) => simLog.push(l)));
  sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
  const set = (name, value) => sim.stdin.write(`var ${name}\t${JSON.stringify(value)}\n`);
  const bridge = mcduPage && await simBridge();
  const browser = await chromium.launch();
  try {
    const base = `http://localhost:${port}`;
    const ctx = await browser.newContext({ viewport: { width: 1180, height: 820 }, hasTouch: true });
    const page = await ctx.newPage();
    page.setDefaultTimeout(8000);
    const crashes = [];
    page.on('pageerror', (e) => crashes.push(e.stack.slice(0, 400)));

    // PIN
    const pin = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/pin.txt'), 'utf8');
    assert.match(pin, /^\d{6}$/);
    assert.match(await (await fetch(`${base}/setup/connect`)).text(), new RegExp(pin));
    await page.goto(base);
    await page.screenshot({ path: path.join(shots, 'pin.png') });
    await page.fill('#pin', pin === '000000' ? '111111' : '000000');
    await page.click('button');
    assert.match(await page.textContent('.problem'), /stimmt nicht/);
    await page.fill('#pin', pin);
    await page.click('button');
    await page.waitForSelector('#bar button');

    // every display starts, shows a picture and never writes to the aircraft
    const view = async (label) => { await require('./bar.js')(page, label); };
    const frame = async (key) => (await page.waitForSelector(`iframe[data-view="${key}"]`, { state: 'attached' })).contentFrame();
    const content = { pfd1: 'NAV', nd1: 'TAS', ewd: '82', sd: 'ENGINE', isis: '1018', fcu: '' };
    const labels = { pfd1: 'PFD', nd1: 'ND', ewd: 'E/WD', sd: 'SD', isis: 'ISIS', fcu: 'FCU' };
    const box = {};
    for (const key of Object.keys(content)) {
      await view(labels[key]);
      const f = await frame(key);
      await f.waitForFunction(() => document.body && document.body.classList.contains('on'), null, { timeout: 12000 });
      await f.waitForFunction((t) => document.body.textContent.includes(t), content[key]);
      await sleep(300);
      box[key] = JSON.stringify(await page.locator(`iframe[data-view="${key}"]`).boundingBox());
      await page.screenshot({ path: path.join(shots, `${key}.png`) });
    }
    for (const key of ['nd1', 'ewd', 'sd']) assert.equal(box[key], box.pfd1, `${key} sits exactly where the PFD was`);

    // the pilot switches in the cockpit, the browser follows. Covered displays rest, so each one has to be in front.
    await view('ND');
    const nd = await frame('nd1');
    set('L:A32NX_EFIS_L_ND_RANGE', 3);
    await nd.waitForFunction(() => /(^|\D)60(\D|$)/.test([...document.querySelectorAll('text')].map((t) => t.textContent).join(' ')));
    const sd = await frame('sd');
    await view('SD');
    set('L:A32NX_ECAM_SD_CURRENT_PAGE_INDEX', 4);
    await sd.waitForFunction(() => /HYD/.test(document.body.textContent));
    set('L:A32NX_ECAM_SD_CURRENT_PAGE_INDEX', -1);
    await sd.waitForFunction(() => /ENGINE/.test(document.body.textContent));
    await view('ND');
    await sim.stdin.write('event OnInteractionEvent\t["",["A32NX_EFIS_L_CHRONO_PUSHED"]]\n');
    await nd.waitForFunction(() => document.querySelector('.chrono').getAttribute('visibility') !== 'hidden');
    set('L:A32NX_ELEC_AC_ESS_BUS_IS_POWERED', 0); // the ND goes dark with the one in the cockpit
    await nd.waitForFunction(() => document.querySelector('#ND_CONTENT > div').style.display === 'none');
    set('L:A32NX_ELEC_AC_ESS_BUS_IS_POWERED', 1);
    await nd.waitForFunction(() => document.querySelector('#ND_CONTENT > div').style.display === 'block');

    // warnings
    assert.equal(await page.textContent('#alert'), 'Keine Störungen');
    set('L:A32NX_ENGINE_STATE:1', 0);
    await page.waitForSelector('#alert.amber:has-text("TRIEBWERK 1 AUS"), #alert.red:has-text("TRIEBWERK 1 AUS")');
    set('L:A32NX_Ewd_LOWER_LEFT_LINE_1', 260001001);
    set('L:A32NX_Ewd_LOWER_LEFT_LINE_2', 260001008);
    set('L:A32NX_MASTER_WARNING', 1);
    await page.waitForSelector('#alert.red.new');
    assert.equal(await page.textContent('#alert'), 'TRIEBWERK 1 AUS  ·  ENG 1 FIRE');
    await view('Alle vier');
    await sleep(1500);
    await page.screenshot({ path: path.join(shots, 'all.png') });
    set('L:A32NX_ENGINE_STATE:1', 1);
    set('L:A32NX_Ewd_LOWER_LEFT_LINE_1', 0);
    set('L:A32NX_Ewd_LOWER_LEFT_LINE_2', 0);
    set('L:A32NX_MASTER_WARNING', 0);
    await page.waitForFunction(() => document.getElementById('alert').textContent === 'Keine Störungen');
    assert.deepEqual(simLog.filter((l) => /^\["(set|store|trigger|call)"/.test(l)), [], 'displays only watch');

    // MCDU
    if (bridge) {
      await view('MCDU');
      const mcdu = await frame('mcdu');
      await mcdu.waitForSelector('text=MCDU MENU');
      await sleep(500);
      await page.screenshot({ path: path.join(shots, 'mcdu.png') });
      await mcdu.locator('.button').first().click();
      await sleep(300);
      assert.equal(bridge.keys[0], 'event:left:L1');
      bridge.close();
      assert.match(await (await ctx.request.get(`${base}/interfaces/mcdu/`)).text(), /SimBridge läuft gerade nicht/);
    }

    // a second device joins late, phone in portrait
    const phone = await (await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true })).newPage();
    phone.on('pageerror', (e) => crashes.push(e.stack.slice(0, 400)));
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    await phone.goto(`${base}/?k=${key}#all`);
    await sleep(7000);
    await phone.screenshot({ path: path.join(shots, 'phone.png') });
    await phone.goto('about:blank');
    assert.deepEqual([...new Set(crashes)], [], 'no display crashes');

    // too many wrong PINs
    let last;
    for (let i = 0; i < 6; i++) last = await (await fetch(`${base}/pin`, { method: 'POST', headers: { origin: base, 'content-type': 'application/x-www-form-urlencoded' }, body: 'pin=12' })).text();
    assert.match(last, /Zu viele/);
    last = await (await fetch(`${base}/pin`, { method: 'POST', headers: { origin: base, 'content-type': 'application/x-www-form-urlencoded' }, body: `pin=${pin}` })).text();
    assert.match(last, /Zu viele/, 'even the right PIN has to wait');
    console.log('OK');
  } finally {
    await browser.close();
    if (bridge) bridge.close();
    sim.kill();
    server.kill();
    await sleep(200);
    execFileSync(bin, ['-package', pkg, '-uninstall'], { env });
    fs.writeFileSync(path.join(shots, 'server.txt'), out);
  }
})().catch((e) => { console.error(e); process.exit(1); });
