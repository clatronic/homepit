"""Builds web/map-nav.json: airports with runways and frequencies, VOR and NDB, from OurAirports (public domain).
Usage: python3 -I build-nav.py <ourairports-data folder> <output file>

a: [ident, IATA, name, city, kind (0 large, 1 medium, 2 small), lat, lon, elevation ft, runways, frequencies]
   runway: [name, name of the other end, length m, width m, hard surface, lat, lon, lat, lon] (positions only where known)
   frequency: [kind, MHz]
n: [ident, name, kind (0 VOR, 1 VOR/DME or VORTAC, 2 DME or TACAN, 3 NDB), frequency, lat, lon]"""
import csv, json, re, sys
from collections import defaultdict
src, out = sys.argv[1:]
rows = lambda name: csv.DictReader(open(f'{src}/{name}.csv', encoding='utf-8'))
num = lambda s, d=5: round(float(s), d) if s else None
HARD = re.compile(r'ASP|CON|BIT|PEM|TAR|PAVE|MAC|COP', re.I)
FREQ = {'ATIS': 'ATIS', 'D-ATIS': 'ATIS', 'AWOS': 'AWOS', 'ASOS': 'ASOS', 'CLD': 'Delivery', 'DEL': 'Delivery', 'CLNC DEL': 'Delivery', 'GND': 'Ground', 'APRON': 'Apron', 'APN': 'Apron',
        'RMP': 'Apron', 'RAMP': 'Apron', 'TWR': 'Tower', 'APP': 'Approach', 'A/D': 'Approach', 'DEP': 'Departure', 'DIR': 'Director', 'AFIS': 'AFIS',
        'INFO': 'Info', 'RDO': 'Radio', 'CTAF': 'CTAF', 'UNIC': 'Unicom', 'UNICOM': 'Unicom', 'A/G': 'Radio'}
ORDER = ['ATIS', 'AWOS', 'ASOS', 'Delivery', 'Apron', 'Ground', 'Tower', 'AFIS', 'Info', 'CTAF', 'Unicom', 'Radio', 'Approach', 'Director', 'Departure']

runways, freqs = defaultdict(list), defaultdict(set)
for r in rows('runways'):
    if r['closed'] == '1' or r['le_ident'].startswith('H') or not r['le_ident'] or not r['length_ft']:
        continue
    way = [r['le_ident'], r['he_ident'], round(float(r['length_ft']) * .3048), round(float(r['width_ft'] or 0) * .3048), 1 if HARD.search(r['surface']) else 0]
    ends = [num(r[k]) for k in ('le_latitude_deg', 'le_longitude_deg', 'he_latitude_deg', 'he_longitude_deg')]
    runways[r['airport_ref']].append(way + ends if None not in ends else way)
for r in rows('airport-frequencies'):
    kind = FREQ.get(r['type'].upper())
    # Civil airband only. Military UHF is of no use on the A320's radios.
    if kind and r['frequency_mhz'] and 118 <= float(r['frequency_mhz']) < 137:
        freqs[r['airport_ref']].add((ORDER.index(kind), kind, round(float(r['frequency_mhz']), 3)))

airports, seen = [], set()
for r in rows('airports'):
    kind = {'large_airport': 0, 'medium_airport': 1, 'small_airport': 2}.get(r['type'])
    ident = r['icao_code'] or (r['ident'] if re.fullmatch('[A-Z]{4}', r['ident']) else '')
    ways = sorted(runways[r['id']], key=lambda w: -w[2])
    if kind is None or not ident or ident in seen or (kind == 2 and not ways):
        continue
    seen.add(ident)
    airports.append([ident, r['iata_code'], r['name'], r['municipality'], kind, num(r['latitude_deg']), num(r['longitude_deg']), num(r['elevation_ft'], 0), ways,
                     [list(f[1:]) for f in sorted(freqs[r['id']])]])
airports.sort(key=lambda a: (a[4], -(a[8][0][2] if a[8] else 0)))

navaids = []
for r in rows('navaids'):
    kind = {'VOR': 0, 'VOR-DME': 1, 'VORTAC': 1, 'DME': 2, 'TACAN': 2, 'NDB': 3, 'NDB-DME': 3}.get(r['type'])
    if kind is None or not r['ident'] or not r['frequency_khz']:
        continue
    f = int(r['frequency_khz'])
    navaids.append([r['ident'], r['name'], kind, f if kind == 3 else round(f / 1000, 2), num(r['latitude_deg'], 4), num(r['longitude_deg'], 4)])
navaids.sort(key=lambda n: n[2])
json.dump({'a': airports, 'n': navaids}, open(out, 'w', encoding='utf-8'), ensure_ascii=False, separators=(',', ':'))
print(len(airports), 'airports', [sum(a[4] == k for a in airports) for k in (0, 1, 2)], len(navaids), 'navaids')
