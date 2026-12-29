# HomePit (Testversion 0.46)

Das Schweizer Taschenmesser für dein Heimcockpit. HomePit hieß bis Version 0.35 „flyPad Remote“. PIN, Einstellungen, Autostart und Fenster bleiben beim Update erhalten. Die Ordner auf dem PC heißen deshalb weiter `FlyPadRemote` und `flyPad Remote`.

HomePit zeigt das originale flyPad und die Cockpit-Anzeigen des FlyByWire A32NX im Browser: auf Tablet, Handy, Laptop oder einem zweiten PC. Auf den Geräten wird nichts installiert.

Die Anzeigen sind mit der A32NX-Version 2020.15.0 (Stable für MSFS 2020) geprüft, bisher nur mit simulierten Flugzeugdaten.

## Installieren

1. Simulator beenden.
2. `homepit-setup-0.46.exe` auf dem Simulator-PC starten. Administratorrechte braucht es nicht.
   Das Programm ist nicht signiert, deshalb warnt Windows. „Weitere Informationen“ und „Trotzdem ausführen“ wählen.
   Eine ältere Version wird dabei beendet und ersetzt. PIN und angemeldete Geräte bleiben erhalten. Den alten entpackten Ordner kannst du löschen.
3. Fragt die Windows-Firewall, private Netzwerke erlauben.
4. Im Browser des PCs öffnet sich die Übersicht. „Auf Tablet oder Handy öffnen“ zeigt dort Adresse und PIN. Öffne die Adresse auf jedem Gerät im selben Netzwerk und gib einmal die PIN ein. Das Gerät merkt sich den Zugang. Der QR-Code geht auch.
5. Erst jetzt den Simulator starten und einen Flug mit dem A32NX laden. Läuft er noch, wartet HomePit mit dem Erweitern des A32NX, bis du ihn beendest, denn sonst kann er beim Laden abstürzen.
6. Vollbild: im Browser des Geräts „Zum Home-Bildschirm“ wählen. „✕“ blendet die Leiste aus, „☰“ holt sie zurück.

HomePit startet ab dann bei jeder Anmeldung an Windows und läuft im Hintergrund. Ein Klick auf das Symbol neben der Uhr öffnet das Menü in einem eigenen Fenster, ein Rechtsklick auch Einstellungen, PIN und „Beenden“. Das Menü sieht am PC genauso aus wie auf Tablet und Handy. Ganz oben steht die Adresse mit IP und Port, unter der andere Geräte es öffnen. Offene Seiten auf anderen Geräten verbinden sich nach einem Neustart des PCs von selbst wieder.

Tipp: Gib dem PC im Router eine feste IP-Adresse, dann bleibt die Adresse immer gleich.

## Die Übersicht

Das Haus in der Leiste öffnet die Übersicht. Von dort kommst du zu allem.

- „Ist alles bereit?“ zeigt mit Grün, Gelb und Rot, ob Simulator, Flugzeug, Monitore und Geräte bereit sind, und sagt dazu, was zu tun ist.
- „Auf Tablet oder Handy öffnen“ zeigt Adresse, PIN und QR-Code. Die PIN steht nur auf dem PC selbst.
- Ein Tipp auf den Stern einer Kachel macht sie zum Favoriten. Favoriten stehen ganz oben, jedes Gerät hat seine eigenen.
- Unter „Gespeicherte Einstellungen“ holst du alles, was du gespeichert hast, mit einem Tipp zurück.

## Sprache

HomePit nimmt die Sprache von Windows. Es gibt Deutsch, Englisch, Französisch, Spanisch, Portugiesisch, Italienisch, Russisch, Chinesisch und Japanisch, sonst erscheint Englisch. Ändern kannst du sie im Menü. Der Copilot und der Fluglehrer sprechen Deutsch und Englisch.

## Fenster auf dem PC

Auf der Einstellungsseite fügst du Fenster hinzu, zum Beispiel das Deckenpanel. Jedes geht ohne Tabs und Adresszeile auf, in Edge oder Chrome. Zieh es auf den gewünschten Monitor. Platz, Größe, Vollbild (F11) und Ansicht merkt sich das Programm und öffnet das Fenster beim nächsten Start wieder dort. Ein geschlossenes Fenster kommt beim nächsten Start wieder, bis du es auf der Einstellungsseite entfernst.

