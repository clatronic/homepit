/* HomePit, all views: what they are called, what they are for and how to use them. Used by the bar, the overview and the help.
 * SPDX-License-Identifier: GPL-3.0 */
'use strict';
// w and h: size of the picture as the simulator draws it. optional: a module of its own, shown once its file is there.
// name: on the overview. label: in the bar. code: what pilots call it, shown next to both. text: one line on what it is for. help: how to use it.
const VIEWS = {
  pad: {
    label: 'flyPad', name: 'flyPad', text: T`Das Tablet im Cockpit: Beladung, Tanken, Rollkarten und Startwerte`,
    help: [T`Das ist dasselbe Tablet wie im Cockpit. Was du hier tippst, passiert sofort im Simulator.`, T`Unter „Ground“ bestellst du Bodenstrom, Treibstoff und Treppen. Unter „Performance“ rechnet es die Werte für Start und Landung aus.`, T`Auf dem Handy ist die Schrift klein. Ein Tablet oder das Querformat ist bequemer.`],
    w: 1430, h: 1000, src: () => '/_app/frame.html',
    icon: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M7 9h5M7 12h8M7 15h4"/>',
  },
  all: {
    label: T`Alle vier`, name: T`Vier Hauptanzeigen`, text: T`Fluglage, Navigation, Triebwerke und Systeme auf einen Blick`,
    help: [T`Gut für ein Tablet, das vor dir steht: die vier wichtigsten Anzeigen nebeneinander.`, T`Mit „Captain“ oder „Copilot“ am Ende der Leiste wechselst du die Seite, von der sie stammen.`],
    icon: '<rect x="3" y="3" width="8" height="8" rx="1"/><rect x="13" y="3" width="8" height="8" rx="1"/><rect x="3" y="13" width="8" height="8" rx="1"/><rect x="13" y="13" width="8" height="8" rx="1"/>',
  },
  pfd: {
    label: T`Fluglage`, code: 'PFD', name: T`Fluglage`, text: T`Geschwindigkeit, Höhe, Lage und was der Autopilot tut`,
    help: [T`Links steht die Geschwindigkeit, rechts die Höhe, in der Mitte der künstliche Horizont.`, T`Ganz oben steht, was Schub und Autopilot gerade tun. Was die Kürzel bedeuten, erklärt dir der Fluglehrer.`, T`Hier kannst du nur ablesen. Gedreht und gedrückt wird im Simulator oder an deiner Hardware.`],
    w: 768, h: 768, sides: true, src: (i) => `/_app/display.html?d=PFD&i=${i}`,
    icon: '<circle cx="12" cy="12" r="9"/><path d="M3.5 14.5l17-5M9 12h6"/>',
  },
  nd: {
    label: T`Navigation`, code: 'ND', name: T`Navigation`, text: T`Route, Kurs, Wegpunkte und andere Flugzeuge`,
    help: [T`Die grüne Linie ist die Route aus dem Bordcomputer, das gelbe Flugzeug bist du.`, T`Wie weit die Karte reicht und was sie zeigt, stellst du im Cockpit an den Knöpfen neben dem Autopilot-Bedienfeld ein.`],
    w: 768, h: 768, sides: true, src: (i) => `/_app/display.html?d=ND&i=${i}`,
    icon: '<path d="M3 15a9 9 0 0 1 18 0M12 6v3M6 9l1.5 1.5M18 9l-1.5 1.5M12 21v-8M9 17l3-1 3 1"/>',
  },
  ewd: {
    label: T`Triebwerke`, code: 'E/WD', name: T`Triebwerke und Warnungen`, text: T`Schub, Treibstoff, Klappen und Meldungen`,
    help: [T`Oben stehen die Werte der Triebwerke, unten Merkzettel und Warnungen. Blaue Zeilen sind Schritte, die du abarbeitest.`, T`Die wichtigste Warnung steht außerdem immer ganz oben in HomePit. Ein Tipp darauf öffnet diese Anzeige.`],
    w: 768, h: 768, src: () => '/_app/display.html?d=EWD',
    icon: '<path d="M12 4l9 16H3zM12 10v4M12 17v.5"/>',
  },
  sd: {
    label: T`Systeme`, code: 'SD', name: T`Flugzeugsysteme`, text: T`Schaubilder von Strom, Hydraulik, Treibstoff und Türen`,
    help: [T`Zeigt immer das System, das gerade wichtig ist.`, T`Eine andere Seite rufst du im Cockpit am Bedienfeld unter den Anzeigen auf, zum Beispiel FUEL für Treibstoff oder DOOR für Türen.`],
    w: 768, h: 768, src: () => '/_app/display.html?d=SD',
    icon: '<circle cx="6" cy="6" r="2.5"/><circle cx="18" cy="6" r="2.5"/><circle cx="12" cy="18" r="2.5"/><path d="M8.5 6h7M7 8.3l4 7.5M17 8.3l-4 7.5"/>',
  },
  isis: {
    label: T`Reserve`, code: 'ISIS', name: T`Reserve-Instrument`, text: T`Lage, Höhe und Tempo, falls die großen Anzeigen ausfallen`,
    help: [T`Das kleine Instrument in der Mitte des Cockpits. Es misst mit eigenen Fühlern und läuft auch bei einem Stromausfall weiter.`],
    w: 512, h: 512, src: () => '/_app/display.html?d=ISIS',
    icon: '<rect x="5" y="5" width="14" height="14" rx="3"/><path d="M8 13.5l8-3M10.5 12h3"/>',
  },
  fcu: {
    label: T`Autopilot`, code: 'FCU', name: T`Autopilot-Anzeige`, text: T`Eingestelltes Tempo, Kurs, Höhe und Steigen`,
    help: [T`Zeigt die Werte, die am Autopilot-Bedienfeld eingestellt sind. Ein Punkt neben einem Wert heißt: Der Bordcomputer gibt ihn vor.`, T`Diese Seite zeigt nur an. Gedreht wird im Simulator oder an deiner Hardware.`],
    w: 1280, h: 640, src: () => '/_app/display.html?d=FCU',
    icon: '<rect x="2" y="7" width="20" height="10" rx="2"/><circle cx="7" cy="12" r="2"/><circle cx="17" cy="12" r="2"/><path d="M12 10v4"/>',
  },
  mcdu: {
    label: T`Bordcomputer`, code: 'MCDU', name: T`Bordcomputer`, text: T`Flugplan eintippen, Startwerte eingeben, Route ändern`,
    help: [T`Du tippst hier wie am echten Bordcomputer. INIT ist die Seite für Start und Ziel, F-PLN der Flugplan, PERF die Geschwindigkeiten.`, T`Bleibt die Seite leer, läuft auf dem PC SimBridge von FlyByWire nicht. Es kommt mit dem Installer von FlyByWire und startet mit dem Flugzeug.`],
    src: () => '/interfaces/mcdu/',
    icon: '<rect x="5" y="2" width="14" height="20" rx="2"/><path d="M8 6h8M8 9h5M8 14h.5M12 14h.5M16 14h.5M8 18h.5M12 18h.5M16 18h.5"/>',
  },
  ovh: {
    label: T`Deckenpanel`, code: 'Overhead', name: T`Deckenpanel`, text: T`Alle Schalter über dem Kopf: Strom, Licht, Treibstoff, Enteisung`, optional: true,
    help: [T`Ein Tipp drückt den Schalter im Simulator. Ist das Panel dafür zu klein, vergrößert der erste Tipp nur die Stelle. Das Panel zeigt immer, wie der Schalter dort gerade steht.`, T`Vergrößern geht mit zwei Fingern oder mit den Knöpfen unten. Ist nicht das ganze Panel zu sehen, wechselt „Hinten“ und „Vorn“ zwischen den beiden Hälften.`, T`Schalter mit einer Schutzkappe brauchen zwei Tipps: erst die Kappe, dann der Schalter.`],
    src: () => '/_app/overhead.html',
    icon: '<path d="M4 4h16l-2 16H6z"/><path d="M9 8h1M14 8h1M9 12h1M14 12h1M9.5 16h.5M14 16h.5"/>',
  },
  // Four views of one page. They share its frame, see index.html: frame is the key, tab is what the page opens.
  win: {
    label: T`Ansicht`, name: T`Ansicht wählen`, text: T`Was die Monitore zeigen: Cockpit oder nur die Landschaft, und von welchem Platz du schaust`, optional: true, frame: 'win', tab: 'look', more: true,
    help: [T`Tippe auf das Bild, das deine Monitore zeigen sollen. Der Simulator wechselt sofort dorthin.`, T`Darunter wählst du den Platz: Captain, Mitte oder Copilot.`],
    src: () => '/fenster/',
    icon: '<path d="M3 18V8l5-3h8l5 3v10zM12 5v13M3 18h18"/>',
  },
  fx: {
    label: T`Effekte`, name: T`Fenster-Effekte`, text: T`Rahmen, Regentropfen, Wischer, Eis und Blitze auf den Scheiben`, optional: true, frame: 'win', tab: 'sheet', more: true,
    help: [T`Schalte an, was du auf den Scheiben sehen willst. Es gilt für alle Monitore, oder du wählst oben einen einzelnen.`, T`Zu sehen sind die Effekte bei „Nur die Landschaft“ und „Landschaft mit Fensterrahmen“.`],
    src: () => '/fenster/?sheet',
    icon: '<path d="M4 4h16v16H4z"/><path d="M9 8c1.6 2 2.2 3 2.2 4a2.2 2.2 0 0 1-4.4 0c0-1 .6-2 2.2-4zM16 12.5c1 1.300 1.500 2 1.500 2.700a1.500 1.500 0 0 1-3 0c0-.7.5-1.400 1.500-2.700z"/>',
  },
  track: {
    label: 'Headtracking', name: 'Headtracking', text: T`Dreh den Kopf, und der Blick im Cockpit dreht sich mit. Mit Handy oder Webcam`, optional: true, frame: 'win', tab: 'track', more: true,
    help: [T`Eine Kamera sieht deinen Kopf, und der Blick im Cockpit vom Simulator folgt ihm. Dafür nimmst du ein Handy mit der App oder eine Webcam.`, T`Auf der Seite steht, für welche Handys es die App gibt, und ob dein Kopf gerade erkannt wird.`],
    src: () => '/fenster/?track',
    icon: '<circle cx="12" cy="10" r="4"/><path d="M5 21a7 7 0 0 1 14 0M4 5.5L2 8l2 2.5M20 5.5L22 8l-2 2.5"/>',
  },
  desk: {
    label: T`Monitore`, name: T`Monitore einrichten`, text: T`Wie viele Monitore oder Beamer es sind und wo sie stehen`, optional: true, frame: 'win', tab: 'desk', more: true,
    help: [T`Der Assistent fragt mit Bildern, welcher Monitor wo steht. Das machst du nur einmal, am besten bevor der Simulator läuft.`, T`Hier tauschst du auch links und rechts oder machst die Einrichtung rückgängig.`],
    src: () => '/fenster/?desk',
    icon: '<rect x="8" y="5" width="8" height="8" rx="1"/><path d="M6 6L2 7.500v5L6 12M18 6l4 1.500v5L18 12M12 13v4M8.500 19.500h7"/>',
  },
  // The page before "Blick". It stays for a PC without the program behind that one.
  cam: { label: 'Blick', name: 'Blick nach draußen', text: 'Was die Monitore zeigen: Cockpit oder nur die Landschaft', optional: true, help: ['Tippe auf ein Bild, und der Simulator wechselt zu dieser Ansicht.'], src: () => '/_app/camera.html', icon: '<path d="M3 18V8l5-3h8l5 3v10zM12 5v13M3 18h18"/>' },
  wx: {
    label: T`Wetter`, name: T`Wetter und Uhrzeit`, text: T`Nebel, Regen, Seitenwind oder Gewitter mit einem Tipp, dazu Morgen, Mittag, Abend oder Nacht`, optional: true,
    help: [T`Wähle ein Wetter, stell Stärke und Wind ein und tippe unten auf „Wetter anwenden“.`, T`Mit „Live-Wetter“ kommt wieder das echte Wetter von draußen.`, T`Die Uhrzeit stellst du oben. Morgen, Abend und Nacht richten sich nach der Sonne am Ort des Flugzeugs.`],
    src: () => '/_app/weather.html',
    icon: '<path d="M7 15a4 4 0 1 1 .8-7.9A5 5 0 0 1 17.5 8.5 3.3 3.3 0 0 1 17 15zM8 18l-1 2.5M12.5 18l-1 2.5M17 18l-1 2.5"/>',
  },
  start: {
    label: T`Gespeichert`, name: T`Gespeicherte Einstellungen`, text: T`Ansicht, Wetter, Fenster und Tablets speichern und mit einem Tipp zurückholen`, optional: true,
    help: [T`Stell Monitore, Wetter und Tablets so ein, wie du sie magst. Gib hier einen Namen ein, etwa „Abends allein“, und tippe auf „Speichern“.`, T`Beim nächsten Flug stellt ein Knopf alles wieder her, hier und auf der Übersicht. Blick und Wetter kommen auf Wunsch nach jedem neuen Flug von selbst.`],
    src: () => '/_app/start.html',
    icon: '<path d="M12 3v9M6.5 6.5a8 8 0 1 0 11 0"/>',
  },
  map: {
    label: T`Karte`, name: T`Flugkarte`, text: T`Wo du gerade bist, deine Route, Flughäfen und Rollwege`, optional: true,
    help: [T`Dein Flugzeug, die restliche Route und die nächsten Wegpunkte. Ziehen verschiebt die Karte, zwei Finger vergrößern sie.`, T`Tippe auf einen Flughafen für Pisten und Frequenzen. „Rollkarte zeigen“ lädt seine Rollwege aus dem Simulator.`],
    src: () => '/_app/map.html',
    icon: '<path d="M3 6l6-2 6 2 6-2v14l-6 2-6-2-6 2zM9 4v14M15 6v14"/>',
  },
  real: {
    label: T`Echte Flüge`, name: T`Echte Flüge`, text: T`Einen Flug von heute oder gestern suchen und nachfliegen`, optional: true,
    help: [T`Such einen Flughafen und wähle einen Flug. HomePit zeigt die geflogene Strecke und führt dich Schritt für Schritt zu Flugplan, Startplatz und Uhrzeit.`, T`Für die Suche brauchst du ein kostenloses Konto. Wie das geht, steht unten auf der Seite.`],
    src: () => '/_app/flights.html',
    icon: '<path d="M21 4c-1-1-2.5-.5-3.5.5L14 8 5 5.5 3.5 7l7 4L7 14.5l-2.5-.5L3 15.5l3.5 2 2 3.5 1.5-1.5-.5-2.5L13 13.5l4 7 1.5-1.5L16 10l3.5-3.5C20.5 5.5 22 5 21 4z"/>',
  },
  cop: {
    label: T`Copilot`, name: T`Copilot`, text: T`Liest die Checklisten vor und sagt, was als Nächstes dran ist`, optional: true,
    help: [T`Der Copilot führt dich vom kalten Cockpit bis zum Parken. Er sieht selbst, welche Schalter schon stimmen, und erklärt, wozu jeder gut ist.`, T`Tippe einmal auf „Stimme einschalten“, dann spricht er. Der Browser erlaubt Ton erst nach einem Tipp.`],
    src: () => '/_app/copilot.html',
    icon: '<path d="M4 13a8 8 0 0 1 16 0"/><rect x="3" y="12" width="4" height="7" rx="1.5"/><rect x="17" y="12" width="4" height="7" rx="1.5"/><path d="M19 19c0 2-2 2.5-5 2.5"/>',
  },
  coach: {
    label: T`Fluglehrer`, name: T`Fluglehrer`, text: T`Frag ihn, was das Flugzeug gerade tut und warum`, optional: true,
    help: [T`Tippe auf eine Frage oder schreib eine eigene. Der Fluglehrer sieht deine Instrumente und antwortet dazu.`, T`Häufige Fragen beantwortet er sofort und kostenlos. Für freie Fragen kannst du am PC eine KI verbinden.`],
    src: () => '/_app/coach.html',
    icon: '<path d="M4 5h16v11H11l-4 4v-4H4zM8 9h8M8 12h5"/>',
  },
  fail: {
    label: T`Ausfälle`, name: T`Ausfälle üben`, text: T`Triebwerk, Hydraulik oder Vogelschlag auslösen und wieder beheben`, optional: true,
    help: [T`Tippe auf eine Übung, dann wartet sie auf den passenden Moment. Oder wähle selbst ein System und wann es ausfallen soll.`, T`„Alles beheben“ unten macht das Flugzeug wieder heil.`],
    src: () => '/_app/failures.html',
    icon: '<path d="M13 2L5 13h6l-1 9 9-12h-6z"/>',
  },
  land: {
    label: T`Landung`, name: T`Landung auswerten`, text: T`Wie sanft, wie genau und was du beim nächsten Mal besser machst`, optional: true,
    help: [T`HomePit zeichnet jeden Anflug von selbst auf. Sobald du ausgerollt bist, steht hier die Auswertung mit Tipps.`, T`Vor der ersten Landung siehst du dir mit „Beispiel ansehen“ an, wie das aussieht.`],
    src: () => '/_app/landing.html',
    icon: '<path d="M2 20h20M3 8l2 1 3 4 11 4M8 13l-1-6 2 .5 4 7"/>',
  },
  set: {
    label: T`Einstellungen`, name: T`Einstellungen`, text: T`Fenster am PC, Stimme, Autostart und PIN`, optional: true,
    help: [T`Die Einstellungen gelten für HomePit am PC, egal auf welchem Gerät du sie änderst. PIN und QR-Code stehen am PC auf der Übersicht.`, T`Unter „Fenster am PC“ legst du Ansichten auf deine Monitore. HomePit merkt sich, wo sie liegen.`],
    src: () => '/setup',
    icon: '<path d="M3 6h9M18 6h3M3 12h3M12 12h9M3 18h11M20 18h1"/><circle cx="15" cy="6" r="2.6"/><circle cx="9" cy="12" r="2.6"/><circle cx="17" cy="18" r="2.6"/>',
  },
};
// The bar shows one group at a time, the overview shows them all. Without a label it is only on the overview.
const GROUPS = [
  { label: T`Flug`, name: T`Flug`, text: T`Was du unterwegs brauchst`, ids: ['cop', 'map', 'wx', 'real'],
    icon: '<path d="M21 4c-1-1-2.5-.5-3.5.5L14 8 5 5.5 3.5 7l7 4L7 14.5l-2.5-.5L3 15.5l3.5 2 2 3.5 1.5-1.5-.5-2.5L13 13.5l4 7 1.5-1.5L16 10l3.5-3.5C20.5 5.5 22 5 21 4z"/>' },
  { label: T`Bedienen`, name: T`Bedienen`, text: T`Tippen und schalten wie im Cockpit`, ids: ['pad', 'mcdu', 'ovh'],
    icon: '<path d="M9 12V5.500a1.700 1.700 0 0 1 3.400 0V11l5 1.200a2 2 0 0 1 1.500 2.300L18 20.500h-7.500L6 15.200c-1-1.500.8-2.900 2-1.700z"/><path d="M6.500 8.500a4.500 4.500 0 1 1 8.400 0"/>' },
  { label: T`Anzeigen`, name: T`Anzeigen`, text: T`Ablesen, was das Flugzeug gerade tut`, ids: ['all', 'pfd', 'nd', 'ewd', 'sd', 'isis', 'fcu'],
    icon: '<circle cx="12" cy="12" r="9"/><path d="M3.5 14.5l17-5M9 12h6"/>' },
  { label: T`Blick`, name: T`Blick nach draußen`, text: T`Was du auf den großen Monitoren siehst`, ids: ['win', 'cam', 'fx', 'track'],
    icon: '<path d="M3 18V8l5-3h8l5 3v10zM12 5v13M3 18h18"/>' },
  { label: T`Üben`, name: T`Üben`, text: T`Verstehen und besser werden`, ids: ['coach', 'fail', 'land'],
    icon: '<path d="M2 9.500L12 5l10 4.500L12 14zM6.500 11.500V16c3 2.500 8 2.500 11 0v-4.500M22 9.500V15"/>' },
  { label: T`Einrichten`, name: T`Einrichten`, text: T`Einmal einstellen, dann läuft es von selbst`, ids: ['start', 'desk', 'set'],
    icon: '<path d="M3 6h9M18 6h3M3 12h3M12 12h9M3 18h11M20 18h1"/><circle cx="15" cy="6" r="2.600"/><circle cx="9" cy="12" r="2.600"/><circle cx="17" cy="18" r="2.600"/>' },
];
const nameOf = (v) => (v.code ? `${v.name} (${v.code})` : v.name);
if (typeof module !== 'undefined') module.exports = { VIEWS, GROUPS, nameOf };
