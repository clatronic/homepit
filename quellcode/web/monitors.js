/* HomePit, view page: which monitors stand where. monitors.go does the arithmetic and writes it for the simulator.
 * SPDX-License-Identifier: GPL-3.0 */
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const make = (tag, set) => Object.assign(document.createElement(tag), set);
  const SHAPES = ['16:9', '21:9', '32:9'];
  const PLACES = [['FarLeft', 'Ganz links'], ['Left', 'Links'], ['Middle', 'Mitte'], ['Right', 'Rechts'], ['FarRight', 'Ganz rechts']];
  const INNER = { FarLeft: 'Left', FarRight: 'Right' }; // beside which one the outermost stand
  const SIDES = ['Left', 'Right', 'FarLeft', 'FarRight']; // each after its neighbour
  const sign = (place) => (place === 'Middle' ? 0 : /Left/.test(place) ? -1 : 1);
  const title = (place) => PLACES.find((p) => p[0] === place)[1];
  const num = (v) => String(v).replace('.', ',');
  let state = null;
  let busy = false;
  let timer = null;
  let run = 0;
  const now = () => state.Setups[state.Active];
  const outer = (c, place) => (INNER[place] ? !!c[place].On && outer(c, INNER[place]) : c.Count === 3 || (c.Count === 2 && c.Side === place.toLowerCase()));
  const used = (c, place) => place === 'Middle' || outer(c, place);

  async function ask(body) {
    const mine = ++run;
    busy = !!body;
    if (state) render();
    let next = null;
    try {
      const r = await fetch('/monitors', body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      if (r.ok) next = await r.json();
    } catch { /* shown below */ }
    if (mine !== run) return;
    busy = false;
    if (next && next.Bad && document.activeElement) document.activeElement.blur(); // a refused value goes back
    if (next) state = next;
    if (body || !next) tell(next ? next.Say : 'Keine Verbindung zum PC. Läuft HomePit dort noch?', !next || next.Bad);
    if (state) render();
  }
  function tell(text, bad) {
    $('say').textContent = text || '';
    $('say').className = bad ? 'bad' : '';
  }
  // The outermost places belong to the setup only with a monitor.
  function tidy(c) {
    for (const place of Object.keys(INNER)) {
      if (!c[place].On) c[place] = { Inch: 0, Shape: '', On: '', Fine: 0 };
      else if (!c[place].Inch) {
        const d = state.Displays.find((x) => x.Name === c[place].On);
        Object.assign(c[place], { Inch: (d && d.Inch) || 24, Shape: d ? shapeOf(d) : '16:9' });
      }
    }
  }
  const save = () => { tidy(now()); return ask({ Do: 'save', Setups: state.Setups, Active: state.Active }); };

  function segment(box, items, get, set) {
    for (const [value, text] of items) $(box).append(make('button', { type: 'button', textContent: text, onclick: () => { set(now(), value); save(); } }));
    return () => [...$(box).children].forEach((b, i) => b.setAttribute('aria-pressed', get(now()) === items[i][0]));
  }
  const segments = [
    segment('count', [[1, '1'], [2, '2'], [3, '3']], (c) => c.Count, (c, v) => { c.Count = v; }),
    segment('where', [['left', 'Links'], ['right', 'Rechts']], (c) => c.Side, (c, v) => { c.Side = v; }),
    segment('wider', [[false, 'Nur draußen'], [true, 'Front- und Seitenscheiben']], (c) => c.Wider, (c, v) => { c.Wider = v; }),
  ];
  // Leaves a field alone while someone types in it.
  const fill = (e, v) => { if (e !== document.activeElement) e.value = v; };
  const value = (e, set) => {
    e.onchange = () => {
      const v = e.type === 'number' ? e.valueAsNumber : e.value.trim();
      if (v === '' || Number.isNaN(v)) { e.blur(); render(); return; }
      set(now(), v);
      save();
    };
    return e;
  };
  value($('name'), (c, v) => { c.Name = v; });
  value($('distance'), (c, v) => { c.Distance = v; });

  const cards = {};
  for (const [place, name] of PLACES) {
    const card = make('section', { className: 'spot' });
    const row = (text, control, unit) => {
      const l = make('label', { textContent: text });
      if (unit) { const u = make('span', { className: 'unit' }); u.append(control, unit); l.append(u); } else l.append(control);
      return l;
    };
    const on = value(make('select', {}), (c, v) => {
      if (v === '-') { c[place].On = ''; return; }
      for (const [other] of PLACES) if (other !== place && c[other].On === v) c[other].On = c[place].On; // the two change places
      c[place].On = v;
      const d = state.Displays.find((x) => x.Name === v);
      if (!d) return;
      if (d.Inch) c[place].Inch = d.Inch;
      c[place].Shape = shapeOf(d);
    });
    const inch = value(make('input', { type: 'number', inputMode: 'decimal', min: 10, max: 100, step: 0.5 }), (c, v) => { c[place].Inch = v; });
    const shape = value(make('select', {}), (c, v) => { c[place].Shape = v; });
    for (const s of SHAPES) shape.append(new Option(s === '16:9' ? '16:9' : `${s} Widescreen`, s));
    const fine = value(make('input', { type: 'number', min: -120, max: 120, step: 0.5 }), (c, v) => { c[place].Fine = v; });
    card.append(make('h2', { textContent: name }), row('Monitor am PC', on), row('Größe', inch, 'Zoll'), row('Format', shape));
    if (place !== 'Middle') card.append(row('Feinabstimmung, plus dreht weiter nach außen', fine, 'Grad'));
    $('spots').append(card);
    cards[place] = { card, on, inch, shape, fine };
  }
  const shapeOf = (d) => SHAPES.map((s) => [s, Math.abs(Math.log((d.W / d.H) / (s.split(':')[0] / s.split(':')[1])))]).sort((a, b) => a[1] - b[1])[0][0];
  const display = (d) => `${(d.Name.match(/\d+$/) || [''])[0]}: ${d.W} × ${d.H}${d.Main ? ', Hauptmonitor' : ''}`;

  // How far around the outer pictures reach. The aircraft begins at about 137° behind the free view.
  const reach = (c) => Math.max(...SIDES.filter((place) => outer(c, place)).map((place) => state.Plan[place].Angle + Math.atan(Math.tan(state.Plan.Height * Math.PI / 360) * state.Plan[place].W / state.Plan[place].H) * 180 / Math.PI), 0);

  // The desk from above, to scale: eye, monitors and what each of them shows.
  function draw(c) {
    const p = state.Plan;
    const mid = p.Middle.W / 2;
    const list = [{ place: 'Middle', x: 0, y: -c.Distance, turn: 0, half: mid }];
    const edge = { Left: [mid + 1.5, -c.Distance], Right: [mid + 1.5, -c.Distance] }; // how far out the next one begins
    for (const place of SIDES) {
      if (!outer(c, place)) continue;
      const half = p[place].W / 2;
      const a = p[place].Stand * Math.PI / 180;
      const [x, y] = edge[INNER[place] || place];
      list.push({ place, turn: sign(place) * a, half, x: sign(place) * (x + half * Math.cos(a)), y: y + half * Math.sin(a) });
      edge[INNER[place] || place] = [x + (2 * half + 1.5) * Math.cos(a), y + (2 * half + 1.5) * Math.sin(a)];
    }
    const ends = (m) => [-1, 1].map((s) => [m.x + s * m.half * Math.cos(m.turn), m.y + s * m.half * Math.sin(m.turn)]);
    const all = [[0, 8], ...list.flatMap(ends)];
    const box = $('plan').getBoundingClientRect();
    const [w, h] = [box.width || 800, box.height || 300];
    const [x0, x1, y0, y1] = [Math.min(...all.map((q) => q[0])), Math.max(...all.map((q) => q[0])), Math.min(...all.map((q) => q[1])), Math.max(...all.map((q) => q[1]))];
    const side = w < 500 ? 78 : 120;
    const k = Math.min((w - 2 * side) / (x1 - x0), (h - 74) / (y1 - y0));
    const X = (x) => (w / 2 + (x - (x0 + x1) / 2) * k).toFixed(1);
    const Y = (y) => (50 + (y - y0) * k).toFixed(1);
    let svg = '';
    for (const m of list) {
      const [a, b] = ends(m);
      svg += `<path d="M${X(0)} ${Y(0)}L${X(a[0])} ${Y(a[1])}L${X(b[0])} ${Y(b[1])}z" fill="#7fd5ff" fill-opacity="${m.place === 'Middle' ? 0.16 : 0.09}"/><path d="M${X(a[0])} ${Y(a[1])}L${X(b[0])} ${Y(b[1])}" stroke="#7fd5ff" stroke-width="6" stroke-linecap="round"/>`;
      const out = m.place === 'Middle' ? [0, -16] : [Math.sign(m.x) * (w < 500 ? 46 : 58), -6];
      const text = `${num(c[m.place].Inch)} Zoll`;
      const sub = m.place === 'Middle' ? '' : `${sign(m.place) < 0 ? '−' : ''}${num(p[m.place].Angle)}°`;
      svg += `<text x="${Number(X(m.x)) + out[0]}" y="${Number(Y(m.y)) + out[1]}">${text}${sub ? `<tspan class="soft" x="${Number(X(m.x)) + out[0]}" dy="18">${sub}</tspan>` : ''}</text>`;
    }
    svg += `<circle cx="${X(0)}" cy="${Y(0)}" r="7" fill="#fff"/>`;
    $('plan').setAttribute('viewBox', `0 0 ${w} ${h}`);
    $('plan').innerHTML = svg;

    const sides = list.slice(1);
    const lines = [];
    if (sides.length) {
      const stand = (far) => [...new Set(sides.filter((m) => !!INNER[m.place] === far).map((m) => Math.round(p[m.place].Stand)))].join(' und ');
      const more = sides.some((m) => INNER[m.place]);
      lines.push(`Stell ${more ? 'die Monitore neben dem mittleren' : sides.length > 1 ? 'die äußeren Monitore' : 'den zweiten Monitor'} etwa ${stand(false)}° schräg zu dir${more ? `, die ganz außen etwa ${stand(true)}°` : ''}. Die Zahl unter der Größe ist der Winkel des Bildes im Simulator.`);
      if (sides.some((m) => Math.abs(p[m.place].H / p.Middle.H - 1) > 0.06)) lines.push('Die Monitore sind verschieden hoch. Richte sie so aus, dass ihre Mitten auf einer Höhe liegen, dann läuft der Horizont durch.');
    }
    $('angles').textContent = lines.join(' ');
  }

  // The preview: the same pictures side by side, each as large as its monitor.
  const paint = flypadPreview($('preview'));
  const look = {}; // what someone chose here, until the setup's own recommendation changes
  let painted = '';
  const choice = (c) => (look.wider === c.Wider ? look : Object.assign(look, { wider: c.Wider, card: c.Wider ? 'glass' : 'free', seat: c.Wider ? 'mid' : 'capt' }));
  const chosen = (c) => { const v = choice(c); return v.card + (v.seat === 'mid' ? 'mid' : ''); };
  function pickView(set) {
    Object.assign(choice(now()), set);
    if (state.Preview) ask({ Do: 'show', View: chosen(now()) }); else render();
  }
  for (const v of flypadCameras.AHEAD) $('look').append(make('button', { type: 'button', value: v.id, textContent: v.name, onclick: () => pickView({ card: v.id }) }));
  for (const [id, text] of flypadCameras.SEATS) $('chair').append(make('button', { type: 'button', value: id, textContent: text, onclick: () => pickView({ seat: id }) }));

  // The zoom moves all pictures at once: closer means a smaller part of the view, and the outer ones turn along.
  const half = (height, m) => Math.atan(Math.tan(height * Math.PI / 360) * m.W / m.H) * 180 / Math.PI;
  const beside = (height, place) => half(height, state.Plan.Middle) + half(height, state.Plan[place]);
  const fits = (height, place) => {
    const inner = INNER[place];
    const v = inner ? beside(height, inner) + half(height, state.Plan[inner]) + half(height, state.Plan[place]) : beside(height, place);
    return Math.min(v + (now()[place].Fine || 0), 180);
  };
  const tenth = (v) => Math.round(v * 10) / 10;
  const part = (height) => Math.tan(height * Math.PI / 360);
  const closerFor = (height) => Math.max(-70, Math.min(70, Math.round((1 - part(height) / part(state.Plan.Base)) * 100)));
  let dragging = false;
  let later = null;
  function zoomTo(v) { // the same as in monitors.go, so that the preview follows the finger
    const p = state.Plan;
    now().Closer = v;
    p.Height = Math.atan(part(p.Base) * (1 - v / 100)) * 360 / Math.PI;
    for (const place of SIDES) if (outer(now(), place)) p[place].Angle = tenth(fits(p.Height, place));
  }
  const zoomNow = (v) => { zoomTo(v); save(); };
  $('closer').oninput = () => {
    dragging = true;
    zoomTo($('closer').valueAsNumber);
    render();
    if (!later) later = setTimeout(() => { later = null; if (dragging) zoomNow($('closer').valueAsNumber); }, 250); // the monitors follow
  };
  $('closer').onchange = () => { dragging = false; zoomNow($('closer').valueAsNumber); };
  $('plain-zoom').onclick = () => zoomNow(0);
  $('real-zoom').onclick = () => zoomNow(closerFor(state.Plan.Real));
  function zoom(c) {
    const v = c.Closer || 0;
    if (!dragging) $('closer').value = v;
    $('closer-text').textContent = v ? `${Math.abs(v)} % ${v > 0 ? 'näher heran' : 'weiter weg'}` : 'wie geplant';
    $('plain-zoom').disabled = busy || !v;
    $('real-zoom').disabled = busy || v === closerFor(state.Plan.Real);
  }

  const inSim = () => (window.flypadView ? window.flypadView() : {});
  // The height of the picture in degrees, as measured by others for the cockpit camera and confirmed by photos of a real setup:
  // the slider's middle shows 140 times the camera's zoom, one end 1.5 times as much and the other a third.
  const seen = (lens, slider) => 140 * lens * (slider < 50 ? 1.5 - slider / 100 : 1 - (slider - 50) * 0.013);
  function live() {
    const { view, zoom: slider, lens } = inSim();
    if (!/-multi$/.test(view || '') || typeof slider !== 'number') return null;
    return { slider, height: tenth(seen(lens || Number(state.Zoom), slider)) };
  }
  $('keep').onclick = () => { const l = live(); if (l) zoomNow(closerFor(l.height)); };

  // What really holds in the simulator, so that nobody has to guess.
  function facts(c) {
    const l = live();
    const there = SIDES.filter((place) => outer(c, place) && state.Written && state.Written[place] !== undefined);
    const rows = [];
    if (l) rows.push(['Zoom-Regler', `${num(Math.round(l.slider))} %, das Bild ist ${num(l.height)}° hoch`]);
    for (const place of there) rows.push([`Winkel ${title(place).toLowerCase()}`, `${num(state.Written[place])}° eingestellt${l ? `, ${num(tenth(fits(l.height, place)))}° passen zu diesem Zoom` : ''}`]);
    if (state.WroteAt) rows.push(['Eingerichtet', `am ${state.WroteAt} Uhr`]);
    if (state.File) rows.push(['Datei', state.File]);
    const off = l && there.some((place) => Math.abs(state.Written[place] - fits(l.height, place)) > 3);
    let text;
    if (!there.length) text = 'Für diesen Aufbau gibt es im Simulator noch keine Seitenbilder. Richte ihn unten ein.';
    else if (state.Changed) text = 'Achtung: Nach dem Einrichten hat jemand die Winkel geändert, zum Beispiel der Simulator selbst. Richte den Aufbau unten neu ein.';
    else if (!state.Same) text = 'Der Simulator hat noch den alten Aufbau. Was du hier geändert hast, gilt erst, wenn du es unten einrichtest.';
    else if (!l) text = state.Running ? 'Wähle auf der Seite „Sicht“ „Mehrere Monitore“, dann siehst du hier, ob Zoom und Winkel zusammenpassen.' : 'Der Aufbau ist eingerichtet. Im Flug siehst du hier, ob Zoom und Winkel zusammenpassen.';
    else if (off) text = 'Der Zoom im Simulator wurde verstellt, deshalb passen die Seiten nicht zur Mitte. Tippe die Sicht auf der Seite „Sicht“ neu an, dann stimmt er wieder.';
    else text = 'Zoom und Winkel passen zusammen.';
    $('verdict').textContent = text;
    $('numbers').replaceChildren(...rows.flatMap(([a, b]) => [make('dt', { textContent: a }), make('dd', { textContent: b })]));
    $('facts').hidden = c.Count < 2;
    $('keep').parentElement.hidden = !l || !off;
    $('keep').disabled = busy || !l || closerFor(l.height) === (c.Closer || 0);
  }

  function pictures(c, missing) {
    zoom(c);
    facts(c);
    if (state.Preview) { // it can be changed on the monitors as well
      const v = flypadCameras.parse(state.Preview);
      Object.assign(choice(c), { card: v.card, seat: v.seat });
    }
    const v = choice(c);
    for (const b of $('look').children) b.setAttribute('aria-pressed', b.value === v.card);
    for (const b of $('chair').children) b.setAttribute('aria-pressed', b.value === v.seat);
    $('chair').hidden = v.card === 'free'; // no difference in the open air
    $('about').textContent = {
      free: 'Nur die Landschaft, kein Stück Flugzeug.',
      glass: v.seat === 'mid' ? 'In der Mitte die Frontscheiben, außen die Seitenscheiben. Bei Regen gibt es Tropfen auf der Scheibe.' : 'In der Mitte deine Frontscheibe vom Captain-Platz. Bei Regen gibt es Tropfen auf der Scheibe.',
      cockpit: 'Das Cockpit mit Rahmen und Instrumenten.',
    }[v.card] + ' Größen und Winkel stammen aus deinem Aufbau, die Landschaft ist gezeichnet.'
      + (v.card === 'free' && reach(c) > 135 ? ' Bei diesem weiten Ausschnitt ist im Simulator am äußeren Rand das Flugzeug zu sehen. Schieb den Zoom näher heran.' : '');
    $('show').textContent = state.Preview ? 'Vorschau beenden' : 'Auf den Monitoren zeigen';
    $('show').disabled = busy || (!state.Preview && (state.Running || missing.length > 0));
    $('where-show').textContent = state.Preview ? 'Die Vorschau läuft auf den Monitoren am PC. Änderungen siehst du dort sofort, Esc beendet sie.'
      : state.Running ? 'Der Simulator läuft, dort siehst du das echte Bild.'
      : missing.length ? `Wähle dafür unten den angeschlossenen Monitor für ${missing.join(' und ')} aus.` : 'Zeigt die Bilder im Vollbild am PC.';

    const canvas = $('preview');
    const wide = canvas.parentElement.clientWidth - 32;
    if (!paint || wide <= 0) return;
    const shows = chosen(c);
    const list = PLACES.filter(([place]) => used(c, place)).map(([place]) => [place, state.Plan[place]]);
    const gap = 2; // cm
    const cm = wide / (list.reduce((sum, m) => sum + m[1].W, 0) + gap * (list.length - 1));
    const tall = Math.max(...list.map((m) => m[1].H));
    const scale = Math.min(cm, 340 / tall);
    const k = devicePixelRatio;
    const [w, h] = [Math.round(wide * k), Math.round(tall * scale * k)];
    let x = (w - (list.reduce((sum, m) => sum + m[1].W, 0) + gap * (list.length - 1)) * scale * k) / 2;
    const views = list.map(([place, m]) => {
      const p = { x: Math.round(x), y: Math.round((tall - m.H) / 2 * scale * k), w: Math.round(m.W * scale * k), h: Math.round(m.H * scale * k), turn: place === 'Middle' ? 0 : sign(place) * m.Angle, height: state.Plan.Height };
      x += (m.W + gap) * scale * k;
      return p;
    });
    const next = JSON.stringify([shows, views, w, h]);
    if (next === painted) return;
    painted = next;
    canvas.width = w;
    canvas.height = h;
    paint(shows, views);
  }

  function render() {
    const c = now();
    $('setups').replaceChildren(...state.Setups.map((s, i) => {
      const b = make('button', { type: 'button', textContent: s.Name, onclick: () => { state.Active = i; save(); } });
      b.setAttribute('aria-pressed', i === state.Active);
      return b;
    }));
    segments.forEach((f) => f());
    fill($('name'), c.Name);
    fill($('distance'), c.Distance);
    const pick = `oben „Mehrere Monitore“ und „${c.Wider ? 'Mitte' : 'Captain'}“, dann „${c.Wider ? 'Draußen mit Scheibe' : 'Draußen ganz frei'}“`;
    $('second').hidden = c.Count !== 2;
    const taken = PLACES.filter(([place]) => used(c, place)).length;
    for (const [place] of PLACES) {
      const f = cards[place];
      const s = c[place];
      // The outermost ones are offered once there are monitors left for them.
      f.card.hidden = !(used(c, place) || (INNER[place] && c.Count === 3 && state.Displays.length > taken));
      const there = state.Displays.some((d) => d.Name === s.On);
      const options = [new Option(INNER[place] ? 'Keiner' : 'Noch nicht gewählt', '-'), ...state.Displays.map((d) => new Option(display(d), d.Name))];
      if (s.On && !there) options.push(new Option('Gerade nicht angeschlossen', s.On));
      if (f.on !== document.activeElement || busy === false) f.on.replaceChildren(...options);
      f.on.value = s.On || '-';
      if (INNER[place]) for (const e of [f.inch, f.shape, f.fine]) e.closest('label').hidden = !s.On;
      fill(f.inch, s.Inch);
      f.shape.value = s.Shape;
      f.shape.disabled = there; // Windows knows
      fill(f.fine, s.Fine);
    }
    draw(c);

    const missing = PLACES.filter(([place]) => used(c, place) && !state.Displays.some((d) => d.Name === c[place].On)).map((x) => `„${x[1]}“`);
    const open = c.Count > 1 ? missing : [];
    pictures(c, missing);
    let text;
    if (state.Same && !state.Pending) text = state.Running ? 'Dieser Aufbau ist im Simulator eingerichtet. Wähle auf der Seite „Sicht“ ' + pick + '.' : 'Dieser Aufbau ist eingerichtet. Starte den Simulator, lade einen Flug und wähle auf der Seite „Sicht“ ' + pick + '.';
    else if (state.Pending) text = 'Vorgemerkt. Beende den Simulator, dann richtet HomePit den Aufbau von selbst ein. Warte etwa zehn Sekunden, bevor du ihn wieder startest.';
    else if (state.Running) text = 'Der Simulator läuft gerade. Merk den Aufbau vor, dann wird er eingerichtet, sobald du den Simulator beendest.';
    else if (!state.Config) text = 'Die Einstellungen des Simulators wurden auf diesem PC nicht gefunden.';
    else if (open.length) text = `Wähle noch den angeschlossenen Monitor für ${open.join(' und ')} aus.`;
    else text = 'HomePit legt die Fenster im Simulator für dich an. Danach startest du ihn neu.';
    if (!state.Same && !state.Running && state.Others) text += ` Im Simulator ${state.Others === 1 ? 'gibt es schon ein eigenes Renderfenster. Es wird' : `gibt es schon ${state.Others} eigene Renderfenster. Sie werden`} ersetzt und beim Rückgängigmachen zurückgeholt.`;
    if (state.MainOn && c.Middle.On && state.MainOn !== c.Middle.On) text += ' Das Hauptfenster des Simulators liegt noch auf einem anderen Monitor. Zieh es im Simulator einmal auf den mittleren.';
    if (state.Failed) text = `Das Einrichten nach dem Beenden hat nicht geklappt: ${state.Failed} ${text}`;
    $('ready').textContent = text;
    $('apply').disabled = busy || (!state.Pending && (!state.Config || open.length > 0));
    $('apply').textContent = state.Pending ? 'Doch nicht einrichten' : state.Running ? 'Nach dem Beenden einrichten' : state.Same ? 'Neu einrichten' : 'Im Simulator einrichten';
    $('remove').hidden = !state.Done;
    $('remove').disabled = busy || state.Running;
    $('swap').hidden = !state.Swap || !state.Same;
    $('swap').disabled = busy;
    $('delete').hidden = state.Setups.length < 2;
  }

  $('new').onclick = () => {
    if (state.Setups.length >= 12) { tell('Mehr als zwölf Aufbauten gehen nicht.', true); return; }
    let n = 1;
    while (state.Setups.some((s) => s.Name === `Aufbau ${n}`)) n++;
    state.Setups.push({ ...structuredClone(now()), Name: `Aufbau ${n}` });
    state.Active = state.Setups.length - 1;
    save();
  };
  $('delete').onclick = () => {
    if (!confirm(`Aufbau „${now().Name}“ löschen?`)) return;
    state.Setups.splice(state.Active, 1);
    state.Active = 0;
    save();
  };
  $('show').onclick = () => ask(state.Preview ? { Do: 'hide' } : { Do: 'show', View: chosen(now()) });
  $('apply').onclick = () => ask({ Do: 'apply' });
  $('remove').onclick = () => ask({ Do: 'remove' });
  $('swap').onclick = () => ask({ Do: 'swap' });

  function show(on) {
    $('monitors').hidden = !on;
    $('views').hidden = on;
    scrollTo(0, 0);
    clearInterval(timer);
    if (!on) return;
    tell('');
    ask();
    timer = setInterval(() => { if (!busy && !dragging && !document.hidden && !$('monitors').contains(document.activeElement?.closest('input:not([type=range]), select'))) ask(); }, 5000);
  }
  $('manage').onclick = () => show(true);
  $('back').onclick = () => show(false);
  addEventListener('resize', () => { if (state && !$('monitors').hidden) render(); });
})();