Verschiebt Windows Fenster von selbst, weil ein Monitor aus ist, zählt das nicht als neuer Platz.

## Einstellungen

Mit Windows starten, Verknüpfung auf dem Desktop, Fenster beim Start öffnen, PIN ändern und alle Geräte abmelden. Selten Gebrauchtes wie der Ordner des A32NX steht unter „Mehr Einstellungen“.

Lädt ein Gerät die Seite immer wieder neu, hilft „Problem melden“ auf der Einstellungsseite.

Meldungen des Programms stehen in `%APPDATA%\FlyPadRemote\protokoll.txt`.

## Problem melden

Klemmt etwas, erstellt „Problem melden“ auf der Einstellungsseite eine Textdatei mit Versionen, Zustand und den letzten Meldungen. PIN, Schlüssel, Namen und Adressen sind entfernt. Du siehst den ganzen Text, bevor du ihn speicherst. Verschickt wird nichts von selbst.

## Neue Versionen

HomePit sieht kurz nach dem Start und dann einmal am Tag bei GitHub nach, ob es eine neue Version gibt, und fragt dann: „Möchtest du jetzt aktualisieren?“ Bei Ja lädt HomePit sie, spielt sie ein und startet neu. Bei Nein fragt es beim nächsten Start wieder. Den Hinweis findest du bis dahin auf der Übersicht am PC, in den Einstellungen und im Menü des Symbols neben der Uhr. Nichts passiert ohne dein Ja, und nie, während der Simulator läuft. Die Frage kommt dann erst, wenn er beendet ist. Angenommen wird nur der Installer aus github.com/clatronic/homepit, dessen Prüfsumme zu der Angabe von GitHub passt. GitHub erfährt dabei wie bei jedem Seitenaufruf die Adresse deines Anschlusses, HomePit schickt sonst nichts mit. Willst du das nicht, schalte „Nach neuen Versionen sehen“ unter „Mehr Einstellungen“ aus. Version 0.40 und ältere sehen noch nicht nach, von dort lädst du die neue einmal selbst.

## Anzeigen

PFD, ND, E/WD, SD, ISIS und FCU laufen mit dem Original-Code aus deinem A32NX und zeigen, was im Cockpit eingestellt ist: ND-Modus und Reichweite, ECAM-Seite, Strom an oder aus. Sie zeigen nur an und ändern nichts am Flugzeug. „Captain“ und „Copilot“ wechselt bei PFD und ND die Seite, „Alle vier“ zeigt PFD, ND, E/WD und SD zusammen.

Das MCDU kommt von SimBridge und ist bedienbar. SimBridge muss dafür auf dem PC laufen.

Die Leiste hat neben der Übersicht sechs Bereiche: Flug (Copilot, Karte, Wetter, Echte Flüge), Bedienen (flyPad, Bordcomputer MCDU, Deckenpanel Overhead), Anzeigen (Alle vier, Fluglage PFD, Navigation ND, Triebwerke E/WD, Systeme SD, Reserve ISIS, Autopilot FCU), Blick (Ansicht, Effekte, Headtracking), Üben (Fluglehrer, Ausfälle, Landung) und Einrichten (Gespeichert, Monitore, Einstellungen). Beim ersten Tipp zeigt dir die Übersicht, was in einem Bereich steckt. Danach öffnet er wieder die Ansicht, die du dort zuletzt hattest.

Verdeckte Ansichten machen Pause, damit der Simulator weniger zu tun hat. Nur flyPad, Copilot und Fluglehrer laufen im Hintergrund weiter.

Solange der Simulator verbunden ist, bleibt das Display von Tablet und Handy an. Dafür muss die Seite einmal angetippt werden. Auf echten Geräten ist das noch nicht geprüft.

