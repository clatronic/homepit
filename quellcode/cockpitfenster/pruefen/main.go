// Flugzeug-Check makes the window frames of all installed aircraft and shows them on a page.
// SPDX-License-Identifier: GPL-3.0
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cockpitfenster/cockpit"
	"cockpitfenster/flugzeug"
)

type entry struct {
	Folder, Name, Note string
	State              string // wartet, liest, fertig, fehlt, zu
	Picture            string
	aircraft           *flugzeug.Aircraft
}

var page = template.Must(template.New("").Parse(`<!doctype html><html lang="de"><meta charset="utf-8"><title>Flugzeug-Check</title>
{{if .Busy}}<meta http-equiv="refresh" content="4">{{end}}
<style>
:root{color-scheme:dark}*{box-sizing:border-box}
body{margin:0;background:#0f141a;color:#e8edf2;font:16px/1.5 "Segoe UI",system-ui,sans-serif}
main{max-width:1180px;margin:0 auto;padding:40px 24px 80px}
h1{font-size:30px;font-weight:600;margin:0 0 6px}p{margin:0;color:#9fb0c0}
.bar{height:6px;border-radius:3px;background:#1e2833;margin:22px 0 34px;overflow:hidden}.bar i{display:block;height:100%;background:#4aa8ff}
article{background:#161d26;border:1px solid #232e3a;border-radius:14px;overflow:hidden;margin:0 0 20px}
article img{display:block;width:100%}
header{display:flex;gap:14px;align-items:baseline;padding:14px 18px}
header b{font-weight:600;font-size:17px}header span{color:#9fb0c0;margin-left:auto;text-align:right}
h2{font-size:18px;font-weight:600;margin:36px 0 10px}
details{margin:36px 0 0;color:#9fb0c0}summary{cursor:pointer;color:#e8edf2;margin:0 0 10px}
li{color:#9fb0c0;margin:3px 0}li b{color:#e8edf2;font-weight:500}ul{padding-left:20px;margin:0}
</style><main>
<h1>Flugzeug-Check</h1>
<p>{{if .Message}}{{.Message}}{{else if .Busy}}{{.Done}} von {{.All}} Flugzeugen geprüft. Die Seite aktualisiert sich von selbst.{{else}}Fertig. {{.Good}} von {{.All}} Flugzeugen haben eigene Fensterrahmen.{{end}}</p>
<div class="bar"><i style="width:{{.Percent}}%"></i></div>
{{range .List}}{{if .Picture}}<article><header><b>{{.Name}}</b><span>{{.Note}}</span></header><img src="{{.Picture}}" alt="Fensterrahmen für {{.Name}}: links, Mitte und rechts"></article>{{end}}{{end}}
{{if .Rest}}<h2>Ohne eigene Rahmen</h2><ul>{{range .List}}{{if eq .State "fehlt"}}<li><b>{{.Name}}</b>: {{.Note}}</li>{{end}}{{end}}</ul>{{end}}
{{if .Shut}}<details><summary>{{.Shut}} weitere Ordner ohne lesbares Cockpit</summary><p>Meist Lackierungen und Flugzeuge für den Verkehr, einige sind verschlüsselt. Das ist kein Fehler.</p><ul>{{range .List}}{{if eq .State "zu"}}<li>{{.Name}}</li>{{end}}{{end}}</ul></details>{{end}}
</main></html>`))

func write(dir string, list []*entry, busy bool, message string) {
	done, good, shut, rest := 0, 0, 0, false
	for _, e := range list {
		switch e.State {
		case "fertig":
			done++
			good++
		case "zu":
			shut++
		case "fehlt":
			done++
			rest = true
		}
	}
	var b bytes.Buffer
	page.Execute(&b, map[string]any{"List": list, "Busy": busy, "Done": done, "All": len(list) - shut, "Shut": shut, "Good": good, "Rest": rest,
		"Percent": 100 * done / max(len(list)-shut, 1), "Message": message})
	tmp := filepath.Join(dir, "index.neu")
	if os.WriteFile(tmp, b.Bytes(), 0o644) == nil {
		os.Rename(tmp, filepath.Join(dir, "index.html"))
	}
	var t strings.Builder
	for _, e := range list {
		fmt.Fprintf(&t, "%s\t%s\t%s\t%s\n", e.Folder, e.Name, e.State, e.Note)
	}
	os.WriteFile(filepath.Join(dir, "bericht.txt"), []byte(strings.ReplaceAll(t.String(), "\n", "\r\n")), 0o644)
}

