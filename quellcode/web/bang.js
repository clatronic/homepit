/* HomePit: the bang of a bird strike. The aircraft has no sound for it, so it is computed here and played by the browser.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
const bang = (() => {
  let audio = null;
  let played = 0;

  // Browsers stay silent until the page was tapped once.
  function wake() {
    const Audio = window.AudioContext || window.webkitAudioContext;
    if (!Audio) return;
    if (!audio) audio = new Audio();
    if (audio.state !== 'running') audio.resume().catch(() => {});
  }

  function play() {
    // Several windows on the same computer hear the same strike, one of them is enough.
    const last = Number(localStorage.getItem('flypad-remote-bang'));
    if (Date.now() - last < 400) return;
    localStorage.setItem('flypad-remote-bang', Date.now());
    wake();
    if (!audio) return;
    played++;
    const now = audio.currentTime + 0.02;
    const out = audio.createDynamicsCompressor();
    out.connect(audio.destination);
    // The blow: a low tone that drops quickly.
    const blow = audio.createOscillator();
    const blowGain = audio.createGain();
    blow.frequency.setValueAtTime(140, now);
    blow.frequency.exponentialRampToValueAtTime(38, now + 0.25);
    blowGain.gain.setValueAtTime(1, now);
    blowGain.gain.exponentialRampToValueAtTime(0.001, now + 0.5);
    blow.connect(blowGain).connect(out);
    blow.start(now);
    blow.stop(now + 0.5);
    // The crack and the rattling of the engine after it: noise that gets duller.
    const length = Math.round(audio.sampleRate * 1.6);
    const buffer = audio.createBuffer(1, length, audio.sampleRate);
    const data = buffer.getChannelData(0);
    for (let i = 0; i < length; i++) {
      const t = i / audio.sampleRate;
      const rattle = t < 0.08 ? 1 : 0.22 * (0.5 + 0.5 * Math.sin(2 * Math.PI * 17 * t)) * Math.exp(-2.2 * t);
      data[i] = (Math.random() * 2 - 1) * rattle;
    }
    const noise = audio.createBufferSource();
    const filter = audio.createBiquadFilter();
    noise.buffer = buffer;
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(2600, now);
    filter.frequency.exponentialRampToValueAtTime(320, now + 0.4);
    noise.connect(filter).connect(out);
    noise.start(now);
  }

  function connect() {
    const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
    watchLink(ws);
    ws.onopen = () => ws.send(JSON.stringify({ t: 'on', l: '', e: 'FLYPAD_REMOTE_BANG' }));
    ws.onmessage = (e) => {
      const m = JSON.parse(e.data);
      if (m.t === 'ev' && m.e === 'FLYPAD_REMOTE_BANG') play();
    };
    ws.onclose = () => setTimeout(connect, 2000);
  }
  connect();
  document.addEventListener('click', wake, true);
  return { played: () => played, running: () => !!audio && audio.state === 'running' };
})();