Die Zeile ganz oben zeigt in jeder Ansicht Störungen: rote und gelbe Meldungen aus dem E/WD und im Flug ein stehendes Triebwerk. Antippen öffnet das E/WD. „Keine Daten vom Simulator“ heißt, dass gerade nichts überwacht wird.

Feste Ansicht für ein Gerät: Die Adresse merkt sich die Auswahl, zum Beispiel `#pfd`, `#nd-fo` oder `#all-pur` (ohne Leiste).

## Deckenpanel (Overhead)

Das Deckenpanel ist dem Cockpit des A32NX nachgebaut und bedienbar. Ist es zu klein für den Finger, vergrößert der erste Tipp die Stelle. Danach bedienst du die Taste. Zoomen geht auch mit zwei Fingern oder mit + und −. Tasten mit Schutzkappe brauchen zwei Tipps, der erste öffnet die Kappe. TEST-Tasten wirken, solange du sie hältst.

Außenlichter, Scheibenwischer, Kraftstoffpumpen und Dome-Licht sind noch nicht im echten Simulator geprüft. Achte dort besonders darauf, ob Taste und Cockpit übereinstimmen.

## Blick

Unter „Blick“, „Ansicht“ bestimmst du, was deine Monitore am PC zeigen. Die Seite sieht am Tablet genauso aus wie am PC. Dort öffnet Strg+Alt+E das Menü mit dieser Seite, auch über dem Simulator.

- Oben wählst du mit einem Tipp, was die Monitore zeigen: das Cockpit, nur die Landschaft oder die Landschaft mit Fensterrahmen.
- Darunter wählst du deinen Platz: Captain, Mitte oder Copilot. Er gilt für alle Monitore.
- „Aus einem Kabinenfenster schauen“ hat sechs Plätze. Der A32NX hat keine Kabine, deshalb gibt es dort keinen Fensterrahmen.
- „Monitore“ steht unter „Einrichten“: Der Assistent fragt, welche Monitore wo stehen, und trägt Winkel und Zoom für den Simulator ein. Für Beamer gibt es vier Aufbauten mit Testbild, mit echten Beamern ist das noch ungeprüft. Eine gewölbte Leinwand oder überlappende Bilder brauchen ein zusätzliches Programm.
- „Effekte“: Rahmen, Regen, Wischer, Eis und mehr einzeln einstellen, auch für jeden Monitor getrennt.
- Das Fragezeichen oben rechts erklärt jede Seite. Dort findest du auch alle Tasten am PC und was zu tun ist, wenn etwas nicht passt.

Nach jedem neuen Flug tippst du den Blick einmal wieder an, oder du überlässt das den gespeicherten Einstellungen.

HomePit ergänzt dafür 27 Kameras in der `cameras.cfg` des A32NX und trägt für die Monitore Renderfenster in die `UserCfg.opt` des Simulators ein. Von der `UserCfg.opt` kommt vorher eine Kopie nach `%APPDATA%\FlyPadRemote\sicherung`. Beim Deinstallieren kommt die `cameras.cfg` in den Originalzustand, und die Renderfenster kommen wieder weg. Solange mehrere Monitore ein Bild zeigen, steht der Cockpit-Zoom des Simulators auf 50 %, danach wieder auf deinem Wert.

Die Rahmen berechnet das Programm auf deinem PC aus dem Flugzeug, das du installiert hast. Beim ersten Laden eines Flugzeugs dauert das ein bis zwei Minuten. Mit dem A32NX von FlyByWire und drei Monitoren sind Rahmen, Regen, Scheibenwischer, Eis, Nacht und „Menüs freihalten“ im echten Simulator geprüft. Kopfbewegung, andere Flugzeuge und mehr als drei Monitore sind dort noch ungeprüft.

Bei „Effekte“, „Kopfbewegung“ kann auch die Kamera eines Laptops im selben WLAN deinen Kopf verfolgen. Öffne HomePit dafür auf dem Laptop und lade dort das kleine Programm herunter.

