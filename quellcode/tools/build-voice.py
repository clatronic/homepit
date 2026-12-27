"""Records the fixed texts of the copilot with Qwen3-TTS (Apache 2.0) and checks every recording with Whisper.

Usage: node voice-lines.js <checklists.json5> > lines.json
       python build-voice.py lines.json <Qwen3-TTS-12Hz-1.7B-Base> <reference.wav> <faster-whisper-small> <work dir> [en|de]
Can be stopped and started again, finished recordings are kept. pack-voice.py turns the work dir into web/voice.
"""
import difflib, hashlib, json, os, re, sys, time
import librosa, numpy as np, soundfile as sf, torch
from faster_whisper import WhisperModel
from qwen_tts import Qwen3TTSModel

lines, model, ref, wsp, work = sys.argv[1:6]
only = sys.argv[6] if len(sys.argv) > 6 else None
REF = 'Before start checklist complete. One hundred knots. V one. Rotate. Positive climb, gear up. We are passing five thousand feet, one thousand to go.'
BATCH, ROUNDS = 12, 5
os.makedirs(work, exist_ok=True)
state_file = os.path.join(work, 'state.json')
state = json.load(open(state_file)) if os.path.exists(state_file) else {}

ONES = 'zero one two three four five six seven eight nine'.split()
spell = lambda w: ' '.join(w)
DE = [(r'E/WD', 'E W D'), (r'EMER EXIT LT', 'Emergency Exit Light'), (r'IGN/START', 'Ignition Start'), (r'\bALT CST\b', 'Altitude Constraint'), (r'\bALTN LAW\b', 'Alternate Law'), (r'\bALT\b', 'Altitude'),
      (r'\bRWY TRK\b', 'Runway Track'), (r'\bGA TRK\b', 'Go-around Track'), (r'\bRWY\b', 'Runway'), (r'\bBRK FAN\b', 'Brake Fan'), (r'\bHDG\b', 'Heading'), (r'\bLOC\b', 'Localizer'), (r'\bENG\b', 'Engine'), (r'\bCALLS\b', 'Calls'),
      (r'\bV1\b', 'V eins'), (r'\bV2\b', 'V zwei'), (r'\bECAM\b', 'Ekam'), (r'\bADIRS\b', 'Adirs'), (r'\bTOGA\b', 'Toga'), (r'\bTCAS\b', 'Tikas'), (r'\bA320\b', 'A dreihundertzwanzig'), (r'10\.000', 'zehntausend'), (r'2\.000', 'zweitausend'), (r'1\.000', 'tausend'),
      (r'PFDs', 'P F Ds'), (r'\b(APU|MCDU|FCU|QNH|PFD|ILS|LS|PWS|FPA|SRS|VR|CL|AP)\b', lambda m: spell(m[0]))]
EN = [(r'\bADIRS\b', 'adirs'), (r'\bECAM\b', 'ee-cam'), (r'\bTCAS\b', 'tee-cass'), (r'\bTOGA\b', 'toga'), (r'\b(FCU|SID|MDA|DH)\b', lambda m: spell(m[0]) if m[0] != 'SID' else 'sid'), (r'\bSTD\b', 'standard'), (r'\bstby\b', 'standby'), (r'^ta$', 'T A'),
      (r'\bbaro ref\b', 'baro reference'), (r'\beng\b', 'engine'), (r'\bldg\b', 'landing'), (r'\belec\b', 'electric'), (r'\bemer\b', 'emergency'), (r'\bnorm\b', 'normal'), (r'\bign\b', 'ignition'), (r'\bmax\b', 'max'), (r'\bto no blue\b', 'takeoff, no blue'), (r'\bno blue\b', 'no blue'), (r'\balt\b', 'altitude'), (r'^nav$', 'nav'),
      (r'\bV 1\b', 'V one'), (r'\bV R\b', 'V R'), (r'\bV 2\b', 'V two'), (r'^split$', 'split'), (r'[()]', ','), (r'^Decel$', 'Decel'), (r'\d+', lambda m: ' '.join(ONES[int(c)] for c in m[0]))]

def spoken(lang, text):
    for a, b in DE if lang == 'de' else EN:
        text = re.sub(a, b, text)
    text = re.sub(r'\s+', ' ', text).strip(' ,')
    return text[0].upper() + text[1:] + ('' if text[-1] in '.!?' else '.')

