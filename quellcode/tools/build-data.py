"""Builds data/a320.csv and data/airports.csv.
Usage: python3 -I build-data.py <tar1090-db csv branch>/aircraft.csv.gz <ourairports-data folder> <data folder>"""
import csv, gzip, sys
src, ours, out = sys.argv[1:]
TYPES = {'A318', 'A319', 'A320', 'A321', 'A19N', 'A20N', 'A21N'}
n = 0
with gzip.open(src, 'rt', encoding='utf-8') as f, open(f'{out}/a320.csv', 'w', newline='\n') as o:
    for line in f:
        c = line.rstrip('\n').split(';')
        if len(c) > 2 and c[2] in TYPES:
            o.write(f'{c[0].lower()};{c[1]};{c[2]}\n')
            n += 1
print(n, 'aircraft')
n = 0
names = {r['code']: r['name'] for r in csv.DictReader(open(f'{ours}/countries.csv', encoding='utf-8'))}
with open(f'{out}/airports.csv', 'w', encoding='utf-8', newline='\n') as o:
    for r in csv.DictReader(open(f'{ours}/airports.csv', encoding='utf-8')):
        icao = r['icao_code'] or (r['ident'] if len(r['ident']) == 4 and r['ident'].isalpha() else '')
        if not icao or r['type'] not in ('large_airport', 'medium_airport') or not (r['iata_code'] or r['type'] == 'large_airport'):
            continue
        big = '1' if r['type'] == 'large_airport' else '0'
        city = r['municipality'].replace(';', ',')
        o.write(';'.join([icao, r['iata_code'], city, r['name'].replace(';', ','), names.get(r['iso_country'], ''), f"{float(r['latitude_deg']):.4f}", f"{float(r['longitude_deg']):.4f}", big, r['keywords'].replace(';', ',')]) + '\n')
        n += 1
print(n, 'airports')