Steht „Der Blick ist gerade ausgeschaltet“ auf der Seite, tippe auf „Jetzt starten“. Ob dieser Teil mit HomePit startet, stellst du in den Einstellungen unter „Mehr Einstellungen“ mit „Fensterrahmen mitstarten“ ein. Er heißt als Programm Cockpitfenster und steht unter GPL-3.0, der Quellcode liegt in „quellcode-0.46.zip“ im Ordner „quellcode/cockpitfenster“. Die Gesichtserkennung YuNet hat ihre eigene Lizenz, sie liegt als „LICENSE-YuNet.txt“ neben dem Programm.

## Headtracking

Unter „Blick“, „Headtracking“: Dreh den Kopf, und der Blick im Cockpit vom Simulator dreht sich mit. Ein Handy mit der App oder eine Webcam sieht deinen Kopf. Schalte es am besten ein, bevor du den Simulator startest. Es ist für eine Person gedacht und wirkt nur im „Cockpit“, in der Landschaft macht es Pause.

- „Mitte setzen“ (Strg+Alt+M) macht deinen Blick geradeaus zum Blick nach vorn.
- Strg+Alt+H schaltet Headtracking ein und aus, Strg+Alt+Bild auf und Bild ab ändern die Sitzhöhe.
- Beim ersten Mal tippst du auf „opentrack holen“. HomePit lädt dann eine kleine Datei des freien Programms opentrack von dessen Seite auf GitHub und prüft sie. Sie liegt mit ihrer Lizenz in `%APPDATA%\FlyPadRemote\trackir`. HomePit gehört weder zu opentrack noch zum Hersteller von TrackIR.

## Blick vom Pilotensitz

Beim Blick nach draußen steht die Kamera genau auf dem Platz, den du gewählt hast: Captain, Mitte oder Copilot. Das Flugzeug ist nicht im Bild. In allen anderen Ansichten siehst du es wie gewohnt. Das ist von Anfang an eingeschaltet. Du findest es in den Einstellungen unter „Mehr Einstellungen“ als „Blick vom Pilotensitz“, dort steht auch, ob es eingerichtet ist.

Umstellen geht nur bei beendetem Simulator. Läuft er noch, holt HomePit das nach, sobald er beendet ist. Ist der Blick ausgeschaltet, steht die Kamera vor der Flugzeugnase.

Der Simulator kann das Flugzeug von sich aus nicht ausblenden. HomePit ändert dafür die Dateien `A320_NEO*.gltf` und `A320_NEO*.xml` im Ordner `model` des A32NX. Vorher kommt eine Kopie nach `%APPDATA%\FlyPadRemote\modell-original`. Geht eine Datei nicht, bleiben alle, wie sie waren. Ausschalten und Deinstallieren stellen die Originale wieder her. Beim nächsten Start rechnet HomePit die Rahmen aus dem Flugzeug einmal neu, das dauert ein bis zwei Minuten.

Der Platz des Captains ist im echten Simulator mit drei Monitoren geprüft, Mitte und Copilot noch nicht.

## Gespeicherte Einstellungen

Stell einmal alles so ein, wie du es magst: Blick und Platz, Effekte auf den Scheiben, Wetter, Fenster am PC und die Seiten auf Tablets und Handys. Dann gehst du auf „Einrichten“, „Gespeichert“, gibst einen Namen ein und tippst auf „Speichern“. Ab da stellt ein Tipp alles wieder her. Bis zu acht passen hinein, zum Beispiel „Abends allein“ und „Mit Copilot“. „Rückgängig“ nimmt den letzten Schritt zurück. Wo deine Monitore stehen, wird dabei nicht gespeichert.

- „Bei jedem neuen Flug automatisch anwenden“: Blick und Wetter kommen, sobald du nach „Bereit zum Fliegen“ im Cockpit sitzt. Ein laufender Flug ändert sich nie von selbst.
- Das gespeicherte Wetter ersetzt dann das Wetter von der Weltkarte. Jeder Teil lässt sich einzeln ausschalten.
- Der Wind richtet sich nach der Bahn im FMS. Steht dort noch keine, nimmt er die Flugzeugnase. Tippe dann später noch einmal.
- Monitore: Fehlen die eingerichteten Fenster in den Einstellungen des Simulators, trägt der Knopf sie wieder ein. Das geht nur, solange der Simulator nicht läuft.
- Fenster am PC: Der Knopf öffnet gespeicherte Fenster von HomePit, die gerade zu sind.

