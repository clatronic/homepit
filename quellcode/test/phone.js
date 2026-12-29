// Opens the pages on pretend phones and checks that nothing loads by itself again and again.
// Usage: PORT=8397 node phone.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium, devices } = require('playwright');
const open = require('./bar.js');
const [bin, pkg, shots] = process.argv.slice(2);
const port = Number(process.env.PORT || 8397);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
fs.mkdirSync(shots, { recursive: true });

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  await sleep(1000);
  const sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js')], { stdio: ['pipe', 'ignore', 'inherit'] });
  const browser = await chromium.launch();
  const base = `http://127.0.0.1:${port}`; // like another device, localhost is the PC itself
  const secret = (f) => fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote', f), 'utf8').trim();
  try {
    for (const name of ['iPhone 14', 'Pixel 7']) {
      const ctx = await browser.newContext({ ...devices[name] });
      const page = await ctx.newPage();
      let loads = [];
      page.on('framenavigated', (f) => loads.push(f.url().split('#')[0]));
      const count = (part) => loads.filter((u) => u.includes(part)).length;
      const note = () => page.textContent('#note');

      await page.goto(base);
      await sleep(4000);
      assert.equal(loads.length, 1, 'the PIN page stays still');
      await page.fill('#pin', secret('pin.txt'));
      await page.tap('button');
      await sleep(3000);
      await page.waitForSelector('.tiles button');
      await page.tap('.link');
      assert.match(await page.textContent('#connect'), /nur am PC/);
      await page.tap('.link');
      assert.equal(await page.locator('.tiles [data-view=set]').count(), 1, 'the same menu as on the PC');
      assert.match(await page.textContent('.link strong'), new RegExp(`^http://[\\d.]+:${port}$`));
      assert.equal(await page.locator('iframe').count(), 0, 'a phone opens nothing heavy by itself');
      await page.screenshot({ path: path.join(shots, `${name.replace(/\W/g, '')}-start.png`) });
      for (const [label, url] of [['flyPad', 'frame.html'], ['PFD', 'd=PFD'], ['Overhead', 'overhead.html'], ['Ausfälle', 'failures.html'], ['Karte', 'map.html'], ['Echte Flüge', 'flights.html'], ['Copilot', 'copilot.html']]) {
        loads = [];
        await open(page, label);
        await sleep(3500);
        assert.equal(count(url), label === 'PFD' ? 2 : 1, `${label} loads once: ${loads}`);
        assert.equal(await note(), '', label);
      }
      loads = [];
      await open(page, 'MCDU');
      await sleep(12000);
      assert.equal(count('mcdu'), 1, 'the hint about SimBridge stays still');

      // The phone runs out of memory and starts the page again and again.
      await open(page, 'PFD');
      for (let i = 0; i < 4; i++) { await page.reload(); await sleep(300); }
      await sleep(1000);
      assert.match(await page.textContent('#hint'), /mehrmals neu geladen/);
      assert.equal(await page.locator('iframe').count(), 0);
      await open(page, 'Overhead');
      await sleep(1500);
      assert.equal(await note(), '');
      await ctx.close();

      // A browser that stores nothing must not send the displays around in circles either.
      const strict = await browser.newContext({ ...devices[name] });
      await strict.addInitScript(() => { Storage.prototype.setItem = () => {}; });
      const p2 = await strict.newPage();
      loads = [];
      p2.on('framenavigated', (f) => loads.push(f.url()));
      await p2.goto(`${base}/?k=${secret('key.txt')}#pfd`);
      await sleep(9000);
      assert.equal(count('d=PFD'), 2, 'a display starts twice at most');
      assert.equal(await p2.frameLocator('iframe').locator('body.on').count(), 1, 'and is visible then');
      await strict.close();
    }
    const list = await (await fetch(`http://localhost:${port}/setup/report`)).text();
    assert.match(list, /PIN-Seite[^<]*iPhone/);
    assert(!list.includes(secret('key.txt')), 'the key is not in the list');
    console.log('OK');
  } catch (e) {
    console.error(e);
    process.exitCode = 1;
  } finally {
    await browser.close();
    sim.kill();
    server.kill();
  }
})();
