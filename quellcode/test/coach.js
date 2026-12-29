// Checks the flight instructor: its own answers in many situations, then the whole way from the voice at one device to the spoken answer at another.
// Usage: node coach.js <flypad-remote binary> <screenshot dir>     The AI is a pretend one, so no key and no money is needed.
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');
const { chromium } = require('playwright');
require('./de.js');
const COACH = require('../web/coach-data.js');
const [bin, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8396);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const f32 = new Float32Array(1);
const u32 = new Uint32Array(f32.buffer);
const word = (x) => ((f32[0] = x), u32[0] + 3 * 2 ** 32);

// --- Answers without AI ---------------------------------------------------------------------------------------------
const cruise = { gnd: 0, fwc: 6, fm: 3, agl: 34000, vs: 0, gs: 450, cas: 275, mach: 0.78, pa: 35000, ba: 35400, qnhMode: 0, ap1: 1, ap2: 0, athr: 2, thrMode: 8, thrMsg: 0, vert: 10, lat: 20, vertArm: 0, latArm: 0, fcuAlt: 35000, target: 275, spdManaged: 1, hdgManaged: 1,
  vls: 215, vmax: 300, greenDot: 220, tla1: 25, tla2: 25, e1: 1, e2: 1, n11: 84, n12: 84, flaps: 0, gear: 0, gearL: 0, gearR: 0, gearC: 0, brakes: 0, splr: 0, brk: 0, park: 0, locOk: 0, gsOk: 0, gsDev: 0, tdReached: 0, profileOn: 0, fuel: 5400, tl: 60, ta: 5000, dh: 200, destQnh: 1013, slp: 1013, qnh: 1013 };
