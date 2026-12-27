/* HomePit, copilot: what the crew does in each part of the flight, how the aircraft shows that it is done, and why.
 * The switch positions follow FlyByWire's own presets and warning computer (A32NX 2020.15.0).
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
const FLOW = (() => {
  // Short name: [variable, unit]. Everything the copilot reads.
  const vars = {
    fwc: ['L:A32NX_FWC_FLIGHT_PHASE', 'number'], fm: ['L:A32NX_FMGC_FLIGHT_PHASE', 'number'],
    gnd: ['SIM ON GROUND', 'bool'], agl: ['PLANE ALT ABOVE GROUND MINUS CG', 'feet'], vs: ['VERTICAL SPEED', 'feet per minute'], gs: ['GROUND VELOCITY', 'knots'],
    cas: ['L:A32NX_ADIRS_ADR_1_COMPUTED_AIRSPEED', 'number'], pa: ['L:A32NX_ADIRS_ADR_1_ALTITUDE', 'number'], ba: ['L:A32NX_ADIRS_ADR_1_BARO_CORRECTED_ALTITUDE_1', 'number'],
    tat: ['TOTAL AIR TEMPERATURE', 'celsius'], cloud: ['AMBIENT IN CLOUD', 'bool'], slp: ['SEA LEVEL PRESSURE', 'millibars'],
    // electrics, air, ADIRS
    bat1: ['L:A32NX_OVHD_ELEC_BAT_1_PB_IS_AUTO', 'bool'], bat2: ['L:A32NX_OVHD_ELEC_BAT_2_PB_IS_AUTO', 'bool'], ac1: ['L:A32NX_ELEC_AC_1_BUS_IS_POWERED', 'bool'],
    extAvail: ['L:A32NX_EXT_PWR_AVAIL:1', 'bool'], ext: ['L:A32NX_OVHD_ELEC_EXT_PWR_PB_IS_ON', 'bool'],
    apuMaster: ['L:A32NX_OVHD_APU_MASTER_SW_PB_IS_ON', 'bool'], apuAvail: ['L:A32NX_OVHD_APU_START_PB_IS_AVAILABLE', 'bool'], apuBleed: ['L:A32NX_OVHD_PNEU_APU_BLEED_PB_IS_ON', 'bool'],
    pack1: ['L:A32NX_OVHD_COND_PACK_1_PB_IS_ON', 'bool'], pack2: ['L:A32NX_OVHD_COND_PACK_2_PB_IS_ON', 'bool'],
    ir1: ['L:A32NX_OVHD_ADIRS_IR_1_MODE_SELECTOR_KNOB', 'number'], ir2: ['L:A32NX_OVHD_ADIRS_IR_2_MODE_SELECTOR_KNOB', 'number'], ir3: ['L:A32NX_OVHD_ADIRS_IR_3_MODE_SELECTOR_KNOB', 'number'],
    align1: ['L:A32NX_ADIRS_ADIRU_1_STATE', 'number'], align2: ['L:A32NX_ADIRS_ADIRU_2_STATE', 'number'], align3: ['L:A32NX_ADIRS_ADIRU_3_STATE', 'number'],
    oxyOff: ['L:PUSH_OVHD_OXYGEN_CREW', 'bool'], eai1: ['ENG ANTI ICE:1', 'bool'], eai2: ['ENG ANTI ICE:2', 'bool'], yellowAuto: ['L:A32NX_OVHD_HYD_EPUMPY_PB_IS_AUTO', 'bool'],
    // signs, lights, doors
    belts: ['CABIN SEATBELTS ALERT SWITCH', 'bool'], smoke: ['L:XMLVAR_SWITCH_OVHD_INTLT_NOSMOKING_Position', 'number'], emer: ['L:XMLVAR_SWITCH_OVHD_INTLT_EMEREXIT_Position', 'number'],
    nav: ['LIGHT NAV', 'bool'], beacon: ['LIGHT BEACON', 'bool'], wing: ['LIGHT WING', 'bool'], strobe: ['L:LIGHTING_STROBE_0', 'number'],
    noseTo: ['CIRCUIT SWITCH ON:17', 'bool'], landL: ['CIRCUIT SWITCH ON:18', 'bool'], landR: ['CIRCUIT SWITCH ON:19', 'bool'], noseTaxi: ['CIRCUIT SWITCH ON:20', 'bool'],
    door: ['INTERACTIVE POINT OPEN:0', 'percent'], catering: ['INTERACTIVE POINT OPEN:3', 'percent'], cargo: ['L:A32NX_FWD_DOOR_CARGO_LOCKED', 'bool'],
    // fuel and engines
    p2: ['FUELSYSTEM PUMP SWITCH:2', 'number'], p3: ['FUELSYSTEM PUMP SWITCH:3', 'number'], p5: ['FUELSYSTEM PUMP SWITCH:5', 'number'], p6: ['FUELSYSTEM PUMP SWITCH:6', 'number'],
    ctr1: ['FUELSYSTEM VALVE SWITCH:9', 'number'], ctr2: ['FUELSYSTEM VALVE SWITCH:10', 'number'], master1: ['FUELSYSTEM VALVE SWITCH:1', 'number'], master2: ['FUELSYSTEM VALVE SWITCH:2', 'number'],
    fuel: ['L:A32NX_TOTAL_FUEL_QUANTITY', 'number'], fuelL: ['FUEL TANK LEFT MAIN QUANTITY', 'gallons'], fuelR: ['FUEL TANK RIGHT MAIN QUANTITY', 'gallons'], gal: ['FUEL WEIGHT PER GALLON', 'kilogram'],
    mode: ['L:XMLVAR_ENG_MODE_SEL', 'number'], e1: ['L:A32NX_ENGINE_STATE:1', 'number'], e2: ['L:A32NX_ENGINE_STATE:2', 'number'],
    n11: ['L:A32NX_ENGINE_N1:1', 'number'], n12: ['L:A32NX_ENGINE_N1:2', 'number'], n1lim: ['L:A32NX_AUTOTHRUST_THRUST_LIMIT', 'number'],
    tla1: ['L:A32NX_AUTOTHRUST_TLA:1', 'number'], tla2: ['L:A32NX_AUTOTHRUST_TLA:2', 'number'], flex: ['L:A32NX_AIRLINER_TO_FLEX_TEMP', 'number'],
    rev1: ['L:A32NX_REVERSER_1_DEPLOYED', 'bool'], rev2: ['L:A32NX_REVERSER_2_DEPLOYED', 'bool'], fcdc4: ['L:A32NX_FCDC_1_DISCRETE_WORD_4', 'number'],
    // levers and pedestal
    park: ['L:A32NX_PARK_BRAKE_LEVER_POS', 'bool'], flaps: ['L:A32NX_FLAPS_HANDLE_INDEX', 'number'], splr: ['L:A32NX_SPOILERS_ARMED', 'bool'],
    gear: ['L:A32NX_GEAR_HANDLE_POSITION', 'number'], gearL: ['L:A32NX_GEAR_LEFT_POSITION', 'number'], gearR: ['L:A32NX_GEAR_RIGHT_POSITION', 'number'], gearC: ['L:A32NX_GEAR_CENTER_POSITION', 'number'],
    rud: ['L:A32NX_FAC_1_RUDDER_TRIM_POS', 'number'], trim: ['L:A32NX_FCDC_1_ELEVATOR_TRIM_POS', 'number'], trimFm: ['L:A32NX_FM1_TO_PITCH_TRIM', 'number'],
    brk: ['L:A32NX_AUTOBRAKES_ARMED_MODE', 'number'], decel: ['L:A32NX_AUTOBRAKES_DECEL_LIGHT', 'bool'],
    radar: ['L:XMLVAR_A320_WeatherRadar_Sys', 'number'], pws: ['L:A32NX_SWITCH_RADAR_PWS_Position', 'number'], xpdr: ['L:A32NX_TRANSPONDER_MODE', 'number'], tcas: ['L:A32NX_SWITCH_TCAS_Position', 'number'],
    cabin: ['L:A32NX_CABIN_READY', 'bool'], toConfig: ['L:A32NX_TO_CONFIG_NORMAL', 'bool'], conf3: ['L:A32NX_GPWS_FLAPS3', 'bool'],
    // MCDU and FCU
    plan: ['L:A32NX_FM_LATERAL_FLIGHTPLAN_AVAIL', 'bool'], v1: ['L:AIRLINER_V1_SPEED', 'knots'], vr: ['L:AIRLINER_VR_SPEED', 'knots'], v2: ['L:AIRLINER_V2_SPEED', 'knots'], toFlaps: ['L:A32NX_TO_CONFIG_FLAPS', 'number'],
    qnhMode: ['L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE', 'number'], qnhUnit: ['L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE_MODE', 'number'], qnh: ['L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE', 'number'], qnhModeR: ['L:A32NX_FCU_EFIS_R_DISPLAY_BARO_MODE', 'number'],
    fcuAlt: ['L:A32NX_FCU_AFS_DISPLAY_ALT_VALUE', 'number'], ls: ['L:A32NX_FCU_EFIS_L_LS_LIGHT_ON', 'bool'],
    ta: ['L:A32NX_FM1_TRANS_ALT', 'number'], tl: ['L:A32NX_FM1_TRANS_LVL', 'number'], destQnh: ['L:A32NX_DESTINATION_QNH', 'millibar'], mda: ['L:A32NX_FM1_MINIMUM_DESCENT_ALTITUDE', 'number'], dh: ['L:A32NX_FM1_DECISION_HEIGHT', 'number'],
    ap1: ['L:A32NX_FMGC_1_AP_ENGAGED', 'bool'], ap2: ['L:A32NX_FMGC_2_AP_ENGAGED', 'bool'], athr: ['L:A32NX_AUTOTHRUST_STATUS', 'number'], vert: ['L:A32NX_FMA_VERTICAL_MODE', 'number'], lat: ['L:A32NX_FMA_LATERAL_MODE', 'number'],
  };
  // These arrive as ARINC 429 words. Invalid words become undefined.
  const arinc = ['cas', 'pa', 'ba', 'fcdc4', 'rud', 'trim', 'trimFm', 'ta', 'tl', 'mda', 'dh'];
  const f32 = new Float32Array(1);
  const u32 = new Uint32Array(f32.buffer);
  function word(raw) {
    u32[0] = raw % 2 ** 32;
    const ssm = Math.floor(raw / 2 ** 32);
    return ssm === 3 || ssm === 2 ? f32[0] : undefined;
  }

  const bit = (value, n) => value !== undefined && Math.floor(value / 2 ** (n - 1)) % 2 === 1;
  const running = (v) => v.e1 === 1 && v.e2 === 1;
  const hpa = (v) => (v.qnhUnit === 2 ? v.qnh * 33.8639 : v.qnh);
  const qnhText = (v) => (v.qnhMode === 0 ? 'STD' : v.qnhUnit === 2 ? v.qnh.toFixed(2) : String(Math.round(v.qnh)));
  const qnhOk = (v) => v.qnhMode === 1 && Math.abs(hpa(v) - v.slp) < 2;
  const icing = (v) => v.tat <= 10 && !!v.cloud;
  const minimum = (v) => (v.dh >= 0 ? `DH ${Math.round(v.dh)}` : v.mda > 0 ? `MDA ${Math.round(v.mda)}` : '');
  const gearDown = (v) => v.gear > 0.5 && v.gearL > 0.99 && v.gearR > 0.99 && v.gearC > 0.99;
  const landFlaps = (v) => (v.conf3 ? 3 : 4);
  const thousands = (n) => grouped(Math.round(n / 100) * 100);

  /* Steps. do: what to do. where: the place in the cockpit. why: explanation. ok(v): done according to the aircraft; without it the pilot confirms.
   * hint(v): what exactly is still missing. na(v): not needed now. due(v): false while it is too early. opt: worth doing, but never blocks. */
  /* One engine is on and the other one is not. */
  const single = (v) => (v.e1 === 1) !== (v.e2 === 1);
  const mctOk = (v) => { const t = v.e1 === 1 ? v.tla1 : v.tla2; return t > 33.3 && t < 36.7; };

  const phases = [
    {
      id: 'prep', name: T`Cockpit vorbereiten`, list: 'COCKPIT PREPARATION',
      intro: T`Wir wecken das Flugzeug auf. Erst Strom, dann die Navigation, danach bekommt der Bordcomputer die Route.`,
      items: [
        { id: 'bat', do: T`Batterien 1 und 2 einschalten`, where: T`Overhead, ELEC`, why: T`Die Batterien versorgen die wichtigsten Systeme, bis Bodenstrom oder APU übernehmen. Ohne sie lässt sich die APU nicht starten.`, ok: (v) => v.bat1 && v.bat2 },
        { id: 'power', do: T`Bodenstrom oder APU aufschalten`, where: T`Overhead, ELEC und APU`, why: T`Die Batterien halten nur kurz. Erst Bodenstrom oder der Generator der APU bringt alle Anzeigen und Pumpen ans Netz.`, ok: (v) => v.ac1, hint: (v) => (v.extAvail ? T`EXT PWR zeigt AVAIL, einmal drücken genügt.` : v.apuMaster ? T`Die APU läuft an. Warte auf AVAIL.` : T`Kein Bodenstrom da. Fordere ihn im flyPad unter Ground an oder starte die APU.`) },
        { id: 'adirs', do: T`ADIRS 1, 2 und 3 auf NAV`, where: T`Overhead, links oben`, why: T`Die drei Trägheitsplattformen messen Lage und Position. Sie müssen sich erst einige Minuten ausrichten, darum kommen sie so früh dran. Das Flugzeug darf dabei nicht rollen.`, ok: (v) => v.ir1 === 1 && v.ir2 === 1 && v.ir3 === 1 },
        { id: 'oxy', do: T`Crew-Sauerstoff einschalten`, where: T`Overhead, OXYGEN`, why: T`Damit liegt an unseren Masken Sauerstoff an, falls der Kabinendruck ausfällt. Das weiße OFF muss dunkel sein.`, ok: (v) => v.oxyOff === 0 },
        { id: 'nav', do: T`NAV- und Logolicht einschalten`, where: T`Overhead, EXT LT`, why: T`Die Positionslichter zeigen allen am Vorfeld, dass das Flugzeug unter Strom steht.`, ok: (v) => v.nav },
        { id: 'signs', do: T`Anschnallzeichen, NO SMOKING und Notlicht setzen`, where: T`Overhead, SIGNS`, why: T`Das Notlicht auf ARM geht bei Stromausfall von selbst an und weist den Weg zu den Ausgängen.`, ok: (v) => v.belts && v.smoke !== undefined && v.smoke !== 2 && v.emer === 1, hint: (v) => [!v.belts && T`SEAT BELTS auf ON`, v.smoke === 2 && T`NO SMOKING auf AUTO oder ON`, v.emer !== 1 && T`EMER EXIT LT auf ARM`].filter(Boolean).join(', ') },
        { id: 'route', do: T`Route ins MCDU eingeben`, where: T`MCDU, INIT und F-PLN`, why: T`Der Bordcomputer rechnet daraus Kurs, Höhen und Spritverbrauch. Mit SimBrief lädst du den Plan über INIT REQUEST.`, ok: (v) => v.plan },
        { id: 'perf', do: T`Startgeschwindigkeiten V1, VR und V2 eingeben`, where: 'MCDU, PERF', why: T`Bis V1 kannst du den Start abbrechen, bei VR ziehst du die Nase hoch, V2 ist die sichere Geschwindigkeit mit nur einem Triebwerk. Das flyPad rechnet die Werte unter Performance aus. FLEX geht nur, wenn auf der Seite PERF eine FLEX-Temperatur steht, sonst nimm TOGA.`, ok: (v) => v.v1 > 0 && v.vr > 0 && v.v2 > 0 },
        { id: 'qnh', do: T`QNH am Höhenmesser einstellen`, where: T`FCU, links`, why: T`Mit dem örtlichen Luftdruck zeigt der Höhenmesser die richtige Höhe über dem Meer. Ein Hektopascal daneben sind schon knapp 30 Fuß Fehler.`, ok: qnhOk, hint: (v) => (v.slp ? T`Hier herrschen ${Math.round(v.slp)} hPa, eingestellt ist ${qnhText(v)}.` : '') },
        { id: 'fcu', do: T`Erste freigegebene Höhe am FCU drehen`, where: 'FCU, ALT', why: T`Der Autopilot steigt nie über diese Höhe hinaus. Sie ist deine Sicherung gegen einen Verstoß gegen die Freigabe.`, value: (v) => (v.fcuAlt ? T`${thousands(v.fcuAlt)} Fuß` : '') },
      ],
    },
    {
      id: 'before', name: T`Vor dem Anlassen`, list: 'BEFORE START',
      when: (v) => v.beacon,
      intro: T`Alle sind an Bord. Wir machen das Flugzeug bereit für das Zurückschieben und die Triebwerke.`,
      items: [
        { id: 'align', do: T`Warten, bis die ADIRS ausgerichtet sind`, where: T`E/WD, Meldung IR IN ALIGN`, why: T`Erst danach kennen Autopilot und Karte unsere Lage und Position. Solange nicht bewegen.`, ok: (v) => v.align1 === 2 && v.align2 === 2 && v.align3 === 2 },
        { id: 'doors', do: T`Türen schließen`, where: T`flyPad, Ground`, why: T`Mit offener Tür dürfen wir nicht rollen, und die Kabine baut keinen Druck auf.`, ok: (v) => v.door < 5 && v.catering < 5 && v.cargo !== 0 },
        { id: 'pumps', do: T`Alle Treibstoffpumpen einschalten`, where: T`Overhead, FUEL`, why: T`Sie drücken den Treibstoff mit gleichmäßigem Druck zu den Triebwerken. Alle sechs Tasten müssen dunkel sein.`, ok: (v) => v.p2 && v.p3 && v.p5 && v.p6 && v.ctr1 && v.ctr2 },
        { id: 'apu', do: T`APU starten`, where: T`Overhead, APU`, why: T`Das kleine Triebwerk im Heck liefert Strom und die Druckluft, mit der wir die großen Triebwerke andrehen.`, ok: (v) => v.apuAvail || running(v), hint: (v) => (v.apuMaster ? T`MASTER SW ist an. START drücken und auf AVAIL warten.` : T`Zuerst MASTER SW, dann START.`) },
        { id: 'bleed', do: T`APU BLEED einschalten`, where: T`Overhead, AIR COND`, why: T`Die Zapfluft der APU dreht gleich die Triebwerke an. Ohne sie bewegt sich nichts.`, ok: (v) => v.apuBleed || running(v) },
        { id: 'ext', do: T`Bodenstrom trennen`, where: T`Overhead, ELEC`, why: T`Die APU versorgt uns jetzt allein. Das Kabel muss ab sein, bevor wir geschoben werden.`, ok: (v) => v.ext === 0 },
        { id: 'beacon', do: T`BEACON einschalten`, where: T`Overhead, EXT LT`, why: T`Das rote Blitzlicht warnt alle draußen: Hier laufen gleich Triebwerke, Abstand halten.`, ok: (v) => v.beacon },
      ],
    },
    {
      id: 'start', name: T`Triebwerke anlassen`,
      when: (v) => v.mode === 2 || v.e1 > 0 || v.e2 > 0,
      intro: T`Jetzt starten wir die Triebwerke. Die Automatik überwacht alles, wir schauen auf Temperatur und Drehzahl.`,
      items: [
        { id: 'mode', do: T`ENG MODE auf IGN/START`, where: T`Mittelkonsole`, why: T`Damit schaltet das ECAM auf die Triebwerksseite, und die Klimaanlage gibt die Druckluft für den Start frei.`, ok: (v) => v.mode === 2 || v.e2 > 0 || running(v) },
        { id: 'eng2', do: T`Triebwerk 2 starten, ENG MASTER 2 auf ON`, where: T`Mittelkonsole`, why: T`Das rechte zuerst, denn es treibt die Hydraulik für die Parkbremse an.`, ok: (v) => v.e2 === 1, hint: (v) => (v.e2 === 2 ? T`Triebwerk 2 läuft hoch. Warte auf AVAIL.` : '') },
        { id: 'eng1', do: T`Triebwerk 1 starten, ENG MASTER 1 auf ON`, where: T`Mittelkonsole`, why: T`Erst wenn das zweite stabil läuft. So reicht die Druckluft für beide nacheinander.`, ok: (v) => v.e1 === 1, hint: (v) => (v.e1 === 2 ? T`Triebwerk 1 läuft hoch. Warte auf AVAIL.` : '') },
      ],
    },
    {
      id: 'after', name: T`Nach dem Anlassen`, list: 'AFTER START',
      when: running,
      intro: T`Beide Triebwerke laufen und versorgen das Flugzeug selbst. Wir räumen auf und stellen alles für den Start ein.`,
      items: [
        { id: 'norm', do: T`ENG MODE auf NORM`, where: T`Mittelkonsole`, why: T`Der Startvorgang ist vorbei. Auf NORM kommt die Klimaanlage zurück.`, ok: (v) => v.mode === 1 },
        { id: 'bleed', do: T`APU BLEED ausschalten`, where: T`Overhead, AIR COND`, why: T`Die Triebwerke liefern jetzt selbst Druckluft. Bliebe die APU dran, könnten Abgase in die Kabine ziehen.`, ok: (v) => v.apuBleed === 0 },
        { id: 'ice', do: T`Triebwerks-Enteisung einschalten`, where: T`Overhead, ANTI ICE`, why: T`Unter 10 Grad und in Wolken oder Nebel setzt sich am Einlauf Eis an, das ins Triebwerk brechen kann.`, na: (v) => !icing(v) && !v.eai1, ok: (v) => v.eai1 && v.eai2 },
        { id: 'splr', do: T`Störklappen scharf stellen`, where: T`Mittelkonsole, Hebel hochziehen`, why: T`Beim Startabbruch fahren sie von selbst aus und drücken das Flugzeug auf die Räder, damit die Bremsen greifen.`, ok: (v) => v.splr },
        { id: 'rud', do: T`Seitentrimmung auf null`, where: T`Mittelkonsole, RUD TRIM`, why: T`Sonst zieht das Flugzeug beim Start zur Seite.`, ok: (v) => Math.abs(v.rud) < 0.3 },
        { id: 'flaps', do: T`Klappen auf Startstellung`, where: T`Mittelkonsole`, why: T`Sie geben dem Flügel mehr Auftrieb bei wenig Geschwindigkeit. Die Stellung muss zu den Startdaten im MCDU passen.`, ok: (v) => (v.toFlaps > 0 ? v.flaps === v.toFlaps : v.flaps >= 1 && v.flaps <= 3), hint: (v) => (v.toFlaps > 0 ? T`Im MCDU steht CONF ${v.toFlaps}, der Hebel steht auf ${v.flaps}.` : '') },
        { id: 'trim', do: T`Höhentrimmung einstellen`, where: T`Trimmrad`, why: T`Sie gleicht den Schwerpunkt aus. Passt sie nicht, geht die Nase beim Rotieren zu leicht oder zu schwer hoch.`, na: (v) => v.trimFm === undefined, ok: (v) => Math.abs(v.trim - v.trimFm) <= 1.2, hint: (v) => T`Soll ${trimText(v.trimFm)}, ist ${trimText(v.trim)}.` },
        { id: 'apu', do: T`APU ausschalten`, where: T`Overhead, APU MASTER SW`, why: T`Sie verbraucht nur noch Treibstoff. Sie kühlt noch kurz nach und geht dann von selbst aus.`, opt: true, ok: (v) => v.apuMaster === 0 },
      ],
    },
    {
      id: 'taxi', name: T`Rollen`, list: 'TAXI',
      when: (v) => running(v) && v.gs > 5 && v.noseTaxi,
      intro: T`Wir rollen zur Startbahn. Höchstens 30 Knoten geradeaus und rund 10 in Kurven. Unterwegs prüfen wir Steuerung und Startkonfiguration.`,
      items: [
        { id: 'light', do: T`NOSE-Licht auf TAXI`, where: T`Overhead, EXT LT`, why: T`Es leuchtet den Rollweg aus und zeigt anderen, dass wir uns bewegen.`, ok: (v) => v.noseTaxi || v.noseTo },
        { id: 'ctl', do: T`Steuerung prüfen: Sidestick und Pedale voll ausschlagen`, where: T`ECAM, Seite F/CTL`, why: T`Das ECAM zeigt, ob jedes Ruder dem Knüppel folgt. Besser hier merken als nach dem Abheben.` },
        { id: 'brk', do: T`Autobrake auf MAX`, where: T`Panel in der Mitte`, why: T`Bei einem Startabbruch bremst das Flugzeug dann sofort mit voller Kraft.`, ok: (v) => v.brk === 3 },
        { id: 'radar', do: T`Wetterradar an und Windscherwarnung auf AUTO`, where: T`Mittelkonsole`, why: T`Das Radar erkennt gefährliche Fallwinde vor uns, bevor wir hineinfliegen.`, ok: (v) => v.radar !== undefined && v.radar !== 1 && v.pws === 1, hint: (v) => [v.radar === 1 && T`Radar auf SYS 1`, v.pws !== 1 && T`PWS auf AUTO`].filter(Boolean).join(', ') },
        { id: 'xpdr', do: T`Transponder auf AUTO`, where: T`Mittelkonsole, ATC`, why: T`So sieht uns die Flugsicherung mit Kennung und Höhe auf dem Radar.`, ok: (v) => v.xpdr > 0 },
        { id: 'cabin', do: T`Kabine klar melden lassen`, where: T`Overhead, CALLS`, why: T`Alle müssen sitzen und angeschnallt sein. Drücke CALLS ALL, dann meldet FlyByWire die Kabine als bereit.`, ok: (v) => v.cabin },
        { id: 'config', do: T`T.O CONFIG drücken`, where: T`ECAM-Bedienfeld`, why: T`Der Computer prüft Klappen, Trimmung, Bremsen und Störklappen, als würden wir jetzt Gas geben. Passt etwas nicht, warnt er sofort.`, ok: (v) => v.toConfig },
      ],
    },
    {
      id: 'lineup', name: T`Auf die Startbahn`, list: 'LINE-UP',
      when: (v) => running(v) && v.strobe === 0 && v.landL,
      intro: T`Gleich geht es los. Wir machen uns für alle sichtbar und schalten den Kollisionsschutz scharf.`,
      items: [
        { id: 'tcas', do: T`TCAS auf TA/RA`, where: T`Mittelkonsole, ATC`, why: T`Das Gerät warnt vor anderen Flugzeugen und sagt, ob wir steigen oder sinken sollen.`, ok: (v) => v.tcas === 2 },
        { id: 'strobe', do: T`STROBE auf ON`, where: T`Overhead, EXT LT`, why: T`Die weißen Blitze sieht jeder: Die Bahn ist besetzt.`, ok: (v) => v.strobe === 0 },
        { id: 'land', do: T`Landescheinwerfer an und NOSE auf T.O`, where: T`Overhead, EXT LT`, why: T`Volles Licht heißt für den Turm und andere Piloten, dass wir starten.`, ok: (v) => v.landL && v.landR && v.noseTo },
      ],
    },
    {
      id: 'takeoff', name: T`Start`, quick: true,
      intro: T`Startlauf. Erst auf 50 Prozent, kurz stabilisieren lassen, dann auf FLEX oder TOGA. Ich sage die Geschwindigkeiten an.`,
      short: T`Start.`,
      items: [
        { id: 'thr', do: T`Schubhebel auf FLEX oder TOGA`, why: T`FLEX startet mit verringertem Schub und schont die Triebwerke. TOGA ist die volle Leistung. FLEX geht nur, wenn auf der Seite PERF eine FLEX-Temperatur steht, sonst nimm TOGA.`, ok: (v) => v.fwc >= 5 || Math.max(v.tla1, v.tla2) > 33.3 },
        { id: 'gear', do: T`Fahrwerk einfahren`, where: T`Fahrwerkshebel`, why: T`Sobald wir sicher steigen. Das Fahrwerk bremst stark, ohne es steigen wir viel besser.`, due: (v) => v.fwc >= 5 && v.gnd === 0 && v.vs > 300, ok: (v) => v.gear < 0.5 },
        { id: 'clb', do: T`Schubhebel auf CL`, where: T`Wenn LVR CLB auf dem PFD blinkt`, why: T`Ab hier regelt die Automatik den Schub. Die Hebel bleiben bis zur Landung in dieser Raste.`, due: (v) => v.fwc >= 5 && v.agl > 1400, na: single, ok: (v) => v.tla1 > 20 && v.tla1 < 27 && v.tla2 > 20 && v.tla2 < 27 },
        { id: 'mct', do: T`Hebel des laufenden Triebwerks auf FLEX/MCT`, where: T`Schubhebel`, why: T`Mit nur einem Triebwerk brauchst du den höchsten Dauerschub. CL wäre zu wenig.`, na: (v) => !single(v), due: (v) => v.fwc >= 5 && v.agl > 1400, ok: mctOk },
      ],
    },
    {
      id: 'abort', name: T`Startabbruch`, quick: true,
      intro: T`Startabbruch. Schub auf Leerlauf, Umkehrschub und geradeaus bis zum Stillstand. Auf der Bahn ist jetzt Zeit zum Nachdenken.`,
      short: T`Startabbruch. Leerlauf, Umkehrschub, anhalten.`,
      items: [
        { id: 'stop', do: T`Auf der Bahn anhalten`, where: T`Schubhebel und Bremsen`, why: T`Die Autobrake bremst mit voller Kraft, sobald die Störklappen draußen sind. Hilf mit dem Umkehrschub nach und halte die Mitte mit den Pedalen.`, ok: (v) => v.gs < 1 },
        { id: 'park', do: T`Parkbremse setzen`, where: T`Mittelkonsole`, why: T`So steht das Flugzeug sicher, während du den Grund suchst.`, ok: (v) => v.park },
        { id: 'ecam', do: T`Punkte auf dem E/WD abarbeiten`, where: 'ECAM', why: T`Dort steht, was ausgefallen ist und was du der Reihe nach tun musst. Bei Feuer zuerst.` },
        { id: 'leave', do: T`Entscheiden: Bahn verlassen oder evakuieren`, where: T`Funk und Kabine`, why: T`Brennt nichts, rollst du von der Bahn, sobald die Bremsen es erlauben. Bei Feuer oder Rauch stellst du die Triebwerke ab und alle steigen hier aus.` },
      ],
    },
    {
      id: 'climb', name: T`Steigflug`,
      intro: T`Wir steigen auf Reiseflughöhe. Erst holen wir Geschwindigkeit und fahren die Klappen ein, dann wird es ruhiger.`,
      items: [
        { id: 'clb', do: T`Schubhebel auf CL`, where: T`Schubhebel`, why: T`Ab hier regelt die Automatik den Schub.`, na: single, ok: (v) => v.tla1 > 20 && v.tla1 < 27 && v.tla2 > 20 && v.tla2 < 27 },
        { id: 'mct', do: T`Hebel des laufenden Triebwerks auf FLEX/MCT`, where: T`Schubhebel`, why: T`Mit nur einem Triebwerk brauchst du den höchsten Dauerschub. CL wäre zu wenig.`, na: (v) => !single(v), ok: mctOk },
        { id: 'gear', do: T`Fahrwerk einfahren`, where: T`Fahrwerkshebel`, why: T`Es bremst stark und verträgt nicht jede Geschwindigkeit.`, ok: (v) => v.gear < 0.5 },
        { id: 'flaps', do: T`Klappen einfahren`, where: T`Mittelkonsole`, why: T`Bei F auf dem Geschwindigkeitsband auf 1, bei S auf 0. Erst dann trägt der Flügel ohne Klappen.`, ok: (v) => v.flaps === 0 },
        { id: 'splr', do: T`Störklappen entschärfen`, where: T`Mittelkonsole, Hebel drücken`, why: T`In der Luft brauchen wir sie nicht mehr automatisch.`, ok: (v) => v.splr === 0 },
        { id: 'std', do: T`Höhenmesser auf STD`, where: T`FCU, Knopf ziehen`, why: T`Über der Übergangshöhe fliegen alle mit demselben Normdruck. So stimmen die Abstände zueinander.`, due: (v) => v.pa > (v.ta || 18000), ok: (v) => v.qnhMode === 0 },
        { id: 'lights', do: T`Landescheinwerfer ausschalten`, where: T`Overhead, EXT LT`, why: T`Über 10.000 Fuß ist weniger Verkehr, die Lampen werden geschont.`, due: (v) => v.pa > 10000, ok: (v) => !v.landL && !v.landR && !v.noseTo },
        { id: 'belts', do: T`Anschnallzeichen ausschalten`, where: T`Overhead, SIGNS`, why: T`Wenn die Luft ruhig ist, dürfen die Passagiere aufstehen.`, due: (v) => v.pa > 10000, opt: true, ok: (v) => !v.belts },
      ],
    },
    {
      id: 'cruise', name: T`Reiseflug`,
      intro: T`Reiseflughöhe erreicht. Jetzt ist Zeit, in Ruhe die Ankunft vorzubereiten. Das sollte vor dem Sinkflug fertig sein.`,
      items: [
        { id: 'fuel', do: T`Treibstoff prüfen`, where: T`ECAM, Seite FUEL`, why: T`Vergleiche den Rest mit der Vorhersage im MCDU. Eine Abweichung kann ein Leck oder mehr Gegenwind bedeuten.`, value: (v) => (v.fuel ? T`${thousands(v.fuel)} kg an Bord` : '') },
        { id: 'arr', do: T`Landebahn und Anflug auswählen`, where: 'MCDU, F-PLN, ARRIVAL', why: T`Der Bordcomputer berechnet daraus, wo wir sinken müssen.` },
        { id: 'qnh', do: T`QNH und Wind vom Ziel eingeben`, where: 'MCDU, PERF APPR', why: T`Damit rechnet er die Anfluggeschwindigkeit und den Kabinendruck für die Landung.`, ok: (v) => v.destQnh > 0 },
        { id: 'min', do: T`Minimum eingeben`, where: 'MCDU, PERF APPR', why: T`Siehst du in dieser Höhe die Bahn nicht, startest du durch. Das Flugzeug ruft dir MINIMUM zu.`, ok: (v) => !!minimum(v), value: minimum },
      ],
    },
    {
      id: 'descent', name: T`Sinkflug`,
      intro: T`Wir sinken. Die Kunst ist, Höhe und Geschwindigkeit gleichzeitig loszuwerden. Bist du zu hoch, helfen die Bremsklappen.`,
      items: [
        { id: 'brk', do: T`Autobrake auf LO oder MED`, where: T`Panel in der Mitte`, why: T`LO reicht für lange Bahnen, MED für kurze oder nasse. MAX ist nur für den Start.`, ok: (v) => v.brk === 1 || v.brk === 2 },
        { id: 'min', do: T`Minimum eingeben`, where: 'MCDU, PERF APPR', why: T`Siehst du in dieser Höhe die Bahn nicht, startest du durch.`, ok: (v) => !!minimum(v), value: minimum },
        { id: 'belts', do: T`Anschnallzeichen einschalten`, where: T`Overhead, SIGNS`, why: T`Weiter unten wird es unruhiger, und die Kabine braucht Zeit zum Aufräumen.`, due: (v) => v.pa < 12000, ok: (v) => v.belts },
        { id: 'lights', do: T`Landescheinwerfer einschalten`, where: T`Overhead, EXT LT`, why: T`Unter 10.000 Fuß ist viel Verkehr. Mit Licht sieht man uns besser, Vögel weichen eher aus.`, due: (v) => v.pa < 10000, ok: (v) => v.landL && v.landR },
        { id: 'qnh', do: T`Höhenmesser auf QNH vom Ziel`, where: T`FCU, Knopf drücken`, why: T`Ab der Übergangsfläche zählt wieder die echte Höhe über dem Meer.`, due: (v) => v.pa < (v.tl ? v.tl * 100 : 6000), ok: (v) => v.qnhMode === 1 },
      ],
    },
    {
      id: 'approach', name: T`Anflug`, list: 'APPROACH',
      intro: T`Anflug. Wir werden langsamer und fahren stufenweise die Klappen aus. Wer hier früh dran ist, landet entspannt.`,
      items: [
        { id: 'appr', do: T`Anflugphase aktivieren`, where: 'MCDU, PERF, ACTIVATE APPR PHASE', why: T`Das Flugzeug bremst dann von selbst auf die Anfluggeschwindigkeit.`, ok: (v) => v.fm === 5 },
        { id: 'qnh', do: T`QNH vom Ziel prüfen`, where: T`FCU, links`, why: T`Der falsche Druck ist im Anflug gefährlich, denn dann stimmt die Höhe über dem Boden nicht.`, ok: qnhOk, hint: (v) => (v.slp ? T`Hier herrschen ${Math.round(v.slp)} hPa, eingestellt ist ${qnhText(v)}.` : '') },
        { id: 'belts', do: T`Anschnallzeichen einschalten`, where: T`Overhead, SIGNS`, why: T`Vor der Landung sitzen alle.`, ok: (v) => v.belts },
        { id: 'ls', do: T`LS-Taste drücken`, where: T`FCU, links`, why: T`Damit zeigt das PFD den Leitstrahl des ILS an.`, opt: true, ok: (v) => v.ls },
        { id: 'flaps1', do: T`Klappen auf 1`, where: T`Mittelkonsole`, why: T`Bei Green Dot, dem grünen Punkt auf dem Geschwindigkeitsband. So bleibt genug Auftrieb beim Langsamerwerden.`, due: (v) => !(v.cas >= 230), ok: (v) => v.flaps >= 1 },
        { id: 'flaps2', do: T`Klappen auf 2`, where: T`Mittelkonsole`, why: T`Etwa ab 2.000 Fuß über Grund und unter 200 Knoten.`, due: (v) => v.agl < 2600 && !(v.cas >= 200), ok: (v) => v.flaps >= 2 },
      ],
    },
    {
      id: 'landing', name: T`Landung`, list: 'LANDING', quick: true,
      intro: T`Endanflug. Fahrwerk raus, Klappen voll, Störklappen scharf. In 1.000 Fuß muss alles stehen.`,
      short: T`Endanflug.`,
      items: [
        { id: 'gear', do: T`Fahrwerk ausfahren`, where: T`Fahrwerkshebel`, why: T`Drei grüne Dreiecke zeigen, dass es verriegelt ist.`, ok: gearDown, hint: (v) => (v.gear > 0.5 ? T`Das Fahrwerk fährt aus.` : '') },
        { id: 'splr', do: T`Störklappen scharf stellen`, where: T`Mittelkonsole, Hebel hochziehen`, why: T`Beim Aufsetzen fahren sie von selbst aus. Ohne sie federt das Flugzeug und bremst schlecht.`, ok: (v) => v.splr },
        { id: 'brk', do: T`Autobrake setzen`, where: T`Panel in der Mitte`, why: T`Bremst nach dem Aufsetzen gleichmäßig.`, opt: true, ok: (v) => v.brk > 0 },
        { id: 'flaps', do: T`Klappen auf Landestellung`, where: T`Mittelkonsole`, why: T`Voll ausgefahren sind wir am langsamsten und sehen die Bahn am besten.`, due: (v) => !(v.cas >= (landFlaps(v) === 4 ? 177 : 185)), ok: (v) => v.flaps === landFlaps(v), hint: (v) => T`Ziel ist ${landFlaps(v) === 4 ? 'FULL' : 'CONF 3'}, der Hebel steht auf ${v.flaps}.` },
        { id: 'nose', do: T`NOSE-Licht auf T.O`, where: T`Overhead, EXT LT`, why: T`Volles Licht für die Landung.`, opt: true, ok: (v) => v.noseTo },
        { id: 'cabin', do: T`Kabine klar melden lassen`, where: T`Overhead, CALLS`, why: T`Drücke CALLS ALL, dann meldet FlyByWire die Kabine als bereit.`, ok: (v) => v.cabin },
      ],
    },
    {
      id: 'goaround', name: T`Durchstarten`, quick: true,
      intro: T`Durchstarten. Hebel auf TOGA, Nase hoch, eine Klappenstufe zurück. Danach haben wir alle Zeit.`,
      short: T`Durchstarten. TOGA, Klappen eine Stufe zurück.`,
      items: [
        { id: 'gear', do: T`Fahrwerk einfahren`, where: T`Fahrwerkshebel`, why: T`Sobald wir sicher steigen.`, due: (v) => v.vs > 300, ok: (v) => v.gear < 0.5 },
        { id: 'clb', do: T`Schubhebel auf CL`, where: T`Wenn LVR CLB auf dem PFD blinkt`, why: T`Dann regelt die Automatik wieder den Schub.`, due: (v) => v.agl > 1400, na: single, ok: (v) => v.tla1 < 27 && v.tla2 < 27 },
        { id: 'mct', do: T`Hebel des laufenden Triebwerks auf FLEX/MCT`, where: T`Schubhebel`, why: T`Mit nur einem Triebwerk brauchst du den höchsten Dauerschub. CL wäre zu wenig.`, na: (v) => !single(v), due: (v) => v.agl > 1400, ok: mctOk },
        { id: 'flaps', do: T`Klappen stufenweise auf 1`, where: T`Mittelkonsole`, why: T`Auf 1 bist du bereit für den nächsten Anflug.`, due: (v) => v.agl > 1400, ok: (v) => v.flaps <= 1 },
      ],
    },
    {
      id: 'afterland', name: T`Nach der Landung`, list: 'AFTER LANDING',
      intro: T`Willkommen am Boden. Erst die Bahn verlassen, dann räumen wir auf.`,
      items: [
        { id: 'splr', do: T`Störklappen entschärfen`, where: T`Mittelkonsole, Hebel drücken`, why: T`Das gilt auch als Zeichen an den anderen Piloten: Die Bahn ist frei, bitte aufräumen.`, ok: (v) => v.splr === 0 },
        { id: 'lights', do: T`Landescheinwerfer aus, NOSE auf TAXI`, where: T`Overhead, EXT LT`, why: T`Wir wollen auf dem Vorfeld niemanden blenden.`, ok: (v) => !v.landL && !v.landR && !v.noseTo },
        { id: 'strobe', do: T`STROBE auf AUTO`, where: T`Overhead, EXT LT`, why: T`Am Boden gehen die Blitze dann aus.`, ok: (v) => v.strobe !== 0 },
        { id: 'flaps', do: T`Klappen einfahren`, where: T`Mittelkonsole`, why: T`Damit sie nicht mit Fahrzeugen am Gate zusammenstoßen.`, ok: (v) => v.flaps === 0 },
        { id: 'radar', do: T`Wetterradar und PWS ausschalten`, where: T`Mittelkonsole`, why: T`Die Strahlung ist für Menschen vor der Nase schädlich.`, ok: (v) => v.radar === 1 && v.pws === 0 },
        { id: 'apu', do: T`APU starten`, where: T`Overhead, APU`, why: T`Sie übernimmt den Strom, sobald die Triebwerke aus sind. Mit Bodenstrom am Gate geht es auch ohne.`, opt: true, ok: (v) => v.apuAvail, hint: (v) => (v.apuMaster ? T`MASTER SW ist an. START drücken und auf AVAIL warten.` : T`Zuerst MASTER SW, dann START.`) },
      ],
    },
    {
      id: 'park', name: T`Parken`, list: 'PARKING',
      when: (v) => v.park && v.gs < 1,
      intro: T`Wir stehen. Bevor die Triebwerke ausgehen, braucht das Flugzeug eine andere Stromquelle, sonst wird es dunkel.`,
      items: [
        { id: 'park', do: T`Parkbremse setzen`, where: T`Mittelkonsole`, why: T`Erst danach dürfen Leute ans Flugzeug.`, ok: (v) => v.park },
        { id: 'power', do: T`Stromquelle prüfen: APU oder Bodenstrom`, where: T`Overhead, ELEC und APU`, why: T`Die Generatoren hängen an den Triebwerken. Ohne Ersatz gehen die Anzeigen aus.`, ok: (v) => v.apuAvail || v.ext || (!v.e1 && !v.e2) },
        { id: 'eng', do: T`Beide Triebwerke abstellen`, where: T`ENG MASTER 1 und 2 auf OFF`, why: T`Drei Minuten Leerlauf nach der Landung lassen sie abkühlen und schonen die Turbine.`, ok: (v) => v.master1 === 0 && v.master2 === 0 },
        { id: 'beacon', do: T`BEACON ausschalten`, where: T`Overhead, EXT LT`, why: T`Aus heißt für die Bodencrew: Ihr dürft herankommen. Warte, bis die Triebwerke stehen.`, ok: (v) => !v.beacon },
        { id: 'belts', do: T`Anschnallzeichen ausschalten`, where: T`Overhead, SIGNS`, why: T`Jetzt dürfen alle aufstehen.`, ok: (v) => !v.belts },
        { id: 'pumps', do: T`Treibstoffpumpen ausschalten`, where: T`Overhead, FUEL`, why: T`Ohne laufende Triebwerke brauchen wir sie nicht. Mit laufender APU darf eine linke Pumpe anbleiben.`, ok: (v) => !v.p3 && !v.p5 && !v.p6 && !v.ctr1 && !v.ctr2 && (!v.p2 || v.apuMaster) },
      ],
    },
    {
      id: 'secure', name: T`Flugzeug verlassen`, list: 'SECURING AIRCRAFT',
      when: (v) => v.ir1 === 0 && v.ir2 === 0 && v.ir3 === 0,
      intro: T`Feierabend. Wir legen das Flugzeug schlafen, Batterien immer zuletzt.`,
      items: [
        { id: 'adirs', do: T`ADIRS 1, 2 und 3 auf OFF`, where: T`Overhead, links oben`, why: T`Vor den Batterien, damit sie sauber herunterfahren.`, ok: (v) => v.ir1 === 0 && v.ir2 === 0 && v.ir3 === 0 },
        { id: 'oxy', do: T`Crew-Sauerstoff ausschalten`, where: T`Overhead, OXYGEN`, why: T`Verhindert, dass über Nacht Sauerstoff entweicht.`, ok: (v) => !!v.oxyOff },
        { id: 'apu', do: T`APU BLEED und APU ausschalten`, where: T`Overhead, APU`, why: T`Erst die Luft weg, dann das Triebwerk, damit es ohne Last abkühlt.`, ok: (v) => !v.apuBleed && !v.apuMaster },
        { id: 'signs', do: T`Notlicht und NO SMOKING ausschalten`, where: T`Overhead, SIGNS`, why: T`Sonst geht das Notlicht an, sobald der Strom weg ist, und leert seine Akkus.`, ok: (v) => v.emer === 2 && v.smoke === 2 },
        { id: 'ext', do: T`Bodenstrom trennen`, where: T`Overhead, ELEC`, why: T`Jetzt braucht ihn niemand mehr.`, ok: (v) => v.ext === 0 },
        { id: 'bat', do: T`Batterien ausschalten`, where: T`Overhead, ELEC`, why: T`Sonst sind sie morgen leer.`, ok: (v) => !v.bat1 && !v.bat2 },
      ],
    },
  ];
  const trimText = (n) => (n === undefined ? T`unbekannt` : `${Math.abs(n).toFixed(1)} ${n > 0 ? 'DN' : 'UP'}`);

  /* Entries of FlyByWire's own checklists. The list itself comes from the installed aircraft, here is only what its file leaves open:
   * German wording, the live value, and a check where the file has none. */
  const lamps = (n) => (n === 2 ? 'TA/RA' : n === 1 ? 'TA' : 'STBY');
  const memo = (v, items) => items.filter(([ok]) => !ok).map(([, name]) => name);
  const toMemo = (v) => memo(v, [[v.brk === 3, 'AUTO BRK MAX'], [v.belts, 'SEAT BELTS'], [v.cabin, 'CABIN'], [v.splr, 'SPLRS'], [v.toFlaps > 0 ? v.flaps === v.toFlaps : v.flaps >= 1 && v.flaps <= 3, 'FLAPS'], [v.toConfig, 'T.O CONFIG']]);
  const ldgMemo = (v) => memo(v, [[gearDown(v), 'LDG GEAR'], [v.belts, 'SEAT BELTS'], [v.cabin, 'CABIN'], [v.splr, 'SPLRS'], [v.flaps === landFlaps(v), 'FLAPS']]);
  const entries = [
    [/^GEAR PINS/, { de: T`Fahrwerksstifte und Abdeckungen`, deResult: T`entfernt` }],
    [/^FUEL QUANTITY/, { de: T`Treibstoffmenge`, value: (v) => (v.fuel ? `${Math.round(v.fuel / 100) * 100} KG` : ''), ok: (v) => Math.abs(v.fuelL - v.fuelR) * v.gal < 300, bad: T`Links und rechts sind ungleich betankt.` }],
    [/^SEAT BELTS/, { de: T`Anschnallzeichen`, bad: T`Die Anschnallzeichen sind aus.` }],
    [/^ADIRS/, { de: 'ADIRS', ok: (v) => v.ir1 === 1 && v.ir2 === 1 && v.ir3 === 1, bad: T`Nicht alle drei ADIRS stehen auf NAV.` }],
    [/^BARO REF/, { de: T`Höhenmesser`, value: qnhText, ok: (v) => qnhOk(v) && v.qnhModeR === 1, bad: T`Das QNH passt nicht zum Luftdruck, oder eine Seite steht auf STD.` }],
    [/^PARKING BRAKE/, { de: T`Parkbremse`, value: (v) => (v.park ? 'SET' : 'RELEASED') }],
    [/^T\.?O\.? SPEEDS/, { de: T`Startdaten`, value: (v) => (v.v1 > 0 ? `V1 ${v.v1}, VR ${v.vr}, V2 ${v.v2}, ${v.flex ? `FLEX ${v.flex}` : 'TOGA'}` : ''), ok: (v) => v.v1 > 0 && v.vr > 0 && v.v2 > 0, bad: T`Im MCDU fehlen die Startgeschwindigkeiten.` }],
    [/^WINDOWS/, { de: T`Fenster`, deResult: T`geschlossen` }],
    [/^BEACON/, { de: T`Beacon`, bad: T`Der Beacon ist aus.` }],
    [/^ANTI ICE/, { de: T`Enteisung`, value: (v) => (v.eai1 && v.eai2 ? 'ENG ON' : 'OFF'), ok: (v) => !icing(v) || (v.eai1 && v.eai2), bad: T`Es besteht Vereisungsgefahr, die Enteisung der Triebwerke ist aus.` }],
    [/^ECAM STATUS/, { de: 'ECAM-Status', deResult: T`geprüft` }],
    [/^PITCH TRIM/, { de: T`Höhentrimmung`, value: (v) => (v.trim === undefined ? '' : trimText(v.trim)), ok: (v) => (v.trimFm === undefined || v.trim === undefined ? undefined : Math.abs(v.trim - v.trimFm) <= 1.2), bad: T`Die Trimmung passt nicht zum Wert im MCDU.` }],
    [/^RUDDER TRIM/, { de: T`Seitentrimmung`, ok: (v) => Math.abs(v.rud) < 0.3, bad: T`Die Seitentrimmung steht nicht auf null.` }],
    [/^FLIGHT CONTROL/, { de: T`Steuerung`, deResult: T`geprüft` }],
    [/^FLAPS SETTING/, { de: T`Klappen`, value: (v) => `CONF ${v.flaps === 1 ? '1+F' : v.flaps}`, ok: (v) => (v.toFlaps > 0 ? v.flaps === v.toFlaps : v.flaps >= 1 && v.flaps <= 3), bad: T`Die Klappen passen nicht zu den Startdaten.` }],
    [/^RADAR/, { de: T`Wetterradar und PWS`, bad: T`Radar oder PWS steht falsch.` }],
    [/^ENG MODE SEL/, { de: T`Triebwerkswahlschalter`, value: (v) => ['CRANK', 'NORM', 'IGN'][v.mode] || '' }],
    [/^ECAM MEMO/, { de: 'ECAM-Memo', ok: (v, name) => !(name === 'LANDING' ? ldgMemo(v) : toMemo(v)).length, bad: (v, name) => T`Auf dem Memo ist noch blau: ${(name === 'LANDING' ? ldgMemo(v) : toMemo(v)).join(', ')}.` }],
    [/^CABIN$/, { de: T`Kabine`, ok: (v) => !!v.cabin, bad: T`Die Kabine ist noch nicht klar gemeldet. Drücke CALLS ALL.` }],
    [/^T\.?O\.? RWY/, { de: T`Startbahn` }],
    [/^TCAS/, { de: 'TCAS', value: (v) => lamps(v.tcas), ok: (v) => v.tcas === 2, bad: T`Das TCAS steht nicht auf TA/RA.` }],
    [/^PACKS/, { de: T`Klimaanlage 1 und 2`, value: (v) => (v.pack1 && v.pack2 ? 'ON' : !v.pack1 && !v.pack2 ? 'OFF' : 'SPLIT') }],
    [/^MINIMUM/, { de: T`Minimum`, value: minimum, ok: (v) => !!minimum(v), bad: T`Im MCDU fehlt das Minimum.` }],
    [/^AUTO ?BRAKE/, { de: T`Autobrake`, value: (v) => ['OFF', 'LO', 'MED', 'MAX'][v.brk] || '' }],
    [/^RWY & SID/, { de: T`Startbahn und Abflugroute` }],
    [/^FCU ALT/, { de: T`Höhe am FCU`, value: (v) => (v.fcuAlt ? `${Math.round(v.fcuAlt)} FT` : '') }],
    [/^PARK BRK/, { de: T`Parkbremse oder Bremsklötze`, ok: (v) => (v.park ? true : undefined) }],
    [/^ENGINES/, { de: T`Triebwerke`, bad: T`Mindestens ein Triebwerk dreht noch.` }],
    [/^WING LIGHTS/, { de: T`Flügellichter`, bad: T`Die Flügellichter sind noch an.` }],
    [/^FUEL PUMPS/, { de: T`Treibstoffpumpen`, bad: T`Es laufen noch Treibstoffpumpen.` }],
    [/^YELLOW ELEC PUMP/, { de: T`Gelbe Elektropumpe`, bad: T`Die gelbe Elektropumpe ist noch an.` }],
    // The aircraft's file expects 0 here, but 0 is the switch in the ON position (see FlyByWire's own power-up preset).
    [/^OXYGEN/, { de: T`Sauerstoff`, ok: (v) => !!v.oxyOff, bad: T`Der Crew-Sauerstoff ist noch an.` }],
    [/^EMER EXIT/, { de: T`Notlicht`, bad: T`Das Notlicht ist noch nicht aus.` }],
    [/^BATTERIES/, { de: T`Batterien`, bad: T`Die Batterien sind noch an.` }],
  ];
  const listNames = { 'COCKPIT PREPARATION': T`Cockpit-Vorbereitung`, 'BEFORE START': T`Vor dem Anlassen`, 'AFTER START': T`Nach dem Anlassen`, TAXI: T`Rollen`, 'LINE-UP': T`Aufrollen`, '<< DEPARTURE CHANGE >>': T`Geänderter Abflug`, APPROACH: T`Anflug`, LANDING: T`Landung`, 'AFTER LANDING': T`Nach der Landung`, PARKING: T`Parken`, 'SECURING AIRCRAFT': T`Flugzeug sichern` };
  const results = { ON: T`an`, OFF: T`aus`, SET: T`gesetzt`, RELEASED: T`gelöst`, CLOSED: T`geschlossen`, CHECKED: T`geprüft`, REMOVED: T`entfernt`, READY: T`bereit`, NEUTRAL: T`neutral`, 'ON & AUTO': T`an und Auto` };

  /* Things that easily slip. hold: seconds the condition must last. Spoken once each time, shown as long as it lasts. */
  const airborne = (v) => v.gnd === 0 && v.fwc >= 5 && v.fwc <= 7;
  const watch = [
    { id: 'gearUp', hold: 8, test: (v) => airborne(v) && v.fm <= 2 && v.vs > 300 && v.agl > 300 && v.gear > 0.5, say: T`Das Fahrwerk ist noch draußen.` },
    { id: 'flapsUp', hold: 10, test: (v) => airborne(v) && v.fm === 2 && v.agl > 4000 && v.flaps > 0, say: T`Die Klappen sind noch ausgefahren.` },
    { id: 'std', hold: 5, test: (v) => airborne(v) && v.fm <= 3 && v.vs > 300 && v.ta && v.pa > v.ta + 500 && v.qnhMode !== 0, say: T`Übergangshöhe durchflogen. Höhenmesser auf Standard.` },
    { id: 'qnh', hold: 5, test: (v) => airborne(v) && (v.fm === 4 || v.fm === 5) && v.tl && v.pa < v.tl * 100 - 300 && v.qnhMode === 0, say: T`Unter der Übergangsfläche. Höhenmesser auf QNH.` },
    { id: 'fast', hold: 10, test: (v) => airborne(v) && v.pa < 9700 && v.cas > 258, say: T`Unter 10.000 Fuß sind höchstens 250 Knoten üblich.` },
    { id: 'lightsOff', hold: 20, test: (v) => airborne(v) && v.fm <= 3 && v.pa > 11000 && (v.landL || v.landR), say: T`Die Landescheinwerfer sind noch an.` },
    { id: 'lightsOn', hold: 10, test: (v) => airborne(v) && (v.fm === 4 || v.fm === 5) && v.pa < 9500 && !v.landL && !v.landR, say: T`Die Landescheinwerfer sind noch aus.` },
    { id: 'apu', hold: 10, test: (v) => airborne(v) && v.fm === 2 && v.pa > 10000 && v.apuMaster && v.e1 === 1 && v.e2 === 1, say: T`Die APU läuft noch mit.` },
    { id: 'ice', hold: 10, test: (v) => v.e1 === 1 && v.e2 === 1 && icing(v) && v.tat > -35 && !(v.eai1 && v.eai2), say: T`Wolken und unter 10 Grad: Enteisung der Triebwerke einschalten.` },
    { id: 'bleed', hold: 4, test: (v) => v.gnd && v.mode === 2 && !v.e1 && !v.e2 && !v.apuBleed, say: T`APU BLEED ist aus. Ohne Zapfluft dreht kein Triebwerk an.` },
    { id: 'gearDown', hold: 3, test: (v) => airborne(v) && v.fm === 5 && v.vs < -300 && v.agl < 1500 && v.gear < 0.5, say: T`Das Fahrwerk ist noch drin!` },
    { id: 'landing', hold: 2, test: (v) => airborne(v) && v.fm === 5 && v.vs < -300 && v.agl < 1000 && v.gear > 0.5 && (!v.splr || v.flaps < 3), say: T`Noch nicht landebereit. Störklappen und Klappen prüfen.` },
  ];

  /* Calls of the pilot monitoring. Each fires once when its condition becomes true. */
  const near = (v) => (v.qnhMode === 0 ? v.pa : v.ba);
  const calls = [
    { test: (v) => v.fwc === 3 && Math.max(v.tla1, v.tla2) > 33.3 && v.n1lim > 0 && Math.min(v.n11, v.n12) > v.n1lim - 1.5, en: 'Thrust set', de: T`Startschub steht` },
    { test: (v) => (v.fwc === 3 || v.fwc === 4) && v.gnd && v.cas >= 100, en: 'One hundred', de: T`Einhundert` },
    { test: (v) => (v.fwc === 3 || v.fwc === 4) && v.gnd && v.v1 > 0 && v.cas >= v.v1 - 2, en: 'V one', de: 'V eins' },
    { test: (v) => (v.fwc === 3 || v.fwc === 4) && v.gnd && v.vr > 0 && v.cas >= v.vr - 1, en: 'Rotate', de: T`Rotieren` },
    { test: (v) => v.fwc === 5 && v.gnd === 0 && v.vs > 300 && v.agl > 40, en: 'Positive climb', de: T`Positive Steigrate` },
    { test: (v) => v.fwc === 6 && v.fcuAlt > 0 && Math.abs(v.vs) > 300 && Math.abs(near(v) - v.fcuAlt) < 1000 && Math.abs(near(v) - v.fcuAlt) > 700 && (v.fcuAlt > near(v)) === (v.vs > 0), en: 'One thousand to go', de: T`Noch 1.000 Fuß` },
    { test: (v) => v.fwc === 8 && bit(v.fcdc4, 11) && bit(v.fcdc4, 12), en: 'Spoilers', de: T`Störklappen sind draußen` },
    { test: (v) => v.fwc === 8 && v.rev1 && v.rev2, en: 'Reverse green', de: T`Umkehrschub steht` },
    { test: (v) => v.fwc === 8 && v.decel, en: 'Decel', de: T`Autobrake bremst` },
    { test: (v) => (v.fwc === 8 || v.fwc === 9) && v.gnd && v.cas < 70 && v.cas > 50, en: 'Seventy knots', de: '70 Knoten' },
  ];

  /* What the autopilot shows on the top line of the PFD. */
  const vertical = {
    10: ['ALT', T`Das Flugzeug hält die am FCU eingestellte Höhe.`], 11: ['ALT*', T`Es fängt die eingestellte Höhe gerade ab.`],
    12: ['OP CLB', T`Volle Steigleistung. Die Nase regelt die Geschwindigkeit, Höhenbeschränkungen aus dem MCDU werden ignoriert.`],
    13: ['OP DES', T`Leerlauf. Die Nase regelt die Geschwindigkeit, Höhenbeschränkungen aus dem MCDU werden ignoriert.`],
    14: ['V/S', T`Feste Steig- oder Sinkrate. Der Schub regelt die Geschwindigkeit.`], 15: ['FPA', T`Fester Flugwinkel. Der Schub regelt die Geschwindigkeit.`],
    20: ['ALT CST', T`Es hält eine Höhenbeschränkung aus dem Flugplan und steigt oder sinkt danach von selbst weiter.`], 21: ['ALT CST*', T`Es fängt eine Höhenbeschränkung aus dem Flugplan ab.`],
    22: ['CLB', T`Steigflug nach Flugplan, mit allen Höhenbeschränkungen.`], 23: ['DES', T`Sinkflug entlang des berechneten Profils.`], 24: ['FINAL', T`Es folgt dem berechneten Gleitpfad zur Bahn.`],
    30: ['G/S*', T`Es fängt den Gleitpfad des ILS ein.`], 31: ['G/S', T`Es folgt dem Gleitpfad des ILS mit rund 3 Grad nach unten.`], 32: ['LAND', T`Kurs und Gleitpfad sind fest verriegelt.`], 33: ['FLARE', T`Es hebt die Nase zum sanften Aufsetzen.`], 34: ['ROLL OUT', T`Es hält die Bahnmitte.`],
    40: ['SRS', T`Die Nase steuert die beste Steiggeschwindigkeit nach dem Start, etwa V2 plus 10.`], 41: ['SRS', T`Durchstarten mit der besten Steiggeschwindigkeit.`], 50: ['TCAS', T`Es weicht einem anderen Flugzeug aus.`],
  };
  const lateral = {
    10: ['HDG', T`Du bestimmst den Kurs am FCU.`], 11: ['TRACK', T`Du bestimmst den Kurs über Grund am FCU.`], 20: ['NAV', T`Es folgt der Route aus dem MCDU.`],
    30: ['LOC*', T`Es dreht auf den Landekurs ein.`], 31: ['LOC', T`Es ist auf dem Landekurs zur Bahn.`], 32: ['LAND', ''], 33: ['FLARE', ''], 34: ['ROLL OUT', ''],
    40: ['RWY', T`Es hält die Bahnmitte.`], 41: ['RWY TRK', T`Es hält den Kurs der Startbahn.`], 50: ['GA TRK', T`Es hält den Kurs beim Durchstarten.`],
  };

  /* Warnings on the E/WD: pattern, spoken title, explanation. The first match wins. */
  const warnings = [
    [/THR LEVERS NOT SET/, T`Schubhebel stehen nicht richtig`, T`Schieb beide Hebel weiter nach vorn: mit eingegebener FLEX-Temperatur in die Raste FLEX/MCT, ohne sie ganz nach vorn auf TOGA.`],
    [new RegExp(`${T`BEIDE TRIEBWERKE AUS`}|ALL ENG`), T`Beide Triebwerke aus`, T`Nase leicht runter und Geschwindigkeit halten, dann reicht die Höhe am weitesten. Arbeite die Punkte auf dem E/WD ab.`],
    [new RegExp(`${[1, 2].map((n) => T`TRIEBWERK ${n} AUS`).join('|')}|ENG \\d (?:FAIL|SHUT DOWN)`), T`Triebwerk ausgefallen`, T`Mit einem Triebwerk fliegt der A320 sicher weiter. Erst Kurs mit dem Seitenruder halten, dann die Punkte auf dem E/WD abarbeiten.`],
    [/ENG (\d) FIRE/, T`Feuer im Triebwerk`, T`Schubhebel des Triebwerks auf Leerlauf, ENG MASTER aus, FIRE-Taste drücken, dann nach 10 Sekunden die erste Löschflasche.`],
    [/APU FIRE/, T`Feuer in der APU`, T`APU FIRE drücken, nach 10 Sekunden die Löschflasche, dann APU MASTER aus.`],
    [/CARGO SMOKE/, T`Rauch im Frachtraum`, T`FWD ISOL VALVE und CAB FANS ausschalten, dann am Overhead unter CARGO SMOKE auf DISCH drücken und so bald wie möglich landen.`],
    [/SMOKE/, T`Rauch`, T`Sauerstoffmaske auf und so bald wie möglich landen.`],
    [/OVER ?SPEED|VFE|VMO/, T`Zu schnell`, T`Schub weg oder Bremsklappen raus. Bei ausgefahrenen Klappen gelten niedrigere Grenzen.`],
    [/EMER CONFIG/, T`Notstrom`, T`Beide Generatoren liefern nichts. Schalte GEN 1 und GEN 2 aus und wieder ein. Hilft das nicht, starte die APU. Arbeite die Punkte auf dem E/WD ab und lande bald.`],
    [/^CONFIG|NOT IN T\.O/, T`Startkonfiguration stimmt nicht`, T`So nicht starten. Klappen, Störklappen, Trimmung und Parkbremse prüfen.`],
    [/EXCESS CAB ALT|CAB PR/, T`Problem mit dem Kabinendruck`, T`Bei zu großer Kabinenhöhe Masken auf und zügig auf 10.000 Fuß sinken.`],
    [/HYD/, T`Hydraulik`, T`Es gibt drei getrennte Kreise, Grün, Gelb und Blau. Mit einem Ausfall fliegt das Flugzeug fast normal, aber Klappen oder Bremsen können langsamer sein.`],
    [/ELEC/, T`Elektrik`, T`Jeder Generator allein kann das Flugzeug versorgen. Die APU ist eine gute Reserve.`],
    [/F\/CTL/, T`Flugsteuerung`, T`Einer der Steuerungscomputer oder eine Ruderfläche fehlt. Sanft steuern und auf Hinweise wie ALTN LAW achten.`],
    [/L\/G/, T`Fahrwerk`, T`Prüfe am Fahrwerkspanel, ob alle drei Dreiecke grün sind. Zur Not lässt es sich von Hand ausfahren.`],
    [/BRAKES HOT/, T`Bremsen heiß`, T`Vor dem Start abkühlen lassen, BRK FAN hilft. In der Luft das Fahrwerk länger draußen lassen.`],
    [/BRAKES/, T`Bremsen`, T`Rechne mit einem längeren Bremsweg.`],
    [/FUEL/, T`Treibstoff`, T`Sieh auf der FUEL-Seite nach, ob Menge und Verteilung stimmen, bevor du etwas umpumpst.`],
    [/ICE/, T`Vereisung`, T`Enteisung für Triebwerke und Flügel einschalten und das Eisgebiet verlassen.`],
    [/^AIR|COND/, T`Klima und Zapfluft`, T`Eine Anlage reicht für den ganzen Flug, manchmal nur bis zu einer geringeren Höhe.`],
    [/A\/THR LIMITED/, T`Automatischer Schub begrenzt`, T`Die Schubhebel stehen zu weit hinten. Schieb beide in die Raste CL.`],
    [/A\/THR OFF/, T`Automatischer Schub aus`, T`Du regelst den Schub jetzt selbst mit den Hebeln.`],
    [/AP OFF/, T`Autopilot aus`, T`Du fliegst jetzt von Hand. Mit AP 1 oder AP 2 am FCU schaltest du ihn wieder ein.`],
    [/AUTO FLT/, T`Rechner der Flugautomatik`, T`Ein Rechner fehlt. Sieh oben auf dem PFD nach, ob Autopilot und automatischer Schub noch an sind.`],
    [/IR .*ALIGN/, T`ADIRS richten sich aus`, T`Das Flugzeug nicht bewegen, bis die Meldung verschwindet.`],
    [/NAV/, T`Navigation`, T`Ein Messgerät liefert keine oder abweichende Werte. Vergleiche beide PFDs mit dem Standby-Instrument.`],
    [/LAND ASAP/, T`Bald landen`, T`Rot heißt am nächsten geeigneten Flughafen, bernstein heißt eine frühe Landung überlegen.`],
    [/ENG/, T`Triebwerk`, T`Beobachte Drehzahl, Temperatur und Öl auf der Triebwerksseite.`],
  ];

  const noAir = T`Höhe und Geschwindigkeit von ADR 1 fehlen. Vergleiche mit dem rechten PFD und dem Standby-Instrument.`;
  function summary(v) {
    const out = [];
    const alt = near(v);
    if (v.gnd === 0 && (alt === undefined || v.cas === undefined)) return [noAir];
    if (v.gnd) {
      const eng = running(v) ? T`beide Triebwerke laufen` : v.e1 || v.e2 ? T`ein Triebwerk ist in Betrieb oder läuft hoch` : T`die Triebwerke sind aus`;
      out.push(T`Wir ${v.gs > 40 ? T`sind auf der Bahn` : v.gs > 1 ? T`rollen mit ${Math.round(v.gs)} Knoten` : T`stehen`}, ${eng}.`);
    } else if (alt !== undefined) {
      const move = v.vs > 300 ? T`steigen durch` : v.vs < -300 ? T`sinken durch` : T`fliegen in`;
      out.push(T`Wir ${move} ${thousands(alt)} Fuß mit ${Math.round(v.cas)} Knoten.`);
      if (v.fcuAlt && Math.abs(v.fcuAlt - alt) > 300) out.push(T`Am FCU sind ${thousands(v.fcuAlt)} Fuß eingestellt.`);
      out.push(v.ap1 || v.ap2 ? T`Der Autopilot fliegt.` : T`Du fliegst von Hand.`);
      if (vertical[v.vert]) out.push(`${vertical[v.vert][0]}: ${vertical[v.vert][1]}`);
      if (lateral[v.lat] && lateral[v.lat][1]) out.push(`${lateral[v.lat][0]}: ${lateral[v.lat][1]}`);
    }
    return out;
  }

  /* Which part of the flight this is. s remembers { id, flown, next: the pilot wants to prepare the next flight, abort: a take-off that has not left the ground, halt: it has stopped since }. */
  function detect(v, s, complete) {
    if (v.fwc === undefined || v.gnd === undefined) return s.id;
    if (v.fwc >= 3 && v.fwc <= 8) s.flown = true;
    if (v.fwc === 2) s.flown = false;
    // Full thrust on the ground, and the next thing would be to stop again.
    if (v.gnd && (v.fwc === 3 || v.fwc === 4)) { s.abort = true; s.halt = false; }
    if (!v.gnd || v.fwc === 2) s.abort = false;
    const order = (ids, start) => {
      let i = Math.max(ids.indexOf(s.id), 0);
      if (start !== undefined) i = Math.max(i, start);
      for (let n = i + 1; n < ids.length; n++) if (phase(ids[n]).when && phase(ids[n]).when(v)) i = n;
      while (i < ids.length - 1 && complete(ids[i])) i++;
      return ids[i];
    };
    if (v.fwc >= 2 && v.fwc <= 9) s.next = false;
    if ((v.fwc <= 1 && !s.flown) || (v.fwc === 10 && s.next)) return order(['prep', 'before', 'start']);
    if (v.fwc === 2) return running(v) ? order(['after', 'taxi', 'lineup']) : 'start';
    if (v.fwc >= 3 && v.fwc <= 5) {
      // Full thrust in the air after an approach is a go-around, even before the flight computer says so.
      const again = !v.gnd && ['descent', 'approach', 'landing', 'goaround'].includes(s.id);
      return v.fm === 6 || again ? 'goaround' : 'takeoff';
    }
    if (v.fwc === 6) {
      if (v.fm === 6) return 'goaround';
      if (v.fm === 5) return v.agl < 2200 || v.gear > 0.5 || (s.id === 'landing' && v.agl < 3000) ? 'landing' : 'approach';
      if (v.fm === 4) return v.agl < 2500 && v.vs < 0 && (v.cas < 210 || v.flaps > 0 || v.gear > 0.5) ? 'landing' : 'descent';
      if (v.fm === 3) return 'cruise';
      return 'climb';
    }
    if (s.abort && (v.fwc === 8 || v.fwc === 9)) {
      if (v.gs < 1) s.halt = true;
      if (!s.halt || v.gs < 5) return 'abort';
      s.abort = false;
    }
    if (v.fwc === 7 || v.fwc === 8) return 'landing';
    return order(['afterland', 'park', 'secure'], v.fwc !== 9 ? 1 : undefined);
  }
  const phase = (id) => phases.find((p) => p.id === id);

  return { vars, arinc, word, phases, phase, entries, listNames, results, watch, calls, vertical, lateral, warnings, noAir, summary, detect };
})();
if (typeof module !== 'undefined') module.exports = FLOW;
