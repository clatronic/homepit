// vorschau-effekte draws the three windows with effects over a landscape: vorschau-effekte <land folder> <out> <scene>...
package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"cockpitfenster/cockpit"
	"cockpitfenster/effekte"
)

type scene struct {
	land               string
	frame, sky, ground effekte.Color
	look               effekte.Look
	sim                effekte.Sim
	flash              float64
	glow               bool
}

var (
	night = scene{land: "night", frame: effekte.Color{.05, .045, .042}, sky: effekte.Color{.16, .155, .15}, ground: effekte.Color{.03, .03, .03}, sim: effekte.Sim{On: true, Panel: .6, Screens: .8}}
	grey  = scene{land: "grey", frame: effekte.Color{.80, .78, .76}, sky: effekte.Color{.84, .81, .78}, ground: effekte.Color{.40, .38, .36}}
	day   = scene{land: "day", frame: effekte.Color{1, 1, 1}, sky: effekte.Color{.95, .88, .78}, ground: effekte.Color{.16, .22, .18}}
)

func scenes() map[string]scene {
	m := map[string]scene{"nacht-ohne": night, "eis-ohne": grey, "tag-ohne": day}
	n := night
	n.glow, n.look.Mirror = true, 1
	m["nacht"] = n
	n.flash = .9
	m["blitz"] = n
	g := day
	g.frame, g.sky, g.ground = effekte.Color{.9, .88, .86}, effekte.Color{.85, .74, .62}, effekte.Color{.2, .26, .22}
	g.look.Ice = effekte.Ice{Frost: .30, Mist: .1}
	m["eis-wenig"] = g
	g.look.Ice = effekte.Ice{Frost: .62, Mist: .5}
	m["eis"] = g
	g.look.Ice = effekte.Ice{Frost: 1, Mist: .5}
	m["eis-voll"] = g
	g.look.Ice = effekte.Ice{Mist: .75}
	m["beschlag"] = g
	d := day
	d.look.Dirt = 1
	m["schmutz"] = d
	return m
}

func main() {
	all := scenes()
	inside := effekte.Inside(cockpit.Plain.Model())
	for _, name := range os.Args[3:] {
		s := all[name]
		for i, place := range []string{"links", "mitte", "rechts"} {
			f, err := os.Open(filepath.Join(os.Args[1], s.land+"-"+[]string{"l", "m", "r"}[i]+".png"))
			if err != nil {
				panic(err)
			}
			im, _ := png.Decode(f)
			b := im.Bounds()
			w, h := b.Dx(), b.Dy()
			land := image.NewRGBA(b)
			draw.Draw(land, b, im, b.Min, draw.Src)
			v := cockpit.Plain.Look(place, cockpit.Usual)
			raw := cockpit.Plain.Model().Frame(v, w, h, true)
			t := time.Now()
			in := inside.Frame(v, w, h, true)
			t1 := time.Since(t)
			g := effekte.NewGlass(place, w, h)
			t = time.Now()
			g.View(v, raw)
			l := s.look
			l.Sky, l.Ground = s.sky, s.ground
			if s.glow {
				l.Glow = effekte.Glow(s.sim, 0)
			}
			for g.Pending() {
				time.Sleep(time.Millisecond)
			}
			t2 := time.Since(t)
			g.Set(l)
			t = time.Now()
			g.Move(0)
			t3 := time.Since(t)
			out := make([]byte, w*h*4)
			t = time.Now()
			g.Paint(out, b)
			fmt.Println(name, place, "Innenlicht", t1, "Muster", t2, "Mischen", t3, "Malen", time.Since(t))
			flash := make([]byte, w*h*4)
			g.Flash(raw, flash)
			for i := 0; i < len(raw); i += 4 {
				a := float64(raw[i+3])
				for c := range 3 {
					fr := min(float64(raw[i+c])*s.frame[c]+float64(in[i+c])*l.Glow[c], a)
					behind := float64(land.Pix[i+2-c])
					if s.flash > 0 { // the simulator lights the clouds itself
						behind = behind*2.4 + 26
					}
					un := min(float64(out[i+c])+behind*(1-float64(out[i+3])/255), 255)
					land.Pix[i+2-c] = byte(min(fr+un*(1-a/255)+float64(flash[i+c])*s.flash, 255))
				}
			}
			o, _ := os.Create(filepath.Join(os.Args[2], name+"-"+[]string{"l", "m", "r"}[i]+".png"))
			(&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(o, land)
			o.Close()
		}
	}
}
