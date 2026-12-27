/* HomePit, flight instructor: turns the values of the aircraft into plain German, and finds the usual reasons for
 * "why does it not ...". Works without the AI, and gives the AI its facts. Tables come from copilot-flow.js.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
const COACH = (() => {
  const landing = typeof LANDING !== 'undefined' ? LANDING : require('./landing-data.js');
  const F = typeof FLOW !== 'undefined' ? FLOW : require('./copilot-flow.js');
  const vars = {
    ...F.vars,
    vertArm: ['L:A32NX_FMA_VERTICAL_ARMED', 'number'], latArm: ['L:A32NX_FMA_LATERAL_ARMED', 'number'], thrMode: ['L:A32NX_AUTOTHRUST_MODE', 'number'], thrMsg: ['L:A32NX_AUTOTHRUST_MODE_MESSAGE', 'number'],
    spdManaged: ['L:A32NX_FCU_SPD_MANAGED_DOT', 'bool'], hdgManaged: ['L:A32NX_FCU_HDG_MANAGED_DOT', 'bool'],
    fcuHdg: ['L:A32NX_FCU_AFS_DISPLAY_HDG_TRK_VALUE', 'number'], fcuVs: ['L:A32NX_FCU_AFS_DISPLAY_VS_FPA_VALUE', 'number'], fpaMode: ['L:A32NX_FCU_AFS_DISPLAY_TRK_FPA_MODE', 'bool'],
    target: ['L:A32NX_FMGC_1_PFD_SELECTED_SPEED', 'number'], vls: ['L:A32NX_FAC_1_V_LS', 'number'], vmax: ['L:A32NX_FAC_1_V_MAX', 'number'], greenDot: ['L:A32NX_FAC_1_V_MAN', 'number'],
    mach: ['L:A32NX_ADIRS_ADR_1_MACH', 'number'], sat: ['L:A32NX_ADIRS_ADR_1_STATIC_AIR_TEMPERATURE', 'number'], windDir: ['L:A32NX_ADIRS_IR_1_WIND_DIRECTION_BNR', 'number'], windSpd: ['L:A32NX_ADIRS_IR_1_WIND_SPEED_BNR', 'number'],
    track: ['L:A32NX_ADIRS_IR_1_TRACK', 'number'], heading: ['L:A32NX_ADIRS_IR_1_HEADING', 'number'], pitch: ['L:A32NX_ADIRS_IR_1_PITCH', 'number'], roll: ['L:A32NX_ADIRS_IR_1_ROLL', 'number'],
    tdReached: ['L:A32NX_PFD_MSG_TD_REACHED', 'bool'], constraint: ['L:A32NX_FMGC_1_FM_ALTITUDE_CONSTRAINT', 'number'], profile: ['L:A32NX_PFD_TARGET_ALTITUDE', 'feet'], profileOn: ['L:A32NX_PFD_LINEAR_DEVIATION_ACTIVE', 'bool'],
    locOk: ['L:A32NX_RADIO_RECEIVER_LOC_IS_VALID', 'number'], gsOk: ['L:A32NX_RADIO_RECEIVER_GS_IS_VALID', 'number'], locDev: ['L:A32NX_RADIO_RECEIVER_LOC_DEVIATION', 'number'], gsDev: ['L:A32NX_RADIO_RECEIVER_GS_DEVIATION', 'number'],
    exped: ['L:A32NX_FMA_EXPEDITE_MODE', 'bool'],
    brakes: ['L:A32NX_SPOILERS_HANDLE_POSITION', 'number'], weight: ['TOTAL WEIGHT', 'kilograms'], wptDist: ['L:A32NX_EFIS_L_TO_WPT_DISTANCE', 'number'],
    lat_: ['PLANE LATITUDE', 'degrees'], lon_: ['PLANE LONGITUDE', 'degrees'],
  };
  const arinc = [...F.arinc, 'target', 'vls', 'vmax', 'greenDot', 'mach', 'sat', 'windDir', 'windSpd', 'track', 'heading', 'pitch', 'roll', 'constraint'];

  const ft = (n) => T`${grouped(Math.round(n / 10) * 10)} Fuß`;
  const kt = (n) => T`${Math.round(n)} Knoten`;
  const known = (n) => typeof n === 'number' && !Number.isNaN(n);
  const has = (mask, bit) => Math.floor((mask || 0) / 2 ** bit) % 2 === 1;
  const altitude = (v) => (v.qnhMode === 0 ? v.pa : v.ba) ?? v.pa ?? v.ba;
  const ap = (v) => !!(v.ap1 || v.ap2);
  const lever = (t) => (!known(t) ? T`unbekannt` : t < -0.5 ? T`Umkehrschub` : t < 1 ? T`Leerlauf` : t < 24 ? T`zwischen Leerlauf und CL` : t < 26 ? 'CL' : t < 34 ? T`zwischen CL und FLEX/MCT` : t < 36 ? 'FLEX/MCT' : t < 44 ? T`zwischen FLEX/MCT und TOGA` : 'TOGA');
  const inCL = (v) => v.tla1 > 24 && v.tla1 < 26 && v.tla2 > 24 && v.tla2 < 26;
  const belowCL = (v) => Math.max(v.tla1, v.tla2) <= 24;
  const THRUST = { 0: T`keine Anzeige`, 1: 'MAN TOGA', 3: 'MAN FLEX', 5: 'MAN MCT', 6: 'MAN THR', 7: 'SPEED', 8: 'MACH', 9: 'THR MCT', 10: 'THR CLB', 11: 'THR LVR', 12: 'THR IDLE', 13: 'A.FLOOR', 14: 'TOGA LK' };
  const MESSAGE = { 1: 'THR LK', 2: 'LVR TOGA', 3: 'LVR CLB', 4: 'LVR MCT', 5: 'LVR ASYM' };
  const FM = [T`Vorbereitung`, T`Start`, T`Steigflug`, T`Reiseflug`, T`Sinkflug`, T`Anflug`, T`Durchstarten`, T`Beendet`];
  const vert = (v) => (F.vertical[v.vert] || [T`keiner`, ''])[0];
  const lat = (v) => (F.lateral[v.lat] || [T`keiner`, ''])[0];
  const armed = (v) => [['ALT', 'vertArm', 0], ['ALT CST', 'vertArm', 1], ['CLB', 'vertArm', 2], ['DES', 'vertArm', 3], ['G/S', 'vertArm', 4], ['FINAL', 'vertArm', 5], ['NAV', 'latArm', 0], ['LOC', 'latArm', 1]].filter(([, k, b]) => has(v[k], b)).map(([n]) => n);
  const profileDelta = (v) => (v.profileOn && known(v.profile) && known(altitude(v)) ? altitude(v) - v.profile : undefined);

  /* The facts for the AI. ctx: { warnings: [title], tod: NM to the top of descent, route: { rest, next }, log: [text], open: [text], phase } */
  function facts(v, ctx = {}) {
    const alt = altitude(v);
    const out = [];
    const add = (name, value) => { if (value !== undefined && value !== '' && value !== null) out.push(`${name}: ${value}`); };
    add('Flugabschnitt', ctx.phase);
    add('Phase im Bordcomputer', FM[v.fm]);
    add('Am Boden', v.gnd ? 'ja' : 'nein');
    if (known(alt)) add('Angezeigte Höhe', `${ft(alt)} (Höhenmesser auf ${v.qnhMode === 0 ? 'STD' : 'QNH'})`);
    if (!v.gnd && known(v.agl)) add('Höhe über Grund', ft(v.agl));
    if (known(v.vs)) add('Steig- oder Sinkrate', `${Math.round(v.vs / 10) * 10} Fuß pro Minute`);
    if (known(v.cas)) add('Geschwindigkeit', `${kt(v.cas)} angezeigt${known(v.mach) && v.mach > 0.45 ? `, Mach ${v.mach.toFixed(2)}` : ''}, ${kt(v.gs)} über Grund`);
    if (known(v.target)) add('Zielgeschwindigkeit', `${kt(v.target)}, ${v.spdManaged ? 'managed (Bordcomputer)' : 'selected (vom Piloten gedreht)'}`);
    if (!v.gnd) add('Grenzen auf dem Geschwindigkeitsband', [known(v.vls) && `VLS ${Math.round(v.vls)}`, known(v.greenDot) && `Green Dot ${Math.round(v.greenDot)}`, known(v.vmax) && `VMAX ${Math.round(v.vmax)}`].filter(Boolean).join(', '));
    if (!v.gnd && known(v.pitch)) add('Lage', `Nase ${v.pitch.toFixed(1)} Grad, Querneigung ${Math.abs(Math.round(v.roll || 0))} Grad`);
    add('Autopilot', ap(v) ? `an (${[v.ap1 && 'AP1', v.ap2 && 'AP2'].filter(Boolean).join(' und ')})` : 'aus');
    add('Automatischer Schub', ['aus', 'bereit, aber nicht aktiv', 'aktiv'][v.athr]);
    add('Schubanzeige auf dem PFD', THRUST[v.thrMode]);
    add('Blinkende Schubmeldung', MESSAGE[v.thrMsg]);
    add('Schubhebel', `links ${lever(v.tla1)}, rechts ${lever(v.tla2)}`);
    add('Triebwerke', [1, 2].map((n) => `${n} ${['aus', 'läuft', 'startet', 'startet neu', 'fährt herunter'][v[`e${n}`]] || 'unbekannt'}${v[`e${n}`] === 1 && known(v[`n1${n}`]) ? ` mit ${Math.round(v[`n1${n}`])} Prozent N1` : ''}`).join(', '));
    add('Vertikaler Modus', vert(v));
    add('Lateraler Modus', lat(v));
    add('Scharfgestellte Modi', armed(v).join(', ') || 'keine');
    if (v.exped) add('EXPED', 'an');
    if (v.fcuAlt) add('Höhe am FCU', ft(v.fcuAlt));
    if ((v.vert === 14 || v.vert === 15) && known(v.fcuVs)) add(v.fpaMode ? 'FPA am FCU' : 'V/S am FCU', v.fpaMode ? `${v.fcuVs.toFixed(1)} Grad` : `${Math.round(v.fcuVs)} Fuß pro Minute`);
    add('Kurs am FCU', v.hdgManaged ? 'managed, folgt der Route' : known(v.fcuHdg) && v.fcuHdg >= 0 ? `${Math.round(v.fcuHdg)} Grad gedreht` : undefined);
    if (known(v.heading)) add('Steuerkurs', `${Math.round(v.heading)} Grad${known(v.track) ? `, Kurs über Grund ${Math.round(v.track)} Grad` : ''}`);
    if (known(v.windSpd) && !v.gnd) add('Wind', `aus ${Math.round(((v.windDir || 0) + 360) % 360)} Grad mit ${kt(v.windSpd)}`);
    if (v.constraint > 0) add('Nächste Höhenbeschränkung', ft(v.constraint));
    if (v.tdReached) add('Meldung auf dem PFD', 'T/D REACHED');
    if (known(ctx.tod)) add('Entfernung bis T/D (Luftlinie)', `${Math.round(ctx.tod)} NM`);
    const delta = profileDelta(v);
    if (delta !== undefined) add('Zum Sinkprofil', Math.abs(delta) < 200 ? 'genau auf dem Profil' : `${ft(Math.abs(delta))} ${delta > 0 ? 'zu hoch' : 'zu tief'}`);
    if (ctx.route) {
      if (ctx.route.next) add('Nächster Wegpunkt', `${ctx.route.next}${v.wptDist > 0 ? ` in ${Math.round(v.wptDist)} NM` : ''}`);
      if (known(ctx.route.rest)) add('Reststrecke zum Ziel (Luftlinie)', `${Math.round(ctx.route.rest)} NM nach ${ctx.route.to}`);
    }
    if (v.fm >= 3 || v.ls) {
      add('ILS-Signal', `LOC ${v.locOk ? 'empfangen' : 'kein Signal'}, Gleitpfad ${v.gsOk ? 'empfangen' : 'kein Signal'}, LS-Anzeige ${v.ls ? 'an' : 'aus'}`);
      if (v.gsOk) add('Lage zum Gleitpfad', Math.abs(v.gsDev) < 0.1 ? 'genau darauf' : v.gsDev > 0 ? 'wir sind darüber, zu hoch' : 'wir sind darunter');
    }
    add('Klappenhebel', ['0', '1', '2', '3', 'FULL'][v.flaps]);
    add('Fahrwerk', v.gear > 0.5 ? (v.gearL > 0.99 && v.gearR > 0.99 && v.gearC > 0.99 ? 'ausgefahren und verriegelt' : 'fährt aus') : v.gearL > 0.01 ? 'fährt ein' : 'eingefahren');
    add('Bremsklappen', `${v.brakes > 0.05 ? `${Math.round(v.brakes * 100)} Prozent draußen` : 'drin'}${v.splr ? ', scharf gestellt' : ''}`);
    add('Autobrake', ['aus', 'LO', 'MED', 'MAX'][v.brk]);
    add('Parkbremse', v.park ? 'gesetzt' : 'gelöst');
    if (v.v1 > 0 && (v.gnd || v.fm <= 1)) add('Startgeschwindigkeiten', `V1 ${v.v1}, VR ${v.vr}, V2 ${v.v2}`);
    if (v.fuel) add('Treibstoff', `${Math.round(v.fuel / 10) * 10} Kilogramm`);
    if (v.weight) add('Gewicht', `${(v.weight / 1000).toFixed(1)} Tonnen`);
    if (known(v.sat)) add('Außentemperatur', `${Math.round(v.sat)} Grad${v.cloud ? ', in Wolken' : ''}`);
    add('Enteisung der Triebwerke', v.eai1 && v.eai2 ? 'an' : v.eai1 || v.eai2 ? 'nur ein Triebwerk an' : 'aus');
    add('Strom', `${v.ac1 ? 'Netz versorgt' : 'Hauptnetz ohne Strom'}${v.apuAvail ? ', APU läuft' : ''}${v.ext ? ', Bodenstrom an' : ''}`);
    if (v.gnd) add('ADIRS', [1, 2, 3].map((n) => ['aus', 'richtet sich aus', 'bereit'][v[`align${n}`]]).join(', '));
    add('Meldungen auf dem ECAM', ctx.warnings && ctx.warnings.length ? ctx.warnings.join('; ') : 'keine');
    if (ctx.open && ctx.open.length) add('Laut Ablauf in diesem Abschnitt noch offen', ctx.open.join('; '));
    if (ctx.landing) out.push('Letzte Landung:', landing.facts(ctx.landing));
    if (ctx.log && ctx.log.length) out.push('Verlauf der letzten Minuten:', ...ctx.log.map((l) => `- ${l}`));
    return out.join('\n');
  }

  /* What the question is about. The first match wins, so narrow topics come first. */
  const topics = [
    ['landing', /aufgesetzt|aufsetzen|gelandet|\b(wie war|war|bewert\w*|analys\w*)\b.*(landung|anflug)|(meine|letzte)n? landung/],
    ['warning', /warn|meldung|piep|störung|fehler|ecam|master|alarm|kaputt|ausgefallen/],
    ['approach', /\bils\b|gleitpfad|gleit|glide|\bloc\b|localizer|leitstrahl|\bappr|fängt.*(ein|nicht)/],
    ['mode', /modus|\bmodi|\bfma\b|oben.*(pfd|steht)|bedeutet|steht da/],
    ['profile', /(bin|sind) (ich|wir) (noch )?zu (hoch|tief|niedrig)|\bt ?\/? ?d\b|top of descent|wann.*sink|profil/],
    ['descend', /sink|sinkt|runter|abstieg|descent|nach unten|tiefer/],
    ['climb', /steig|klettert|höher|climb|nach oben/],
    ['speed', /schnell|langsam|geschwindigkeit|speed|knoten|brems|tempo|beschleunig/],
    ['turn', /kurs|kurve|dreht|biegt|abbieg|heading|richtung|route|strecke|links|rechts/],
    ['thrust', /schub|autothrust|a ?\/? ?thr|\bgas\b|triebwerk|leistung/],
    ['ap', /autopilot|auto pilot|\bap ?[12]?\b/],
    ['next', /als n(ä|ae)chstes|was (soll|muss|kann) ich|was jetzt|was nun|vergessen|zu tun|checkliste/],
    ['status', /passiert|was macht er|wo sind wir|lage|status|überblick/],
  ];
  // The same in the other languages, by the beginnings of words. The order counts here as well.
  const elsewhere = [
    ['landing', /my landing|last landing|touch.?down|atterrissage|aterriza|pouso|aterrag|atterraggio|посадк|着陆怎|我的着陆|落地|着陸/],
    ['warning', /warning|\bmessage|caution|alarm|ecam|broken|alert|panne|aviso|avería|falha|guasto|avviso|предупрежд|неисправ|отказ|警告|故障|警報/],
    ['approach', /\bils\b|glide|\bloc\b|localizer|\bappr|approche|plan de descente|aproxima|senda|planeo|planeio|rampa de|avvicinamento|sentiero|глиссад|заход|下滑道|进近|グライド|アプローチ|進入/],
    ['mode', /\bmodes?\b|\bmodo|modalità|\bfma\b|\bpfd\b|режим|模式|モード/],
    ['profile', /too (high|low)|trop (haut|bas)|(muy|demasiado) (alt|baj)|(muito|demasiado) (alt|baix)|troppo (alt|bass)|(alto|baixo) demais|\bt ?\/ ?d\b|top of descent|слишком (выс|низ)|太高|太低|高すぎ|低すぎ|profil/],
    ['descend', /descen|descend|desç|\bdesc|sink|\b(di)?scend[eio]|disces|going down|снижа|снизи|下降|降下/],
    ['climb', /climb|ascend|asciend|going up|mont|\bsub[ei]|\bsob[ei]|subir|\bsal[ie]|набира|набор|поднима|爬升|上升|上昇/],
    ['speed', /speed|fast|slow|knots|vitesse|rapide|\bvite|lent|velocid|rápid|velocità|veloc|скорост|быстр|медленн|速度|[太么]快|太慢|速い|遅い/],
    ['turn', /turn|heading|route|course|left|\bright\b(?! now)|\bcap\b|virage|tourne|rumbo|gira|curva|proa|\brota|\bvira|курс|поворот|поворач|маршрут|转弯|左转|右转|航向|航路|旋回|曲が|針路/],
    ['thrust', /thrust|a ?\/? ?thr|throttle|engine|power|poussée|moteur|empuje|motor|empuxo|spinta|тяг|двигател|推力|发动机|エンジン/],
    ['ap', /auto ?-?pilot|\bap ?[12]?\b|piloto automático|pilota automatico|pilote automatique|автопилот|自动驾驶|自動操縦|オートパイロット/],
    ['next', /what (should|must|do|can) i|next|now what|check ?list|que dois-je|que faire|ensuite|prochain|qué (debo|hago|tengo)|siguiente|(o )?que (devo|faço)|próxim|cosa (devo|faccio)|prossim|что (мне )?(сейчас |теперь )?(делать|дальше)|чек-лист|该做什么|下一步|检查单|何をす|次は|チェックリスト/],
    ['status', /happening|status|where are we|what is it doing|se passe|pasando|acontecendo|succede|происходит|в чём дело|发生了?什么|状态|怎么回事|何が起き|状況|どうなって/],
  ];
  const topicOf = (question) => ((LANG === 'de' ? topics : elsewhere).find(([, p]) => p.test(question.toLowerCase())) || [null])[0];

  const handsOff = T`Der Autopilot ist aus, du fliegst von Hand.`;
  const says = (table, mode) => (table[mode] && table[mode][1] ? T`Oben auf dem PFD steht ${table[mode][0]}. ${table[mode][1]}` : '');
  const FOLLOWS_PATH = (v) => v.vert === 24 || (v.vert >= 30 && v.vert <= 34);

  // At FLEX or TOGA the automatic thrust only waits, and that is right until LVR CLB flashes.
  const atTakeoff = (v) => v.athr === 1 && [1, 3, 5].includes(v.thrMode) && v.thrMsg !== 3;
  const waitForClimb = [T`Der automatische Schub ist bereit, das ist jetzt richtig so.`, T`Zieh die Hebel erst in die Raste CL, wenn auf dem PFD LVR CLB blinkt.`];

  const rules = {
    descend(v, ctx) {
      const alt = altitude(v);
      if (v.gnd) return [T`Wir stehen am Boden.`];
      if (!known(alt)) return [F.noAir];
      if (v.vs < -400) {
        const slow = v.vert === 23 && v.vs > -1300 && (v.fm < 4 || profileDelta(v) < -200);
        return [T`Er sinkt gerade, mit ${ft(-v.vs)} pro Minute.`, slow ? T`So flach geht es, weil wir noch unter dem berechneten Profil sind. Sobald er es trifft, sinkt er von selbst steiler.` : ''];
      }
      if (FOLLOWS_PATH(v)) return [says(F.vertical, v.vert)];
      if (!ap(v)) return [handsOff, T`Drück die Nase sanft nach unten und nimm den Schub zurück, oder schalte am FCU AP 1 ein.`];
      if (v.vert === 40 || v.vert === 41) return [T`Er ist noch im Startmodus SRS und will steigen. Dreh am FCU die Höhe unter unsere jetzige und zieh den ALT-Knopf.`];
      if (v.fcuAlt >= alt - 150) {
        if (v.vert === 12 || v.vert === 22) return [T`Er steigt gerade auf ${ft(v.fcuAlt)}, so ist es am FCU eingestellt.`, T`Dreh am ALT-Knopf eine niedrigere Höhe und zieh ihn, dann sinkt er sofort.`];
        return [T`Am FCU stehen ${ft(v.fcuAlt)}, also nicht tiefer als wir gerade fliegen. Darunter sinkt er nie.`, T`Dreh am ALT-Knopf eine niedrigere Höhe. Danach drücken für den Sinkflug nach Plan, oder ziehen, damit er sofort sinkt.`];
      }
      if (v.vert === 20 || v.vert === 21) return [T`Er hält ${v.constraint > 0 ? T`mit ${ft(v.constraint)} ` : ''}eine Höhenbeschränkung aus dem Flugplan. Danach sinkt er von selbst weiter.`, T`Willst du nicht warten, zieh den ALT-Knopf am FCU.`];
      if (v.vert === 14 || v.vert === 15) return [T`Er hält eine feste Rate, und die zeigt nicht nach unten.`, v.fpaMode ? T`Dreh am V/S-Knopf auf etwa minus 3 Grad.` : T`Dreh am V/S-Knopf auf etwa minus 1.500, oder zieh den ALT-Knopf.`];
      if (v.vert === 13 || v.vert === 23) return [T`Der Sinkflug ist mit ${vert(v)} schon ausgelöst, die Nase senkt sich gerade erst.`, Math.max(v.tla1, v.tla2) > 26 ? T`Deine Schubhebel stehen aber über CL. Zieh sie zurück in die Raste CL.` : v.cas < v.target - 10 ? T`Er holt dabei zuerst Geschwindigkeit.` : ''];
      const when = v.tdReached ? T`Den Punkt T/D haben wir schon erreicht.` : known(ctx.tod) && ctx.tod > 3 ? T`Bis zum Punkt T/D sind es noch etwa ${Math.round(ctx.tod)} Meilen.` : T`Der A320 beginnt den Sinkflug nie von selbst.`;
      return [T`${ft(v.fcuAlt)} sind am FCU gedreht, aber der Sinkflug ist nicht ausgelöst. Er hält mit ${vert(v)} die Höhe.`, T`${when} Drück den ALT-Knopf für den Sinkflug nach Plan, oder zieh ihn, damit er sofort sinkt.`];
    },
    climb(v) {
      const alt = altitude(v);
      if (v.gnd) return [T`Wir stehen am Boden.`];
      if (!known(alt)) return [F.noAir];
      if (v.vs > 400) return [T`Er steigt gerade, mit ${ft(v.vs)} pro Minute.`, v.brakes > 0.05 ? T`Die Bremsklappen sind aber draußen und bremsen. Schieb den Hebel nach vorn.` : v.vs < 1000 && altitude(v) > 30000 ? T`So weit oben ist die Luft dünn, mehr schafft er bei unserem Gewicht kaum.` : ''];
      if (v.brakes > 0.05) return [T`Die Bremsklappen sind draußen. Schieb den Hebel in der Mittelkonsole ganz nach vorn.`];
      if (!ap(v)) return [handsOff, T`Zieh die Nase sanft hoch und prüfe, ob die Schubhebel in der Raste CL stehen.`];
      if (v.fcuAlt <= alt + 150) return [T`Am FCU stehen ${ft(v.fcuAlt)}, höher steigt er nicht.`, T`Dreh am ALT-Knopf eine größere Höhe. Danach drücken für den Steigflug nach Plan, oder ziehen, damit er direkt steigt.`];
      if (belowCL(v)) return [T`Die Schubhebel stehen unter der Raste CL, darum fehlt ihm die Leistung.`, T`Schieb beide nach vorn in die Raste CL.`];
      if (v.e1 !== 1 || v.e2 !== 1) return [T`Es läuft nur ein Triebwerk, damit steigt er viel schlechter.`, T`Schau auf dem PFD, dass die Geschwindigkeit nicht unter Green Dot fällt.`];
      if (v.vert === 20 || v.vert === 21) return [T`Er hält ${v.constraint > 0 ? T`mit ${ft(v.constraint)} ` : ''}eine Höhenbeschränkung aus dem Flugplan. Danach steigt er von selbst weiter.`, T`Willst du nicht warten, zieh den ALT-Knopf am FCU.`];
      if (v.vert === 14 || v.vert === 15) return [T`Er hält eine feste Rate, und die zeigt nicht nach oben.`, T`Dreh am V/S-Knopf auf plus, oder zieh den ALT-Knopf.`];
      if (v.vert === 12 || v.vert === 22) return [T`Der Steigflug ist mit ${vert(v)} schon ausgelöst.`, v.cas < v.target - 8 ? T`Er holt zuerst Geschwindigkeit, danach steigt er.` : alt > 30000 ? T`So weit oben kann er für mehr Höhe zu schwer sein. Schau im MCDU auf der Seite PROG nach REC MAX.` : T`Gib ihm einen Moment.`];
      return [T`${ft(v.fcuAlt)} sind am FCU gedreht, aber der Steigflug ist nicht ausgelöst. Er hält mit ${vert(v)} die Höhe.`, T`Drück den ALT-Knopf für den Steigflug nach Plan, oder zieh ihn, damit er direkt steigt.`];
    },
    speed(v, ctx, question) {
      if (v.gnd) return [T`Wir ${v.gs > 1 ? T`rollen mit ${kt(v.gs)}` : T`stehen`}.`, v.park && v.gs < 1 ? T`Die Parkbremse ist gesetzt.` : ''];
      if (known(v.vmax) && v.cas > v.vmax) return [T`Zu schnell! ${v.flaps ? T`Bei dieser Klappenstellung` : T`Gerade`} sind höchstens ${kt(v.vmax)} erlaubt.`, T`Nimm den Schub weg und zieh die Bremsklappen.`];
      if (known(v.vls) && v.cas < v.vls - 3) return [T`Zu langsam! Das Minimum ist gerade ${kt(v.vls)}.`, T`Nase runter und Schub geben.`];
      const out = [];
      const diff = known(v.target) ? v.cas - v.target : 0;
      if (!v.athr) out.push(T`Der automatische Schub ist aus, du regelst die Geschwindigkeit selbst.`, T`Mit der Taste A/THR am FCU und den Hebeln in der Raste CL übernimmt er wieder.`);
      else if (atTakeoff(v)) out.push(...waitForClimb);
      else if (v.athr === 1) out.push(T`Der automatische Schub ist nur bereit, aber nicht aktiv.`, T`Stell beide Schubhebel in die Raste CL.`);
      else if (diff > 12) {
        out.push(T`Wir haben ${kt(v.cas)}, Ziel sind ${kt(v.target)}.`);
        if (v.vert === 23) out.push(T`Im Sinkflug nach Plan darf er etwas schneller werden, um das Profil zu halten. Zieh die Bremsklappen, wenn es zu viel wird.`);
        else if (v.vs < -500) out.push(T`Beim Sinken nimmt er nur langsam ab. Zieh die Bremsklappen oder sinke flacher.`);
        else out.push(T`Er nimmt schon Schub weg, das dauert einen Moment.`);
      } else if (diff < -12) {
        out.push(T`Wir haben ${kt(v.cas)}, Ziel sind ${kt(v.target)}.`);
        out.push(v.brakes > 0.05 ? T`Die Bremsklappen sind draußen. Schieb den Hebel ganz nach vorn.` : belowCL(v) ? T`Die Schubhebel stehen unter CL und begrenzen ihn. Schieb sie in die Raste CL.` : T`Er beschleunigt noch.`);
      } else {
        out.push(T`Er hält ${kt(v.target ?? v.cas)}, ${v.spdManaged ? T`das gibt der Bordcomputer vor` : T`das hast du am FCU gedreht`}.`);
        if (!v.spdManaged) out.push(T`Drück den Geschwindigkeitsknopf, dann übernimmt wieder der Bordcomputer.`);
        else if (altitude(v) < 10500 && v.target > 235 && v.target < 260) out.push(T`Unter 10.000 Fuß plant er mit höchstens 250 Knoten.`);
        else if (v.fm === 4 && /schnell|brems/.test(question || '')) out.push(T`Langsamer wird er erst mit der Anflugphase. Du kannst sie im MCDU auf der Seite PERF aktivieren.`);
        else out.push(T`Willst du etwas anderes, dreh am Geschwindigkeitsknopf und zieh ihn.`);
      }
      return out;
    },
    turn(v) {
      if (v.gnd) return [T`Am Boden lenkst du selbst mit den Pedalen.`];
      if (!ap(v)) return [handsOff, T`Folge dem senkrechten grünen Balken auf dem PFD, oder schalte am FCU AP 1 ein.`];
      if (v.lat === 10 || v.lat === 11) {
        const to = known(v.fcuHdg) && v.fcuHdg >= 0 ? T` und fliegt ${Math.round(v.fcuHdg)} Grad` : '';
        if (has(v.latArm, 0)) return [T`Er folgt dem Kurs am FCU${to}. NAV ist scharf und übernimmt, sobald er die Route kreuzt.`, T`Kreuzt er sie nicht, dreh den Kurs auf die Route zu.`];
        if (has(v.latArm, 1)) return [T`Er folgt dem Kurs am FCU${to}. LOC ist scharf und übernimmt, sobald er den Landekurs erreicht.`];
        return [T`Er folgt nicht der Route, sondern dem Kurs am FCU${to}.`, T`Drück den HDG-Knopf, dann fliegt er wieder die Route aus dem MCDU.`];
      }
      if (v.lat === 20) return [T`Er folgt der Route aus dem MCDU.`, Math.round(v.wptDist) > 1 ? T`Der nächste Wegpunkt ist noch ${Math.round(v.wptDist)} Meilen entfernt. Kurven beginnt er schon kurz davor.` : T`Kurven beginnt er schon kurz vor dem Wegpunkt.`];
      return [says(F.lateral, v.lat) || T`Lateral ist gerade kein Modus aktiv. Drück den HDG-Knopf für die Route oder zieh ihn für einen eigenen Kurs.`];
    },
    approach(v) {
      if (v.gnd) return [T`Wir sind am Boden.`];
      if (v.vert >= 31 && v.vert <= 34) return [T`Er ist auf dem Gleitpfad, alles passt.`, says(F.vertical, v.vert)];
      if (v.vert === 24) return [says(F.vertical, 24)];
      const loc = v.lat === 30 || v.lat === 31;
      if (!v.locOk && !loc) return [T`Ich sehe kein ILS-Signal.`, T`Prüfe im MCDU auf der Seite RAD NAV, ob das ILS der Landebahn eingetragen ist, und ob wir nah genug davor sind.`];
      if (!has(v.vertArm, 4) && v.vert !== 30) return [T`Der Gleitpfad ist nicht scharf gestellt${loc ? T`, nur der Landekurs` : ''}.`, T`Drück am FCU die Taste APPR. Dann muss auf dem PFD in Blau G/S stehen.`];
      if (!loc) return [T`LOC und Gleitpfad sind scharf, aber wir sind noch nicht auf dem Landekurs.`, T`Flieg mit höchstens 30 Grad Unterschied auf ihn zu. Erst nach LOC fängt er den Gleitpfad.`];
      if (v.vert === 30) return [says(F.vertical, 30)];
      if (v.gsOk && v.gsDev > 0.15) return [T`Wir sind über dem Gleitpfad, von oben fängt er ihn schlecht.`, T`Dreh am FCU eine Höhe über unserer jetzigen und zieh V/S mit etwa minus 1.500, bis er ihn von oben trifft. Klappt das nicht bis 1.000 Fuß über Grund, starte durch.`];
      return [T`Alles ist scharf, wir sind noch unter dem Gleitpfad.`, T`Halte die Höhe, er kommt von oben auf uns zu und wird dann von selbst eingefangen.`];
    },
    profile(v, ctx) {
      if (v.gnd) return [T`Wir stehen am Boden.`];
      if (v.gsOk && v.fm >= 4 && v.ls) return [Math.abs(v.gsDev) < 0.1 ? T`Wir sind genau auf dem Gleitpfad.` : v.gsDev > 0 ? T`Wir sind über dem Gleitpfad, also zu hoch.` : T`Wir sind unter dem Gleitpfad.`];
      const delta = profileDelta(v);
      if (delta !== undefined) {
        if (Math.abs(delta) < 200) return [T`Wir sind genau auf dem berechneten Sinkprofil.`];
        return delta > 0 ? [T`Wir sind ${ft(delta)} zu hoch.`, T`Zieh die Bremsklappen, bis der grüne Punkt neben dem Höhenband wieder in der Mitte ist.`] : [T`Wir sind ${ft(-delta)} unter dem Profil.`, T`Das ist unkritisch, er sinkt flacher, bis er es trifft.`];
      }
      if (v.tdReached) return [T`Den Punkt T/D haben wir erreicht.`, T`Dreh am FCU die niedrigere Höhe und drück den ALT-Knopf.`];
      if (v.fm < 4 && known(ctx.tod)) return [T`Bis zum Punkt T/D sind es noch etwa ${Math.max(2, Math.round(ctx.tod))} Meilen, ungefähr ${Math.max(2, Math.round((ctx.tod / Math.max(v.gs, 150)) * 60))} Minuten.`, T`Dort drehst du die niedrigere Höhe und drückst den ALT-Knopf.`];
      if (v.fm === 3 || v.fm === 2) return [T`Den Punkt T/D sehe ich noch nicht.`, T`Wähle im MCDU Landebahn und Anflug. Dann erscheint er als weißer Pfeil auf dem ND.`];
      return [];
    },
    thrust(v) {
      const out = [];
      if (v.thrMsg === 3) out.push(T`Auf dem PFD blinkt LVR CLB. Zieh oder schieb beide Schubhebel in die Raste CL.`);
      else if (v.thrMsg === 4) out.push(T`Auf dem PFD steht LVR MCT. Schieb den Hebel des laufenden Triebwerks in die Raste FLEX/MCT.`);
      else if (v.thrMode === 14 || v.thrMode === 13) out.push(T`Der Schutz gegen das Überziehen hat vollen Schub gegeben. Nase runter, dann den automatischen Schub mit der Taste am Hebel abschalten und neu einschalten.`);
      else if (v.gnd) out.push(T`Am Boden gibst du den Schub mit den Hebeln selbst vor. Sie stehen auf ${lever(v.tla1)}.`);
      else if (!v.athr) out.push(T`Der automatische Schub ist aus.`, T`Drück A/THR am FCU und stell die Hebel in die Raste CL.`);
      else if (atTakeoff(v)) out.push(...waitForClimb);
      else if (v.athr === 1) out.push(T`Der automatische Schub ist bereit, aber nicht aktiv.`, T`Stell beide Schubhebel in die Raste CL.`);
      else if (v.thrMode === 12) out.push(T`Er sinkt im Leerlauf, die Nase regelt dabei die Geschwindigkeit.`, T`Das ist richtig so.`);
      else if (v.thrMode === 10) out.push(T`Er gibt volle Steigleistung, die Nase regelt dabei die Geschwindigkeit.`);
      else out.push(T`Der automatische Schub ist aktiv und hält ${known(v.target) ? kt(v.target) : T`die Geschwindigkeit`}.`, inCL(v) ? T`Die Hebel bewegen sich beim Airbus nicht mit, sie bleiben in CL.` : '');
      return out;
    },
    ap(v, ctx) {
      if (ap(v)) return [T`Der Autopilot ist an.`, T`Er fliegt ${lat(v)} und ${vert(v)}.`];
      if (v.gnd) return [T`Am Boden lässt er sich nicht einschalten. Das geht kurz nach dem Abheben, ab etwa 100 Fuß.`];
      return [handsOff, T`Drück AP 1 am FCU und halte dabei den Sidestick ruhig, sonst schaltet er gleich wieder ab.`, ctx.apOff ? T`Abgeschaltet hat er sich ${ctx.apOff}.` : ''];
    },
    warning(v, ctx) {
      const list = ctx.warnings || [];
      if (!list.length) return [T`Auf dem ECAM steht gerade keine Störung.`];
      const w = list.map((t) => F.warnings.find(([p]) => p.test(t))).find(Boolean);
      return w ? [T`Auf dem ECAM steht ${list[0]}.`, w[2]] : [T`Auf dem ECAM steht ${list[0]}.`, T`Arbeite die blauen Zeilen darunter der Reihe nach ab.`];
    },
    mode(v) {
      if (v.gnd && !F.vertical[v.vert]) return [T`Der Autopilot ist noch nicht aktiv, darum ist die obere Zeile auf dem PFD fast leer.`];
      return [F.vertical[v.vert] && `${F.vertical[v.vert][0]}: ${F.vertical[v.vert][1]}`, F.lateral[v.lat] && F.lateral[v.lat][1] && `${F.lateral[v.lat][0]}: ${F.lateral[v.lat][1]}`];
    },
    next(v, ctx) {
      const open = ctx.open || [];
      if (!open.length) return [T`Gerade ist nichts offen.`, ctx.phase ? T`Wir sind im Abschnitt ${ctx.phase}.` : ''];
      return [T`Als Nächstes: ${open[0]}.`, open[1] ? T`Danach: ${open[1]}.` : ''];
    },
    status: (v) => F.summary(v),
  };

  /** The answer without AI, or an empty text if the question fits no topic. */
  function answer(question, v, ctx = {}) {
    if (topicOf(question) === 'landing') return landing.answer(ctx.landing);
    if (v.gnd === undefined) return T`Ich habe gerade keine Daten vom Simulator. Lade einen Flug mit dem FlyByWire A32NX.`;
    const topic = topicOf(question);
    return topic ? rules[topic](v, ctx, question.toLowerCase()).filter(Boolean).join(' ') : '';
  }

  /** What the crew still has to do in this part of the flight. s remembers { id, flown } between the calls. */
  function progress(v, s) {
    const openIn = (p) => p.items.filter((i) => !i.opt && i.ok && !(i.na && i.na(v)) && !(i.due && !i.due(v)) && !i.ok(v));
    s.id = F.detect(v, s, (id) => !openIn(F.phase(id)).length);
    const p = F.phase(s.id);
    return { phase: p.name, open: openIn(p).map((i) => i.do) };
  }

  /* Changes worth remembering: [name, value now]. */
  const watched = (v) => [
    ['Autopilot', ap(v) ? 'an' : 'aus'], ['Automatischer Schub', ['aus', 'bereit', 'aktiv'][v.athr]], ['Vertikaler Modus', vert(v)], ['Lateraler Modus', lat(v)],
    ['Höhe am FCU', v.fcuAlt ? ft(v.fcuAlt) : undefined], ['Geschwindigkeit', v.spdManaged === undefined ? undefined : v.spdManaged ? 'managed' : 'selected'],
    ['Klappenhebel', known(v.flaps) ? ['0', '1', '2', '3', 'FULL'][v.flaps] : undefined], ['Fahrwerkshebel', known(v.gear) ? (v.gear > 0.5 ? 'unten' : 'oben') : undefined],
    ['Schubhebel', known(v.tla1) ? lever(v.tla1) : undefined], ['Bremsklappen', known(v.brakes) ? (v.brakes > 0.05 ? 'draußen' : 'drin') : undefined],
  ];
  const sample = (v) => `${known(altitude(v)) ? ft(altitude(v)) : '?'}, ${known(v.cas) ? kt(v.cas) : '?'}, ${known(v.vs) ? Math.round(v.vs / 50) * 50 : '?'} Fuß pro Minute`;

  /** Short values for the picture beside the conversation: the autopilot line as on the PFD, height, speed. */
  function panel(v) {
    const alt = altitude(v);
    const up = armed(v);
    const pick = (list) => up.filter((m) => list.includes(m)).slice(0, 2).join(' ');
    const engaged = [v.ap1 && 'AP1', v.ap2 && 'AP2'].filter(Boolean).join('+');
    const number = (n, step) => grouped(Math.round(n / step) * step);
    return {
      fma: [
        [v.thrMode ? THRUST[v.thrMode] : '', MESSAGE[v.thrMsg] || ''],
        [F.vertical[v.vert] ? vert(v) : '', pick(['ALT', 'ALT CST', 'CLB', 'DES', 'G/S', 'FINAL'])],
        [F.lateral[v.lat] ? lat(v) : '', pick(['NAV', 'LOC'])],
        [engaged || T`AP aus`, ['', 'A/THR', 'A/THR'][v.athr] || '', !engaged && !v.gnd],
      ],
      values: [
        [T`Tempo`, known(v.cas) ? String(Math.round(v.cas)) : '–', known(v.target) && !v.gnd ? T`Ziel ${Math.round(v.target)}` : T`Knoten`],
        [T`Höhe`, known(alt) ? number(alt, 20) : '–', v.fcuAlt ? `FCU ${number(v.fcuAlt, 100)}` : T`Fuß`],
        [T`Steigen`, known(v.vs) ? `${v.vs > 50 ? '+' : ''}${number(v.vs, 100).replace('-', '−')}` : '–', T`Fuß/Minute`],
      ],
      alt, fcu: v.fcuAlt || 0, fcuText: v.fcuAlt ? number(v.fcuAlt, 100) : '', vs: known(v.vs) ? Math.round(v.vs / 100) * 100 : 0, ground: !!v.gnd,
    };
  }

  return { vars, arinc, word: F.word, panel, facts, topicOf, answer, progress, watched, sample, altitude };
})();
if (typeof module !== 'undefined') module.exports = COACH;