const descent = { ...cruise, fm: 4, pa: 20000, vert: 23, vs: -2200, fcuAlt: 6000, thrMode: 12, cas: 290, target: 290, vmax: 350 };
const approach = { ...cruise, fm: 5, qnhMode: 1, ba: 4000, pa: 3900, agl: 3600, fcuAlt: 3000, cas: 180, target: 180, vls: 135, vmax: 200, flaps: 2, vert: 10, lat: 10, fcuHdg: 210, hdgManaged: 0, locOk: 1, gsOk: 1, ls: 1 };
const cases = [
  ['Warum sinkt er nicht?', cruise, 'Am FCU stehen 35.000 Fuß, also nicht tiefer'],
  ['Warum sinkt er nicht?', { ...cruise, fcuAlt: 12000 }, 'der Sinkflug ist nicht ausgelöst. Er hält mit ALT', { tod: 42 }, 'noch etwa 42 Meilen'],
  ['warum geht der nicht runter', { ...cruise, fcuAlt: 12000, tdReached: 1 }, 'T/D haben wir schon erreicht'],
  ['Warum sinkt er nicht?', { ...cruise, fcuAlt: 12000, vert: 14, fcuVs: 0 }, 'feste Rate'],
  ['Warum sinkt er nicht?', { ...cruise, fcuAlt: 12000, vert: 20, constraint: 24000 }, '24.000 Fuß eine Höhenbeschränkung'],
  ['Warum sinkt er nicht?', { ...cruise, ap1: 0 }, 'Der Autopilot ist aus'],
  ['Warum sinkt er so flach?', { ...descent, vs: -1000, fm: 3 }, 'noch unter dem berechneten Profil'],
  ['Warum steigt er nicht?', cruise, 'höher steigt er nicht'],
  ['Warum steigt er nicht?', { ...cruise, fcuAlt: 37000 }, 'der Steigflug ist nicht ausgelöst'],
  ['Warum steigt er nicht?', { ...cruise, fcuAlt: 37000, vert: 12, tla1: 0, tla2: 0 }, 'unter der Raste CL'],
  ['Warum steigt er nicht?', { ...cruise, fcuAlt: 37000, vert: 12, brakes: 0.5 }, 'Bremsklappen sind draußen'],
  ['Warum ist er so schnell?', { ...descent, cas: 310 }, 'um das Profil zu halten'],
  ['Warum ist er so schnell?', { ...approach, cas: 210 }, 'Zu schnell!'],
  ['Warum ist er so langsam?', { ...cruise, cas: 200 }, 'Zu langsam!'],
  ['Warum bremst er nicht?', { ...descent, cas: 290 }, 'Anflugphase'],
  ['Warum wird er nicht schneller?', { ...cruise, athr: 1 }, 'nicht aktiv'],
  ['Warum fliegt er nicht die Route?', { ...cruise, lat: 10, fcuHdg: 120, hdgManaged: 0 }, 'Kurs am FCU und fliegt 120 Grad'],
  ['Warum dreht er nicht?', { ...cruise, wptDist: 34 }, 'noch 34 Meilen'],
  ['Warum fängt er den Gleitpfad nicht?', approach, 'nicht scharf gestellt'],
  ['Warum sinkt er nicht auf dem Gleitpfad?', { ...approach, vertArm: 16, latArm: 2 }, 'noch nicht auf dem Landekurs'],
  ['Was ist mit dem ILS?', { ...approach, vertArm: 16, lat: 31, gsDev: 0.5 }, 'über dem Gleitpfad'],
  ['Was ist mit dem ILS?', { ...approach, vertArm: 16, lat: 31, gsDev: -0.5 }, 'unter dem Gleitpfad'],
  ['Was ist mit dem ILS?', { ...approach, locOk: 0 }, 'kein ILS-Signal'],
  ['Bin ich zu hoch?', { ...descent, profileOn: 1, profile: 18500 }, '1.500 Fuß zu hoch'],
  ['Bin ich zu hoch?', { ...descent, profileOn: 1, profile: 20050 }, 'genau auf dem berechneten'],
  ['Was macht der Schub?', { ...cruise, thrMsg: 3 }, 'LVR CLB'],
  ['Warum ist der Autopilot aus?', { ...cruise, ap1: 0 }, 'AP 1', { apOff: 'vor 20 Sekunden' }, 'vor 20 Sekunden'],
  ['Was bedeutet die Warnung?', cruise, 'gelbe', { warnings: ['HYD G SYS LO PR'] }, 'drei getrennte Kreise'],
  ['Was bedeutet die Anzeige oben auf dem PFD?', descent, 'DES: Sinkflug entlang'],
  ['Was soll ich jetzt tun?', descent, 'Als Nächstes: Autobrake', { open: ['Autobrake auf LO oder MED'] }],
  ['Was passiert gerade?', descent, 'Wir sinken durch 20.000 Fuß'],
  ['Wie heißt die Hauptstadt von Peru?', cruise, null],
  ['Warum sinkt er nicht?', {}, 'keine Daten vom Simulator'],
];
for (const [q, v, want, ctx, more] of cases) {
  const a = COACH.answer(q, v, ctx);
  if (want === null) assert.equal(a, '', q);
  else for (const w of [want === 'gelbe' ? more : want, more].filter(Boolean)) assert(a.includes(w), `${q}\n  soll enthalten: ${w}\n  ist: ${a}`);
  assert(!/undefined|NaN|null/.test(a), a);
}
for (const v of [cruise, descent, approach, { gnd: 1 }, {}]) assert(!/undefined|NaN|null/.test(COACH.facts(v, { log: ['x'] })), COACH.facts(v));
console.log(`${cases.length} Fragen ohne KI richtig beantwortet`);
if (process.env.PRINT) for (const [q, v, , ctx] of cases) console.log(`\n? ${q}\n  ${COACH.answer(q, v, ctx)}`);
if (process.env.PRINT) console.log(`\n${COACH.facts(descent, { tod: 12, log: ['vor 20 Sekunden: x'] })}`);

