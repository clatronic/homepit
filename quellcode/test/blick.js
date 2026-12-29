// The bar of HomePit and the page behind "Blick": four views share one page of Cockpitfenster, each side follows the other.
// Usage: PORT=8399 node blick.js <flypad-remote binary> <aircraft package copy> <screenshot dir>     Cockpitfenster is a pretend one with the real pages.
require('./de.js');
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const http = require('http');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8399);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const dir = path.join(shots, 'cfg/FlyPadRemote');
fs.rmSync(dir, { recursive: true, force: true });
fs.mkdirSync(dir, { recursive: true });
const from = path.join(__dirname, '../cockpitfenster');
const { state, m: desk } = JSON.parse(fs.readFileSync(path.join(__dirname, 'blick.json')));
const KEY = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ';
let slow = 0;

(async () => {
  const frames = http.createServer(async (q, s) => {
    const name = q.url.split('?')[0].slice(KEY.length + 2);
    const file = { '': 'page', aufbau: 'setup', beamer: 'beamer', planer: 'planer' }[name];
    if (file) {
      await sleep(slow);
      s.setHeader('content-type', 'text/html; charset=utf-8');
      s.end(fs.readFileSync(path.join(from, `${file}.html`), 'utf8').replace('/* sprache */', () => `const LANG = "de", WORDS = {};\n${fs.readFileSync(path.join(from, 'sprache.js'), 'utf8')}`));
      return;
    }
    s.setHeader('content-type', 'application/json');
    s.end(JSON.stringify(name === 'state' ? state : name === 'monitore' ? desk : name === 'bereit' ? { Monitors: 'ok' } : {}));
  });
  await new Promise((r) => frames.listen(0, '127.0.0.1', r));
  fs.writeFileSync(path.join(dir, 'cockpitfenster.url'), `http://127.0.0.1:${frames.address().port}/${KEY}/`);
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env: { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') }, stdio: 'ignore' });
  let browser;
  try {
    const base = `http://localhost:${port}`;
    while (!fs.existsSync(path.join(dir, 'key.txt')) || !await fetch(base).catch(() => null)) await sleep(200);
    const key = fs.readFileSync(path.join(dir, 'key.txt'), 'utf8').trim();
    browser = await chromium.launch();
    const errors = [];
    const start = async (hash) => {
      const c = await browser.newContext({ viewport: { width: 1180, height: 820 } });
      const p = await c.newPage();
      p.setDefaultTimeout(8000);
      p.on('pageerror', (e) => errors.push(e.message));
      await p.goto(`${base}/?k=${key}#${hash}`);
      await p.waitForSelector('.tiles button', { state: 'attached' });
      return p;
    };
    const inner = (p) => p.frames().find((f) => /\/fenster\//.test(f.url()));
    // what the bar marks, and which part and which page the frame shows
    const at = async (p, view, part, url = '') => {
      const now = async () => {
        const f = inner(p);
        return JSON.stringify([await p.evaluate(() => location.hash.slice(1)), await p.getAttribute('#views [aria-pressed=true]', 'data-view'), f && await f.evaluate(() => (document.getElementById('tabs') && document.querySelector('#look') ? ['look', 'sheet', 'track', 'desk', 'help'].filter((i) => !document.getElementById(i).hidden).join() : 'page')).catch(() => ''), f && new URL(f.url()).pathname.slice(9)]);
      };
      const want = JSON.stringify([view, view, part, url]);
      for (let i = 0; i < 60 && await now() !== want; i++) await sleep(100);
      assert.equal(await now(), want);
    };
    const p = await start('home');
    await p.click('.tiles [data-view=fx]');
    await at(p, 'fx', 'sheet');
    assert(await inner(p).evaluate(() => document.getElementById('tabs').offsetHeight === 0), 'no second bar inside');
    for (const [v, part] of [['track', 'track'], ['win', 'look'], ['fx', 'sheet']]) { await p.click(`#views [data-view=${v}]`); await at(p, v, part); }
    await p.screenshot({ path: path.join(shots, 'effekte.png') });
    await p.evaluate(() => show('desk'));
    await at(p, 'desk', 'desk');
    // the assistant stays where it is while another view is shown, and when the window changes its size
    await inner(p).click('#setup');
    await at(p, 'desk', 'page', 'aufbau');
    await p.evaluate(() => show('home'));
    await p.evaluate(() => show('desk'));
    await p.setViewportSize({ width: 900, height: 800 });
    await sleep(500);
    await at(p, 'desk', 'page', 'aufbau');
    await p.evaluate(() => show('win'));
    await at(p, 'win', 'look');
    // the long help leads on into the parts
    await p.click('#what');
    await p.click('#help .plain');
    await at(p, 'win', 'help');
    await inner(p).evaluate(() => [...document.querySelectorAll('#help button.plain')].find((b) => /Monitore einrichten/.test(b.textContent)).click());
    await at(p, 'desk', /./ && await inner(p).evaluate(() => (document.querySelector('#look') ? 'desk' : 'page')), new URL(inner(p).url()).pathname.slice(9));
    // a second tap on "Monitore" leads out of the assistant again
    await p.evaluate(() => show('desk'));
    await at(p, 'desk', 'desk');
    await inner(p).click('#beam');
    await at(p, 'desk', 'page', 'beamer');
    await p.click('#views [data-view=desk]');
    await at(p, 'desk', 'desk');
    // every help leads to the keys, also before the page behind it has loaded; an area nobody has opened shows what is in it
    for (const x of [p, await start('home')]) {
      await x.evaluate(() => show('home'));
      await x.click('#what');
      await x.click('#help .plain');
      await at(x, 'win', 'help');
      await inner(x).waitForFunction(() => document.getElementById('allKeys').open);
    }
    const w = await start('home');
    await w.click('#groups button:has(span:text-is("Einrichten"))');
    assert(await w.evaluate(() => !document.getElementById('home').hidden && !!document.querySelector('#views [data-view=set]') && !document.querySelector('iframe')));
    await w.screenshot({ path: path.join(shots, 'bereich.png') });
    // several taps while the page still loads
    slow = 700;
    const q = await start('home');
    await q.evaluate(() => { show('win'); show('fx'); show('track'); });
    await at(q, 'track', 'track');
    // the keys are asked for while the page behind them still loads
    const late = await start('home');
    await late.evaluate(() => { show('fx'); toggleHelp(true); [...document.querySelectorAll('#help .plain')].pop().click(); });
    await at(late, 'fx', 'help');
    assert(await inner(late).evaluate(() => document.getElementById('allKeys').open));
    // the menu opens where it was asked to, however often it was opened before
    const often = await start('home');
    for (const n of [1, 2, 3, 4]) { await often.goto(`${base}/?menu=${n}#desk`); await often.waitForSelector('.tiles button', { state: 'attached' }); }
    assert.equal(await often.evaluate(() => view), 'desk');
    // the menu over the simulator opens the assistant at once
    const r = await start('win-aufbau');
    await at(r, 'desk', 'page', 'aufbau');
    const t = await start('connect');
    await t.waitForSelector('#connect .pin');
    // a window on the PC may show each of them
    for (const v of ['fx', 'track', 'desk']) assert.equal(await p.evaluate((x) => fetch('/setup/do', { method: 'POST', body: new URLSearchParams({ do: 'add', view: x }) }).then((a) => a.status), v) < 500, true);
    assert.deepEqual(errors, []);
    console.log('blick OK');
  } catch (e) {
    console.error(e);
    process.exitCode = 1;
  } finally {
    await browser?.close();
    server.kill();
    frames.close();
  }
})();
