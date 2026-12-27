// Pretend SimConnect with an invented layout for EDDF. It fills whatever fields the client defined, in the client's order.
// Usage: node fake-simconnect.js <port or pipe>. The runways lie where they are, taxiways and stands are made up.
const net = require('net');
const REF = [50.026421, 8.543125];
const M = 111195;
const K = Math.cos(REF[0] * Math.PI / 180);
const xy = (lat, lon) => [(lon - REF[1]) * M * K, (lat - REF[0]) * M];
const WAYS = [['07C', '25C', 4000, 60, 50.0326, 8.53463, 50.0451, 8.58698], ['07R', '25L', 4000, 45, 50.0275, 8.53417, 50.0401, 8.58653], ['18', '36', 4000, 45, 50.03415, 8.52594, 49.99849, 8.5263], ['07L', '25R', 2800, 45, 50.0371, 8.49708, 50.0458, 8.53372]];
const points = [], stands = [], paths = [], names = [''];
const point = (x, z) => points.push({ TYPE: 1, ORIENTATION: 0, BIAS_X: x, BIAS_Z: z }) - 1;
const nameIndex = (n) => (names.includes(n) ? names.indexOf(n) : names.push(n) - 1);
const path = (TYPE, START, END, name, WIDTH = 23) => paths.push({ TYPE, WIDTH, START, END, NAME_INDEX: nameIndex(name) });
// A frame along runway 07C: s metres along it, t metres to the left.
const [x0, z0] = xy(50.0326, 8.53463);
const [x1, z1] = xy(50.0451, 8.58698);
const len = Math.hypot(x1 - x0, z1 - z0);
const [ux, uz] = [(x1 - x0) / len, (z1 - z0) / len];
const at = (s, t) => [x0 + ux * s - uz * t, z0 + uz * s + ux * t];
const track = 90 - Math.atan2(uz, ux) * 180 / Math.PI;
const stops = Array.from({ length: 11 }, (_, i) => i * 400);
const line = (t, name) => {
  const ids = stops.map((s) => point(...at(s, t)));
  ids.slice(1).forEach((id, i) => path(1, ids[i], id, name));
  return ids;
};
const [n, l, s, c] = [line(190, 'N'), line(290, 'L'), line(-250, 'M'), line(-700, 'S')];
[0, 1, 3, 5, 7, 9, 10].forEach((i, k) => {
  const [a, b] = [point(...at(stops[i], 0)), point(...at(stops[i], -520))];
  path(1, a, n[i], `N${k + 1}`); path(1, n[i], l[i], `N${k + 1}`); path(1, a, s[i], `M${k + 1}`); path(1, s[i], b, `M${k + 1}`); path(1, b, c[i], `S${k + 1}`);
});
path(2, n[0], n[1], '07C'); // along a runway, not drawn
path(6, l[0], l[2], ''); // for vehicles, not drawn
path(5, l[10], n[10], 'X');
// Piers with stands on both sides, reached from taxiway L.
[['A', 1000], ['B', 1800], ['C', 2600]].forEach(([letter, pos], g) => {
  for (const side of [-1, 1]) {
    let last = l[stops.findIndex((v) => v === (side < 0 ? pos - 200 : pos + 200) || v === pos + (side < 0 ? -200 : 200))];
    for (let i = 0; i < 9; i++) {
      const next = point(...at(pos + side * 200, 380 + i * 62));
      path(4, last < 0 || last === undefined ? next : last, next, `${letter}${side < 0 ? 1 : 2}`, 20);
      last = next;
      const [x, z] = at(pos + side * 70, 380 + i * 62);
      stands.push({ TYPE: 9 + (i % 2), TAXI_POINT_TYPE: 1, NAME: 12 + g, SUFFIX: i === 4 ? 12 : 0, NUMBER: i * 2 + (side < 0 ? 1 : 2), ORIENTATION: 0, HEADING: (track + (side < 0 ? 90 : 270)) % 360, RADIUS: 26, BIAS_X: x, BIAS_Z: z });
      path(3, next, stands.length - 1, '', 5);
    }
  }
});
for (let i = 0; i < 8; i++) {
  const [x, z] = at(600 + i * 90, -800);
  stands.push({ TYPE: i ? 5 : 13, TAXI_POINT_TYPE: 1, NAME: 1, SUFFIX: 0, NUMBER: 301 + i, ORIENTATION: 0, HEADING: track, RADIUS: 30, BIAS_X: x, BIAS_Z: z });
}
const SIDE = { L: 1, R: 2, C: 3 };
const runways = WAYS.map(([a, b, LENGTH, WIDTH, la, lo, lb, lob]) => {
  const [p, q] = [xy(la, lo), xy(lb, lob)];
  return { LATITUDE: (la + lb) / 2, LONGITUDE: (lo + lob) / 2, HEADING: (90 - Math.atan2(q[1] - p[1], q[0] - p[0]) * 180 / Math.PI + 360) % 360, LENGTH, WIDTH,
    PRIMARY_NUMBER: parseInt(a, 10), PRIMARY_DESIGNATOR: SIDE[a[2]] || 0, SECONDARY_NUMBER: parseInt(b, 10), SECONDARY_DESIGNATOR: SIDE[b[2]] || 0 };
});
const AIRPORT = { ICAO: 'EDDF', LATITUDE: REF[0], LONGITUDE: REF[1], ALTITUDE: 111 };
const LISTS = { RUNWAY: [1, runways], TAXI_POINT: [14, points], TAXI_PARKING: [15, stands], TAXI_PATH: [16, paths], TAXI_NAME: [17, names.map((NAME) => ({ NAME }))] };
const FIELDS = {
  f64: ['LATITUDE', 'LONGITUDE', 'ALTITUDE'], f32: ['HEADING', 'LENGTH', 'WIDTH', 'RADIUS', 'BIAS_X', 'BIAS_Z'],
  i32: ['TYPE', 'TAXI_POINT_TYPE', 'SUFFIX', 'NUMBER', 'ORIENTATION', 'START', 'END', 'NAME_INDEX', 'PRIMARY_NUMBER', 'PRIMARY_DESIGNATOR', 'SECONDARY_NUMBER', 'SECONDARY_DESIGNATOR'],
};
function encode(group, name, value) {
  if (group === 'TAXI_NAME') { const b = Buffer.alloc(32); b.write(value, 'latin1'); return b; }
  const kind = name === 'NAME' ? 'i32' : Object.keys(FIELDS).find((k) => FIELDS[k].includes(name));
  if (!kind) return null;
  const b = Buffer.alloc(kind === 'f64' ? 8 : 4);
  if (kind === 'f64') b.writeDoubleLE(value); else if (kind === 'f32') b.writeFloatLE(value); else b.writeInt32LE(value);
  return b;
}
const u32 = (...v) => { const b = Buffer.alloc(4 * v.length); v.forEach((x, i) => b.writeUInt32LE(x >>> 0, 4 * i)); return b; };
const text = (b, from, size) => b.toString('latin1', from, from + size).split('\0')[0];
net.createServer((sock) => {
  let got = Buffer.alloc(0);
  const defs = {};
  const send = (id, ...parts) => { const body = Buffer.concat(parts); sock.write(Buffer.concat([u32(12 + body.length, 5, id), body])); };
  sock.on('error', () => {});
  sock.on('data', (d) => {
    got = Buffer.concat([got, d]);
    while (got.length >= 16 && got.length >= got.readUInt32LE(0)) {
      const m = got.subarray(0, got.readUInt32LE(0));
      got = got.subarray(m.length);
      const [kind, id] = [m.readUInt32LE(8) & 0xffff, m.readUInt32LE(12)];
      if (kind === 1) {
        if (text(m, 277, 3) !== 'HK') throw new Error('open');
        const name = Buffer.alloc(256); name.write('KittyHawk');
        send(2, name, u32(11, 0, 282174, 999, 11, 0, 62651, 3, 0, 0));
      } else if (kind === 0x45) (defs[m.readUInt32LE(16)] ||= []).push(text(m, 20, 256));
      else if (kind === 0x46) {
        const [def, request, icao] = [defs[m.readUInt32LE(16)], m.readUInt32LE(20), text(m, 24, 16)];
        console.log(icao);
        if (icao === 'EDZZ') return; // never answers
        if (icao !== 'EDDF') { send(1, u32(1, id, 0)); continue; }
        const groups = {};
        const open = [];
        for (const f of def) {
          if (f.startsWith('OPEN ')) open.push(f.slice(5));
          else if (f.startsWith('CLOSE ')) { if (open.pop() !== f.slice(6)) throw new Error(f); } else (groups[open.at(-1)] ||= []).push(f);
        }
        const item = (type, group, rec, list) => send(28, u32(request, 7, 0, type, ...list), ...groups[group].map((f) => encode(group, f, rec[f])));
        item(0, 'AIRPORT', AIRPORT, [0, 0, 0]);
        for (const [group, [type, list]] of Object.entries(LISTS)) if (groups[group]) list.forEach((rec, i) => item(type, group, rec, [1, i, list.length]));
        send(29, u32(request));
      }
    }
  });
}).listen(process.argv[2], () => console.log('ready'));
