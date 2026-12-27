// A climb out of Frankfurt for the pretend simulator, so the cockpit displays have something to show.
const f32 = new Float32Array(1);
const u32 = new Uint32Array(f32.buffer);
const word = (value) => ((f32[0] = value), u32[0] + 3 * 2 ** 32); // valid ARINC 429 word
const bits = (...n) => word(n.reduce((sum, b) => sum + 2 ** (b - 1), 0));
const vars = {
  'LIGHT POTENTIOMETER:87': 0.8, 'L:A32NX_OVHD_INTLT_ANN': 1, 'E:ABSOLUTE TIME': 63933998400, 'L:A32NX_FWC_FLIGHT_PHASE': 6, 'L:A32NX_ECAM_SD_CURRENT_PAGE_INDEX': -1,
  'L:A32NX_ELEC_AC_ESS_BUS_IS_POWERED': 1, 'L:A32NX_ELEC_AC_2_BUS_IS_POWERED': 1, 'L:A32NX_ELEC_DC_ESS_BUS_IS_POWERED': 1, 'L:A32NX_ELEC_DC_HOT_1_BUS_IS_POWERED': 1,
  'SIM ON GROUND': 0, 'L:XMLVAR_ENG_MODE_SEL': 1, 'L:A32NX_COLD_AND_DARK_SPAWN': 1,
  'L:A32NX_EFIS_L_ND_MODE': 3, 'L:A32NX_EFIS_L_ND_RANGE': 1, 'L:A32NX_EFIS_R_ND_MODE': 2, 'L:A32NX_EFIS_R_ND_RANGE': 2,
  'L:A32NX_EFIS_L_TO_WPT_IDENT_0': 0, 'L:A32NX_EFIS_L_TO_WPT_BEARING': 1.2, 'L:A32NX_EFIS_L_TO_WPT_DISTANCE': 12.4, 'L:A32NX_EFIS_L_TO_WPT_ETA': 46000,
  'L:A32NX_FCU_HEALTHY': 1, 'L:A32NX_FCU_DISCRETE_WORD_1': bits(11), 'L:A32NX_FCU_DISCRETE_WORD_2': bits(11),
  'L:A32NX_FCU_AFS_DISPLAY_SPD_MACH_VALUE': 250, 'L:A32NX_FCU_AFS_DISPLAY_HDG_TRK_VALUE': 70, 'L:A32NX_FCU_AFS_DISPLAY_ALT_VALUE': 24000, 'L:A32NX_FCU_AFS_DISPLAY_LVL_CH_MANAGED': 1, 'L:A32NX_FCU_AFS_DISPLAY_VS_FPA_DASHES': 1,
  'L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE': 1, 'L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE': 1018, 'L:A32NX_FCU_EFIS_R_DISPLAY_BARO_MODE': 1, 'L:A32NX_FCU_EFIS_R_DISPLAY_BARO_VALUE': 1018,
  'L:A32NX_FCU_SELECTED_AIRSPEED': word(250), 'L:A32NX_FCU_SELECTED_ALTITUDE': word(24000), 'L:A32NX_FCU_SELECTED_HEADING': word(70),
  'L:A32NX_FCU_ATS_DISCRETE_WORD': bits(13, 14), 'L:A32NX_FCU_ATS_FMA_DISCRETE_WORD': bits(18),
  'L:A32NX_FM1_HEALTHY_DISCRETE': 1, 'L:A32NX_FM2_HEALTHY_DISCRETE': 1, 'L:A32NX_FM1_TRANS_ALT': word(5000), 'L:A32NX_FM2_TRANS_ALT': word(5000),
  'L:A32NX_AUTOTHRUST_THRUST_LIMIT_TYPE': 1, 'L:A32NX_AUTOTHRUST_THRUST_LIMIT': 84.2, 'L:A32NX_AUTOTHRUST_THRUST_LIMIT_TOGA': 88, 'L:A32NX_ENGINE_IDLE_N1': 19.5,
  'L:A32NX_TOTAL_FUEL_QUANTITY': 6400, 'L:A32NX_SLIDES_ARMED': 1, 'L:A32NX_COND_PACK_FLOW_VALVE_1_IS_OPEN': 1,
  'L:A32NX_TCAS_MODE': 2, 'NAV HAS NAV:1': 1, 'NAV IDENT:1': 'FFM', 'NAV HAS DME:1': 1, 'NAV DME:1': 14.2,
  'L:A32NX_PNEU_ENG_1_REGULATED_TRANSDUCER_PRESSURE': 42, 'L:A32NX_PNEU_ENG_2_REGULATED_TRANSDUCER_PRESSURE': 42,
};
for (const s of ['LEFT', 'RIGHT']) {
  vars[`L:A32NX_FCU_${s}_EIS_DISCRETE_WORD_1`] = bits(12);
  vars[`L:A32NX_FCU_${s}_EIS_DISCRETE_WORD_2`] = bits(29);
  vars[`L:A32NX_FCU_${s}_EIS_BARO_HPA`] = word(1018);
  vars[`L:A32NX_FCU_${s}_EIS_BARO`] = word(30.06);
}
for (const n of [1, 2]) {
  Object.assign(vars, {
    [`L:A32NX_FAC_${n}_HEALTHY`]: 1, [`L:A32NX_FAC_${n}_V_LS`]: word(198), [`L:A32NX_FAC_${n}_V_ALPHA_PROT`]: word(180), [`L:A32NX_FAC_${n}_V_ALPHA_LIM`]: word(170), [`L:A32NX_FAC_${n}_V_MAX`]: word(350),
    [`L:A32NX_FAC_${n}_V_MAN`]: word(214), [`L:A32NX_FAC_${n}_SPEED_TREND`]: word(6), [`L:A32NX_FAC_${n}_ESTIMATED_SIDESLIP`]: word(0), [`L:A32NX_FAC_${n}_SIDESLIP_TARGET`]: word(0),
    [`L:A32NX_FCDC_${n}_DISCRETE_WORD_1`]: bits(11, 24), [`L:A32NX_FCDC_${n}_DISCRETE_WORD_2`]: bits(11),
    [`L:A32NX_FMGC_${n}_DISCRETE_WORD_1`]: bits(11), [`L:A32NX_FMGC_${n}_DISCRETE_WORD_2`]: bits(12), [`L:A32NX_FMGC_${n}_DISCRETE_WORD_3`]: bits(12), [`L:A32NX_FMGC_${n}_DISCRETE_WORD_4`]: bits(11, 12, 13),
    [`L:A32NX_FMGC_${n}_DISCRETE_WORD_5`]: bits(19), [`L:A32NX_FMGC_${n}_DISCRETE_WORD_7`]: word(0), [`L:A32NX_FMGC_${n}_PFD_SELECTED_SPEED`]: word(250), [`L:A32NX_FMGC_${n}_ROLL_FD_COMMAND`]: word(1), [`L:A32NX_FMGC_${n}_PITCH_FD_COMMAND`]: word(1),
    [`L:A32NX_ENGINE_N1:${n}`]: 82.4, [`L:A32NX_ENGINE_N2:${n}`]: 92.1, [`L:A32NX_ENGINE_EGT:${n}`]: 702, [`L:A32NX_ENGINE_FF:${n}`]: 3120, [`L:A32NX_ENGINE_STATE:${n}`]: 1, [`L:A32NX_AUTOTHRUST_N1_COMMANDED:${n}`]: 84, [`L:A32NX_AUTOTHRUST_TLA_N1:${n}`]: 84.2,
    [`L:A32NX_FADEC_POWERED_ENG${n}`]: 1, [`A:FUELSYSTEM VALVE SWITCH:${n}`]: 1, [`ENG COMBUSTION:${n}`]: 1, [`ENG N2 RPM:${n}`]: 92, [`ENG OIL PRESSURE:${n}`]: 48, [`ENG OIL QUANTITY:${n}`]: 70, [`GENERAL ENG OIL TEMPERATURE:${n}`]: 88, [`L:A32NX_FUEL_USED:${n}`]: 410,
    [`L:A32NX_SFCC_${n}_SLAT_FLAP_SYSTEM_STATUS_WORD`]: bits(17), [`L:A32NX_SFCC_${n}_SLAT_ACTUAL_POSITION_WORD`]: word(0), [`L:A32NX_SFCC_${n}_FLAP_ACTUAL_POSITION_WORD`]: word(0),
  });
}
for (const n of [88, 89, 90, 91, 92, 93]) vars[`LIGHT POTENTIOMETER:${n}`] = 0.9;
function tick(v, t) {
  const roll = 12 * Math.sin(t / 4);
  const alt = 11000 + 30 * t;
  const hdg = 70 + 3 * Math.sin(t / 6);
  v['PLANE LATITUDE'] = 50.1 + t * 0.00004;
  v['PLANE LONGITUDE'] = 8.9 + t * 0.00011;
  v['E:ABSOLUTE TIME'] = 63933998400 + t;
  Object.assign(v, { 'AIRSPEED INDICATED': 251, 'AIRSPEED MACH': 0.46, 'INDICATED ALTITUDE:3': alt, 'PLANE BANK DEGREES': -roll, 'PLANE PITCH DEGREES': -6, 'A:KOHLSMAN SETTING MB:3': 1018 });
  for (const n of [1, 2, 3]) {
    const adr = { ALTITUDE: alt - 140, BARO_CORRECTED_ALTITUDE_1: alt, BARO_CORRECTED_ALTITUDE_2: alt, COMPUTED_AIRSPEED: 249 + 2 * Math.sin(t), MACH: 0.46, TRUE_AIRSPEED: 301, BAROMETRIC_VERTICAL_SPEED: 1800, STATIC_AIR_TEMPERATURE: -7, TOTAL_AIR_TEMPERATURE: 4, INTERNATIONAL_STANDARD_ATMOSPHERE_DELTA: 1 };
    const ir = { PITCH: 6 + Math.sin(t / 3), ROLL: roll, HEADING: hdg, TRUE_HEADING: hdg + 3, TRACK: hdg + 1, TRUE_TRACK: hdg + 4, GROUND_SPEED: 322, LATITUDE: v['PLANE LATITUDE'], LONGITUDE: v['PLANE LONGITUDE'], VERTICAL_SPEED: 1800, FLIGHT_PATH_ANGLE: 3, DRIFT_ANGLE: 1, BODY_NORMAL_ACC: 0, BODY_LATERAL_ACC: 0, MAINT_WORD: 0, WIND_DIRECTION_BNR: 250, WIND_SPEED_BNR: 24, WIND_DIRECTION: 250, WIND_SPEED: 24 };
    for (const k in adr) v[`L:A32NX_ADIRS_ADR_${n}_${k}`] = word(adr[k]);
    for (const k in ir) v[`L:A32NX_ADIRS_IR_${n}_${k}`] = word(ir[k]);
  }
}
const P = [[50.04, 8.6], [50.12, 8.95], [50.2, 9.4], [50.42, 9.75], [50.6, 10.3]].map(([lat, long]) => ({ lat, long }));
const names = ['', 'CINDY', 'SULUS', 'FULDA', 'ERTES'];
const generic = {};
for (const s of ['L', 'R']) {
  generic[`A32NX_EFIS_VECTORS_${s}_ACTIVE`] = P.slice(1).map((endPoint, i) => ({ type: 0, startPoint: P[i], endPoint }));
  generic[`A32NX_EFIS_${s}_SYMBOLS`] = [
    { databaseId: 'RWY', ident: 'EDDF25C', location: P[0], direction: 250, length: 2.2, type: 32 },
    ...P.slice(1).map((location, i) => ({ databaseId: `W${i}`, ident: names[i + 1], location, type: 8 | 4096 | (i === 1 ? 128 : 0) })),
    { databaseId: 'FFM', ident: 'FFM', location: { lat: 50.053, long: 8.637 }, type: 2 },
  ];
}
generic.A32NX_TCAS_TRAFFIC = [{ ID: '1', lat: 50.16, lon: 9.1, relativeAlt: 21, vertSpeed: -900, intrusionLevel: 0, alive: true }];
tick(vars, 0);
module.exports = { vars, tick, generic };