Das ist bisher nur mit einem nachgestellten Simulator geprüft.

## Karte

Die Live-Karte zeigt das Flugzeug und die restliche Route aus dem FMS. Sie liest nur und ändert nichts am Flugplan. Ist im flyPad die Flugplan-Synchronisierung auf „Save“ gestellt, fragt sie den Plan nicht ab, sondern übernimmt nur, was das FMS von sich aus meldet. Eine Internetverbindung braucht sie nicht.

Dazu kommen rund 13.600 Flughäfen und 11.000 Funkfeuer (VOR violett, NDB rosa). Je näher du heranzoomst, desto mehr erscheint: erst große Flughäfen, dann kleine, dann Name, Höhe, Pistenlänge und die wichtigsten Frequenzen. Tippst du einen Flughafen an, siehst du alle Pisten und Frequenzen.

„Rollkarte zeigen“ oder weiteres Heranzoomen blendet Rollwege mit ihren Buchstaben und die Parkpositionen ein. Diese Daten kommen aus deinem Simulator, passen also zu deinen installierten Flughäfen. Der Simulator muss dafür laufen. In der Rollkarte zeigt die Karte keine Küsten und Seen, weil deren Linien dafür zu ungenau sind.

Frequenzen und Funkfeuer stammen von OurAirports und können vom Simulator abweichen. Die Rollkarten sind bisher nur mit einem nachgestellten Simulator geprüft.

## Flüge

Unter „Flug“, „Echte Flüge“ suchst du echte A320-Flüge an einem Flughafen, siehst die geflogene Strecke und öffnest den Flug fertig ausgefüllt in SimBrief. Danach holst du die Route mit „INIT REQUEST“ ins MCDU.

Der PC braucht dafür Internet. Vergangene Tage kommen von OpenSky, dafür brauchst du dort ein kostenloses Konto. Für Flüge von heute brauchst du einen kostenlosen Schlüssel von AeroDataBox. Zugangsdaten speichert das Programm auf dem PC. Trag sie am besten direkt am PC ein, denn im Heimnetz werden sie unverschlüsselt übertragen.

OpenSky, AeroDataBox, der SimBrief-Link und das Stellen der Simulator-Uhr sind bisher nur mit nachgestellten Antworten geprüft.

## Copilot

Der Copilot verfolgt den Flug, sagt den nächsten Schritt an, erklärt ihn und liest die Checklisten vor. Er liest nur mit und betätigt nichts.

Öffne seine Ansicht einmal und tippe einmal hinein, erst dann darf der Browser sprechen. Danach spricht er auch, wenn eine andere Ansicht vorn ist.

## Stimme des Copiloten

Der Copilot spricht jetzt mit einer eigenen, aufgenommenen Stimme statt mit der Stimme des Geräts. Sie klingt auf jedem Gerät gleich und braucht kein Internet. Aufgenommen sind alle Ansagen wie „V one“ und „Rotate“, die Checklisten und die festen Erklärungen, auf Englisch und Deutsch. Englische Zahlen setzt der Copilot aus einzelnen Aufnahmen zusammen. Sätze, zu denen eine Aufnahme fehlt, spricht weiter die Stimme des Geräts.

**Klang.** Auf der Copilot-Seite schaltet der Knopf „Klang: klar“ auf „Klang: wie im Headset“ um. Dieselbe Einstellung steht auf der Einstellungsseite unter „Stimme und Sprachbefehle“. Sie gilt auch für die Ansagen vom PC.

Stimme: künstlich entworfen und erzeugt mit Qwen3-TTS (Apache 2.0). Sie gehört keiner echten Person. Die Ansagen vom PC kommen aus derselben Stimme.

Geprüft ist sie nur im Browser mit einem nachgestellten Flug. Die Aufnahmen hat eine Spracherkennung geprüft, einzelne deutsche Sätze können einen starken Akzent haben.

## Wingman AI und Ansagen vom PC

