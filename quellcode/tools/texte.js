// Collects every German text that the program shows into sprache/alle.txt, the keys for sprache/*.json, and lists what a language lacks.
// Usage: node tools/texte.js. Needs acorn and Playwright.
const fs = require('fs');
const path = require('path');
const acorn = require('acorn');
const walk = require('acorn-walk');
const { chromium } = require('playwright');
const root = path.join(__dirname, '..');
const read = (f) => fs.readFileSync(path.join(root, f), 'utf8');
const all = new Map(); // text: where it was found first
const add = (text, file) => { const k = text.trim(); if (/\p{L}{2}/u.test(k) && !all.has(k)) all.set(k, file); };

function script(code, file) {
  walk.simple(acorn.parse(code, { ecmaVersion: 'latest', allowReturnOutsideFunction: true }), {
    TaggedTemplateExpression(n) {
      if (n.tag.name !== 'T') return;
      if (n.quasi.expressions.length > 10) throw new Error(`${file}: more than ten places`);
      add(n.quasi.quasis.map((q, i) => (i ? `{${i - 1}}` : '') + q.value.cooked).join(''), file);
    },
  });
}

// The program's own texts. Those built from parts are written out here.
const FROM_GO = [
  // coach-ai.go
  'Die Einstellung konnte nicht gespeichert werden.', 'Der alte Schlüssel in claude-key.txt konnte nicht gelöscht werden.', 'Diesen Anbieter kenne ich nicht.', 'Trage zuerst deinen Schlüssel ein.',
  'Das sieht nicht nach einem Schlüssel aus. Er beginnt mit sk-ant-.', 'Im Schlüssel sind Zeichen, die dort nicht hingehören.', 'Diese Adresse verstehe ich nicht. Beispiel: 192.168.1.20:1234', 'Die KI hat zu lange gebraucht.',
  'Die Verbindung zur KI ist abgebrochen.', 'Unter {0} antwortet kein Ollama. Läuft es dort? Auf einem anderen Rechner muss es im Netzwerk freigegeben sein.', 'Unter {0} antwortet keine KI. Läuft sie dort, und ist sie im Netzwerk freigegeben?',
  '{0} ist nicht erreichbar. Ist der PC mit dem Internet verbunden?', 'Bei {0} ist kein Guthaben mehr da.', '{0} nimmt den Schlüssel nicht an.', '{0} lehnt den Zugriff ab.', 'Das Modell {0} gibt es bei {1} nicht.',
  'Das Limit bei {0} ist gerade erreicht.', 'Für das Modell {0} reicht der Speicher nicht. Nimm ein kleineres.', '{0} hat gerade ein Problem. Versuche es gleich noch einmal.', '{0} meldet einen Fehler ({1}). Vielleicht passt das Modell nicht zu Textfragen.',
  // coach.go
  'Wähle noch ein Modell.', 'Darauf habe ich ohne die KI keine Antwort. Frag mich zum Beispiel, warum er nicht sinkt, warum er so schnell ist oder was du als Nächstes tun sollst.',
  'Mehr als {0} Fragen in einer Stunde. Die KI macht zum Schutz vor Kosten kurz Pause.', 'Unterbrochen.', 'Die KI hat diese Frage nicht beantwortet.', 'Die Antwort wurde abgeschnitten.',
  'Die KI ist nicht erreichbar. Ist der PC mit dem Internet verbunden?', 'Der Schlüssel für die KI wird nicht angenommen. Trage ihn am PC neu ein.', 'Für die KI ist kein Guthaben mehr da.', 'Dieser Schlüssel darf die KI nicht benutzen.',
  'Das Limit für die KI ist gerade erreicht.', 'Die KI ist gerade überlastet. Versuche es gleich noch einmal.', 'Die KI meldet einen Fehler ({0}).',
  // flights.go
  '{0} ist gerade nicht erreichbar.', '{0} hat eine unlesbare Antwort geschickt.', '{0} lehnt den Zugang ab. Prüfe die Zugangsdaten unten auf der Seite.', 'Das Kontingent bei {0} ist aufgebraucht.', 'Es geht in etwa {0} Minuten weiter.',
  '{0} meldet einen Fehler ({1}).', 'Die Anmeldung bei OpenSky ist gerade gestört.', 'OpenSky lehnt die Zugangsdaten ab. Prüfe sie unten auf der Seite.', 'OpenSky verlangt ein kostenloses Konto. Wie du es einträgst, steht unten bei „Zugangsdaten“.',
  'Für heute brauchst du einen Schlüssel von AeroDataBox. Du kannst ihn unten auf der Seite eintragen.', 'Diesen Flughafen kenne ich nicht.', 'Dieser Zeitraum geht nicht.', 'OpenSky hat für diesen Tag keine Flüge von hier. Der letzte Tag kommt erst in der Nacht dazu.',
  'Dieser Flug hat keine Flugspur.', 'Das konnte ich nicht lesen.', 'Der Schlüssel darf nur eine Zeile lang sein.', 'Die Zugangsdaten konnten auf dem PC nicht gespeichert werden.', 'Das hat nicht geklappt.',
  // hub.go, desk.go, setup.go, start.go
  'Simulator nicht verbunden', 'Dieses Fenster gibt es nicht mehr.', 'Mehr als 16 Fenster gehen nicht.', 'Weder Edge noch Chrome gefunden.', 'Der Browser startet nicht: {0}', 'In diesem Ordner liegt kein FlyByWire A32NX.',
  'HomePit wird entfernt, aber im Simulator bleibt etwas zurück, zum Beispiel zusätzliche Fenster auf deinen Monitoren. Willst du auch das loswerden, behalte gleich die Einstellungen, installiere HomePit noch einmal und deinstalliere es bei beendetem Simulator.', 'Das ließ sich nicht speichern. Ist die Festplatte voll?', 'Gespeichert.', 'Du solltest jetzt „V one“ und „Rotate“ hören.', 'Diese Ansicht gibt es nicht.', 'Das Fenster geht auf. Zieh es dorthin, wo es liegen soll.', 'Das Fenster geht auf.', 'Gespeichert. Das Fenster geht neu auf.',
  'Die PIN braucht genau sechs Ziffern.', 'Neue PIN gespeichert. Angemeldete Geräte bleiben angemeldet.', 'Alle Geräte sind abgemeldet. Sie brauchen beim nächsten Öffnen wieder die PIN.', 'Unbekannte Einstellung.', 'Windows erlaubt das nicht: {0}',
  'Diesen Blick gibt es nicht.', 'Dieses Wetter lässt sich nicht merken.', 'Gemerkt.', 'Entfernt.',
  // lineup.go, report.go, update.go
  'Gib zuerst einen Namen ein.', 'Der Name ist zu lang.', 'Mehr als acht gespeicherte Einstellungen gehen nicht. Lösche zuerst eine.', 'Diese Einstellung gibt es nicht mehr.', 'Es gibt nichts mehr rückgängig zu machen.', 'Rückgängig gemacht.', 'Gelöscht.',
  'Die neue Version ließ sich nicht prüfen. Es wurde nichts installiert.', 'HomePit {0} ist da. Möchtest du jetzt aktualisieren?', 'Das geht nur am PC.', 'HomePit lädt die neue Version und startet dann neu. Deine Einstellungen bleiben.', 'Die neue Version ließ sich nicht laden. Versuche es später noch einmal.', 'Es gibt gerade keine neuere Version.',
  'Beende zuerst den Simulator. Dann aktualisiert HomePit sich in Ruhe.', 'Die neue Version wird schon geladen.', 'Das Fenster steht wieder in der Liste.',
  // bare.go
  'Geht mit deiner Version des A32NX nicht. Alles andere läuft', 'Wird umgestellt, sobald der Simulator beendet ist', 'Eingerichtet', 'Eingerichtet. Du kannst den Simulator starten.', 'Aus, das Flugzeug ist im Original',
  'die Änderung ließe sich nicht zurücknehmen', 'es fehlen Dateien des Flugzeugmodells', 'seine Kameras lassen sich nicht ergänzen',
  // main.go
  'Der A32NX ist jetzt erweitert. Du kannst den Simulator starten.', 'Der FlyByWire A32NX wurde nicht gefunden. Trag unten unter „Mehr Einstellungen“ seinen Ordner ein.',
  'Der Simulator läuft noch. Beende ihn, dann wird der A32NX von selbst erweitert. Starte den Simulator erst, wenn dieser Hinweis weg ist. Hängt er nach dem Beenden im Hintergrund, dauert das etwa zwei Minuten.',
  'Windows lässt HomePit den A32NX nicht ändern. Prüfe, ob sein Ordner schreibgeschützt ist oder der Ordnerschutz von Windows HomePit sperrt. HomePit versucht es jede Minute noch einmal.', 'Der A32NX konnte nicht erweitert werden. Ist die Festplatte voll, oder hält ein anderes Programm seine Dateien fest? HomePit versucht es jede Minute noch einmal.', 'Den Ordner des A32NX gibt es nicht mehr. Trag unten unter „Mehr Einstellungen“ den neuen ein, oder leere das Feld, dann sucht HomePit selbst.', 'Der Ordner des A32NX ist nicht lesbar: {0}', 'Die PIN stimmt nicht.', 'Zu viele falsche Versuche. Warte eine Minute.', 'Oberfläche', 'PIN-Seite',
  'Kein Ordner für die Einstellungen: {0}', 'entfernt, der A32NX ist wieder im Original', 'war nicht installiert', 'Der A32NX wurde nicht gefunden, es gibt nichts zu entfernen.',
  'Ein anderes Programm benutzt den Anschluss {0}, den HomePit braucht. Starte den PC neu. Hilft das nicht, beende das andere Programm.', 'HomePit {0} läuft noch und lässt sich nicht beenden. Beende es über das Symbol neben der Uhr.', 'Zugangsschlüssel: {0}',
  // monitors.go, as far as other pages show it
  '34 Zoll und zwei 24er', 'Drei gleiche', 'Mehr als zwölf Aufbauten gehen nicht.', 'Es gehen ein bis drei Monitore.', 'Beende zuerst den Simulator. Solange er läuft, überschreibt er diese Einstellungen.', 'Richte den Aufbau zuerst neu ein.',
  'Wähle für „{0}“ aus, welcher angeschlossene Monitor das ist.', 'Die Einstellungen des Simulators wurden nicht gefunden. Starte ihn einmal, beende ihn wieder und tippe dann noch einmal auf „Eintragen“.', 'Die Einstellungen des Simulators sehen anders aus als erwartet.',
  'Die Winkel stehen nicht in den Einstellungen des Simulators. Versuch es noch einmal.', 'Fertig, die Fenster sind angelegt.', 'Die Fenster sind wieder wie vorher.',
  // windows.go, the menu beside the clock
  'Das Programm ließ sich nicht starten.', 'Der Blick ist gerade ausgeschaltet', 'Dieser Teil von HomePit steuert, was deine Monitore zeigen, und zeichnet Fensterrahmen und Regen.', 'Jetzt starten',
  'HomePit läuft', 'HomePit öffnen', 'Einstellungen, Adresse und PIN', 'Gemerkte Fenster öffnen', 'Beenden',
  // wingman.go
  'Wingman AI antwortet nicht. Starte es zuerst am PC und drück dann noch einmal.', 'Wingman AI hat gerade kein Profil geladen. Öffne dort zuerst dein Profil.', 'Wingman AI nimmt die Verbindung nicht an. Es braucht dafür Version 2.0 oder neuer.',
  'Eingetragen, aber die Wingmen waren nicht lesbar: {0}', 'Eingetragen, aber kein Wingman ließ sich verbinden. Schalte HomePit bei deinem Wingman unter MCP selbst ein.', 'Verbunden mit {0} im Profil „{1}“. Sag zum Beispiel: Fahrwerk raus.',
  'Eingerichtet, zuletzt benutzt am {0} um {1} Uhr', 'Verbunden, zuletzt benutzt gerade eben', 'Verbunden, zuletzt benutzt um {0} Uhr',
  // installer.nsi, 0 is the version
  'HomePit {0} installieren', 'HomePit ist installiert', 'Dieses Programm bringt flyPad, Anzeigen und Schalter des FlyByWire A32NX in den Browser.',
  'Beende vorher den Simulator. HomePit hieß bis Version 0.35 „flyPad Remote“ und ersetzt es. PIN, Einstellungen und angemeldete Geräte bleiben erhalten.', 'Fragt später die Windows-Firewall, erlaube private Netzwerke.', 'HomePit jetzt starten', 'Verknüpfung auf dem Desktop anlegen',
  'Du findest HomePit als Symbol neben der Uhr, dort öffnest du auch die Einstellungen. Da stellst du auch ein, ob es mit Windows startet.', 'Die Datei UserCfg.opt ist schreibgeschützt. Entferne in ihren Eigenschaften den Haken bei „Schreibgeschützt“ und versuche es noch einmal.', 'Die Einstellungen sind gerade nicht lesbar. Starte HomePit neu.', 'Das MCDU kommt von SimBridge, und SimBridge läuft gerade nicht.', 'Starte es auf dem PC, zum Beispiel über den FlyByWire Installer. Diese Seite versucht es von selbst wieder.', 'Starte den Simulator erst, wenn HomePit läuft.',
  'Die Erweiterung ließ sich nicht aus dem A32NX entfernen. Läuft der Simulator noch? Dann tippe auf „Nein“, beende ihn und deinstalliere noch einmal. Siehst du ihn nicht mehr, starte den PC neu und deinstalliere dann. Trotzdem weitermachen?', 'Auch PIN, Einstellungen und gespeicherte Zugangsdaten löschen?',
];

