// Opens the preview of the views on three pretend monitors, changes the setup while it runs and ends it.
// The pretend desktop is a single monitor, so the windows open without full screen here and are laid out by this script.
// Needs Xvfb, openbox, xdotool and ImageMagick. Usage: PORT=8396 node preview.js <flypad-remote binary> <aircraft package copy> <work dir>
const { spawn, execFileSync, execSync } = require('child_process');
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const [bin, pkg, dir] = process.argv.slice(2).map((p) => path.resolve(p));
const port = Number(process.env.PORT || 8396);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
fs.rmSync(dir, { recursive: true, force: true });
fs.mkdirSync(dir, { recursive: true });
const displays = [
  { Name: '\\\\.\\DISPLAY1', X: 960, Y: 0, W: 1720, H: 720, Inch: 34, Main: true, Scale: 1 },
  { Name: '\\\\.\\DISPLAY2', X: 0, Y: 0, W: 960, H: 540, Inch: 24, Scale: 1 },
  { Name: '\\\\.\\DISPLAY3', X: 2680, Y: 0, W: 960, H: 540, Inch: 24, Scale: 1 },
];
const chrome = path.join(dir, 'chrome.sh');
fs.writeFileSync(chrome, `#!/bin/sh\necho "$@" >> ${dir}/starts.txt\nfor a; do shift; [ "$a" = --start-fullscreen ] || set -- "$@" "$a"; done\nexec ${chromium.executablePath()} --no-sandbox --use-gl=angle --use-angle=swiftshader --enable-unsafe-swiftshader "$@" >/dev/null 2>&1\n`, { mode: 0o755 });
const running = path.join(dir, 'running');
const env = { ...process.env, DISPLAY: ':78', XDG_CONFIG_HOME: path.join(dir, 'cfg'), XDG_CACHE_HOME: path.join(dir, 'cache'), FLYPAD_DISPLAYS: JSON.stringify(displays), FLYPAD_SIM_RUNNING: running };
const base = `http://localhost:${port}`;
const x = (...a) => execFileSync('xdotool', a.map(String), { env, stdio: ['ignore', 'pipe', 'ignore'] }).toString().trim();
const find = () => { try { return x('search', '--onlyvisible', '--name', 'Vorschau').split('\n').filter(Boolean); } catch { return []; } };
const place = (id) => { const g = x('getwindowgeometry', '--shell', id); return ['X', 'Y', 'WIDTH', 'HEIGHT'].map((k) => Number(g.match(new RegExp(`^${k}=(-?\\d+)`, 'm'))[1])).join(); };
const until = async (test, text, ms = 20000) => { for (let t = 0; t < ms; t += 250) { const r = await test(); if (r) return r; await sleep(250); } throw new Error(text); };
const shot = (name) => execSync(`import -window root ${path.join(dir, name)}`, { env });

(async () => {
  const desktop = [spawn('Xvfb', [':78', '-screen', '0', '3640x720x24'], { stdio: 'ignore' })];
  await sleep(1000);
  desktop.push(spawn('openbox', [], { env, stdio: 'ignore' }));
  await sleep(700);
  const server = spawn(bin, ['-package', pkg, '-port', port, '-no-browser', '-browser', chrome], { env, stdio: ['ignore', 'inherit', 'inherit'] });
  try {
    await until(() => fetch(base).catch(() => null), 'the program runs');
    const key = fs.readFileSync(path.join(dir, 'cfg/FlyPadRemote/key.txt'), 'utf8').trim();
    const ask = async (body) => (await fetch(`${base}/monitors`, { method: body ? 'POST' : 'GET', headers: { Cookie: `flypad=${key}`, Origin: base }, body: body && JSON.stringify(body) })).json();
    const state = await ask();
    assert.match((await ask({ Do: 'show', View: 'free' })).Say, /für jeden Monitor/);
    const c = state.Setups[0];
    [c.Middle.On, c.Left.On, c.Right.On] = displays.map((d) => d.Name);
    const save = () => ask({ Do: 'save', Setups: state.Setups, Active: 0 });
    await save();
    assert.match((await ask({ Do: 'show', View: 'x' })).Say, /gibt es nicht/);
    const r = await ask({ Do: 'show', View: 'free' });
    assert.deepEqual([r.Say, r.Bad, r.Preview], ['', false, 'free']);
    await until(() => find().length === 3, 'three windows');
    const starts = fs.readFileSync(path.join(dir, 'starts.txt'), 'utf8').trim().split('\n');
    assert(starts.length === 3 && starts.every((l) => l.includes('--start-fullscreen')));
    await sleep(1000);
    const over = Object.fromEntries(find().map((id) => { // which monitor each window lies on
      const [px, py, w, h] = place(id).split(',').map(Number);
      return [displays.findIndex((d) => px >= d.X && px + w <= d.X + d.W && py >= d.Y && py + h <= d.Y + d.H), id];
    }));
    assert.deepEqual(Object.keys(over), ['0', '1', '2'], 'one window well inside each monitor');
    for (const [i, id] of Object.entries(over)) { x('windowsize', id, displays[i].W, displays[i].H); x('windowmove', id, displays[i].X, displays[i].Y); }
    await sleep(6500);
    shot('frei.png');
    assert.equal((await ask({ Do: 'show', View: 'cockpitmid' })).Preview, 'cockpitmid');
    await sleep(4000);
    shot('cockpit.png');
    assert.equal(find().length, 3, 'no further windows');

    c.Count = 2; // the left one goes away, and comes back
    await save();
    await until(() => find().length === 2, 'the left window closes');
    c.Count = 3;
    await sleep(1500);
    await save();
    await until(() => find().length === 3, 'the left window comes back');
    await sleep(1500);
    x('windowactivate', '--sync', find()[0]);
    x('key', 'Escape');
    await until(() => find().length === 0, 'Esc ends it on all monitors');
    assert.equal((await ask()).Preview, '');

    await sleep(1500);
    await ask({ Do: 'show', View: 'glass' });
    await until(() => find().length === 3, 'it opens again');
    await sleep(3000);
    fs.writeFileSync(running, '');
    await until(() => find().length === 0, 'it makes way for the simulator');
    assert.match((await ask({ Do: 'show', View: 'free' })).Say, /Simulator läuft/);
    console.log('ok');
  } finally {
    server.kill();
    try { execSync(`pkill -f -- '--user-data-dir=${dir}'`); } catch { /* none */ }
    for (const p of desktop.reverse()) p.kill();
  }
})().catch((e) => { console.error(e); process.exit(1); });