**Wingman AI bedient den A320.** HomePit bringt eine eigene Schnittstelle mit (MCP, Adresse `http://localhost:8390/mcp`). Wingman AI ab Version 2.0 kann sie benutzen. Einrichten:

1. HomePit und Wingman AI starten, in Wingman AI das Profil für den Flugsimulator öffnen.
2. Auf der Einstellungsseite von HomePit unter „Stimme und Sprachbefehle“ bei Wingman AI auf „Verbinden“ klicken. Das trägt HomePit in Wingman AI ein und schaltet es bei allen Wingmen dieses Profils ein.
3. Losfliegen und sprechen, zum Beispiel:
   - „Gear down“, „Klappen zwei“, „Landelichter an“, „Autobrake medium“
   - „Heading 270“, „Steig auf 5000 Fuß“, „QNH 1018“, „Squawk 2000“
   - „Autopilot 1 an“, „Zeig mir die Hydraulikseite“, „APU starten“
   - „Wie hoch sind wir?“, „Welche Warnungen stehen an?“, „Prüf mal das Cockpit“

Geht der Knopf nicht, legst du in Wingman AI selbst einen MCP-Server an: Typ HTTP, Adresse wie oben, und schaltest ihn bei deinem Wingman ein.

Wingman AI meldet nur Erfolg, wenn das Flugzeug den Schalter wirklich übernommen hat. Es fragt nach, bevor es etwas Heikles tut: Triebwerk abstellen, Klappen oder Fahrwerk über der erlaubten Geschwindigkeit, Batterien, Generatoren, Pumpen oder Packs im Flug ausschalten, Parkbremse beim Rollen. Fahrwerk einfahren am Boden geht nie. Schubhebel, Sidestick und Feuergriffe sind absichtlich nicht dabei.

Die Schnittstelle nimmt nur Programme auf diesem PC an. Webseiten und andere Geräte im Netzwerk werden abgewiesen.

**Ansagen im Flug.** „Thrust set“, „One hundred“, „V one“, „Rotate“, „Positive climb“, „One thousand to go“, „Spoilers“, „Reverse green“, „Decel“ und „Seventy knots“ spricht HomePit jetzt selbst über den PC. Dafür muss keine Seite offen sein. „V one“ und „Rotate“ brauchen V1 und VR auf der PERF-Seite im MCDU. Mit „Abspielen“ hörst du eine Probe. Der Copilot im Browser lässt diese Ansagen dann weg, damit nichts doppelt kommt. Schaltest du sie am PC aus, sagt er sie wieder selbst.

Geprüft ist das mit dem Original-Client von Wingman AI und einem nachgestellten Simulator, noch nicht im echten Flug.


## Fluglehrer

Der Fluglehrer beantwortet Fragen zum Flug, gesprochen oder getippt, zum Beispiel „Warum sinkt er nicht?“. Er liest nur mit und betätigt nichts.

Ohne KI antwortet er sofort und kostenlos nach festen Regeln aus den Flugdaten. Für freie Fragen wählst du eine KI, am PC: Klick auf das Symbol von HomePit neben der Uhr, dann „Üben“, „Fluglehrer“, „Einstellungen“.

- Ollama: läuft auf diesem PC oder einem anderen Rechner im Netzwerk. Adresse eintragen, „Verbinden“, Modell wählen. Auf einem anderen Rechner muss Ollama für das Netzwerk freigegeben sein.
- Eigene KI: jeder Dienst mit der Schnittstelle von OpenAI, zum Beispiel LM Studio, mit frei wählbarer Adresse.
- Claude, OpenAI, Gemini, Mistral, OpenRouter: mit eigenem Schlüssel. Die Nutzung kann beim Anbieter Geld kosten.

Deine Frage und die Flugdaten gehen an die KI, die du wählst. Schlüssel bleiben auf dem PC. „Ohne KI“ schaltet sie ab, dort löschst du auch alle Schlüssel.

Zuhören darf der Browser nur am PC. Handy und Tablet können das Mikrofon des PCs mitbenutzen, das schaltest du in den Einstellungen des Fluglehrers ein.

