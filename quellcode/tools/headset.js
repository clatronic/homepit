// Renders the calls for the PC with the headset sound of web/voice.js. Usage: node headset.js <callouts dir>. Needs Playwright.
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const dir = path.resolve(process.argv[2]);

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage();
  const code = fs.readFileSync(path.join(__dirname, '../web/voice.js'), 'utf8').replace("typeof document !== 'undefined'", 'false');
  await page.evaluate((c) => { (0, eval)(`${c}\nwindow.VOICE = VOICE;`); }, code);
  fs.mkdirSync(path.join(dir, 'headset'), { recursive: true });
  for (const name of fs.readdirSync(dir).filter((f) => f.endsWith('.wav'))) {
    const out = await page.evaluate(async (b64) => {
      const data = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0)).buffer;
      const rate = 24000;
      const buffer = await new OfflineAudioContext(1, 1, rate).decodeAudioData(data);
      const ctx = new OfflineAudioContext(1, Math.ceil((buffer.duration + 0.25) * rate), rate);
      VOICE.schedule(ctx, VOICE.chain(ctx, true), [buffer], 0.06);
      const x = (await ctx.startRendering()).getChannelData(0);
      const v = new DataView(new ArrayBuffer(44 + x.length * 2));
      const text = (at, s) => [...s].forEach((c, i) => v.setUint8(at + i, c.charCodeAt(0)));
      text(0, 'RIFF'); v.setUint32(4, 36 + x.length * 2, true); text(8, 'WAVEfmt '); v.setUint32(16, 16, true);
      v.setUint16(20, 1, true); v.setUint16(22, 1, true); v.setUint32(24, rate, true); v.setUint32(28, rate * 2, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true);
      text(36, 'data'); v.setUint32(40, x.length * 2, true);
      x.forEach((s, i) => v.setInt16(44 + i * 2, Math.max(-1, Math.min(1, s)) * 32767, true));
      let s = '';
      for (const b of new Uint8Array(v.buffer)) s += String.fromCharCode(b);
      return btoa(s);
    }, fs.readFileSync(path.join(dir, name)).toString('base64'));
    fs.writeFileSync(path.join(dir, 'headset', name), Buffer.from(out, 'base64'));
  }
  await browser.close();
})();
