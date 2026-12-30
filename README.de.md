<p align="center"><img src="bilder/titel-de.jpg" alt="HomePit, das Schweizer Taschenmesser für dein Heimcockpit"></p>

# HomePit

**Das Schweizer Taschenmesser für dein Heimcockpit.** Mach deine Monitore zu Cockpitfenstern und bediene das Flugzeug vom Tablet. Kostenlos, für den Microsoft Flight Simulator 2020 und den A32NX von FlyByWire.

[English](README.md) · **Deutsch** · [Herunterladen](https://github.com/clatronic/homepit/releases/latest/download/homepit-setup.exe) · [Problem melden](../../issues)

HomePit macht zwei Dinge:

- **Es passt den Simulator an deine Monitore an.** Du sagst, wie groß sie sind und wo sie stehen. HomePit rechnet Winkel und Zoom aus, und jeder Monitor wird zu einem Fenster deines Cockpits.
- **Es bringt das Cockpit auf Tablet, Handy oder einen zweiten PC.** Sie öffnen HomePit im Browser, dort wird nichts installiert.

**Der Rundgang als Video:** alle Funktionen in knapp fünf Minuten, ohne Ton.

https://github.com/user-attachments/assets/a040e0ed-fe59-49ab-b4de-41398dba8581

> **Privates Projekt.** HomePit ist ein Hobbyprojekt in der Freizeit, keine Firma steckt dahinter und es wird nichts verkauft. Es gibt keinen Anspruch auf Hilfe oder Updates, und du nutzt es auf eigene Gefahr.

> **Testversion, hilf mit.** Noch nicht alles ist im echten Simulator getestet. Probier HomePit gern aus und [schreib mir](../../issues), was klappt und was nicht.

## Deine Monitore werden zu Cockpitfenstern

<img src="bilder/umschalten-de.gif" alt="Animation: Drei Monitore mit 27, 34 und 24 Zoll wechseln zwischen Cockpit, Landschaft und Landschaft mit Fensterrahmen" width="820">

<sub>Drei Monitore in drei verschiedenen Größen, Bilder aus dem echten Simulator.</sub>

Der Simulator weiß nicht, wie deine Monitore stehen. Deshalb passen die Bilder oft nicht zusammen. HomePit stellt das für deinen Aufbau ein:

- **Verschiedene Größen:** Deine Monitore müssen nicht gleich sein. Jeder darf eine eigene Größe und Auflösung haben, wie die drei auf dem Bild oben.
- **Richtige Winkel:** Aus Größe, Abstand und Lücke rechnet HomePit aus, wie weit die Seiten zu dir gedreht stehen und was sie zeigen müssen.
- **Dein Bild:** nur die Landschaft für ein Cockpit mit echten Fensterrahmen, die Landschaft mit den Rahmen deines Flugzeugs oder das ganze Cockpit mit Instrumenten.
- **Dein Platz:** Captain, Mitte oder Copilot.
- **Jeder Monitor einzeln:** Rahmen, Regen, Scheibenwischer und Eis lassen sich getrennt einstellen.
- **Noch nichts gekauft?** Der Planer rechnet aus, wie viele Monitore in deinen Raum passen und wie groß sie sein sollten. Auch für Beamer gibt es einen Assistenten.

### So richtest du sie ein

<img src="bilder/monitore-de.gif" alt="Animation: Monitore zuordnen, messen, Werte eintragen" width="820">

1. Beende den Simulator. Öffne „Einrichten“, dann „Monitore“. Das Menü öffnet am PC auch Strg+Alt+E.
2. Tippe auf „Monitore einrichten“. Sag dem Assistenten, welcher Monitor wo steht, und trag die gemessenen Werte ein. Ein Bild zeigt dir, was du messen musst.
3. Starte den Simulator und wähle unter „Blick“, was die Monitore zeigen und auf welchem Platz du sitzt.

Beim ersten Mal berechnet HomePit die Fensterrahmen aus deinem installierten Flugzeug. Das dauert ein bis zwei Minuten. Gefällt dir etwas nicht, holt „Einrichtung rückgängig machen“ deine alten Einstellungen zurück.

### Den Blick wählen

Ein Tipp stellt alle Monitore um, vom PC oder vom Tablet aus. Fensterrahmen, Regentropfen, Scheibenwischer und Eis schaltest du einzeln.

<img src="bilder/blick-de.gif" alt="Animation: Ansicht, Platz und Effekte wählen" width="820">

So sieht Regen mit Scheibenwischer auf dem Monitor aus:

<img src="bilder/regen-de.gif" alt="Animation: Regentropfen auf der Scheibe, der Scheibenwischer läuft" width="720">

<sub>Aus dem echten Simulator, aufgehellt.</sub>

### Mit dem Kopf umsehen

Neu ist **Headtracking**: Dreh den Kopf, und der Blick im Cockpit vom Simulator dreht sich mit. Es ist für eine Person gedacht und wirkt in der Ansicht „Cockpit“, in der Landschaft macht es Pause.

- **Webcam:** Eine normale Webcam am Simulator-PC sieht deinen Kopf. Im echten Simulator ist das noch nicht geprüft, [schreib mir](../../issues) also gern, wie es bei dir läuft.
- **Handy-App:** Die App gibt es noch nicht zum Laden. Wenn genug Leute sie wollen, veröffentliche ich sie. Du hättest sie gern? [Schreib es mir hier](https://github.com/clatronic/homepit/issues/1). Bis dahin geht Headtracking mit der Webcam.

<img src="bilder/kopfblick-de.gif" alt="Animation: Der Kopf dreht sich ein Stück, der Blick im Cockpit dreht sich weiter mit" width="660">

<sub>Das Bild im Monitor kommt aus dem echten Simulator, der Kopf ist gezeichnet und die Bewegung vorgegeben.</sub>

Ein Monitor genügt. Der Blick dreht sich weiter als dein Kopf, so behältst du den Monitor im Auge.

Schalte es unter „Blick“, „Headtracking“ ein, am besten vor dem Start des Simulators. Beim ersten Mal tippst du dort auf „opentrack holen“. HomePit lädt dann eine kleine Datei des freien Programms [opentrack](https://github.com/opentrack/opentrack) von dessen Seite und prüft sie.

<img src="bilder/headtracking-de.gif" alt="Animation: Headtracking einschalten, der Blick folgt dem Kopf" width="820">

<sub>Die Animation zeigt gespielte Daten.</sub>

## Das Cockpit auf dem Tablet

![Kurzer Film: Übersicht, Anzeigen, Deckenpanel, Karte, Wetter und Copilot nacheinander geöffnet](bilder/film-de.gif)

<sub>Die echte Oberfläche auf einem Tablet, mit einem nachgestellten Flug. Der helle Punkt ist der Finger.</sub>

## Was kann es?

Tippe auf eine Funktion, dann zeigt dir eine kurze Animation, wie sie geht. Alle zeigen die echte Oberfläche mit einem nachgestellten Flug.

<details open>
<summary><b>Anzeigen auf dem Tablet:</b> PFD, ND, E/WD, SD, ISIS und FCU, dazu flyPad und MCDU zum Bedienen</summary>
<br>

<img src="bilder/anzeigen-de.gif" alt="Animation: Anzeigen auf dem Tablet" width="820">

</details>

<details>
<summary><b>Deckenpanel zum Antippen:</b> ist eine Taste zu klein für den Finger, vergrößert der erste Tipp die Stelle</summary>
<br>

<img src="bilder/deckenpanel-de.gif" alt="Animation: Deckenpanel zum Antippen" width="820">

</details>

<details>
<summary><b>Live-Karte:</b> Route aus dem Bordcomputer, Flughäfen, Frequenzen und Rollkarten</summary>
<br>

<img src="bilder/karte-de.gif" alt="Animation: Live-Karte" width="820">

</details>

<details>
<summary><b>Wetter und Uhrzeit:</b> zehn Wetterlagen mit einem Tipp, Wind passend zur Bahn, dazu Morgen, Mittag, Abend oder Nacht</summary>
<br>

<img src="bilder/wetter-de.gif" alt="Animation: Wetter und Uhrzeit" width="820">

</details>

<details>
<summary><b>Copilot:</b> sagt den nächsten Schritt an, erklärt ihn und liest die Checklisten vor</summary>
<br>

<img src="bilder/copilot-de.gif" alt="Animation: Copilot" width="820">

</details>

<details>
<summary><b>Ausfälle üben:</b> vom Triebwerksfeuer bis zum Vogelschlag, sofort oder im passenden Moment</summary>
<br>

<img src="bilder/ausfaelle-de.gif" alt="Animation: Ausfälle üben" width="820">

</details>

<details>
<summary><b>Landung auswerten:</b> wie weich, wo auf der Bahn, und was beim nächsten Mal besser geht</summary>
<br>

<img src="bilder/landung-de.gif" alt="Animation: Landung auswerten" width="820">

</details>

<details>
<summary><b>Fluglehrer:</b> sieht deine Instrumente und beantwortet Fragen, auch ohne KI</summary>
<br>

<img src="bilder/fluglehrer-de.gif" alt="Animation: Fluglehrer" width="820">

</details>

<details>
<summary><b>Echte Flüge nachfliegen:</b> Flüge von heute oder gestern suchen und selbst fliegen. Dafür brauchst du meist ein kostenloses Konto bei OpenSky. Die Animation zeigt Beispieldaten</summary>
<br>

<img src="bilder/echtefluege-de.gif" alt="Animation: Echte Flüge nachfliegen" width="820">

</details>

<details>
<summary><b>Einstellungen speichern:</b> Blick, Wetter und Fenster mit einem Tipp zurückholen, auf Wunsch bei jedem neuen Flug</summary>
<br>

<img src="bilder/speichern-de.gif" alt="Animation: Einstellungen speichern" width="820">

</details>

Außerdem: Ansagen wie „V one“ und „Rotate“ vom PC und Sprachsteuerung über Wingman AI. HomePit spricht neun Sprachen, Copilot und Fluglehrer sprechen Deutsch und Englisch.

## Was brauchst du?

- Windows-PC mit Microsoft Flight Simulator **2020**. Der Simulator 2024 wird noch nicht unterstützt.
- Den kostenlosen [A32NX von FlyByWire](https://flybywiresim.com), geprüft mit der Stable-Version 2020.15.0.
- Für Tablet oder Handy: einen aktuellen Browser und dasselbe WLAN wie der PC.
- Für das MCDU: SimBridge von FlyByWire.

## Installieren

1. **Beende den Simulator.**
2. Lade [homepit-setup.exe](https://github.com/clatronic/homepit/releases/latest/download/homepit-setup.exe) herunter (23 MB) und starte die Datei. Administratorrechte brauchst du nicht.
3. **Windows warnt dich vermutlich** mit „Der Computer wurde durch Windows geschützt“. Das liegt daran, dass HomePit nicht signiert ist, denn ein Zertifikat kostet jedes Jahr Geld. Klicke auf „Weitere Informationen“ und dann auf „Trotzdem ausführen“. Lade HomePit nur von dieser Seite. Die Prüfsumme steht neben der Datei auf der [Seite der neuesten Version](https://github.com/clatronic/homepit/releases/latest).
4. Fragt die Windows-Firewall, erlaube **private Netzwerke**. Sonst kommt dein Tablet nicht heran.
5. Im Browser öffnet sich die Übersicht. Tippe oben auf „Tablet oder Handy verbinden“, dann siehst du einen QR-Code und eine PIN. Scanne den Code oder tippe Adresse und PIN am Tablet ein.

   <img src="bilder/verbinden-de.gif" alt="Animation: Tablet mit QR-Code und PIN verbinden" width="820">

6. Starte den Simulator und lade einen Flug mit dem A32NX.

Oben in der Übersicht zeigt „Ist alles bereit?“ in Grün, Gelb und Rot, ob noch etwas fehlt, und was du tun kannst.

### Neue Versionen

HomePit sieht beim Start und dann einmal am Tag bei GitHub nach, ob es eine neue Version gibt, und fragt dich dann, ob es sie installieren soll. Ohne dein Ja passiert nichts, und nie, während der Simulator läuft. In den Einstellungen kannst du das abschalten. Version 0.40 und ältere sehen noch nicht nach, von dort lädst du die neue Version einmal selbst.

## Starten und öffnen

**HomePit läuft im Hintergrund.** Es startet mit Windows und liegt als Symbol unten rechts neben der Uhr. Siehst du es nicht, klicke dort auf den kleinen Pfeil „^“. Hast du es beendet, startest du es über das Windows-Startmenü mit „HomePit“ wieder. Der Autostart lässt sich in den Einstellungen abschalten, dort legst du auch eine Verknüpfung auf dem Desktop an.

Ein Klick auf das Symbol öffnet das Menü, ein Rechtsklick auch „Einstellungen, Adresse und PIN“, gemerkte Fenster und „Beenden“. Das Menü sieht am PC genauso aus wie auf Tablet und Handy. Ganz oben steht die Adresse, unter der andere Geräte es öffnen.

### Am Simulator-PC

Klicke auf das Symbol oder öffne im Browser `http://localhost:8390`. `localhost` heißt „dieser PC“, die Adresse geht also nur dort. Fragt der Browser nach einer PIN, nimm das Symbol, dann brauchst du keine.

Läuft HomePit, gehen auch mitten im Flug diese Tasten:

| Tasten | Was passiert |
|---|---|
| Strg+Alt+E | Menü über dem Simulator öffnen |
| Strg+Alt+A | zum normalen Cockpit und zurück |
| Strg+Alt+F | Rahmen und Effekte ein oder aus |
| Strg+Alt+J | Rahmen mit der Maus ausrichten |
| Strg+Alt+R | Regentropfen ein oder aus |
| Strg+Alt+H | Headtracking ein oder aus |
| Strg+Alt+M | Headtracking: Blick geradeaus neu setzen |
| Strg+Alt+Bild auf, Bild ab | Headtracking: höher oder tiefer sitzen |
| Strg+Alt+K | Fensterrahmen folgen dem Kopf, ein oder aus |

### Auf Tablet, Handy oder einem anderen PC

1. Verbinde das Gerät mit demselben WLAN wie den Simulator-PC.
2. Klicke am Simulator-PC mit rechts auf das Symbol von HomePit und wähle „Einstellungen, Adresse und PIN“.
3. Scanne den QR-Code. Oder tippe im Browser des Geräts die Adresse ein, die dort steht, und danach die PIN.

Die Adresse besteht aus der IP-Adresse deines PCs und dem Port 8390, zum Beispiel `http://192.168.178.20:8390`. Deine Zahlen sind andere. Oft zeigt HomePit die Adresse ohne `:8390`, dann geht beides. `localhost` funktioniert auf anderen Geräten nicht, denn dort würde das Gerät sich selbst suchen.

Die meisten Einstellungen kannst du auch dort ändern. PIN, Geräte abmelden und die KI für den Fluglehrer gehen nur am PC. Die PIN brauchst du je Gerät nur einmal. Tipp: Gib dem PC im Router eine feste IP-Adresse, dann bleibt die Adresse immer gleich.

## Wenn etwas nicht klappt

| Problem | Das hilft |
|---|---|
| Das Tablet findet den PC nicht | Beide müssen im selben WLAN sein, kein Gastnetz. Erlaube HomePit in der Windows-Firewall für private Netzwerke. |
| „Keine Daten vom Simulator“ | Beende den Simulator, warte zwei Minuten, starte ihn neu und lade den A32NX. |
| Nach einem Update des A32NX fehlt etwas | Lass HomePit ein bis zwei Minuten laufen, bevor du den Simulator startest. |
| Der Copilot ist stumm | Öffne seine Seite einmal und tippe hinein. Vorher darf der Browser nicht sprechen. |
| Das MCDU bleibt leer | Starte SimBridge auf dem PC. |

Hilft das nicht, erstelle in den Einstellungen mit „Problem melden“ einen Bericht und [schreib ein Issue](../../issues). PIN, Schlüssel, Namen und Adressen entfernt HomePit. Lies den Bericht trotzdem kurz durch, denn Issues sind öffentlich.

Alle Einzelheiten stehen im [Handbuch](LIESMICH.md).

## Was ändert HomePit an deinem PC?

- **Am A32NX:** Es ergänzt `ExtrasHost/index.js`, `EFB/efb.js`, `cameras.cfg` und `layout.json`. Damit das Flugzeug beim Blick nach draußen nicht im Bild ist, ändert es auch Dateien im Ordner `model`.
- **Am Simulator:** Es ändert die `UserCfg.opt`, aber nur, wenn du Monitore einrichtest. Vorher macht es eine Kopie.
- **Bei anderen Flugzeugen:** Es legt ein eigenes Paket in den Community-Ordner, wenn du den Blick dafür einrichtest.

Beim Entfernen über „Installierte Apps“ in Windows stellt HomePit alles wieder her. Beende vorher den Simulator.

## Sicherheit und Datenschutz

- Ins Internet geht HomePit nur für Funktionen, die es brauchen: die Suche nach neuen Versionen, das flyPad, die Flugsuche, die Datei von opentrack und den Fluglehrer, wenn du dort eine KI wählst. Deine Fragen und die Flugdaten gehen dann an diesen Anbieter.
- Sprichst du mit dem Fluglehrer und kann dein Browser die Sprache nicht selbst erkennen, schickt er die Aufnahme an seinen Hersteller, also Google oder Microsoft.
- Wer PIN oder QR-Code hat, kann alles bedienen. Gib beides nicht weiter, und gib die Ports 80 und 8390 nie im Router frei.
- Das Bild der Kamera für Headtracking und Kopfbewegung wird weder gespeichert noch verschickt.

## Selbst bauen

Du brauchst Go, [go-winres](https://github.com/tc-hib/go-winres) und NSIS. Dann baut `quellcode/installer/build.sh` beide Programme und den Installer.

## Danke

HomePit gäbe es ohne die Arbeit anderer nicht. Danke an alle, die dahinterstehen:

| Projekt | Was HomePit davon hat |
|---|---|
| [FlyByWire Simulations](https://github.com/flybywiresim/aircraft) | den A32NX selbst. Seine Anzeigen und sein flyPad laufen in HomePit, dazu kommen die Beschriftung des Deckenpanels und vier Bilder |
| [SimBridge](https://github.com/flybywiresim/simbridge) von FlyByWire | das MCDU im Browser |
| [Wingman AI](https://github.com/ShipBit/wingman-ai) von ShipBit | die Sprachsteuerung |
| [Natural Earth](https://www.naturalearthdata.com) | Länder und Küsten auf der Karte |
| [OurAirports](https://ourairports.com/data/) | Flughäfen, Frequenzen und Funkfeuer |
| [Mictronics](https://github.com/Mictronics/aircraft-database) | die Datenbank der Flugzeuge für echte Flüge |
| [OpenSky Network](https://opensky-network.org) | die Flugsuche |
| [Qwen3-TTS](https://github.com/QwenLM/Qwen3-TTS) | die künstliche Stimme des Copiloten |
| [YuNet](https://github.com/ShiqiYu/libfacedetection) von Shiqi Yu | die Erkennung der Kopfbewegung |
| [opentrack](https://github.com/opentrack/opentrack) | die Datei, die Headtracking mit dem Simulator verbindet. Sie liegt HomePit nicht bei, du holst sie mit einem Knopf |
| [NoSleep.js](https://github.com/richtr/NoSleep.js) von Rich Tibbett | dass der Bildschirm am Tablet anbleibt |

Danke auch an alle, die an Go und den eingebauten Bibliotheken arbeiten. Sie stehen mit ihren Lizenzen in [LIZENZEN-DRITTER.txt](LIZENZEN-DRITTER.txt). Keines dieser Projekte hat HomePit geprüft oder steht offiziell dahinter.

## Lizenz

Der Quellcode von HomePit steht unter [GPL-3.0](LICENSE). Für einige Inhalte gilt das nicht: Die Beschriftung des Deckenpanels und vier Bilder stammen aus dem A32NX von **FlyByWire Simulations** ([CC BY-NC 4.0](https://creativecommons.org/licenses/by-nc/4.0/deed.de), bearbeitet). HomePit darf deshalb in dieser Form nicht verkauft werden. Alle Angaben stehen in [LIZENZEN-DRITTER.txt](LIZENZEN-DRITTER.txt).

Microsoft Flight Simulator © Microsoft Corporation. HomePit was created under Microsoft's ["Game Content Usage Rules"](https://www.xbox.com/en-US/developers/rules) using assets from Microsoft Flight Simulator, and it is not endorsed by or affiliated with Microsoft.

HomePit ist kein offizielles Produkt von FlyByWire Simulations, Microsoft, Asobo Studio oder Airbus. Nur für den Simulator, nicht für die echte Fliegerei.