## Landung auswerten

Unter „Üben“, „Landung“ steht nach jeder Landung, wie sie war. Du musst nichts einschalten: HomePit schreibt ab 3.000 Fuß über dem Boden mit, auch wenn keine Seite offen ist. Die Auswertung erscheint, sobald du auf 40 Knoten ausgerollt bist.

- Aufsetzen in Fuß pro Minute und g, Hüpfer, Aufsetzpunkt und Abstand zur Mittellinie.
- Bis zu vier Hinweise vom Fluglehrer, ganz ohne KI. Auf der Seite „Fluglehrer“ kannst du auch fragen: „Wie war meine Landung?“
- Kurven für Höhe, Abfangen, Mittellinie und Tempo. Fahr mit dem Finger darüber, dann siehst du die Werte.
- Die letzten 100 Landungen bleiben gespeichert, nur auf deinem PC (Ordner „landings“ bei den Einstellungen).
- „Hart“ heißt ab 540 Fuß pro Minute oder 2,6 g. Ab da schreibt der echte Airbus einen Bericht für die Wartung. Die anderen Stufen sind eine eigene Einteilung.
- Nach dem Update den Simulator einmal neu starten, falls er läuft.

Die Auswertung ist bisher nur mit nachgestellten Landungen geprüft.

## Wetter

Unter „Flug“, „Wetter“ stehen zehn Wetterlagen, jede in den Stärken leicht, normal und kräftig. Tippe eine an, prüfe unten die Zahlen und tippe auf „Wetter anwenden“. Die Windrichtung bezieht sich auf die Start- oder Landebahn aus dem MCDU, ohne Flugplan auf die Flugzeugnase.

- Im Flug ändert sich der Wind über eine Minute, damit das Flugzeug ruhig bleibt. Wolken und Regen wechseln sofort.
- Der Luftdruck bleibt, wie er ist. Der Höhenmesser stimmt also weiter.
- „Live-Wetter“ schaltet das echte Wetter des Simulators wieder ein.
- Gespeicherte Wettervorlagen im Simulator werden nicht verändert.
- Nach dem Update den Simulator einmal neu starten.

Oben auf der Seite stellst du die Uhrzeit im Simulator: Morgen, Mittag, Abend, Dämmerung oder Nacht mit einem Tipp, stundenweise oder genau. Es gilt die Ortszeit am Flugzeug, das Datum bleibt. „Echte Uhrzeit“ stellt die Uhr auf jetzt.

Regen, Schnee, Wind und Temperatur sind im echten Simulator geprüft, Nebel und die Uhrzeit noch nicht.

## Ausfälle

Unter „Ausfälle“ löst du Störungen selbst aus: sofort, nach einer Zeit, überraschend oder beim Durchfliegen einer Geschwindigkeit oder Höhe. Dazu gibt es fertige Übungen, zum Beispiel den Triebwerksausfall kurz nach V1. Dafür muss V1 im MCDU eingetragen sein. „Alles beheben“ setzt alles zurück. Die Liste ist dieselbe wie im flyPad des Cockpits.

Vogelschlag gibt es als Szenario für Triebwerk 1, Triebwerk 2 oder beide und als drei Übungen: nach dem Abheben, wie am Hudson und im Anflug. Erst knallt es, kurz danach fällt das Triebwerk aus. Bei einem einzelnen Triebwerk können später Feuer oder ein Hydraulikleck folgen. Der Knall kommt aus dem Browser, nicht aus dem Simulator, und nur wenn die Seite vorher einmal angetippt wurde. Sichtbare Vögel und Rütteln gibt es nicht.

Beim Triebwerksausfall nutzt HomePit den Ausfall des Simulators. Der ENG MASTER bleibt dabei auf ON, das geht deshalb auch mit echten Schaltern im eigenen Cockpit. Mit „Neu starten“ ist der Ausfall behoben und HomePit startet das Triebwerk. Halten echte Schalter ihre Stellung, steht auf der Seite, was du selbst schalten musst. Triebwerk 1 ist im echten Simulator geprüft, Triebwerk 2 und der Neustart noch nicht.

