/* HomePit, recorded voice: finds the recordings for a text and plays them. Texts without a recording are left to the voice of the device.
 * The recordings are made by tools/build-voice.py from the texts that tools/voice-lines.js lists.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
const VOICE = (() => {
  // --- From written to spoken -----------------------------------------------------------------------------------------
  const spokenGerman = [[/T\.O CONFIG/g, 'Take-off Config'], [/T\.O/g, 'Take-off'], [/hPa/g, 'Hektopascal'], [/\bSTD\b/g, 'Standard'], [/TA\/RA/g, 'T A, R A'], [/\bLO\b/g, 'Low'], [/\bMED\b/g, 'Medium'], [/\bkg\b/gi, 'Kilogramm'], [/\bRNG\b/g, 'Range'], [/1\+F/g, '1 plus F'], [/A\/THR/g, 'Autothrust'], [/OP CLB/g, 'Open Climb'], [/OP DES/g, 'Open Descent'], [/G\/S/g, 'Glideslope'], [/V\/S/g, 'Vertical Speed'], [/\bCLB\b/g, 'Climb'], [/\bDES\b/g, 'Descent'], [/F-PLN/g, 'Flight Plan'], [/\*/g, '']];
  const spokenEnglish = [[/T\.O\.?/g, 'takeoff'], [/\bRWY\b/g, 'runway'], [/\bKG\b/g, 'kilograms'], [/PRED W\/S/g, 'predictive windshear'], [/\bSEL\b/g, 'selector'], [/1\+F/g, '1 plus F'], [/TA\/RA/g, 'T A, R A'], [/\bV([12R])\b/g, 'V $1'], [/\bLO\b/g, 'low'], [/\bMED\b/g, 'medium'], [/\bFT\b/g, 'feet'], [/\bBRK\b/g, 'brake'], [/&/g, 'and'], [/\bCONF\b/g, 'config'], [/\bLT\b/g, 'light'], [/\bDN\b/g, 'down']];
  // Voices spell short capitals and read long ones as words, so only real abbreviations stay in capitals.
  const speakable = (text, lang) => (lang === 'de'
    ? spokenGerman.reduce((s, [a, b]) => s.replace(a, b), text)
    : lang !== 'en' ? text : spokenEnglish.reduce((s, [a, b]) => s.replace(a, b), text).replace(/[A-Z]{2,}/g, (w) => (/^(ADIRS|ECAM|TCAS|FCU|MCDU|QNH|SID|TOGA|STD|MDA|DH)$/.test(w) ? w : w.toLowerCase())));

  // --- From spoken to recordings --------------------------------------------------------------------------------------
  const plain = (s) => s.toLowerCase().replace(/[^\p{L}\p{N}+/. -]/gu, ' ').replace(/[. ]+$/, '').replace(/\s+/g, ' ').trim();
  const sentences = (text) => text.split(/(?<=[.!?])\s+/).filter((s) => plain(s));
  // Numbers the way crews say them: 1018 is one zero one eight, 6400 is six thousand four hundred.
  function digits(n) {
    const round = /^\d+00$/.test(n) && Number(n) >= 1000;
    if (!round) return [...n].map((c) => (c === '.' ? 'decimal' : c));
    const rest = Number(n) % 1000 / 100;
    return [...String(Math.floor(Number(n) / 1000)), 'thousand', ...(rest ? [String(rest), 'hundred'] : [])];
  }
  // The recordings for a text, or null if one is missing. clips: { en: { text: file }, de: { ... } }
  function find(clips, text, lang) {
    const known = clips[lang] || {};
    const files = [];
    const add = (s) => (known[plain(s)] ? files.push(known[plain(s)]) : 0);
    for (const s of sentences(text)) {
      if (add(s)) continue;
      if (lang !== 'en') return null;
      for (const part of s.match(/\bV [12R]\b|\d+(?:\.\d+)?|[^\d,:]+?(?=\s*(?:\bV [12R]\b|\d|[,:]|$))/g) || []) {
        if (!plain(part) || add(part)) continue;
        if (!/^\d/.test(part) || !digits(part).every(add)) return null;
      }
    }
    return files.length ? files : null;
  }

  // --- Sound ----------------------------------------------------------------------------------------------------------
  // Clear, or like an intercom headset: narrow, a little driven, with a trace of hiss while somebody speaks.
  function chain(ctx, headset) {
    const input = ctx.createGain();
    if (!headset) {
      input.connect(ctx.destination);
      return { input, hiss: null };
    }
    const filter = (type, frequency, Q, gain = 0) => {
      const f = ctx.createBiquadFilter();
      f.type = type;
      f.frequency.value = frequency;
      f.Q.value = Q;
      f.gain.value = gain;
      return f;
    };
    const drive = ctx.createWaveShaper();
    drive.curve = Float32Array.from({ length: 1025 }, (_, i) => Math.tanh(2.2 * (i / 512 - 1)) / Math.tanh(2.2));
    const level = ctx.createDynamicsCompressor();
    level.threshold.value = -24;
    level.ratio.value = 5;
    level.attack.value = 0.003;
    level.release.value = 0.12;
    const out = ctx.createGain();
    out.gain.value = 0.46;
    const row = [input, filter('highpass', 320, 0.8), filter('highpass', 320, 0.8), filter('peaking', 1900, 0.9, 5), drive, filter('lowpass', 3600, 0.8), filter('lowpass', 3600, 0.8), level, out, ctx.destination];
    row.reduce((a, b) => (a.connect(b), b));
    const noise = ctx.createBuffer(1, ctx.sampleRate, ctx.sampleRate);
    const data = noise.getChannelData(0);
    for (let i = 0; i < data.length; i++) data[i] = Math.random() * 2 - 1;
    return { input, hiss: noise };
  }
  const GAP = 0.04;
  // Plays the buffers one after the other from time t. Returns the sources and the end.
  function schedule(ctx, target, list, t) {
    const start = t;
    const sources = list.map((buffer) => {
      const s = ctx.createBufferSource();
      s.buffer = buffer;
      s.connect(target.input);
      s.start(t);
      t += buffer.duration + GAP;
      return s;
    });
    if (target.hiss) {
      const s = ctx.createBufferSource();
      const g = ctx.createGain();
      s.buffer = target.hiss;
      s.loop = true;
      g.gain.setValueAtTime(0, Math.max(0, start - 0.06));
      g.gain.linearRampToValueAtTime(0.006, start);
      g.gain.setValueAtTime(0.006, t);
      g.gain.linearRampToValueAtTime(0, t + 0.12);
      s.connect(g).connect(target.input);
      s.start(Math.max(0, start - 0.06));
      s.stop(t + 0.12);
      sources.push(s);
    }
    return { sources, end: t };
  }

  // --- In the browser -------------------------------------------------------------------------------------------------
  let clips = {};
  let ctx = null;
  let targets = {};
  const buffers = new Map();
  if (typeof document !== 'undefined') {
    fetch('/_app/voice/index.json').then((r) => (r.ok ? r.json() : {})).then((c) => { clips = c; }).catch(() => { /* the voice of the device takes over */ });
  }
  function load(file) {
    if (!buffers.has(file)) {
      const b = fetch(`/_app/voice/${file}`).then((r) => {
        if (!r.ok) throw new Error(`${file}: ${r.status}`);
        return r.arrayBuffer();
      }).then((data) => ctx.decodeAudioData(data));
      b.catch(() => buffers.delete(file)); // try again next time
      buffers.set(file, b);
    }
    return buffers.get(file);
  }
  // Has to run inside a tap. soon: texts that must start without any delay later on.
  function unlock(soon = []) {
    const Context = window.AudioContext || window.webkitAudioContext;
    if (!Context || ctx) return;
    if (navigator.audioSession) navigator.audioSession.type = 'playback'; // otherwise the mute switch of an iPhone silences the copilot
    ctx = new Context();
    ctx.resume();
    for (const [text, lang] of soon) for (const f of find(clips, text, lang) || []) load(f).catch(() => {});
  }
  const has = (text, lang) => !!ctx && !!find(clips, text, lang);
  // Calls end() when finished, or fail() if there is no sound. Returns a function that stops it.
  function play(text, lang, headset, end, fail) {
    let sources = [];
    let over = false;
    const finish = (f) => { if (!over) { over = true; f(); } };
    (async () => {
      try {
        const list = await Promise.all(find(clips, text, lang).map(load));
        if (ctx.state !== 'running') {
          await Promise.race([ctx.resume(), new Promise((r) => setTimeout(r, 500))]);
          if (ctx.state !== 'running') throw new Error(`audio is ${ctx.state}`);
        }
        if (over) return;
        const target = targets[headset] || (targets[headset] = chain(ctx, headset));
        const run = schedule(ctx, target, list, ctx.currentTime + (headset ? 0.07 : 0.01));
        sources = run.sources;
        sources[list.length - 1].onended = () => finish(end);
      } catch (e) {
        console.warn(e);
        finish(fail);
      }
    })();
    return () => {
      over = true;
      for (const s of sources) s.stop();
    };
  }
  return { speakable, plain, sentences, find, chain, schedule, unlock, has, play };
})();
if (typeof module !== 'undefined') module.exports = VOICE;
