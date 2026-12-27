// Builds the offline base map from Natural Earth (public domain). Usage: node build-geo.js <world-atlas dir> <natural earth dir> <out dir>
const fs = require('fs'); const path = require('path');
const [wa, ne, out] = process.argv.slice(2);
const read = (f) => JSON.parse(fs.readFileSync(f, 'utf8'));
fs.mkdirSync(out, { recursive: true });
function topo(file) {
  const t = read(path.join(wa, file));
  const uses = new Map();
  const visit = (a, owner) => (Array.isArray(a) ? a.forEach((x) => visit(x, owner)) : uses.set(a < 0 ? ~a : a, (uses.get(a < 0 ? ~a : a) || new Set()).add(owner)));
  t.objects.countries.geometries.forEach((g, i) => g.arcs && visit(g.arcs, i));
  const land = t.objects.land.geometries.flatMap((g) => (g.type === 'Polygon' ? [g.arcs] : g.arcs));
  return { scale: t.transform.scale, translate: t.transform.translate, arcs: t.arcs.map((a) => a.flat()), land, borders: [...uses].filter(([, s]) => s.size > 1).map(([i]) => i) };
}
const r = (x) => Math.round(x * 1000) / 1000;
const lakes = read(path.join(ne, 'ne_10m_lakes.geojson')).features.flatMap((f) => {
  const polys = f.geometry.type === 'Polygon' ? [f.geometry.coordinates] : f.geometry.coordinates;
  return polys.map((rings) => ({ rank: f.properties.scalerank, pts: rings[0].flatMap(([x, y]) => [r(x), r(y)]) }));
}).filter((l) => l.rank <= 6);
const places = read(path.join(ne, 'ne_10m_populated_places.geojson')).features
  .map((f) => [f.properties.NAME_DE || f.properties.NAME, r(f.geometry.coordinates[0]), r(f.geometry.coordinates[1]), f.properties.SCALERANK]).sort((a, b) => a[3] - b[3]);
const low = topo('countries-50m.json');
fs.writeFileSync(path.join(out, 'map-low.json'), JSON.stringify({ ...low, places, lakes: lakes.filter((l) => l.rank <= 1).map((l) => l.pts) }));
fs.writeFileSync(path.join(out, 'map-high.json'), JSON.stringify({ ...topo('countries-10m.json'), lakes: lakes.map((l) => l.pts) }));
