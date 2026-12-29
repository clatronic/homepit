// Writes what the installer says in all languages, from the same files as the pages. Usage: go run ./installer/worte <version> > installer/worte.nsh
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
)

// English comes first: NSIS takes it for every Windows in another language.
var languages = [][2]string{{"en", "English"}, {"de", "German"}, {"fr", "French"}, {"es", "Spanish"}, {"pt", "Portuguese"}, {"it", "Italian"}, {"ru", "Russian"}, {"zh", "SimpChinese"}, {"ja", "Japanese"}}

var texts = [][2]string{
	{"WelcomeTitle", "HomePit {0} installieren"},
	{"Welcome", "Dieses Programm bringt flyPad, Anzeigen und Schalter des FlyByWire A32NX in den Browser."},
	{"Before", "Beende vorher den Simulator. HomePit hieß bis Version 0.35 „flyPad Remote“ und ersetzt es. PIN, Einstellungen und angemeldete Geräte bleiben erhalten."},
	{"Firewall", "Fragt später die Windows-Firewall, erlaube private Netzwerke."},
	{"FinishTitle", "HomePit ist installiert"},
	{"Run", "HomePit jetzt starten"},
	{"Desktop", "Verknüpfung auf dem Desktop anlegen"},
	{"Finish", "Du findest HomePit als Symbol neben der Uhr, dort öffnest du auch die Einstellungen. Da stellst du auch ein, ob es mit Windows startet."},
	{"Later", "Starte den Simulator erst, wenn HomePit läuft."},
	{"Stuck", "Die Erweiterung ließ sich nicht aus dem A32NX entfernen. Läuft der Simulator noch? Dann tippe auf „Nein“, beende ihn und deinstalliere noch einmal. Siehst du ihn nicht mehr, starte den PC neu und deinstalliere dann. Trotzdem weitermachen?"},
	{"Left", "HomePit wird entfernt, aber im Simulator bleibt etwas zurück, zum Beispiel zusätzliche Fenster auf deinen Monitoren. Willst du auch das loswerden, behalte gleich die Einstellungen, installiere HomePit noch einmal und deinstalliere es bei beendetem Simulator."},
	{"Data", "Auch PIN, Einstellungen und gespeicherte Zugangsdaten löschen?"},
}

func main() {
	for _, l := range languages {
		fmt.Printf("!insertmacro MUI_LANGUAGE \"%s\"\n", l[1])
	}
	for _, l := range languages {
		words := map[string]string{}
		if l[0] != "de" {
			data, err := os.ReadFile("sprache/" + l[0] + ".json")
			if err == nil {
				err = json.Unmarshal(data, &words)
			}
			if err != nil {
				log.Fatal(err)
			}
		}
		for _, t := range texts {
			text := words[t[1]]
			if text == "" {
				if text = t[1]; l[0] != "de" {
					log.Fatalf("%s: %q fehlt", l[0], t[1])
				}
			}
			text = strings.NewReplacer("{0}", os.Args[1], "$", "$$", `"`, `$\"`).Replace(text)
			fmt.Printf("LangString %s ${LANG_%s} \"%s\"\n", t[0], strings.ToUpper(l[1]), text)
		}
	}
}
