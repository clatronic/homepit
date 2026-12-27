/* HomePit: names and pictures of the views, for the view page and the start page.
 * SPDX-License-Identifier: GPL-3.0 */
const flypadCameras = (() => {
  'use strict';
  const outside = '<rect width="210" height="90" fill="#5b9bd5"/><path d="M0 22q30-9 60 0t60-3 90 4V0H0z" fill="#8dbce6"/><path d="M0 52h210v38H0z" fill="#4d7048"/><path d="M0 52l40-8 34 8 50-6 86 6z" fill="#6c8a86"/><path d="M101 52h8l34 38H67z" fill="#5a626e"/><path d="M104.5 55h1l.6 6h-2.2zM103.6 65h2.800l1 9h-4.800zM102 79h6l1.5 11h-9z" fill="#fff"/>';
  const drop = (x, y, r) => `<circle cx="${x}" cy="${y}" r="${r}" fill="#e6f3ff" fill-opacity=".55" stroke="#fff" stroke-opacity=".8" stroke-width=".6"/>`;
  const drops = [[14, 14, 3], [33, 37, 2], [48, 9, 2.4], [61, 63, 3], [78, 26, 3.4], [92, 77, 2.2], [97, 12, 1.8], [118, 34, 2.6], [131, 68, 3.2], [142, 15, 3], [157, 46, 2], [171, 74, 2.6], [178, 24, 3.4], [196, 50, 2.8], [22, 74, 2.4], [200, 11, 2]];
  // Out of a window on the left: ahead is on the right.
  const air = '<rect width="210" height="90" fill="#5b9bd5"/><path d="M0 60q26-9 52 0t52-2 52 3 54-3v32H0z" fill="#e4edf7"/><path d="M0 72q30-8 60 0t60-2 90 2v18H0z" fill="#cbdaea"/>';
  const PICTURE = {
    front: `${air}<path d="M0 45l68-24 5-13 5 1-5 18L0 61z" fill="#7b8798"/><path d="M14 58q22-12 50 0 8 14 0 32H12q-8-16 2-32z" fill="#c4cdda"/><ellipse cx="60" cy="76" rx="11" ry="19" fill="#2c3646"/><ellipse cx="61" cy="76" rx="4" ry="6" fill="#7b8798"/>`,
    wing: `${air}<path d="M100 44q32-8 62 0 14 12 16 46H100z" fill="#c4cdda"/><path d="M162 44q14 12 16 46h-7q-1-32-9-46z" fill="#2c3646"/><path d="M0 74l40-46-10-20 5-1 14 21 88 62H0z" fill="#8b96a7"/><path d="M8 78l40-46 36 58" fill="none" stroke="#66717f"/>`,
    tail: `${air}<path d="M210 54L62 34 46 15l-5 1 9 20 40 14 60 40h60z" fill="#8b96a7"/><path d="M70 43l14 5-4 5-14-6zM96 53l18 9-7 6-17-10z" fill="#66717f"/><path d="M64 36l146 28" stroke="#66717f" fill="none"/>`,
    glass: `${outside}${drops.map((d) => drop(...d)).join('')}<path class="post" d="M97 0h16l-2 72h-12z" fill="#2c3646"/>`,
    free: outside,
    cockpit: `${outside}<path d="M0 0h16l12 56 74-9h6l74 9 12-56h16v92H0z" fill="#2c3646"/><path d="M99 0h12l-2 50h-8z" fill="#2c3646"/><g fill="#0a0e15" stroke="#7b8798" stroke-width=".8"><rect x="30" y="66" width="20" height="19" rx="1.5"/><rect x="54" y="66" width="20" height="19" rx="1.5"/><rect x="95" y="62" width="20" height="19" rx="1.5"/><rect x="136" y="66" width="20" height="19" rx="1.5"/><rect x="160" y="66" width="20" height="19" rx="1.5"/></g>`,
  };
  // Which cameras there are and where they look is written in camera.go.
  const AHEAD = [
    { id: 'glass', name: T`Draußen mit Scheibe`, note: T`Ohne Instrumente, bei Regen mit Tropfen`, mid: T`Mit Mittelpfosten, bei Regen mit Tropfen` },
    { id: 'free', name: T`Draußen ganz frei`, note: T`Nur die Landschaft, ohne Flugzeug und Tropfen` },
    { id: 'cockpit', name: T`Cockpit`, note: T`Die normale Sicht vom Pilotensitz`, mid: T`Beide Plätze und das ganze Panel` },
  ];
  const CABIN = [
    { id: 'front', name: T`Vor dem Triebwerk`, note: T`Vorn sitzen, Triebwerk und Flügel im Blick` },
    { id: 'wing', name: T`Am Triebwerk`, note: T`Mitte der Kabine, Flügel und Triebwerk vor dir` },
    { id: 'tail', name: T`Hinter dem Flügel`, note: T`Hinten sitzen, mit Klappen und Flügelspitze` },
  ];
  const SEATS = [['capt', T`Captain`], ['mid', T`Mitte`]];
  const FORMATS = [['wide', T`Widescreen`], ['std', '16:9'], ['multi', T`Mehrere Monitore`]];
  const SIDES = [['left', T`Links`], ['right', T`Rechts`]];

  function parse(id) {
    const [name, part] = (id || '').split('-');
    const card = name.replace(/(mid|fo)$/, '');
    return { card, part, seat: !AHEAD.some((c) => c.id === card) ? undefined : card === name ? 'capt' : /fo$/.test(name) ? 'fo' : 'mid' };
  }

  function nameOf(id) {
    const { card, part, seat: from } = parse(id);
    const c = [...AHEAD, ...CABIN].find((x) => x.id === card);
    if (!c) return id;
    const more = [...FORMATS, ...SIDES].find((x) => x[0] === part);
    return c.name + (from === 'mid' ? T`, Mitte` : from === 'fo' ? T`, Copilot` : '') + (more ? `, ${more[1].replace(/^[LR]/, (l) => l.toLowerCase())}` : '');
  }

  // The same in the words of the page "Blick", which has no shapes of monitors.
  function viewName(id) {
    const { card, part, seat: from } = parse(id);
    if (id === 'cockpit') return T`Normales Cockpit`;
    const name = part === 'multi' && { free: T`Nur die Landschaft`, glass: T`Cockpit ohne Instrumente`, cockpit: T`Cockpit über alle Monitore` }[card];
    return name ? name + { capt: '', mid: T`, Mitte`, fo: T`, Copilot` }[from] : nameOf(id);
  }

  // From the seat it is the same view as from in front of the nose, only better.
  const known = (ids) => (ids || []).map((id) => id.replace(/^seat(.*)-free$/, 'free$1-multi'));

  return { PICTURE, AHEAD, CABIN, SEATS, FORMATS, SIDES, parse, nameOf, viewName, known };
})();