NUM = {w: str(i) for i, w in enumerate(ONES)} | {'hundred': '00', 'thousand': '000', 'seventy': '70', 'niner': '9'}
NUM_DE = {'eins': '1', 'zwei': '2', 'zweitausend': '2000', 'zehntausend': '10000', 'tausend': '1000', 'dreihundertzwanzig': '320', 'drei': '3', 'siebzig': '70', 'einhundert': '100'}
def canon(lang, t):
    t = re.sub(r'(?<=\d)[.,](?=\d{3})', '', t.lower())
    words = re.findall(r'[a-zäöüß]+|\d+', t)
    s = ''.join((NUM if lang == 'en' else NUM_DE).get(w, w) for w in words)
    return s.replace('ß', 'ss').replace('00000', '000')

def trim(a, sr):
    e = librosa.feature.rms(y=a, frame_length=480, hop_length=120, center=True)[0]
    on = np.where(e > e.max() * 0.03)[0]
    return a[max(0, on[0] * 120 - 360): on[-1] * 120 + 1200]

ear = WhisperModel(wsp, device='cpu', compute_type='int8', cpu_threads=4)
def score(lang, text, a, sr):
    r = np.pad(librosa.resample(a, orig_sr=sr, target_sr=16000), 4000)
    heard = ' '.join(s.text for s in ear.transcribe(r, language=lang, beam_size=1, condition_on_previous_text=False)[0]).strip()
    x, y = canon(lang, text), canon(lang, heard)
    s = difflib.SequenceMatcher(None, x, y, autojunk=False).ratio()
    rate = len(re.sub(r'\W', '', text)) / (len(a) / sr)  # letters per second: far off means babble or a cut word
    if not 3.5 < rate < 24:
        s -= 0.4
    return round(s, 3), heard

todo = [l for l in json.load(open(lines)) if (not only or l['lang'] == only)]
for l in todo:
    l['id'] = hashlib.sha1(f"{l['lang']}|{l['key']}".encode()).hexdigest()[:10]
    l['say'] = spoken(l['lang'], l['text'])
tts = Qwen3TTSModel.from_pretrained(model, device_map='cpu', dtype=torch.bfloat16)
prompt = tts.create_voice_clone_prompt(ref_audio=ref, ref_text=REF)

# qwen-tts decodes the whole reference again in front of every text and cuts it off. Two seconds of lead-in sound the same and take a fraction of the time.
SKIP = max(0, prompt[0].ref_code.shape[0] - 25)
decoder = tts.model.speech_tokenizer
decoder.model.float()
decode = decoder.decode
def short_decode(items):
    wavs, sr = decode([{'audio_codes': x['audio_codes'][SKIP:]} for x in items])
    return [np.concatenate([np.zeros(SKIP * 1920, dtype='float32'), np.asarray(w, dtype='float32')]) for w in wavs], sr
decoder.decode = short_decode

start = time.time()
for turn in range(ROUNDS):
    open_ = [l for l in todo if (s := state.get(l['id'], {'score': 0, 'tries': 0}))['score'] < (0.9 if l['lang'] == 'de' else 0.99) and s['tries'] <= turn]
    if turn:
        open_.sort(key=lambda l: len(l['say']))
    else:
        open_ = open_[:10] + sorted(open_[10:], key=lambda l: (l['lang'] != 'en', len(l['say'])))
    for i in range(0, len(open_), BATCH):
        part = open_[i:i + BATCH]
        torch.manual_seed(1000 * turn + i)
        longest = max(len(l['say']) for l in part)
        out, sr = tts.generate_voice_clone(text=[l['say'] for l in part], language=['German' if l['lang'] == 'de' else 'English' for l in part], voice_clone_prompt=prompt, max_new_tokens=int(14 + longest * 1.2))
        for l, a in zip(part, out):
            a = trim(np.asarray(a, dtype='float32'), sr)
            s, heard = score(l['lang'], l['say'], a, sr)
            old = state.get(l['id'], {'score': -1, 'tries': 0})
            new = {**old, 'tries': old['tries'] + 1}
            if s > old['score']:
                sf.write(os.path.join(work, l['id'] + '.wav'), a, sr)
                new = {'score': s, 'tries': old['tries'] + 1, 'lang': l['lang'], 'key': l['key'], 'say': l['say'], 'heard': heard, 'dur': round(len(a) / sr, 2)}
            state[l['id']] = new
        json.dump(state, open(state_file, 'w'), ensure_ascii=False, indent=1)
        print(f"round {turn} {i + len(part)}/{len(open_)} {time.time() - start:.0f}s", flush=True)
