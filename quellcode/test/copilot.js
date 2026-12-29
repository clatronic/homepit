// Flies one whole flight with the pretend simulator and checks what the copilot shows and says.
// Usage: node copilot.js <flypad-remote binary> <aircraft package copy> <screenshot dir>
const { spawn, execFileSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
require('./de.js');
const FLOW = require('../web/copilot-flow.js');
const [bin, pkg, shots] = process.argv.slice(2).map((p) => path.resolve(p));
const script = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js');
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
const port = Number(process.env.PORT || 8394);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const f32 = new Float32Array(1);
const u32 = new Uint32Array(f32.buffer);
const word = (x) => ((f32[0] = x), u32[0] + 3 * 2 ** 32);

(async () => {
  // The PC leaves the calls to the page here. test/wingman.js checks the other way round.
  fs.mkdirSync(path.join(shots, 'cfg/FlyPadRemote'), { recursive: true });
  fs.writeFileSync(path.join(shots, 'cfg/FlyPadRemote/settings.json'), '{"Silent":true}');
  const serve = () => spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: 'ignore' });
  let server = serve();
  await sleep(700);
  const load = () => spawn('node', [path.join(__dirname, 'fake-sim.js'), script]);
  let sim = load();
  const all = new Map(); // the values so far, for a flight that is loaded again
  const simLog = [];
  sim.stdout.on('data', (d) => simLog.push(...d.toString().trim().split('\n')));
  sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
  const raw = (name, value) => { all.set(name, value); put(name, value); };
  const put = (name, value) => sim.stdin.write(`var ${name}\t${JSON.stringify(value)}\n`);
  // The simulator ignores upper and lower case in variable names, the pretend one does not. The checklist file writes some in capitals.
  const set = (values) => {
    for (const [k, x] of Object.entries(values)) {
      const name = FLOW.vars[k][0];
      raw(name, FLOW.arinc.includes(k) ? word(x) : x);
      if (/XMLVAR|_Position$/.test(name)) raw(`L:${name.slice(2).toUpperCase()}`, x);
    }
  };
  // Cold and dark
  raw('L:A32NX_ELEC_AC_1_BUS_IS_POWERED', 0);
  set({ fwc: 1, gnd: 1, oxyOff: 1, emer: 2, smoke: 2, radar: 1, strobe: 2, mode: 1, slp: 1018, qnhMode: 0, qnhUnit: 1, qnh: 1013, qnhModeR: 1, yellowAuto: 1, cargo: 1, tat: 15, pack1: 1, pack2: 1, extAvail: 1, park: 1,
    gear: 1, gearL: 1, gearR: 1, gearC: 1, rud: 0, trim: 0, cas: 0, pa: 300, ba: 364, fcdc4: 0, fuelL: 900, fuelR: 900, gal: 3.04, fuel: 6400, agl: 8, toFlaps: -1 });
  const browser = await chromium.launch();
  const errors = [];
  try {
    await sleep(500);
    const base = `http://localhost:${port}`;
    const ctx = await browser.newContext({ viewport: { width: 1180, height: 820 }, hasTouch: true, deviceScaleFactor: 2 });
    await ctx.addInitScript(() => {
      window.spoken = [];
      let current;
      const fake = {
        getVoices: () => [{ lang: 'de-DE', localService: true }, { lang: 'en-GB', localService: true }],
        cancel() { clearTimeout(current); },
        speak(u) { if (u.text) window.spoken.push(`${u.lang.slice(0, 2)}: ${u.text}`); current = setTimeout(() => u.onend && u.onend(), 60); },
      };
      // The recordings are cut short after decoding, otherwise the flight would take as long as a real one.
      const decode = AudioContext.prototype.decodeAudioData;
      AudioContext.prototype.decodeAudioData = async function (data) {
        const whole = await decode.call(this, data);
        if (whole.duration < 0.2) throw new Error('recording too short');
        const start = this.createBuffer(1, 480, whole.sampleRate);
        start.copyToChannel(whole.getChannelData(0).subarray(0, 480), 0);
        return start;
      };
      // What the recorded voice plays counts as spoken too.
      window.recorded = [];
      window.addEventListener('DOMContentLoaded', () => {
        if (typeof VOICE === 'undefined') return;
        const play = VOICE.play;
        VOICE.play = (text, lang, headset, end, fail) => {
          window.spoken.push(`${lang}: ${text}`);
          window.recorded.push(`${lang}: ${text}`);
          let stop = play(text, lang, headset, () => { window.finished = (window.finished || 0) + 1; end(); }, () => { window.failed = (window.failed || 0) + 1; fail(); });
          return stop;
        };
      });
      Object.defineProperty(window, 'speechSynthesis', { value: fake });
      Object.defineProperty(window, 'SpeechSynthesisUtterance', { value: class { constructor(text) { this.text = text; } } });
    });
    const page = await ctx.newPage();
    page.setDefaultTimeout(5000);
    page.on('response', (r) => r.status() >= 400 && r.request().method() !== 'HEAD' && errors.push(`${r.status()} ${r.url()}`));
    page.on('pageerror', (e) => errors.push(e.stack));
    page.on('console', (m) => m.type() === 'error' && !/404/.test(m.text()) && errors.push(m.text()));
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8');
    await page.goto(`${base}/?k=${key}#cop`);
    const pad = await (await page.waitForSelector('iframe[title=Copilot]')).contentFrame();
    const heading = () => pad.textContent('.big h2');
    const phase = () => pad.textContent('#phases .current');
    const until = async (what, test, ms = 6000) => {
      const end = Date.now() + ms;
      while (!(await test())) {
        if (Date.now() > end) throw new Error(`${what}. Now: ${await phase()} / ${await heading()} / ${JSON.stringify((await pad.evaluate(() => window.spoken)).slice(-6))}`);
        await sleep(50);
      }
    };
    const isNext = (text) => until(`next is "${text}"`, async () => (await heading()).includes(text));
    const isPhase = (text) => until(`phase is "${text}"`, async () => (await phase()) === text);
    const hears = (text) => until(`hears "${text}"`, () => pad.evaluate((t) => window.spoken.some((s) => s.includes(t)), text));
    const quiet = () => pad.evaluate(() => { window.spoken.length = 0; });
    const tap = (text) => pad.click(`button:has-text("${text}")`);
    const shot = (name) => page.screenshot({ path: path.join(shots, `${name}.png`) });
    const readList = async (confirm) => {
      await tap('Checkliste lesen');
      for (let i = 0; i < confirm; i++) { await pad.click('button:has-text("Bestätigen")'); await sleep(300); }
      await hears('checklist complete');
    };

    await isNext('Batterien');
    // The page shows its first step before the simulator has answered.
    await until('the shell sees the connection', async () => (await page.textContent('#note')) === '');
    await sleep(1500);
    assert.deepEqual(await pad.evaluate(() => window.spoken), [], 'silent before the first tap');
    await tap('Stimme einschalten');
    await hears('de: Batterien 1 und 2 einschalten. Die Batterien');
    set({ bat1: 1, bat2: 1 });
    await isNext('Bodenstrom oder APU');
    await until('hint', async () => (await pad.textContent('.big .hint')).includes('EXT PWR zeigt AVAIL'));
    set({ ext: 1, ac1: 1 });
    await isNext('ADIRS');
    await sleep(1800);
    await shot('01-vorbereiten');
    set({ ir1: 1, ir2: 1, ir3: 1, align1: 1, align2: 1, align3: 1, oxyOff: 0, nav: 1, belts: 1, smoke: 1, emer: 1 });
    await isNext('Route');
    set({ plan: 1, v1: 135, vr: 138, v2: 142, toFlaps: 1, flex: 55, trimFm: -0.5 });
    await isNext('QNH');
    await until('QNH hint', async () => (await pad.textContent('.big .hint')).includes('1018 hPa, eingestellt ist STD'));
    set({ qnhMode: 1, qnh: 1018, fcuAlt: 5000 });
    await isNext('Erste freigegebene');
    await tap('Erledigt');
    await isNext('bereit für die Checkliste');
    await hears('Bereit für die Checkliste Cockpit-Vorbereitung');
    // The list catches a switch that was moved back, and goes on once it is right.
    set({ belts: 0 });
    await isNext('Anschnallzeichen');
    set({ belts: 1 });
    await isNext('bereit für die Checkliste');
    // A short gap in the connection costs nothing that is done already, and no step shows without values.
    server.kill('SIGSTOP');
    await until('no steps without values', async () => (await pad.textContent('#now')).includes('keine Daten vom Simulator'), 25000);
    assert.equal(await pad.textContent('#steps'), '');
    server.kill('SIGCONT');
    await until('goes on where it was', async () => (await pad.textContent('#now')).includes('bereit für die Checkliste'), 25000);
    assert.equal(await phase(), 'Cockpit vorbereiten');
    await tap('Checkliste lesen');
    await pad.click('button:has-text("Bestätigen")'); // gear pins
    set({ ir3: 0 });
    await hears('Nicht alle drei ADIRS');
    await shot('02-checkliste-falsch');
    set({ ir3: 1 });
    await hears('en: cockpit preparation checklist complete.');
    await hears('en: 1018');
    await hears('en: 6400 kilograms');
    await isPhase('Vor dem Anlassen');
    await isNext('ausgerichtet');
    set({ align1: 2, align2: 2, align3: 2 });
    await isNext('Treibstoffpumpen');
    set({ p2: 1, p3: 1, p5: 1, p6: 1, ctr1: 1, ctr2: 1 });
    await isNext('APU starten');
    set({ apuMaster: 1, apuAvail: 1 });
    await isNext('APU BLEED einschalten');
    // A missing step does not hold up the flight, but the consequence is announced.
    set({ ext: 0, mode: 2, beacon: 1 });
    await isPhase('Triebwerke anlassen');
    await hears('Ohne Zapfluft dreht kein Triebwerk an');
    set({ apuBleed: 1, e2: 2, master2: 1 });
    await until('starting', async () => (await pad.textContent('.big .hint')).includes('Triebwerk 2 läuft hoch'));
    set({ e2: 1, fwc: 2, e1: 2, master1: 1 });
    await isNext('Triebwerk 1');
    set({ e1: 1, n11: 19, n12: 19 });
    await isPhase('Nach dem Anlassen');
    await isNext('NORM');
    set({ mode: 1, apuBleed: 0, splr: 1, flaps: 2, tat: 6, cloud: 1 });
    await isNext('Enteisung');
    set({ eai1: 1, eai2: 1 });
    await isNext('Klappen auf Startstellung');
    await until('flap hint', async () => (await pad.textContent('.big .hint')).includes('CONF 1, der Hebel steht auf 2'));
    set({ flaps: 1, trim: -0.4 });
    await isNext('APU ausschalten');
    set({ apuMaster: 0, apuAvail: 0 });
    await isNext('bereit für die Checkliste');
    await quiet();
    await readList(1);
    await isPhase('Rollen');
    set({ noseTaxi: 1, gs: 12 });
    await isNext('Steuerung prüfen');
    await tap('Erledigt');
    set({ brk: 3, radar: 0, pws: 1, xpdr: 1 });
    await isNext('Kabine');
    set({ cabin: 1, toConfig: 1 });
    await isNext('bereit für die Checkliste');
    await quiet();
    await readList(2);
    await isPhase('Auf die Startbahn');
    set({ tcas: 2, strobe: 0, landL: 1, landR: 1, noseTo: 1, noseTaxi: 0 });
    await isNext('bereit für die Checkliste');
    await tap('Ohne Checkliste weiter');

    // Take-off run in about the time a real one takes
    await quiet();
    set({ fwc: 3, fm: 1, tla1: 35, tla2: 35, n1lim: 84, n11: 84, n12: 84, vert: 40, lat: 40 });
    await isPhase('Start');
    for (let cas = 30; cas <= 145; cas += 5) { set({ cas, fwc: cas > 80 ? 4 : 3 }); await sleep(120); }
    set({ fwc: 5, gnd: 0, vs: 2200, agl: 120 });
    await hears('Positive climb');
    const calls = (await pad.evaluate(() => window.spoken)).filter((s) => s.startsWith('en:'));
    assert.deepEqual(calls, ['en: Thrust set', 'en: One hundred', 'en: V one', 'en: Rotate', 'en: Positive climb']);
    const played = await pad.evaluate(() => ({ recorded: window.recorded, finished: window.finished, failed: window.failed }));
    if (fs.existsSync(path.join(__dirname, '../web/voice/index.json'))) {
      for (const c of calls) assert(played.recorded.includes(c), `${c} comes from the recorded voice`);
      assert(played.finished > 5 && !played.failed, `recordings play to the end: ${JSON.stringify(played)}`);
      await tap('Stimmklang: klar');
      await until('headset', async () => (await pad.textContent('#tools')).includes('Stimmklang: wie im Headset'));
    }
    await isNext('Fahrwerk einfahren');
    await shot('03-start');
    set({ gear: 0, gearL: 0, gearR: 0, gearC: 0, agl: 1600, pa: 1900, ba: 2000 });
    await isNext('Schubhebel auf CL');
    set({ tla1: 25, tla2: 25, fwc: 6, fm: 2, vert: 22, lat: 20, ap1: 1, ta: 5000, tl: 60 });
    await isPhase('Steigflug');
    await isNext('Klappen einfahren');
    set({ flaps: 0, splr: 0 });
    await isNext('nichts zu tun');
    await hears('Oben auf dem PFD steht jetzt Climb');
    await hears('NAV. Es folgt der Route');
    await quiet();
    set({ fcuAlt: 24000, pa: 5200, ba: 5350 });
    await isNext('STD');
    set({ pa: 5700, ba: 5850 });
    await hears('Übergangshöhe durchflogen', 8000);
    set({ qnhMode: 0, pa: 10400, ba: 10540, cas: 290, agl: 10000 });
    await isNext('Landescheinwerfer aus');
    set({ landL: 0, landR: 0, noseTo: 0, belts: 0 });
    await sleep(500);
    set({ pa: 23150 });
    await hears('en: One thousand to go');
    set({ pa: 24000, vs: 0, fm: 3, vert: 10 });
    await isPhase('Reiseflug');
    await isNext('Treibstoff prüfen');

    // A failure cuts in and is explained
    await quiet();
    set({ e2: 0 });
    raw('L:A32NX_MASTER_WARNING', 1);
    await hears('Achtung: Triebwerk ausgefallen. Mit einem Triebwerk');
    await tap('Was passiert gerade?');
    await until('summary', async () => (await pad.textContent('#alerts')).includes('Wir fliegen in 24.000 Fuß mit 290 Knoten.'));
    await shot('04-stoerung');
    set({ e2: 1 });
    raw('L:A32NX_MASTER_WARNING', 0);
    // The line may come before the light.
    await quiet();
    raw('L:A32NX_Ewd_LOWER_LEFT_LINE_1', 220020501);
    await sleep(150);
    raw('L:A32NX_MASTER_CAUTION', 1);
    await hears('Achtung: Rechner der Flugautomatik');
    assert(!(await pad.evaluate(() => window.spoken.some((x) => x.includes('MASTER CAUT')))));
    raw('L:A32NX_Ewd_LOWER_LEFT_LINE_1', 0);
    raw('L:A32NX_MASTER_CAUTION', 0);

    await tap('Erledigt');
    await tap('Erledigt');
    set({ destQnh: 1015, dh: 200, mda: 0, fm: 4, vs: -1800, pa: 9000, ba: 9054, vert: 23, slp: 1015, cas: 250, cloud: 0 });
    await isPhase('Sinkflug');
    await isNext('Autobrake');
    set({ brk: 2, belts: 1, landL: 1, landR: 1, pa: 5600, ba: 5654 });
    await isNext('QNH');
    set({ qnhMode: 1, qnh: 1018, fm: 5, agl: 4000 });
    await isPhase('Anflug');
    await until('wrong QNH', async () => (await pad.textContent('.big .hint')).includes('1015 hPa, eingestellt ist 1018'));
    set({ qnh: 1015, flaps: 1, ls: 1 });
    await isNext('bereit für die Checkliste'); // the second flap step comes later and does not hold it up
    set({ agl: 2100, pa: 2300, ba: 2354, vert: 31, lat: 31, vs: -700, cas: 160 });
    await isPhase('Landung');
    await isNext('Fahrwerk ausfahren');
    set({ agl: 1400 });
    await hears('Das Fahrwerk ist noch drin');
    // Go around, then a second approach
    set({ fm: 6, tla1: 45, tla2: 45, fwc: 5, vs: 1500 });
    await isPhase('Durchstarten');
    assert(!(await pad.evaluate(() => window.spoken.some((x) => x.includes('Startlauf')))), 'a go-around is not a take-off');
    set({ tla1: 25, tla2: 25, fwc: 6, agl: 3500, pa: 4000 });
    await sleep(1200);
    set({ fm: 5, agl: 2100, vs: -700, gear: 1, gearL: 1, gearR: 1, gearC: 1, splr: 1, flaps: 4, noseTo: 1, cabin: 0 }); // FlyByWire clears the cabin report with every new phase
    await isPhase('Landung');
    await isNext('Kabine');
    set({ cabin: 1 });
    await isNext('bereit für die Checkliste');
    await quiet();
    await readList(0);
    set({ fwc: 7, agl: 400 });
    await sleep(300);
    await quiet();
    set({ fwc: 8, gnd: 1, agl: 8, vs: 0, gs: 130, cas: 130, fcdc4: 2 ** 10 + 2 ** 11, rev1: 1, rev2: 1, tla1: -20, tla2: -20 });
    await hears('Reverse green');
    set({ decel: 1 });
    await hears('Decel');
    set({ cas: 68, gs: 68, fwc: 9 });
    await hears('Seventy knots');
    set({ cas: 0, gs: 15, rev1: 0, rev2: 0, decel: 0, tla1: 0, tla2: 0, fcdc4: 0 });
    await isPhase('Nach der Landung');
    await isNext('Störklappen');
    set({ splr: 0, landL: 0, landR: 0, noseTo: 0, strobe: 1, flaps: 0, radar: 1, pws: 0, apuMaster: 1, apuAvail: 1 });
    await isNext('bereit für die Checkliste');
    set({ gs: 0, park: 1 });
    await isPhase('Parken');
    await isNext('Triebwerke abstellen');
    set({ master1: 0, master2: 0, e1: 0, e2: 0, n11: 0, n12: 0, beacon: 0, belts: 0, p2: 0, p3: 0, p5: 0, p6: 0, ctr1: 0, ctr2: 0, fwc: 10 });
    await isNext('bereit für die Checkliste');
    await quiet();
    await readList(0);
    await isPhase('Flugzeug verlassen');
    await tap('Stattdessen nächsten Flug'); // also while the warning computer still thinks of the old one
    await isPhase('Cockpit vorbereiten');
    await sleep(2500);
    assert.equal(await phase(), 'Cockpit vorbereiten');
    set({ fwc: 8 });
    await isPhase('Landung');
    set({ fwc: 9 });
    await isPhase('Parken');
    set({ fwc: 10 });
    await isNext('bereit für die Checkliste');
    await quiet();
    await readList(0);
    await isPhase('Flugzeug verlassen');
    set({ fwc: 1 }); // the warning computer forgets the flight after five minutes, the copilot must not
    await sleep(1200);
    assert.equal(await phase(), 'Flugzeug verlassen');
    // HomePit starts again: still the same flight. The simulator starts again while nobody looks: another one.
    const pause = Number(process.env.PAUSE || 5) * 1000;
    const gap = async (ms, what) => {
      server.kill();
      await until('no steps without values', async () => (await pad.textContent('#now')).includes('keine Daten vom Simulator'), 25000);
      what?.();
      await sleep(ms);
      server = serve();
      await until('connected again', async () => !(await pad.textContent('#now')).includes('keine Daten vom Simulator'), 25000);
      await sleep(1500);
    };
    await gap(pause);
    assert.equal(await phase(), 'Flugzeug verlassen', 'the same flight goes on');
    errors.length = 0; // the browser complains about the PC that was gone
    set({ ir1: 0, ir2: 0, ir3: 0, oxyOff: 1, apuMaster: 0, emer: 2, smoke: 2 });
    await isNext('Batterien ausschalten');
    set({ bat1: 0, bat2: 0 });
    await isNext('bereit für die Checkliste');
    await quiet();
    await readList(0);
    await hears('en: oxygen');
    await tap('Stattdessen nächsten Flug');
    await isPhase('Cockpit vorbereiten');

    // German checklists, and the layout on a phone
    await tap('Checklisten-Sprache: Englisch');
    await pad.click('button:has-text("Triebwerke anlassen")');
    await page.setViewportSize({ width: 390, height: 844 });
    await sleep(400);
    await shot('05-handy');
    assert(await pad.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no sideways scrolling on a phone');
    assert.deepEqual(simLog.filter((l) => /^\["(set|store|trigger)"/.test(l)), [], 'the copilot changes nothing in the aircraft');
    assert.deepEqual(errors, []);
    set({ gnd: 0, fwc: 6, agl: 5000 });
    await sleep(2500);
    assert.notEqual(await phase(), 'Cockpit vorbereiten');
    await gap(1000, () => { sim.kill(); sim = load(); set({ gnd: 1, fwc: 1, agl: 8 }); for (const [k, x] of all) put(k, x); });
    assert.equal(await phase(), 'Cockpit vorbereiten', 'another flight starts from the beginning');
    errors.length = 0;
    console.log('OK');
  } finally {
    if (errors.length) console.error(errors.join('\n').slice(0, 2000));
    await browser.close();
    sim.kill();
    server.kill();
    await sleep(200);
    execFileSync(bin, ['-package', pkg, '-uninstall'], { env });
  }
})().catch((e) => { console.error(e); process.exit(1); });
