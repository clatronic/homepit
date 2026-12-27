/* HomePit: the presets of the weather page and their pictures, for the weather page and the start page.
 * SPDX-License-Identifier: GPL-3.0 */
const flypadWeather = (() => {
  'use strict';
  const LEVELS = [T`Leicht`, T`Normal`, T`Kräftig`];
  const KEPT = ['Leicht', 'Normal', 'Kräftig']; // what a kept weather says, whatever language it was kept in
  // Three numbers are light, normal and strong. Wind in knots, rain in mm per hour, snow on the ground in metres.
  // Clouds: base and top in feet above the ground, cover, density, scattering.
  const PRESETS = [
    { id: 'calm', name: T`Ruhiger Tag`, note: T`Kaum Wind, weite Sicht`, temp: 18, wind: [2, 5, 8], gust: [2, 5, 10], aloft: 20,
      clouds: (n) => [[4500, 6500, [0.08, 0.15, 0.25][n], 0.5, 0.6]] },
    { id: 'fair', name: T`Schönwetterwolken`, note: T`Sonne und lockere Quellwolken`, temp: 20, wind: [5, 9, 13], gust: [5, 13, 19], aloft: 35,
      clouds: (n) => [[3500, 7000, [0.25, 0.38, 0.5][n], 0.7, 0.5], [28000, 30000, 0.2, 0.2, 0.5]] },
    { id: 'overcast', name: T`Bedeckt`, note: T`Geschlossene Wolken, trocken`, temp: 13, wind: [6, 10, 14], gust: [6, 14, 20], aloft: 40,
      clouds: (n) => [[[3500, 2500, 1500][n], 6500, [0.75, 0.9, 1][n], 0.6, 0.1]] },
    { id: 'rain', name: T`Regentag`, note: T`Regen, nasse Bahn, mäßiger Wind`, temp: 11, wind: [8, 13, 18], gust: [11, 20, 27], aloft: 50, rain: [1, 3, 8], haze: 0.15,
      clouds: (n) => [[[2500, 1800, 1200][n], 14000, [0.85, 0.95, 1][n], 0.8, 0.1]] },
    { id: 'windy', name: T`Windig`, note: T`Böen im Anflug, trocken`, temp: 12, wind: [15, 20, 26], gust: [21, 29, 37], aloft: 65,
      clouds: (n) => [[4000, 8000, [0.3, 0.45, 0.6][n], 0.7, 0.4]] },
    { id: 'cross', name: T`Seitenwind üben`, note: T`Gute Sicht, Wind quer zur Bahn`, temp: 15, wind: [12, 18, 24], gust: [12, 23, 32], aloft: 35, cross: true,
      clouds: () => [[4500, 6500, 0.2, 0.6, 0.5]] },
    { id: 'low', name: T`Tiefe Wolken`, note: T`Für ILS-Anflüge bis kurz vors Minimum`, temp: 8, wind: [4, 5, 7], gust: [4, 5, 10], aloft: 30, haze: 0.3,
      clouds: (n) => [[[800, 450, 250][n], 3500, 1, 0.9, 0]] },
    { id: 'fog', name: T`Nebel`, note: T`Schlechte Sicht am Boden, darüber klar`, temp: 5, wind: [1, 2, 3], gust: [1, 2, 3], aloft: 15, haze: 0.5,
      clouds: (n) => [[-1000, [200, 350, 700][n], 1, [0.3, 0.6, 1][n], 0]] },
    { id: 'snow', name: T`Schneefall`, note: T`Weiße Bahn, Enteisung nötig`, temp: -3, wind: [4, 9, 14], gust: [4, 15, 22], aloft: 40, rain: [0.7, 2, 5], ground: [0.02, 0.05, 0.1], haze: 0.2,
      clouds: (n) => [[[2200, 1500, 900][n], 12000, [0.85, 0.95, 1][n], 0.8, 0.1]] },
    { id: 'storm', name: T`Gewitter in der Nähe`, note: T`Einzelne Zellen, dazwischen Lücken`, temp: 24, wind: [8, 12, 17], gust: [15, 24, 32], aloft: 40, rain: [3, 8, 18], storm: [0.15, 0.35, 0.6],
      clouds: (n) => [[[3500, 3000, 2500][n], 36000, [0.2, 0.3, 0.4][n], 0.9, 0.5], [6000, 9000, 0.3, 0.5, 0.5]] },
  ];
  // ---------- pictures: a cut through the sky, drawn from the same numbers the simulator gets ----------
  function picture(p, n) {
    const y = (ft) => 100 - Math.sqrt(Math.max(ft, 0) / 40000) * 94;
    let seed = [...p.id].reduce((a, c) => a * 31 + c.charCodeAt(0), 7) % 9973;
    const rnd = () => (seed = (seed * 137 + 71) % 9973) / 9973;
    const rain = p.rain ? p.rain[n] : 0;
    const cold = p.temp < 0;
    const cover = Math.max(...p.clouds(n).map((c) => c[2]));
    const [top, low] = p.storm ? ['#3a4663', '#8a93a8'] : p.id === 'fog' ? ['#7ea6c9', '#cfd8e0'] : cover > 0.7 ? ['#6f8299', '#aebac6'] : ['#3f8fd0', '#b9def2'];
    let s = `<defs><linearGradient id="sky-${p.id}" x2="0" y2="1"><stop stop-color="${top}"/><stop offset="1" stop-color="${low}"/></linearGradient></defs><rect width="240" height="110" fill="url(#sky-${p.id})"/>`;
    if (cover < 0.6 && !p.storm) s += '<circle cx="204" cy="22" r="10" fill="#ffe9a8"/>';
    if (rain) {
      const base = y(p.clouds(n)[0][0]);
      for (let i = 0; i < 14 + rain * 5; i++) {
        const x = p.storm ? 66 + rnd() * 56 : rnd() * 240;
        const at = base + rnd() * (98 - base);
        s += cold ? `<circle cx="${x}" cy="${at}" r="1.5" fill="#fff"/>` : `<path d="M${x} ${at}l-2 7" stroke="#dcecff" stroke-width="1.2" opacity=".8"/>`;
      }
    }
    for (const [bottom, tops, amount, density] of [...p.clouds(n)].reverse()) {
      const y0 = y(bottom);
      const y1 = y(tops);
      const tone = p.storm && tops > 20000 ? '#59627a' : amount > 0.7 && p.id !== 'fog' ? '#dde3ea' : '#fff';
      const opacity = 0.45 + 0.5 * density;
      const h = Math.max(y0 - y1, 4);
      if (amount > 0.7) {
        s += `<g fill="${tone}" opacity="${opacity}"><rect y="${y1 + h * 0.3}" width="240" height="${h * 0.7}"/>`;
        for (let x = 0; x <= 240; x += 24) s += `<ellipse cx="${x}" cy="${y1 + h * 0.35}" rx="19" ry="${Math.min(h * 0.35, 9) * (0.7 + rnd() * 0.5)}"/>`;
        s += '</g>';
      } else if (h > 40) {
        // a towering cell with its anvil
        s += `<g fill="${tone}" opacity="${opacity}"><path d="M62 ${y0}h66q8-10-4-18q12-14-4-24q6-14-6-20h34q6-6-8-8h-94q-14 2-6 8h28q-10 8-4 20q-14 10-4 24q-10 8 2 18z"/></g><path d="M94 ${y0}l-7 13h7l-5 13" fill="none" stroke="#ffe27a" stroke-width="2.4"/>`;
      } else {
        const count = Math.max(1, Math.round(amount * 11));
        s += `<g fill="${tone}" opacity="${opacity}">`;
        for (let i = 0; i < count; i++) {
          const x = (i + 0.2 + rnd() * 0.6) * (240 / count);
          const r = Math.min(h, 14);
          s += `<ellipse cx="${x}" cy="${y0 - r * 0.3}" rx="${r * 1.3}" ry="${r * 0.35}"/><ellipse cx="${x - r * 0.3}" cy="${y0 - r * 0.55}" rx="${r * 0.65}" ry="${r * 0.5}"/><ellipse cx="${x + r * 0.45}" cy="${y0 - r * 0.45}" rx="${r * 0.55}" ry="${r * 0.4}"/>`;
        }
        s += '</g>';
      }
    }
    s += `<rect y="100" width="240" height="10" fill="${cold ? '#eef3f8' : '#3c5a48'}"/><path d="M70 105h100" stroke="${cold ? '#8d9aab' : '#d5dce5'}" stroke-width="2" stroke-dasharray="10 6"/>`;
    // The windsock lifts with the wind: limp below 5 knots, straight from 20.
    const lift = Math.max(0, 70 - p.wind[n] * 3.6);
    s += `<path d="M26 102V80" stroke="#10151f" stroke-width="2"/><path d="M26 79l22 2v4l-22 3z" fill="#ff7a3d" transform="rotate(${lift} 26 82)"/>`;
    return `<svg viewBox="0 0 240 110" preserveAspectRatio="xMidYMax slice" aria-hidden="true">${s}</svg>`;
  }

  const weatherName = (w) => `${PRESETS.find((p) => p.id === w.id)?.name ?? w.name}, ${(LEVELS[KEPT.indexOf(w.level)] ?? String(w.level)).toLowerCase()}`;
  return { LEVELS, KEPT, PRESETS, picture, weatherName };
})();