// --- The whole way --------------------------------------------------------------------------------------------------
(async () => {
  fs.rmSync(path.join(shots, 'cfg'), { recursive: true, force: true });
  const pkg = path.join(shots, 'pkg');
  const files = { 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js': '', 'html_ui/Pages/VCockpit/Instruments/A32NX/EFB/efb.js': '', 'html_ui/Pages/VCockpit/Instruments/A32NX/EWD/ewd.js': '' };
  for (const [f, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(pkg, f)), { recursive: true });
    fs.writeFileSync(path.join(pkg, f), text);
  }
  fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: Object.keys(files).map((p) => ({ path: p, size: 0, date: 1 })) }));

  // Pretend Ollama and pretend servers with the format of OpenAI.
  const others = [];
  const other = async (req, res, body) => {
    others.push({ url: req.url, key: req.headers.authorization, body });
    const json = (code, x) => res.writeHead(code, { 'content-type': 'application/json' }).end(JSON.stringify(x));
    if (req.url === '/api/tags') return json(200, { models: [{ name: 'nomic-embed-text:latest' }, { name: 'gemma4:latest' }] });
    if (req.url === '/api/chat') {
      if (mood === 'memory') return json(500, { error: 'model requires more system memory' });
      for (const t of ['<thi', 'nk>Hm', 'm.</think>', 'Er hält die **Höhe**, ', 'weil du nicht gedrückt hast.']) { res.write(`${JSON.stringify({ message: { role: 'assistant', content: t }, done: false })}\n`); await sleep(30); }
      return res.end(`${JSON.stringify({ message: { content: '' }, done: true, done_reason: 'stop' })}\n`);
    }
    if (req.url === '/bare/v2/models') return json(404, {});
    if (req.headers.authorization === 'Bearer wrong') return json(401, { error: { message: 'Incorrect API key' } });
    if (req.url.endsWith('/models')) return json(200, { object: 'list', data: [{ id: 'models/gemini-flash' }, { id: 'models/text-embedding' }] });
    if (mood === 'quota') return json(429, { error: { code: 'insufficient_quota' } });
    res.writeHead(200, { 'content-type': 'text/event-stream' });
    for (const t of ['Der Autopilot hält ', 'die Höhe.']) res.write(`data: ${JSON.stringify({ choices: [{ index: 0, delta: { content: t }, finish_reason: null }] })}\n\n`);
    if (mood === 'broken') { await sleep(150); return res.destroy(); }
    return res.end(`data: ${JSON.stringify({ choices: [{ index: 0, delta: {}, finish_reason: 'stop' }] })}\n\ndata: [DONE]\n\n`);
  };

  // A pretend AI that speaks the streaming format of the Claude API.
  const requests = [];
  let mood = 'fine';
  const claude = http.createServer(async (req, res) => {
    let body = '';
    for await (const c of req) body += c;
    if (!req.url.startsWith('/v1/messages')) return other(req, res, body && JSON.parse(body));
    requests.push({ url: req.url, headers: req.headers, body: JSON.parse(body) });
    if (mood === 'key') return res.writeHead(401, { 'content-type': 'application/json' }).end(JSON.stringify({ type: 'error', error: { type: 'authentication_error', message: 'invalid x-api-key' } }));
    res.writeHead(200, { 'content-type': 'text/event-stream' });
    const send = (type, data) => res.write(`event: ${type}\ndata: ${JSON.stringify({ type, ...data })}\n\n`);
    send('message_start', { message: { id: 'msg_1', type: 'message', role: 'assistant', model: 'claude-opus-5-6', content: [], stop_reason: null, stop_sequence: null, usage: { input_tokens: 900, output_tokens: 1, cache_read_input_tokens: 1500, cache_creation_input_tokens: 0 } } });
    if (mood === 'refuse') {
      send('message_delta', { delta: { stop_reason: 'refusal', stop_sequence: null }, usage: { output_tokens: 1 } });
      send('message_stop', {});
      return res.end();
    }
    send('content_block_start', { index: 0, content_block: { type: 'thinking', thinking: '', signature: '' } });
    send('content_block_stop', { index: 0 });
    send('content_block_start', { index: 1, content_block: { type: 'text', text: '' } });
    for (const t of ['Er hält 35.000 ', 'Fuß, weil am FCU noch ', '35.000 stehen. Dreh ', 'am ALT-Knopf 12.000 ein ', 'und drück ihn.']) {
      send('content_block_delta', { index: 1, delta: { type: 'text_delta', text: t } });
      await sleep(mood === 'slow' ? 700 : 150);
    }
    send('content_block_stop', { index: 1 });
    send('message_delta', { delta: { stop_reason: 'end_turn', stop_sequence: null }, usage: { output_tokens: 180 } });
    send('message_stop', {});
    return res.end();
  });
  await new Promise((r) => claude.listen(0, '127.0.0.1', r));

  const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg'), FLYPAD_COACH_URL: `http://127.0.0.1:${claude.address().port}` };
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  await sleep(700);
  const sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), path.join(pkg, Object.keys(files)[0])], { stdio: ['pipe', 'ignore', 'inherit'] });
  const set = (values) => { for (const [k, x] of Object.entries(values)) sim.stdin.write(`var ${COACH.vars[k][0]}\t${JSON.stringify(COACH.arinc.includes(k) ? word(x) : x)}\n`); };
  set(cruise);
  const browser = await chromium.launch();
  const errors = [];
  try {
    await sleep(500);
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    const open = async (viewport, phone = false) => {
      const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, hasTouch: true });
      // Chromium in our test container only allows WebSockets on localhost. So the phone page runs there too and is told what a real phone would see:
      // no secure page (no microphone), and not the PC itself. What the server does with a real network address is checked separately below.
      if (phone) await ctx.addInitScript(() => {
        Object.defineProperty(window, 'isSecureContext', { value: false });
        const parse = JSON.parse;
        JSON.parse = (...a) => { const m = parse(...a); if (m && m.t === 'hello') m.local = false; return m; };
      });
      await ctx.addInitScript(() => {
        window.spoken = [];
        Object.defineProperty(window, 'speechSynthesis', { value: { getVoices: () => [{ lang: 'de-DE', localService: true }], cancel() { window.cancelled = (window.cancelled || 0) + 1; }, speak(u) { if (u.text) window.spoken.push(u.text); setTimeout(() => u.onend && u.onend(), 30); } } });
        Object.defineProperty(window, 'SpeechSynthesisUtterance', { value: class { constructor(text) { this.text = text; } } });
        window.SpeechRecognition = window.webkitSpeechRecognition = class {
          start() {
            window.recognition = this;
            setTimeout(() => {
              if (window.sayError) this.onerror({ error: window.sayError });
              else { this.onresult({ results: [[{ transcript: 'warum sinkt' }]] }); this.onresult({ results: [[{ transcript: window.sayText || 'warum sinkt er nicht' }]] }); }
              setTimeout(() => this.onend(), 250);
            }, 250);
          }
          stop() { this.onend(); }
        };
        if (navigator.mediaDevices) navigator.mediaDevices.getUserMedia = async () => ({ getTracks: () => [] });
      });
      const page = await ctx.newPage();
      page.setDefaultTimeout(6000);
      page.on('pageerror', (e) => errors.push(e.stack));
      page.on('response', (r) => r.status() >= 500 && errors.push(`${r.status()} ${r.url()}`));
      await page.goto(`http://localhost:${port}/?k=${key}#coach`);
      const frame = await (await page.waitForSelector('iframe[title=Fluglehrer]')).contentFrame();
      await frame.waitForSelector('#log .empty, #log article');
      const until = async (what, test) => {
        const end = Date.now() + 7000;
        while (!(await test())) {
          if (Date.now() > end) throw new Error(`${what}\n${await frame.textContent('body')}\n${JSON.stringify(await frame.evaluate(() => window.spoken))}`);
          await sleep(40);
        }
      };
      return { page, frame, until,
        answer: (text) => until(`Antwort „${text}“`, async () => ((await frame.locator('article').last().textContent({ timeout: 200 }).catch(() => '')) || '').includes(text)),
        hears: (text) => until(`hört „${text}“`, () => frame.evaluate((t) => window.spoken.some((s) => s.includes(t)), text)),
        spoken: () => frame.evaluate(() => window.spoken.splice(0)),
        shot: (n) => page.screenshot({ path: path.join(shots, `${n}.png`) }) };
    };
    const pc = await open({ width: 1180, height: 820 });
    await pc.until('Sim verbunden', async () => (await pc.page.textContent('#note')) === '');
    await pc.shot('01-leer');

    // 1. Voice at the PC, no key: the answer comes from the flight data.
    await pc.frame.click('#talk');
    await pc.answer('Am FCU stehen 35.000 Fuß');
    await pc.answer('ohne KI');
    await pc.hears('Am FCU stehen 35.000 Fuß');
    assert.equal(requests.length, 0, 'ohne Schlüssel geht nichts ins Internet');
    await pc.frame.fill('#q', 'Wie ist das Wetter in Rom?');
    await pc.frame.press('#q', 'Enter');
    await pc.answer('ohne die KI keine Antwort');

    // 2. A phone may not listen itself. First it points to the keyboard, then it borrows the microphone of the PC.
    const phone = await open({ width: 390, height: 844 }, true);
    assert.equal(await phone.frame.evaluate(() => window.isSecureContext), false);
    await phone.until('Sim am Handy', async () => (await phone.page.textContent('#note')) === '');
    await phone.frame.click('#talk');
    await phone.until('Hinweis Tastatur', async () => (await phone.frame.textContent('#hint')).includes('Mikrofon deiner Tastatur'));
    await phone.shot('02-handy');
    await pc.frame.click('#gear');
    await pc.shot('03-einstellungen');
    await pc.frame.click('button:has-text("PC hört für andere Geräte zu")');
    await pc.until('PC hört zu', async () => (await pc.frame.textContent('#settings')).includes('zu: an'));
    await pc.spoken();
    await sleep(300);
    await phone.frame.click('#talk');
    await phone.until('Text vom PC', async () => (await phone.frame.textContent('#hint')).includes('warum sinkt'));
    await phone.hears('Am FCU stehen 35.000 Fuß');
    assert.deepEqual(await pc.spoken(), [], 'nur das Gerät spricht, das gefragt hat');
    await pc.frame.evaluate(() => { window.sayError = 'not-allowed'; });
    await phone.frame.click('#talk');
    await phone.until('Fehler vom PC', async () => (await phone.frame.textContent('#hint')).includes('darf das Mikrofon nicht'));
    await pc.frame.evaluate(() => { window.sayError = ''; });

    // 3. The key can only be stored at the PC.
    const lan = Object.values(os.networkInterfaces()).flat().find((a) => a.family === 'IPv4' && !a.internal).address;
    const origin = `http://${lan}:${port}`;
    const cookie = `flypad=${key}`;
    const refused = (await fetch(`${origin}/coach/ai`, { method: 'POST', headers: { cookie, origin }, body: JSON.stringify({ provider: 'claude', key: 'sk-ant-api03-aaaaaaaaaaaaaaaaaaaaaaaaaaaaa' }) })).status;
    assert.equal(refused, 403);
    const hello = await fetch(`${origin}/coach/events`, { headers: { cookie } });
    assert(new TextDecoder().decode((await hello.body.getReader().read()).value).includes('"local":false'), 'über das Heimnetz ist es nicht der PC');
    const upgraded = await new Promise((done, fail) => http.get(`${origin}/ws`, { headers: { cookie, origin, connection: 'Upgrade', upgrade: 'websocket', 'sec-websocket-version': 13, 'sec-websocket-key': 'dGhlIHNhbXBsZSBub25jZQ==' } }, (r) => done(r.statusCode)).on('upgrade', (r, s) => { s.destroy(); done(r.statusCode); }).on('error', fail));
    assert.equal(upgraded, 101, 'Flugdaten auch über die Adresse im Heimnetz');
    await pc.frame.click('.tiles >> text=Claude');
    await pc.frame.fill('#settings input', 'falsch');
    await pc.frame.click('#settings form .main');
    await pc.until('Schlüssel abgelehnt', async () => (await pc.frame.textContent('#settings .error')).includes('sk-ant-'));
    const secret = 'sk-ant-api03-test-abcdefghijklmnopqrstuvwxyz';
    await pc.frame.fill('#settings input', secret);
    await pc.frame.click('#settings form .main');
    await pc.until('KI an', async () => (await pc.frame.textContent('#mode')).includes('Mit KI'));
    await phone.until('KI auch am Handy', async () => (await phone.frame.textContent('#mode')).includes('Mit KI'));
    assert.equal(fs.statSync(path.join(shots, 'cfg/FlyPadRemote/coach-ai.json')).mode & 0o777, 0o600);
    await pc.frame.click('#gear');

    // 4. With AI: the answer is spoken sentence by sentence, and the request carries facts, trend and the program's own finding.
    set({ fcuAlt: 33000 });
    await sleep(6000); // there and back within five seconds would count as no change
    set({ fcuAlt: 35000, gear: 0, flaps: 0, vert: 14 });
    await sleep(1500);
    await pc.spoken();
    await pc.frame.click('#talk');
    await pc.answer('drück ihn.');
    await pc.answer('Antwort von Claude, etwa');
    const said = await pc.spoken();
    assert.equal(said.length, 2, JSON.stringify(said));
    assert(said[0].endsWith('35.000 stehen.'), said[0]);
    const { headers, body, url } = requests[0];
    assert.equal(headers.authorization || headers['x-api-key'], headers.authorization ? `Bearer ${secret}` : secret);
    assert(url.startsWith('/v1/messages'));
    assert.equal(body.model, 'claude-opus-5-6');
    assert.equal(body.fallbacks, 'default');
    assert.equal(body.output_config.effort, 'low');
    const sent = body.messages[body.messages.length - 1].content[0].text;
    for (const part of ['Angezeigte Höhe: 35.000 Fuß', 'Autopilot: an (AP1)', 'Vertikaler Modus von ALT auf V/S', 'Höhe am FCU von 33.000 Fuß auf 35.000 Fuß', 'befund_des_programms', 'Frage des Piloten: Warum sinkt er nicht?']) assert(sent.includes(part), `${part}\n${sent}`);
    assert(!/undefined|NaN/.test(sent), sent);
    assert.equal(body.messages[0].role, 'user');
    assert.equal(body.messages.length % 2, 1);
    assert(!(await phone.frame.content()).includes(secret));
    set({ fcuAlt: 12000, vert: 23, vs: -1800, pa: 27400, thrMode: 12, vertArm: 1, cas: 288, target: 290 });
    await sleep(900);
    await pc.shot('04-ki');
    assert.equal(await phone.frame.evaluate(() => document.documentElement.scrollWidth - innerWidth), 0, 'nichts ragt am Handy heraus');
    await phone.shot('05-handy-ki');

    // 5. A new question interrupts the old answer.
    mood = 'slow';
    await pc.frame.click('#chips >> text=Warum steigt er nicht?');
    await pc.until('erste Worte', async () => (await pc.frame.locator('article').last().textContent()).includes('Er hält'));
    mood = 'fine';
    await pc.frame.click('#chips >> text=Bin ich zu hoch?');
    await pc.answer('drück ihn.');
    await pc.until('unterbrochen', async () => (await pc.frame.textContent('#log')).includes('Unterbrochen.'));

    // 6. If the AI fails, the finding from the flight data stands, and the reason is shown.
    mood = 'key';
    await pc.frame.click('#chips >> text=Warum steigt er nicht?');
    await pc.answer('höher steigt er nicht');
    await pc.answer('wird nicht angenommen');
    mood = 'refuse';
    await pc.frame.click('#chips >> text=Warum steigt er nicht?');
    await pc.answer('nicht beantwortet');
    await pc.shot('06-fehler');
    // A page that joins later sees the conversation. Foreign websites cannot ask.
    const late = await open({ width: 900, height: 600 });
    assert((await late.frame.locator('article').count()) >= 6);
    const foreign = await fetch(`http://localhost:${port}/coach/ask`, { method: 'POST', headers: { cookie: `flypad=${key}`, origin: 'http://evil.example' }, body: '{"q":"x"}' });
    assert.equal(foreign.status, 403);
    assert.equal((await fetch(`http://localhost:${port}/coach/events`)).status, 403);
    // 7. Other AIs: Ollama, a provider on the internet, an own server without a list of models.
    mood = 'fine';
    const there = `127.0.0.1:${claude.address().port}`;
    const answered = async (text) => { await pc.frame.click('#gear'); await pc.frame.click('#chips >> text=Warum sinkt er nicht?'); await pc.answer(text); await pc.frame.click('#gear'); };
    const fill = (label, x) => pc.frame.getByLabel(label, { exact: true }).fill(x);
    await pc.frame.click('#gear');
    await pc.frame.click('.tiles >> text=Ollama');
    await fill('Adresse', '127.0.0.1:9');
    await pc.frame.click('form.ai .main');
    await pc.until('nicht erreichbar', async () => (await pc.frame.textContent('#settings .error')).includes('antwortet kein Ollama'));
    await fill('Adresse', there);
    await pc.frame.click('form.ai .main');
    await pc.frame.waitForSelector('form.ai select');
    assert.deepEqual(await pc.frame.locator('form.ai option').allTextContents(), ['gemma4:latest']);
    await pc.shot('07-ollama');
    await pc.frame.click('form.ai .main');
    await phone.until('Ollama auch am Handy', async () => (await phone.frame.textContent('#mode')).includes('Mit KI: Ollama, gemma4:latest'));
    await pc.spoken();
    await answered('Antwort von Ollama, gemma4:latest');
    assert.deepEqual(await pc.spoken(), ['Er hält die Höhe, weil du nicht gedrückt hast.']);
    const local = others[others.length - 1];
    assert.equal(local.key, undefined, 'kein fremder Schlüssel an Ollama');
    assert.equal(local.body.options.num_ctx, 8192);
    assert.equal(local.body.messages[0].role, 'system');
    assert(local.body.messages[local.body.messages.length - 1].content.includes('Angezeigte Höhe'));
    mood = 'memory';
    await answered('reicht der Speicher nicht');
    mood = 'fine';

    await pc.frame.click('.tiles >> text=Gemini');
    await fill('Schlüssel', 'wrong');
    await pc.frame.click('form.ai .main');
    await pc.until('falscher Schlüssel', async () => (await pc.frame.textContent('#settings .error')).includes('nimmt den Schlüssel nicht an'));
    await fill('Schlüssel', 'geheim-123');
    await pc.frame.click('form.ai .main');
    await pc.frame.waitForSelector('form.ai select');
    await pc.frame.click('form.ai .main');
    await pc.until('Gemini an', async () => (await pc.frame.textContent('#mode')).includes('gemini-flash'));
    assert.equal(await pc.frame.textContent('.tiles .active >> xpath=..'), 'Geminiaktiv');
    await answered('Antwort von Google Gemini, gemini-flash');
    assert.equal(others[others.length - 1].url, '/gemini/chat/completions');
    assert.equal(others[others.length - 1].key, 'Bearer geheim-123');
    await pc.shot('08-gemini');
    mood = 'quota';
    await answered('kein Guthaben');
    mood = 'broken';
    await answered('abgebrochen');
    mood = 'fine';

    await pc.frame.click('.tiles >> text=Eigene KI');
    await fill('Adresse', `http://${there}/bare/v2/`);
    await fill('Schlüssel', 'nur-hier');
    await pc.frame.click('form.ai .main');
    await fill('Modell', 'mein-modell');
    await pc.frame.click('form.ai .main');
    await pc.until('eigene KI an', async () => (await pc.frame.textContent('#mode')).includes('mein-modell'));
    await answered('Antwort von Eigene KI, mein-modell');
    assert.equal(others[others.length - 1].url, '/bare/v2/chat/completions');
    const local2 = { method: 'POST', headers: { cookie, origin: `http://localhost:${port}` } };
    const read = await (await fetch(`http://localhost:${port}/coach/ai`, { ...local2, body: '{}' })).text();
    assert(read.includes('mein-modell') && !/geheim-123|nur-hier|sk-ant/.test(read), read);
    // A stored key never goes to another address.
    await fetch(`http://localhost:${port}/coach/models`, { ...local2, body: JSON.stringify({ provider: 'own', url: there }) });
    assert.equal(others[others.length - 1].url, '/v1/models');
    assert.equal(others[others.length - 1].key, undefined);

    // Back to Claude without typing the key again. Then everything off and forgotten.
    await pc.frame.click('.tiles >> text=Claude');
    await pc.frame.click('form.ai .main');
    await pc.until('wieder Claude', async () => (await pc.frame.textContent('#mode')).includes('Claude'));
    await pc.frame.click('.tiles >> text=Ohne KI');
    await pc.frame.click('text=Alle Schlüssel löschen');
    await pc.until('KI aus', async () => (await pc.frame.textContent('#mode')).includes('Ohne KI'));
    assert(!/geheim-123|nur-hier|sk-ant/.test(fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/coach-ai.json'), 'utf8')));
    assert.deepEqual(errors, []);
    console.log('Fluglehrer: alles in Ordnung');
  } finally {
    await browser.close();
    sim.kill();
    server.kill();
    claude.close();
  }
})().catch((e) => { console.error(e); process.exit(1); });