(async () => {
  // Old pages that the bar no longer shows stay German.
  const old = /^(camera\.(js|html)|monitors\.js|preview\.(js|html))$/;
  const files = fs.readdirSync(path.join(root, 'web')).filter((f) => /\.(js|html)$/.test(f) && !old.test(f)).sort((a, b) => (b === 'index.html') - (a === 'index.html') || (b === 'views.js') - (a === 'views.js') || a.localeCompare(b));
  const browser = await chromium.launch();
  const page = await browser.newPage();
  for (const f of [...files.map((n) => `web/${n}`), 'setup.html', 'pin.html']) {
    const text = read(f);
    if (f.endsWith('.js')) { script(text, f); continue; }
    for (const m of text.matchAll(/\{\{say \$?\.Lang "([^"]+)"/g)) add(m[1], f);
    for (const m of text.matchAll(/<script>([\s\S]*?)<\/script>/g)) script(m[1], f);
    const bare = text.replace(/<script[\s\S]*?<\/script>/g, '').replace(/<[a-z][^>]*>/g, (t) => t.replace(/\{\{.*?\}\}/g, '')).replace(/\{\{.*?\}\}/g, '<wbr>');
    // The same walk as words() in sprache.js.
    const found = await page.evaluate((html) => {
      const d = new DOMParser().parseFromString(html, 'text/html'), out = [], put = (s) => out.push(s.trim().replace(/\s+/g, ' '));
      for (const e of [d.body, ...d.body.querySelectorAll('*')]) {
        for (const a of ['aria-label', 'placeholder', 'data-wait', 'data-ask']) if (e.hasAttribute(a)) put(e.getAttribute(a));
        if (e.tagName === 'STYLE' || e.parentElement?.closest('[data-whole]')) continue;
        if (e.tagName === 'P' && e.querySelector(':scope > a')) { e.dataset.whole = ''; put(e.innerHTML); continue; }
        for (const n of e.childNodes) if (n.nodeType === 3) put(n.data);
      }
      return [d.title, ...out];
    }, bare);
    for (const s of found) add(s, f);
  }
  await browser.close();
  for (const s of FROM_GO) add(s, 'program');
  const keys = [...all.keys()].filter((k) => !/^(HomePit|PIN|QR-Code|flyPad|\+|[A-Z/]{2,8}|g|A32NX|OpenSky|RapidAPI|Client-ID|Client-Secret|Version|http:\/\/localhost:|\/mcp|Cockpit-Anzeige)$/.test(k));
  fs.writeFileSync(path.join(root, 'sprache/alle.txt'), JSON.stringify(keys, null, 1));
  console.log(`${keys.length} texts, ${keys.join('').length} characters`);
  for (const f of fs.readdirSync(path.join(root, 'sprache')).filter((n) => n.endsWith('.json'))) {
    const words = JSON.parse(read(`sprache/${f}`));
    console.log(f, 'lacks', keys.filter((k) => !words[k]).length, 'and has no use for', Object.keys(words).filter((k) => !keys.includes(k)).length);
  }
  if (process.argv[2]) fs.writeFileSync(process.argv[2], JSON.stringify([...all], null, 1));
})();
