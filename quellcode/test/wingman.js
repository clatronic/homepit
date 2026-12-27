// The settings page connects Wingman AI, the PC speaks the calls, and the copilot page leaves them to it.
// Usage: node wingman.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
// If Wingman AI's configuration service runs on port 49111, the button is tried against it, otherwise the message is checked.
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
require('./de.js');
const FLOW = require('../web/copilot-flow.js');
const [bin, pkg, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const script = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js');
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
const port = Number(process.env.PORT || 8397);
const base = `http://localhost:${port}`;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const f32 = new Float32Array(1);
const u32 = new Uint32Array(f32.buffer);
const word = (x) => ((f32[0] = x), u32[0] + 3 * 2 ** 32);

fs.rmSync(env.XDG_CONFIG_HOME, { recursive: true, force: true }); // the last run has switched the calls off

(async () => {
  let log = '';
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env });
  server.stderr.on('data', (d) => (log += d));
  await sleep(700);
  const sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), script]);
  const simLog = [];
  sim.stdout.on('data', (d) => simLog.push(...d.toString().trim().split('\n')));
  const set = (values) => {
    for (const [k, x] of Object.entries(values)) sim.stdin.write(`var ${FLOW.vars[k][0]}\t${JSON.stringify(FLOW.arinc.includes(k) ? word(x) : x)}\n`);
  };
  const tool = async (name, args) => {
    const r = await fetch(`${base}/mcp`, { method: 'POST', body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }) });
    return (await r.json()).result.content[0].text;
  };
  const browser = await chromium.launch();
  try {
    set({ fwc: 1, gnd: 1, cas: 30, v1: 0, vr: 0, n1lim: 0, n11: 0, n12: 0, tla1: 0, tla2: 0, vs: 0, agl: 8, pa: 300, ba: 300, fcdc4: 0, qnhMode: 1, fcuAlt: 5000 });
    const page = await (await browser.newContext({ viewport: { width: 1180, height: 1500 }, deviceScaleFactor: 2 })).newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.stack));
    await page.goto(`${base}/setup`);
    await page.click('[data-do=hear]');
    await page.waitForSelector('#say:has-text("Rotate")');
    await sleep(2200);
    assert.match(log, /Ansage: v-one[\s\S]*Ansage: rotate/, 'the sample is spoken');

    const wingman = await fetch('http://127.0.0.1:49111/configs').then((r) => r.ok, () => false);
    await page.click('[data-do=wingman]');
    await page.waitForSelector(`#say:has-text("${wingman ? 'Verbunden mit' : 'Starte es zuerst'}")`, { timeout: 40000 });
    console.log('button:', await page.textContent('#say'));
    await tool('read_controls', { controls: ['gear'] });
    await fetch(`${base}/mcp`, { method: 'POST', body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18' } }) });
    await page.waitForSelector('small.on:has-text("Verbunden")', { timeout: 8000 });
    await page.screenshot({ path: path.join(shots, 'einrichtung.png'), fullPage: true });
    await page.locator('section', { hasText: 'Stimme und Sprachbefehle' }).screenshot({ path: path.join(shots, 'stimme.png') });
    await page.setViewportSize({ width: 390, height: 1500 });
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'fits a narrow window');
    await page.setViewportSize({ width: 1180, height: 1500 });

    // The aircraft itself gets the switches, through its own script.
    assert.match(await tool('set_controls', { changes: [{ control: 'autobrake', value: 'med' }, { control: 'wing_lights', value: 'on' }, { control: 'terrain_left', value: 'on' }] }), /terrain_left: now on/);
    assert.ok(simLog.includes('["set","L:A32NX_AUTOBRAKES_ARMED_MODE_SET","number",2]'), 'autobrake');
    assert.ok(simLog.includes('["call","TRIGGER_KEY_EVENT","WING_LIGHTS_SET",false,1,1,0]'), 'events with two values pass the list in agent.js');
    const denied = await fetch(`${base}/mcp`, { method: 'POST', headers: { Origin: 'http://evil.example' }, body: '{}' });
    assert.equal(denied.status, 403);

    // A takeoff with the copilot open: the PC speaks, the page does not.
    const takeoff = async () => {
      set({ fwc: 2, cas: 30, v1: 140, vr: 143 });
      await sleep(600);
      log = '';
      set({ fwc: 4 });
      for (let s = 90; s <= 150; s += 2) {
        set({ cas: s });
        await sleep(100);
      }
      await sleep(1200);
    };
    const ctx = await browser.newContext();
    await ctx.addInitScript(() => {
      window.spoken = [];
      const fake = { getVoices: () => [{ lang: 'en-GB', localService: true }], cancel() {}, speak(u) { if (u.text) window.spoken.push(u.text); setTimeout(() => u.onend && u.onend(), 60); } };
      // The recorded voice counts as spoken too.
      window.addEventListener('DOMContentLoaded', () => {
        const play = VOICE.play;
        VOICE.play = (text, ...rest) => { window.spoken.push(text); return play(text, ...rest); };
      });
      Object.defineProperty(window, 'speechSynthesis', { value: fake });
      Object.defineProperty(window, 'SpeechSynthesisUtterance', { value: class { constructor(text) { this.text = text; } } });
    });
    const cop = await ctx.newPage();
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    await cop.goto(`${base}/_app/copilot.html?k=${key}`);
    await cop.click('#tools [data-do=voice]');
    await sleep(500);
    await takeoff();
    const spoken = () => cop.evaluate(() => window.spoken.splice(0).filter((t) => /rotate|v one|hundred/i.test(t)));
    assert.deepEqual([...log.matchAll(/Ansage: (\S+)/g)].map((m) => m[1]), ['one-hundred', 'v-one', 'rotate'], 'the PC speaks each call once');
    assert.deepEqual(await spoken(), [], 'the page is silent for them');

    // Turned off on the PC, the page takes over.
    await page.uncheck('[data-do=callouts]');
    await page.waitForSelector('#say:has-text("Gespeichert")');
    await cop.reload();
    await cop.click('#tools [data-do=voice]');
    await sleep(2500);
    await takeoff();
    assert.equal(/Ansage/.test(log), false, 'the PC is silent');
    assert.equal((await spoken()).length, 3, 'the page speaks');
    assert.deepEqual(errors, []);
    console.log('ok');
  } finally {
    await browser.close();
    sim.kill();
    if (!process.env.KEEP) server.kill();
  }
  if (process.env.KEEP) process.exit();
})().catch((e) => { console.error(e); process.exit(1); });
