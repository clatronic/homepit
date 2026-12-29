// Opens every page in every language: no German is left, nothing is cut off in the bar, and the choice of the language works.
// Usage: PORT=8399 node sprachen.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8399);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const base = `http://localhost:${port}`;
const only = process.env.LANGS ? process.env.LANGS.split(',') : ['en', 'fr', 'es', 'pt', 'it', 'ru', 'zh', 'ja'];
const all = JSON.parse(fs.readFileSync(path.join(__dirname, '../sprache/alle.txt')));
fs.mkdirSync(path.join(shots, 'cfg/FlyPadRemote'), { recursive: true });
fs.writeFileSync(path.join(shots, 'cfg/FlyPadRemote/cockpitfenster.url'), 'http://127.0.0.1:9/ABCDEFGHIJKLMNOP/'); // it is not running

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env: { ...process.env, FLYPAD_LANG: 'pl-PL', XDG_CONFIG_HOME: path.join(shots, 'cfg') }, stdio: 'ignore' });
  const keyFile = path.join(shots, 'cfg/FlyPadRemote/key.txt');
  while (!fs.existsSync(keyFile) || !await fetch(base).catch(() => null)) await sleep(200);
  const key = fs.readFileSync(keyFile, 'utf8').trim();
  const sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js'), path.join(__dirname, 'flight.js')], { stdio: ['pipe', 'ignore', 'inherit'] });
  const browser = await chromium.launch();
  const bad = [];
  try {
    const context = async (viewport, extra) => {
      const c = await browser.newContext({ viewport, ...extra });
      await c.addInitScript(() => { for (const k of ['SpeechRecognition', 'webkitSpeechRecognition']) if (window[k]) window[k].available = async () => 'unavailable'; });
      await c.addInitScript(() => { window.confirm = () => true; });
      return c;
    };
    const pc = await (await context({ width: 1366, height: 900 })).newPage();
    await pc.goto(`${base}/?k=${key}#home`);
    await pc.waitForSelector('.tiles button');
    await pc.waitForSelector('#ready:not([hidden]) .checks', { state: 'attached' });
    assert.match(await pc.textContent('#ready'), /Is everything ready|All ready/, 'a Windows in another language gets English');
    for (const l of only) {
      const words = JSON.parse(fs.readFileSync(path.join(__dirname, `../sprache/${l}.json`)));
      const german = new Set(all.filter((k) => k !== 'Overhead' && words[k] !== k && /[a-zäöü]{3}/.test(k)));
      const patterns = all.filter((k) => /\{\d\}/.test(k) && k.replace(/\{\d\}/g, '').length > 14 && words[k] !== k).map((k) => new RegExp(`^${k.replace(/[.*+?^${}()|[\]\\]/g, (c) => (c === '{' || c === '}' ? c : `\\${c}`)).replace(/\{\d\}/g, '.*')}$`));
      const look = async (page, name) => {
        for (const f of page.frames()) {
          const e = f.parentFrame() && await f.frameElement();
          if (e && await e.evaluate((x) => x.classList.contains('off'))) continue;
          const texts = await f.evaluate(() => {
            const out = [];
            const walk = document.createTreeWalker(document.documentElement, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
            for (let n = walk.currentNode; n; n = walk.nextNode()) {
              if (n.nodeType === 3 && !/^(SCRIPT|STYLE)$/.test(n.parentNode.tagName)) out.push(n.data);
              else if (n.getAttribute) for (const a of ['title', 'aria-label', 'placeholder', 'alt', 'data-ask', 'data-wait']) if (n.hasAttribute(a)) out.push(n.getAttribute(a));
            }
            return out;
          }).catch(() => []);
          for (const raw of texts) {
            const t = raw.replace(/\s+/g, ' ').trim();
            if (german.has(t) || patterns.some((p) => p.test(t)) || (/[äöüß„]/.test(t) && /\b(der|die|das|und|nicht|ist|auf|ein|den|mit)\b/.test(t))) bad.push(`${l} ${name}: ${t.slice(0, 120)}`);
          }
        }
      };
      // the way the pilot does it: the choice on the overview
      await Promise.all([pc.waitForEvent('load'), pc.selectOption('header select', l)]);
      await pc.waitForSelector('.tiles button');
      await pc.waitForSelector('#ready:not([hidden])');
      assert.match(await pc.evaluate(() => document.documentElement.lang), new RegExp(`^${l}`));
      await sleep(500);
      await pc.screenshot({ path: path.join(shots, `${l}-pc.png`) });
      await look(pc, 'home');
      for (const id of await pc.evaluate(() => Object.keys(VIEWS).filter((k) => !VIEWS[k].optional && !['pad', 'mcdu'].includes(k)))) {
        await pc.evaluate((v) => show(v), id);
        await sleep(id === 'ovh' || id === 'map' ? 1800 : 900);
        await pc.evaluate(() => toggleHelp(true));
        await look(pc, id);
        await pc.evaluate(() => toggleHelp(false));
        if (['start', 'cop', 'coach', 'fail', 'land', 'wx', 'real', 'set', 'map'].includes(id)) await pc.screenshot({ path: path.join(shots, `${l}-${id}.png`) });
      }
      await pc.evaluate(() => show('home'));
      await pc.goto(`${base}/setup`);
      await pc.click('.more summary');
      await pc.screenshot({ path: path.join(shots, `${l}-einstellungen.png`), fullPage: true });
      await look(pc, 'setup');
      await pc.goto(`${base}/?k=${key}#home`);
      await pc.waitForSelector('.tiles button');
      for (const [name, width, height] of [['handy', 390, 844], ['schmal', 320, 568], ['quer', 844, 390], ['tablet', 1180, 820]]) {
        const c = await context({ width, height }, { hasTouch: true, deviceScaleFactor: 2 });
        const p = await c.newPage();
        await p.goto(`${base.replace('localhost', '127.0.0.1')}/?k=${key}#home`);
        await p.waitForSelector('.tiles button');
        await p.waitForSelector('#ready:not([hidden])');
        await sleep(200);
        if (name === 'handy') await p.screenshot({ path: path.join(shots, `${l}-handy.png`) });
        if (await p.evaluate(() => { const h = document.getElementById('home'); return h.scrollWidth > h.clientWidth; })) bad.push(`${l} ${name}: overview too wide`);
        for (const v of ['pfd', 'map', 'wx', 'fail', 'ovh']) {
          await p.evaluate((x) => { VIEWS[x].src = () => 'about:blank'; show(x); }, v);
          const cut = await p.evaluate(() => [...document.querySelectorAll('#bar button')].filter((b) => { const r = b.getBoundingClientRect(); return r.left < -1 || r.top < -1 || r.right > innerWidth + 1 || r.bottom > innerHeight + 1 || b.scrollWidth > b.clientWidth + 1; }).map((b) => b.textContent));
          const stage = await p.evaluate(() => (document.getElementById('stage').clientHeight + document.getElementById('note').offsetHeight) / innerHeight);
          if (cut.length) bad.push(`${l} ${name} ${v}: ${cut}`);
          if (stage < 0.55) bad.push(`${l} ${name} ${v}: only ${stage.toFixed(2)} left for the picture`);
          if (v === 'pfd') await p.screenshot({ path: path.join(shots, `${l}-${name}-leiste.png`) });
        }
        await c.close();
      }
      const pin = await (await context({ width: 390, height: 700 })).newPage();
      await pin.goto(base.replace('localhost', '127.0.0.1'));
      await look(pin, 'pin');
      await pin.context().close();
    }
    assert.deepEqual([...new Set(bad)], []);
    console.log('OK');
  } catch (e) {
    console.error(e.actual && e.actual.join ? [...new Set(bad)].join('\n') : e);
    process.exitCode = 1;
  } finally {
    await browser.close();
    sim.kill();
    server.kill();
    process.exit();
  }
})();
