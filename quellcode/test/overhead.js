// End-to-end check of the overhead panel, and a comparison with the cockpit model of the real aircraft:
// every pushbutton's lights and every variable it writes are worked out from FlyByWire's XML and compared with the page.
// Usage: PORT=8393 node overhead.js <flypad-remote binary> <screenshot dir> <folder with the XML files>
//   XML, from FlyByWire's repository (fbw-a32nx/src): A320_NEO_INTERIOR.xml, Airbus.xml, A32NX_Interior_{Generics,Misc,Elec,EFCS,ADIRS,Fire}.xml
const { spawn } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, shots, xmlDir] = process.argv.slice(2);
const port = Number(process.env.PORT || 8393);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const env = { ...process.env, XDG_CONFIG_HOME: path.join(shots, 'cfg') };
const pkg = path.join(shots, 'aircraft');
const script = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js');
const pad = path.join(pkg, 'html_ui/Pages/VCockpit/Instruments/A32NX/EFB/efb.js');
for (const f of [script, pad]) {
  fs.mkdirSync(path.dirname(f), { recursive: true });
  fs.writeFileSync(f, '// original\n');
}
fs.writeFileSync(path.join(pkg, 'layout.json'), JSON.stringify({ content: [script, pad].map((f) => ({ path: path.relative(pkg, f), size: 12, date: 1 })) }));