// draw puts the three monitors side by side in front of a plain sky.
func draw(p *cockpit.Plane) []byte {
	const h, gap = 330, 10
	places := []string{"links", "mitte", "rechts"}
	wide := map[string]int{"links": int(h * cockpit.Usual.Left), "mitte": int(h * cockpit.Usual.Middle), "rechts": int(h * cockpit.Usual.Right)}
	out := image.NewRGBA(image.Rect(0, 0, wide["links"]+wide["mitte"]+wide["rechts"]+2*gap, h))
	for i := range out.Pix {
		out.Pix[i] = []uint8{15, 20, 26, 255}[i%4]
	}
	x0 := 0
	for _, place := range places {
		w := wide[place]
		px := p.Model().Frame(p.Look(place, cockpit.Usual), w, h, true)
		for y := range h {
			k := float64(y) / h
			sky := [3]float64{88 + 130*k, 140 + 85*k, 200 + 40*k}
			if k > .56 {
				sky = [3]float64{96 - 30*k, 116 - 30*k, 84 - 30*k}
			}
			for x := range w {
				i := (y*w + x) * 4
				a := 1 - float64(px[i+3])/255
				c := func(n int) uint8 { return uint8(min(float64(px[i+2-n])+sky[n]*a, 255)) }
				out.SetRGBA(x0+x, y, color.RGBA{c(0), c(1), c(2), 255})
			}
		}
		x0 += w + gap
	}
	var b bytes.Buffer
	jpeg.Encode(&b, out, &jpeg.Options{Quality: 88})
	return b.Bytes()
}

func main() {
	only := flag.String("flugzeug", "", "nur Ordner, die diesen Text enthalten")
	base := flag.String("ordner", "", "nur zum Testen: Ordner mit Community und Official")
	dir := flag.String("ausgabe", "", "nur zum Testen")
	flag.Parse()
	calm()
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	out := *dir
	if out == "" {
		out = filepath.Join(cache, "FlyPadRemote", "Flugzeug-Check")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return
	}
	roaming, _ := os.UserConfigDir()
	roots := flugzeug.Packages(cache, roaming)
	if *base != "" {
		roots = []string{filepath.Join(*base, "Community"), filepath.Join(*base, "Official", "OneStore")}
	}
	if roots == nil {
		write(out, nil, false, "Der Microsoft Flight Simulator 2020 wurde auf diesem PC nicht gefunden.")
		show(filepath.Join(out, "index.html"))
		return
	}
	write(out, nil, true, "Die installierten Flugzeuge werden gesucht.")
	show(filepath.Join(out, "index.html"))
	h := flugzeug.Open(roots)
	var list []*entry
	for _, f := range h.Folders() {
		if !strings.Contains(strings.ToLower(f), strings.ToLower(*only)) {
			continue
		}
		a, err := h.Find(f, "")
		if a != nil && a.Livery || errors.Is(err, flugzeug.ErrNoView) {
			continue // another paint, or traffic without a cockpit
		}
		e := &entry{Folder: f, Name: f, State: "wartet", aircraft: a}
		if err != nil {
			e.State, e.Note = "fehlt", reason(err)
			if errors.Is(err, flugzeug.ErrLocked) {
				e.State = "zu"
			}
		} else {
			e.Name = a.Name
		}
		list = append(list, e)
	}
	for i, e := range list {
		if e.aircraft == nil {
			continue
		}
		write(out, list, true, "")
		start := time.Now()
		p, fits, err := e.aircraft.Load(filepath.Join(cache, "FlyPadRemote", "Flugzeuge"), cockpit.Usual)
		e.aircraft = nil
		if p == nil {
			e.State, e.Note = "fehlt", reason(err)
			continue
		}
		e.State, e.Note = "fertig", "Fenster wie beim A320 angeordnet"
		if !fits {
			e.Note = "Blick vom Pilotensitz"
		}
		name := fmt.Sprintf("bild-%d-%d.jpg", start.Unix(), i)
		if os.WriteFile(filepath.Join(out, name), draw(p), 0o644) == nil {
			e.Picture = name
		}
		fmt.Println(e.Name, time.Since(start).Round(time.Second/10), len(p.Model().T), fits)
	}
	write(out, list, false, "")
}

func reason(err error) string {
	switch {
	case errors.Is(err, flugzeug.ErrLocked):
		return "Das Modell ist verschlüsselt oder unvollständig."
	case errors.Is(err, flugzeug.ErrNoView):
		return "Es hat kein Cockpit."
	}
	return "Das Modell ließ sich nicht lesen (" + err.Error() + ")."
}