## Was am Flugzeug geändert wird

Das Programm hängt je einen kleinen Abschnitt an `ExtrasHost/index.js`, `EFB/efb.js` und `cameras.cfg` des A32NX an und passt die Dateigrößen in `layout.json` an. Nur wenn du Monitore einrichtest, ändert es auch die `UserCfg.opt` des Simulators. Richtest du den Blick nach draußen für ein anderes Flugzeug ein, legt HomePit dafür das Paket `zz-cockpitfenster-aussensicht` in den Community-Ordner.
Nach einem Update des A32NX fügt das laufende Programm die Abschnitte nach ein bis zwei Minuten von selbst wieder ein. Warte so lange mit dem Start des Simulators.
Entfernen: in den Windows-Einstellungen unter „Installierte Apps“. Beende vorher den Simulator. Danach sind alle Dateien des A32NX wieder im Original, und das Paket für andere Flugzeuge ist weg.

## Noch nicht auf dem Tablet

- Das Geländebild auf dem ND (TERR ON ND). Der Simulator zeichnet es selbst, der Browser bekommt es nicht.
- Was eine Anzeige nur intern mitzählt, kann beim Öffnen kurz abweichen: die Stoppuhr auf dem ND, der Selbsttest und die automatisch gewählte ECAM-Seite.
- Der Kartenhintergrund auf der Pushback-Seite. Die Seite öffnet sich, zeichnet aber keine Karte.
- Navigraph braucht auf dem Tablet eine eigene Anmeldung.

Seiten und Checklisten-Haken sind auf Tablet und Cockpit getrennt. Einstellungen und Flugzeugwerte sind gemeinsam.

## Sicherheit

Nur wer PIN oder QR-Code hat, bekommt Zugang. Damit kann man alles bedienen: Schalter, Ausfälle, Wetter, Monitore am PC, die KI des Fluglehrers und die meisten Einstellungen. PIN ändern, Geräte abmelden, den Ordner des Flugzeugs wählen und die KI einrichten geht nur am PC selbst. Gib beides nicht weiter. In den Einstellungen meldet „Alle abmelden“ alle Geräte wieder ab. Ändere dann auch die PIN, sonst kommt ein Gast mit der alten wieder hinein. Nach fünf falschen PINs ist die Eingabe eine Minute gesperrt. Die Ports 80 und 8390 nicht ins Internet freigeben.

Die Beschriftung des Overheads (`quellcode/web/overhead-*.svg`) ist aus dem Cockpit des FlyByWire A32NX nachgezeichnet: CC BY-NC 4.0, github.com/flybywiresim/aircraft. Nicht kommerziell nutzen.

Die Bilder `web/view-*.webp` sind aus dem Cockpit des FlyByWire A32NX gerechnet: CC BY-NC 4.0, github.com/flybywiresim/aircraft. Nicht kommerziell nutzen.

Kartendaten: Natural Earth (gemeinfrei). Flughäfen, Frequenzen und Funkfeuer: OurAirports (gemeinfrei). Die Abfrage der Rollkarten ist selbst geschrieben, Vorbild waren node-simconnect (LGPL-3.0) und Little Navmap/atools (GPL-3.0). Flugzeugtypen: Datenbank von Mictronics. Lizenz des Programms: GPL-3.0. Kein offizielles Produkt von FlyByWire Simulations. Der Quellcode liegt als `quellcode-0.46.zip` neben der Installationsdatei. Das Symbol neben der Uhr nutzt fyne.io/systray (Apache-2.0). Damit das Display anbleibt, nutzt HomePit NoSleep.js, Copyright (c) Rich Tibbett (MIT-Lizenz).

Das Vorschaubild der Landschaft stammt aus dem Simulator: Microsoft Flight Simulator © Microsoft Corporation. HomePit ist nach Microsofts „Game Content Usage Rules“ entstanden und wird von Microsoft weder unterstützt noch ist es mit Microsoft verbunden.

Alle Angaben zu fremden Inhalten und die Lizenzen der Bibliotheken in den beiden Programmen stehen in `LIZENZEN-DRITTER.txt`.