// ---- cockpit model ----
const read = (f) => fs.readFileSync(path.join(xmlDir, f), 'utf8').replace(/<!--[\s\S]*?-->/g, '');
const interior = read('A320_NEO_INTERIOR.xml');
const templates = {};
for (const f of ['Airbus.xml', ...['Generics', 'Misc', 'Elec', 'EFCS', 'ADIRS', 'Fire'].map((n) => `A32NX_Interior_${n}.xml`)]) {
  for (const m of read(f).matchAll(/<Template Name\s*=\s*"(\w+)">([\s\S]*?)<\/Template>/g)) templates[m[1]] = m[2];
}
const params = (body) => {
  const out = {};
  for (const m of body.matchAll(/<(\w+)>([^<]*)<\/\1>/g)) out[m[1]] ??= m[2].replace(/&gt;/g, '>').replace(/&lt;/g, '<').replace(/&amp;/g, '&').trim();
  // Codes may hold a bare ">" and flags are empty elements.
  for (const m of body.matchAll(/<(\w+)\s*\/>/g)) out[m[1]] ??= 'True';
  return out;
};
const fill = (text, p) => text.replace(/#(\w+)#/g, (_, k) => p[k] ?? '');
/** Follows a template down to FBW_Push_Toggle and returns its final parameters. */
function resolve(name, p) {
  if (name === 'FBW_Push_Toggle' || name === 'FBW_Covered_Push_Toggle') return p;
  const [head, ...uses] = templates[name].split(/<UseTemplate Name="/);
  const use = uses.find((u) => u.startsWith('FBW_Push_Toggle'));
  const all = { ...params(head), ...p };
  for (const k in all) all[k] = fill(all[k], all);
  const inner = params(use.split('</UseTemplate>')[0]);
  for (const k in inner) inner[k] = fill(inner[k], all);
  return resolve('FBW_Push_Toggle', { ...all, ...inner });
}
const nodes = {};
for (const m of interior.matchAll(/<UseTemplate Name="(\w+)">([\s\S]*?)<\/UseTemplate>/g)) {
  const p = params(m[2]);
  const t = p.ANIM_TEMPLATE || m[1];
  const block = interior.slice(0, m.index).split('<DefaultTemplateParameters>').pop();
  if (t === 'FBW_Airbus_FIRE_AGENT') Object.assign(p, { TYPE: params(block).TYPE, ID: params(block).ID });
  if (!/^FBW_(Push_Toggle|Covered_Push_Toggle|AIRBUS_Push_(ELAC|SEC|FAC)_Template|Airbus_(FIRE_AGENT|ADIRS_(IR|ADR)_Button|(?:APU|Engine|External|Battery)_\w+_Switch|Fuel_\w+|AntiIce_\w+|Probes_Window_Heat))$/.test(t)) continue;
  const r = resolve(t, p);
  if (/_(ELAC|SEC|FAC)_/.test(t) && p.ID !== '1') r.NODE_ID += p.ID; // the template numbers them from the second on
  nodes[(p.NODE_ID || r.NODE_ID).replace('PUSH_OVHD_', '')] = r;
}
const bus = '(L:A32NX_OVHD_INTLT_ANN) 0 == (L:A32NX_ELEC_DC_2_BUS_IS_POWERED, Bool) and';
function lampCode(p, n) {
  if (p[`DISABLE_SEQ${n}`]) return '0';
  let code = p[`SEQ${n}_CODE`];
  if (code === undefined && n === 2 && p.TOGGLE_SIMVAR) code = `(${p.TOGGLE_SIMVAR}, Bool)${p.INVERTED ? ' !' : ''}`;
  return `${code ? `${code} ${bus} or` : bus} ${p[`SEQ${n}_POWERED`] ?? 1} and ${p.SEQ_POWERED ?? 1} and`;
}
const pressCode = (p) => (p.TOGGLE_SIMVAR ? `(${p.TOGGLE_SIMVAR}, Bool) ! (>${p.TOGGLE_SIMVAR})` : p.LEFT_SINGLE_CODE);
/** Small interpreter for the simulator's reverse Polish notation. */
function rpn(code, get) {
  const tokens = code.match(/\([^)]*\)|if\{|els\{|\}|[^\s(){}]+/g) || [];
  const st = [];
  const reg = {};
  const writes = {};
  let i = 0;
  const skip = () => { for (let d = 1; d;) { const t = tokens[i++]; if (/\{$/.test(t)) d++; else if (t === '}') d--; } };
  let lastIf = true;
  while (i < tokens.length) {
    const t = tokens[i++];
    const two = (f) => { const b = st.pop(); st.push(Number(f(st.pop(), b))); };
    if (t.startsWith('(>')) { const k = t.slice(2, -1).split(',')[0]; writes[k] = /^K:/.test(k) ? st.splice(-2) : st.pop(); }
    else if (t.startsWith('(')) { const k = t.slice(1, -1).split(',')[0].trim(); st.push(writes[k] ?? get(k)); }
    else if (t === 'if{') { lastIf = !!st.pop(); if (!lastIf) skip(); }
    else if (t === 'els{') { if (lastIf) skip(); }
    else if (t === '}') { /* end of the branch taken; "els{" after it looks at lastIf */ }
    else if (t === '!') st.push(Number(!st.pop()));
    else if (t === 'and' || t === '&&') two((a, b) => !!a && !!b);
    else if (t === 'or' || t === '||') two((a, b) => !!a || !!b);
    else if (t === '==') two((a, b) => a === b);
    else if (t === '<') two((a, b) => a < b);
    else if (t === '>') two((a, b) => a > b);
    else if (t === '%') two((a, b) => a % b);
    else if (t === '+') two((a, b) => a + b);
    else if (/^sp?\d$/.test(t)) { reg[t.at(-1)] = t[1] === 'p' ? st.pop() : st.at(-1); }
    else if (/^l\d$/.test(t)) st.push(reg[t[1]]);
    else { assert(!Number.isNaN(Number(t)), `unknown token ${t} in ${code}`); st.push(Number(t)); }
  }
  return { value: st.at(-1), writes };
}

// Cockpit node: name of the button on the page.
const pairs = {
  ELEC_BAT1: 'ELEC BAT 1', ELEC_BAT2: 'ELEC BAT 2', ELEC_GEN1: 'ELEC GEN 1', ELEC_GEN2: 'ELEC GEN 2', ELEC_APUGEN: 'ELEC APU GEN', ELEC_EXTPWR: 'ELEC EXT PWR',
  ELEC_COMMERCIAL: 'ELEC COMMERCIAL', ELEC_GALYCAB: 'ELEC GALY & CAB', ELEC_IDG1: 'ELEC IDG 1', ELEC_IDG2: 'ELEC IDG 2', ELEC_BUSTIE: 'ELEC BUS TIE', ELEC_ACESSFEED: 'ELEC AC ESS FEED',
  AIRCOND_ENG1BLEED: 'AIR COND ENG 1 BLEED', AIRCOND_ENG2BLEED: 'AIR COND ENG 2 BLEED', AIRCOND_APUBLEED: 'AIR COND APU BLEED', AIRCOND_PACK1: 'AIR COND PACK 1', AIRCOND_PACK2: 'AIR COND PACK 2',
  AIRCOND_HOTAIR: 'AIR COND HOT AIR', AIRCOND_RAMAIR: 'AIR COND RAM AIR', APU_MASTERSW: 'APU MASTER SW', APU_START: 'APU START',
  FUEL_XFEED: 'FUEL X FEED', FUEL_MODESEL: 'FUEL MODE SEL', FUEL_LTKPUMPS1: 'FUEL L TK PUMP 1', FUEL_LTKPUMPS2: 'FUEL L TK PUMP 2', FUEL_PUMP1: 'FUEL CTR TK L XFR', FUEL_PUMP2: 'FUEL CTR TK R XFR',
  FUEL_RTKPUMPS1: 'FUEL R TK PUMP 1', FUEL_RTKPUMPS2: 'FUEL R TK PUMP 2',
  FLTCTL_ELAC: 'FLT CTL ELAC 1', FLTCTL_SEC: 'FLT CTL SEC 1', FLTCTL_FAC: 'FLT CTL FAC 1', FLTCTL_ELAC2: 'FLT CTL ELAC 2', FLTCTL_SEC2: 'FLT CTL SEC 2', FLTCTL_SEC3: 'FLT CTL SEC 3', FLTCTL_FAC2: 'FLT CTL FAC 2',
  ADIRS_IR1: 'ADIRS IR 1', ADIRS_IR2: 'ADIRS IR 2', ADIRS_IR3: 'ADIRS IR 3', ADIRS_1: 'ADIRS ADR 1', ADIRS_2: 'ADIRS ADR 2', ADIRS_3: 'ADIRS ADR 3', ADIRS: 'ON BAT',
  EVAC_COMMAND: 'EVAC COMMAND', EMERELECPWR_GEN1: 'EMER ELEC PWR GEN 1 LINE', EMERELECPWR_RAT: 'EMER ELEC PWR RAT & EMER GEN',
  HYD_ENG1PUMP: 'HYD GREEN ENG 1 PUMP', HYD_ENG2PUMP: 'HYD YELLOW ENG 2 PUMP', HYD_ELECPUMP: 'HYD BLUE ELEC PUMP', HYD_PTU: 'HYD PTU', HYD_ELECPUMPY: 'HYD YELLOW ELEC PUMP',
  HYD_BLUEPUMP: 'MAINTENANCE BLUE PUMP OVRD', HYD_G: 'MAINTENANCE LEAK MEAS G', HYD_B: 'MAINTENANCE LEAK MEAS B', HYD_Y: 'MAINTENANCE LEAK MEAS Y', ENG_FADEC1: 'MAINTENANCE FADEC 1 GND PWR', ENG_FADEC2: 'MAINTENANCE FADEC 2 GND PWR',
  PUSH_OXYGEN_TWRRESET: 'MAINTENANCE OXYGEN TMR RESET', VENTILATION_BLOWER: 'VENTILATION BLOWER', VENTILATION_EXTRACT: 'VENTILATION EXTRACT', VENTILATION_CABFANS: 'VENTILATION CAB FANS',
  ENGMANSTART_1: 'ENG MAN START ENG 1', ENGMANSTART_2: 'ENG MAN START ENG 2', ANTIICE_ENG1: 'ANTI ICE ENG 1', ANTIICE_ENG2: 'ANTI ICE ENG 2', ANTIICE_WING: 'ANTI ICE WING', PROBESWINDOW: 'ANTI ICE PROBE/ WINDOW HEAT',
  FIRE_ENG1_AGENT1: 'FIRE ENG1 AGENT 1', FIRE_ENG1_AGENT2: 'FIRE ENG1 AGENT 2', FIRE_ENG2_AGENT1: 'FIRE ENG2 AGENT 1', FIRE_ENG2_AGENT2: 'FIRE ENG2 AGENT 2', FIRE_AGENT: 'FIRE APU AGENT 1',
  GPWS_TERR: 'GPWS TERR', GPWS_SYS: 'GPWS SYS', GPWS_GSMODE: 'GPWS G/S MODE', GPWS_FLAP: 'GPWS FLAP MODE', GPWS_LDG: 'GPWS LDG FLAP 3', OXYGEN_PASSENGER: 'OXYGEN PASSENGER', OXYGEN_CREW: 'OXYGEN CREW SUPPLY',
  CALLS_EMER: 'CALLS EMER', CABINPRESS_MODESEL: 'CABIN PRESS MODE SEL', CABINPRESS_DITCHING: 'CABIN PRESS DITCHING',
  COCKPITDOORVIDEO: 'COCKPIT DOOR VIDEO', SVGEINT: 'MAINTENANCE SVCE INT OVRD', AVIONICS_COMPLT: 'MAINTENANCE AVIONICS COMPT LT', APU_AUTOEXITING_TEST: 'MAINTENANCE APU AUTO EXTING TEST',
};

(async () => {
  const server = spawn(bin, ['-package', pkg, '-no-browser', '-port', port], { env, stdio: ['ignore', 'pipe', 'pipe'] });
  let out = '';
  server.stdout.on('data', (d) => (out += d));
  server.stderr.on('data', (d) => (out += d));
  await sleep(800);
  let log = [];
  let sim;
  const state = {};
  const set = (n, val) => { state[n] = val; sim.stdin.write(`var ${n}\t${JSON.stringify(val)}\n`); };
  const startSim = () => {
    sim = spawn('node', [path.join(__dirname, 'fake-sim.js'), script]);
    let rest = '';
    sim.stdout.on('data', (d) => {
      const lines = (rest + d).split('\n');
      rest = lines.pop();
      for (const l of lines) {
        const m = JSON.parse(l);
        log.push(m);
        if (m[0] === 'set' && m[1].startsWith('L:')) state[m[1]] = m[3];
      }
    });
    sim.stderr.on('data', (d) => console.error('sim:', d.toString()));
  };
  startSim();
  const browser = await chromium.launch();
  try {
    const ctx = await browser.newContext({ viewport: { width: 1180, height: 820 }, hasTouch: true, deviceScaleFactor: 2 });
    const page = await ctx.newPage();
    page.setDefaultTimeout(5000);
    const crashes = [];
    page.on('pageerror', (e) => crashes.push(e.stack));
    const key = fs.readFileSync(path.join(shots, 'cfg/FlyPadRemote/key.txt'), 'utf8').trim();
    await page.goto(`http://localhost:${port}/?k=${key}`);
    await page.goto(`http://localhost:${port}/_app/overhead.html`);
    await page.waitForSelector('body:not(.offline)', { timeout: 10000 });
    await sleep(600);
    assert.deepEqual(log.filter((l) => l[0] === 'set' || l[1] === 'TRIGGER_KEY_EVENT'), [], 'opening the page changes nothing');

    // ---- lights, against the cockpit model, in random aircraft states ----
    const used = new Set();
    for (const [node, id] of Object.entries(pairs)) {
      assert(nodes[node], `${node} is in the cockpit model`);
      assert.equal(await page.locator(`[data-id="${id}"]`).count(), 1, `${id} is on the page`);
      for (const n of [1, 2]) for (const m of lampCode(nodes[node], n).matchAll(/\(([^>][^,)]*)/g)) used.add(m[1].trim());
    }
    const get = (k) => (k === 'E:ABSOLUTE TIME' ? 0.9 : state[k.replace(/^A:/, '')] ?? 0);
    let seed = 7;
    const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
    const wrong = new Set();
    let compared = 0;
    let lit = 0;
    for (let round = 0; round < 24; round++) {
      for (const k of used) {
        if (k.startsWith('E:')) continue;
        const n = k.replace(/^A:/, '');
        const val = /TANK WEIGHT/.test(n) ? Math.round(random() * 14000) : /PRESSURE/.test(n) ? Math.round(random() * 12)
          : /INTLT_ANN$/.test(n) ? (round % 6 === 0 ? 0 : 1) : /BUS_IS_POWERED/.test(n) ? Number(random() < 0.75) : Number(random() < 0.5);
        set(n, val);
      }
      await sleep(450);
      const shown = await page.evaluate(() => Object.fromEntries([...document.querySelectorAll('.korry')].map((b) => [b.dataset.id, [...b.querySelectorAll('span')].map((s) => [s.textContent, s.classList.contains('on')])])));
      for (const [node, id] of Object.entries(pairs)) {
        [1, 2].forEach((n) => {
          const [text, on] = shown[id][n - 1];
          if (!text) return; // no such legend on this button
          compared++;
          if (on) lit++;
          const code = lampCode(nodes[node], n);
          if (!!rpn(code, get).value !== on) wrong.add(`${id} "${text}": page ${on}, cockpit ${!on}: ${code}`);
        });
      }
    }
    assert.deepEqual([...wrong], [], 'all lights match the cockpit');
    console.log(`lights: ${Object.keys(pairs).length} buttons, ${compared} comparisons (${lit} lit), all equal`);

    // ---- what a tap writes, against the cockpit model ----
    let presses = 0;
    for (const [node, id] of Object.entries(pairs)) {
      const b = page.locator(`[data-id="${id}"]`);
      if (await b.isDisabled()) continue;
      for (let turn = 0; turn < 1 + Number(/FLTCTL|FUEL|APU_M/.test(node)); turn++) {
        if (node.startsWith('FIRE')) set(`L:A32NX_FIRE_BUTTON_${id.split(' ')[1]}`, 1);
        if (node === 'APU_START') await sleep(1100); // the page still shows its own last press of MASTER SW
        if (node === 'APU_START') set('L:A32NX_OVHD_APU_MASTER_SW_PB_IS_ON', 1);
        if (node === 'ELEC_EXTPWR') set('L:A32NX_EXT_PWR_AVAIL:1', 1);
        await sleep(200);
        const want = rpn(pressCode(nodes[node]), get).writes;
        log = [];
        if (await b.evaluate((e) => e.classList.contains('guard'))) {
          await b.tap();
          await sleep(60);
          assert.deepEqual(log, [], `${id}: the first tap only opens the cover`);
        }
        await b.tap();
        await sleep(120);
        const got = {};
        for (const l of log) if (l[0] === 'set') got[l[1]] = Number(l[3]); else if (l[1] === 'TRIGGER_KEY_EVENT') (got[`K:2:${l[2]}`] = [l[5], l[4]]);
        for (const k of Object.keys(want)) {
          if (k.startsWith('L:')) assert.equal(got[k], want[k], `${id} writes ${k}`);
          else if (k === 'K:FUELSYSTEM_VALVE_TOGGLE') assert(Object.keys(got).some((g) => /VALVE_(OPEN|CLOSE)$/.test(g) && got[g] === want[k].at(-1)), `${id} moves its valve`);
          else if (k === 'K:FUELSYSTEM_PUMP_TOGGLE') assert(Object.keys(got).some((g) => /PUMP_(ON|OFF)$/.test(g) && got[g] === want[k].at(-1)), `${id} switches its pump`);
          else assert(k in got, `${id} sends ${k}, got ${JSON.stringify(got)}`);
          if (k.startsWith('K:2:')) assert.deepEqual(got[k], want[k], `${id} ${k}`);
        }
        for (const k of Object.keys(got)) if (k.startsWith('L:')) assert(k in want, `${id} must not write ${k}`);
        presses++;
        await sleep(node === 'HYD_BLUEPUMP' ? 500 : 0);
      }
    }
    console.log(`taps: ${presses}, all write what the cockpit button writes`);

    // ---- switches, held buttons, sliders ----
    const tap = async (id, text) => { log = []; await page.locator(`[data-id="${id}"] button`, { hasText: new RegExp(`^${text}$`) }).tap(); await sleep(350); return log.map((l) => (l[0] === 'set' ? [l[1], l[3]] : l.slice(2))); };
    assert.deepEqual(await tap('EXT LT STROBE', 'AUTO'), [['L:STROBE_0_AUTO', 0], ['K:STROBES_OFF', 0], ['L:STROBE_0_AUTO', 1], ['K:STROBES_ON', 0]]);
    assert.deepEqual(await tap('EXT LT LAND L', 'ON'), [['B:LIGHTING_LANDING_2_Set', 0]]);
    assert.deepEqual(await tap('EXT LT NOSE', 'TAXI'), [['B:LIGHTING_LANDING_1_Set', 1]]);
    for (const [t, x] of [['ON', 1], ['OFF', 0]]) assert.deepEqual(await tap('EXT LT RWY TURN OFF', t), [['A:LIGHT TAXI:2', x], ['A:LIGHT TAXI:3', x]]);
    assert.deepEqual(await tap('ADIRS IR 2 MODE', 'NAV'), [['L:A32NX_OVHD_ADIRS_IR_2_MODE_SELECTOR_KNOB', 1]]);
    assert.deepEqual(await tap('WIPER L', 'SLOW'), [['K:ELECTRICAL_CIRCUIT_TOGGLE', 77], ['ELECTRICAL_CIRCUIT_POWER_SETTING_SET', false, 77, 75, 0]]);
    log = [];
    const test = page.locator('[data-id="FIRE TEST ENG1"]');
    await test.scrollIntoViewIfNeeded();
    const box = await test.boundingBox();
    await page.mouse.move(box.x + 10, box.y + 10);
    await page.mouse.down();
    await sleep(200);
    await page.mouse.up();
    await sleep(150);
    assert.deepEqual(log.filter((l) => l[0] === 'set').map((l) => [l[1], l[3]]), [['L:A32NX_FIRE_TEST_ENG1', 1], ['L:A32NX_FIRE_TEST_ENG1', 0]], 'held button');
    set('L:A32NX_FIRE_BUTTON_ENG2', 0);
    set('L:A32NX_FIRE_GUARD_ENG2', 0);
    await sleep(1200);
    log = [];
    await page.locator('[data-id="FIRE ENG2"]').tap();
    await sleep(200);
    assert.deepEqual(log.map((l) => [l[1], l[3]]), [['L:A32NX_FIRE_GUARD_ENG2', 1]], 'the fire pushbutton needs its cover open');
    await page.locator('[data-id="AIR COND COCKPIT"]').fill('200');
    await sleep(300);
    assert.equal(state['L:A32NX_OVHD_COND_CKPT_SELECTOR_KNOB'], 200);

    await test.scrollIntoViewIfNeeded();
    Object.assign(box, await test.boundingBox());
    // ---- a held button when the simulator goes away ----
    await page.mouse.move(box.x + 10, box.y + 10);
    await page.mouse.down();
    await sleep(150);
    sim.kill();
    await sleep(300);
    await page.mouse.up();
    assert(await page.evaluate(() => document.body.classList.contains('offline')));
    log = [];
    startSim();
    await page.waitForSelector('body:not(.offline)', { timeout: 10000 });
    await sleep(300);
    assert(log.some((l) => l[1] === 'L:A32NX_FIRE_TEST_ENG1' && l[3] === 0), 'released after reconnecting');

    // ---- pictures: aircraft on battery power with external power available ----
    const normal = { ELEC_AC_1: 1, ELEC_AC_2: 1, ELEC_AC_ESS_SHED: 1, ELEC_DC_BAT: 1, ELEC_DC_2: 1, ELEC_DC_ESS: 1 };
    for (const k in normal) set(`L:A32NX_${k}_BUS_IS_POWERED`, 1);
    for (const m of fs.readFileSync(path.join(__dirname, '../web/overhead.js'), 'utf8').matchAll(/'(A32NX_\w+_(?:IS_AUTO|IS_ON|IS_NORMAL))'/g)) set(`L:${m[1]}`, 1);
    for (const i of [1, 2, 3]) { set(`L:A32NX_OVHD_ADIRS_IR_${i}_PB_IS_ON`, 1); set(`L:A32NX_OVHD_ADIRS_ADR_${i}_PB_IS_ON`, 1); set(`L:A32NX_SEC_${i}_PUSHBUTTON_PRESSED`, 1); }
    for (const i of [1, 2]) { for (const c of ['ELAC', 'FAC']) set(`L:A32NX_${c}_${i}_PUSHBUTTON_PRESSED`, 1); set(`L:A32NX_ELAC_${i}_DIGITAL_OP_VALIDATED`, 1); set(`L:A32NX_FAC_${i}_HEALTHY`, 1); set(`L:A32NX_ELEC_BAT_${i}_POTENTIAL`, 25.8); set(`L:A32NX_OVHD_ELEC_BAT_${i}_PB_IS_AUTO`, 1); set(`GENERAL ENG MASTER ALTERNATOR:${i}`, 1); set(`L:A32NX_OVHD_ELEC_ENG_GEN_${i}_PB_HAS_FAULT`, 1); }
    set('L:A32NX_EXT_PWR_AVAIL:1', 1); set('L:A32NX_OVHD_INTLT_ANN', 1); set('L:A32NX_EVAC_COMMAND_TOGGLE', 1); set('APU GENERATOR SWITCH:1', 1);
    set('L:A32NX_VENTILATION_BLOWER_TOGGLE', 1); set('L:A32NX_VENTILATION_EXTRACT_TOGGLE', 1); set('L:A32NX_OVHD_PNEU_APU_BLEED_PB_IS_ON', 0);
    for (const n of ['G', 'B', 'Y']) set(`L:A32NX_OVHD_HYD_LEAK_MEASUREMENT_${n}_PB_IS_AUTO`, 1);
    set('L:A32NX_OVHD_HYD_EPUMPY_OVRD_IS_ON', 0); set('L:A32NX_OVHD_PRESS_DITCHING_PB_IS_ON', 0); set('L:A32NX_RCDR_GROUND_CONTROL_ON', 0);
    await sleep(700);
    await page.screenshot({ path: path.join(shots, 'overhead-tablet.png'), fullPage: true });
    await page.locator('[data-id="INT LT ANN LT"] button').first().tap();
    await sleep(400);
    await page.screenshot({ path: path.join(shots, 'overhead-lighttest.png'), fullPage: true });
    await page.locator('[data-id="INT LT ANN LT"] button').nth(1).tap();
    for (const [w, h, file] of [[390, 844, 'phone'], [820, 1180, 'portrait'], [1920, 1080, 'desktop']]) {
      await page.setViewportSize({ width: w, height: h });
      await sleep(300);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `no sideways scrolling at ${w}`);
      await page.screenshot({ path: path.join(shots, `overhead-${file}.png`), fullPage: true });
    }
    // ---- on a phone the first tap only enlarges, the second one works the button ----
    await page.setViewportSize({ width: 390, height: 844 });
    // Right after the change of the size the page may take the first tap for the end of a drag.
    for (let i = 0; i < 5 && (await page.locator('[data-id="HYD PTU"]').boundingBox()).width > 14; i++) { await page.getByLabel('Ganzes Panel zeigen').tap({ force: true }); await sleep(700); }
    const hyd = page.locator('[data-id="HYD PTU"]');
    const spot = async () => { const r = await hyd.boundingBox(); return [r.x + r.width / 2, r.y + r.height / 2, r.width]; };
    let [x, y, w0] = await spot();
    log = [];
    await page.touchscreen.tap(x, y);
    await sleep(500);
    assert.deepEqual(log, [], 'the first tap writes nothing');
    let w1;
    [x, y, w1] = await spot();
    assert(w1 > 40 && w0 < 14, `enlarged from ${w0} to ${w1}`);
    assert(Math.abs(x - 195) < 60 && y > 200 && y < 650, `the spot is in the middle: ${x} ${y}`);
    await page.screenshot({ path: path.join(shots, 'overhead-phone-zoom.png') });
    await page.touchscreen.tap(x, y);
    await sleep(300);
    assert.deepEqual(log.map((l) => l[1]), ['L:A32NX_OVHD_HYD_PTU_PB_IS_AUTO'], 'the second one works it');

    // ---- turning a knob, covers, and the rear panel ----
    await page.setViewportSize({ width: 1400, height: 1080 });
    await page.getByLabel('Ganzes Panel zeigen').click({ force: true });
    await sleep(800);
    set('L:A32NX_OVHD_COND_FWD_SELECTOR_KNOB', 150);
    for (const n of ['CKPT', 'AFT']) set(`L:A32NX_OVHD_COND_${n}_SELECTOR_KNOB`, 150);
    for (const e of ['ENG1', 'APU', 'ENG2']) { set(`L:A32NX_FIRE_BUTTON_${e}`, 0); set(`L:A32NX_FIRE_GUARD_${e}`, 0); }
    await sleep(1300);
    await page.screenshot({ path: path.join(shots, 'overhead-front.png') });
    const dial = await page.locator('.dial', { has: page.locator('[data-id="AIR COND FWD CABIN"]') }).boundingBox();
    const [cx, cy, rr] = [dial.x + dial.width / 2, dial.y + dial.height / 2, dial.width / 3];
    await page.mouse.move(cx, cy - rr);
    await page.mouse.down();
    for (let a = 0; a <= 90; a += 10) await page.mouse.move(cx + rr * Math.sin(a * Math.PI / 180), cy - rr * Math.cos(a * Math.PI / 180));
    await sleep(200);
    await page.locator('[data-id="HYD BLUE ELEC PUMP"]').evaluate((e) => e.classList.add('open'));
    await page.locator('[data-id="EMER ELEC PWR MAN ON"]').evaluate((e) => e.classList.add('open'));
    for (const e of ['ENG1', 'APU', 'ENG2']) set(`L:A32NX_FIRE_BUTTON_${e}`, 0);
    set('L:A32NX_FIRE_GUARD_ENG1', 1); set('L:A32NX_FIRE_GUARD_ENG2', 0); set('L:A32NX_FIRE_GUARD_APU', 0);
    await sleep(400);
    await page.screenshot({ path: path.join(shots, 'overhead-turning.png') });
    await page.mouse.up();
    assert(Math.abs(state['L:A32NX_OVHD_COND_FWD_SELECTOR_KNOB'] - 250) <= 5, `a quarter turn is 100 of 300, got ${state['L:A32NX_OVHD_COND_FWD_SELECTOR_KNOB']}`);
    await page.getByLabel('Zwischen vorderem und hinterem').click();
    await sleep(900);
    await page.screenshot({ path: path.join(shots, 'overhead-rear.png') });
    await page.setViewportSize({ width: 1180, height: 820 });
    await page.goto(`http://localhost:${port}/#ovh`);
    await page.waitForSelector('iframe[data-view=ovh]');
    await sleep(1500);
    await page.screenshot({ path: path.join(shots, 'overhead-shell.png') });
    assert.deepEqual(crashes, []);
    console.log('OK');
  } finally {
    await browser.close();
    sim.kill();
    server.kill();
    fs.writeFileSync(path.join(shots, 'server.txt'), out);
  }
})().catch((e) => { console.error(e); process.exit(1); });
