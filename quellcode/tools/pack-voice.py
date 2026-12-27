"""Turns the recordings of build-voice.py into web/voice and the calls into callouts: python pack-voice.py <work dir> <web/voice> <callouts>
Same loudness for all, short fades, small MP3 files (every browser plays them) and index.json. Needs ffmpeg.
ok.json in the work dir lists the ids that were checked by hand although Whisper did not understand them.
Afterwards run node headset.js <callouts>."""
import json, os, subprocess, sys
from concurrent.futures import ThreadPoolExecutor
import numpy as np, soundfile as sf

work, out, calls = sys.argv[1:4]
os.makedirs(out, exist_ok=True)
ok_file = os.path.join(work, 'ok.json')
OK = json.load(open(ok_file)) if os.path.exists(ok_file) else []
CALLS = ['thrust set', 'one hundred', 'v one', 'rotate', 'positive climb', 'one thousand to go', 'spoilers', 'reverse green', 'decel', 'seventy knots']
state = json.load(open(os.path.join(work, 'state.json')))
GOOD = {'en': 0.85, 'de': 0.82}
index = {'en': {}, 'de': {}}
left = []

def pack(item):
    id_, s = item
    a, sr = sf.read(os.path.join(work, id_ + '.wav'), dtype='float32')
    top = np.abs(a).max()
    a = a * min(0.12 / np.sqrt(np.mean(a[np.abs(a) > 0.02 * top] ** 2)), 0.92 / top)
    a[:96] *= np.linspace(0, 1, 96)
    a[-480:] *= np.linspace(1, 0, 480)
    if s['lang'] == 'en' and s['key'] in CALLS:
        sf.write(os.path.join(calls, s['key'].replace(' ', '-') + '.wav'), a, sr, subtype='PCM_16')
    subprocess.run(['ffmpeg', '-y', '-loglevel', 'error', '-f', 'f32le', '-ar', str(sr), '-ac', '1', '-i', '-', '-b:a', '48k', '-map_metadata', '-1', os.path.join(out, id_ + '.mp3')], input=a.tobytes(), check=True)

good = []
for id_, s in state.items():
    if s['score'] >= GOOD[s['lang']] or id_ in OK:
        good.append((id_, s))
        index[s['lang']][s['key']] = id_ + '.mp3'
    else:
        left.append(s)
with ThreadPoolExecutor(4) as pool:
    list(pool.map(pack, good))
json.dump(index, open(os.path.join(out, 'index.json'), 'w'), ensure_ascii=False, separators=(',', ':'))
print(len(good), 'packed,', len(left), 'left to the voice of the device')
for s in left:
    print(s['score'], s['lang'], s['say'], '|', s['heard'])
