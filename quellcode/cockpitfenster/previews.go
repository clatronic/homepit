package main

// Small pictures of the views for the page: a photo from the simulator behind the frames that the pilot has.

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"sync"

	"cockpitfenster/cockpit"
)

const previewHigh, previewGap = 120, 4

// The view from the captain's seat on a runway, without the aircraft, on the left, middle and right monitor. The sky in the
// middle is evened out.
//
//go:embed landschaft.jpg
var outsideJPEG []byte

var outside = sync.OnceValue(func() map[string]func(x, y float64) [3]float64 {
	photo, err := jpeg.Decode(bytes.NewReader(outsideJPEG))
	if err != nil {
		return nil
	}
	full := photo.Bounds()
	at := func(x, y int) [3]float64 {
		r, g, b, _ := photo.At(min(max(x, 0), full.Dx()-1), min(max(y, 0), full.Dy()-1)).RGBA()
		return [3]float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
	}
	// part shows x and y from the middle of the horizon, as parts of the height of the picture
	part := func(from, to int, mirror float64) func(x, y float64) [3]float64 {
		return func(x, y float64) (sum [3]float64) {
			h := float64(full.Dy())
			px, py := float64(from+to)/2+x*mirror*h, (.52+y)*h
			for _, dy := range []int{0, 1} { // it is made smaller
				for _, dx := range []int{0, 1} {
					for i, v := range at(min(max(int(px)+dx, from), to-1), int(py)+dy) {
						sum[i] += v / 4
					}
				}
			}
			return sum
		}
	}
	left, right := part(0, 532, 1), part(927, 1458, 1)
	return map[string]func(x, y float64) [3]float64{"links": left, "mitte": part(532, 927, 1), "rechts": right, "links2": part(0, 532, -1), "rechts2": part(927, 1458, -1)}
})

// previews are data addresses, one for each mode of "view". The monitors stand side by side as the pilot has them.
func previews(o options, p *cockpit.Plane, d cockpit.Desk, shown map[string]display, height float64) (out []string) {
	chair := o.mode("chair")
	o = options{Desk: o.Desk} // as it is without the sliders
	aspect := map[string]float64{"links": d.Left, "mitte": d.Middle, "rechts": d.Right, "links2": d.FarLeft, "rechts2": d.FarRight}
	var places []string
	W := -previewGap
	for _, place := range allPlaces {
		if _, ok := shown[place]; ok {
			places = append(places, place)
			W += int(previewHigh*aspect[place]) + previewGap
		}
	}
	if len(places) == 0 {
		return nil
	}
	modes := len(featureOf("view").Modes)
	for i := range modes + 1 { // the last one is the simulator's usual cockpit, always from the captain's seat
		mode := i
		if o.set("chair", chair); i == modes {
			mode = viewCockpit - 1
			o.set("chair", cockpit.Captain)
		}
		o.set("view", mode+1)
		pic, x0 := image.NewRGBA(image.Rect(0, 0, W, previewHigh)), 0
		draw.Draw(pic, pic.Bounds(), image.NewUniform(color.RGBA{0x17, 0x1e, 0x2b, 255}), image.Point{}, draw.Src)
		for _, place := range places {
			w := int(previewHigh * aspect[place])
			plane := p
			if mode+1 == viewBare {
				plane = &cockpit.Plane{Seat: p.Seat, SeatHeight: p.SeatHeight, Model: func() *cockpit.Mesh { return &cockpit.Mesh{Eye: p.Model().Eye} }}
			}
			px := plane.Model().Frame(o.look(plane, place, d, height), w, previewHigh, true)
			photo := outside()[place]
			k := min(1, map[bool]float64{true: 395, false: 531}[place == "mitte"]/300/aspect[place]) // a wide monitor shows less of its height
			for y := range previewHigh {
				for x := range w {
					i := (y*w + x) * 4
					rest := 1 - float64(px[i+3])/255
					c := photo((float64(x)-float64(w)/2)/previewHigh*k, (float64(y)/previewHigh-.52)*k)
					pic.SetRGBA(x0+x, y, color.RGBA{uint8(float64(px[i+2]) + c[0]*rest), uint8(float64(px[i+1]) + c[1]*rest), uint8(float64(px[i]) + c[2]*rest), 255})
				}
			}
			if mode+1 == viewCockpit && place == "mitte" {
				panel(pic, x0, w)
			}
			x0 += w + previewGap
		}
		var b bytes.Buffer
		if jpeg.Encode(&b, pic, &jpeg.Options{Quality: 85}) != nil {
			return nil
		}
		out = append(out, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(b.Bytes()))
	}
	return out
}

// panel draws the instruments in front of the pilot, so that this view cannot be mistaken for one with frames only.
func panel(pic *image.RGBA, x0, w int) {
	box := func(l, t, r, b float64, c color.RGBA) {
		draw.Draw(pic, image.Rect(x0+int(l*float64(w)), int(t*previewHigh), x0+int(r*float64(w)), int(b*previewHigh)), image.NewUniform(c), image.Point{}, draw.Src)
	}
	box(.06, .60, 1, 1, color.RGBA{74, 86, 102, 255})
	box(.42, .54, 1, .66, color.RGBA{58, 68, 82, 255})
	for i := range 4 { // the glareshield
		l := .47 + float64(i)*.13
		box(l, .58, l+.08, .62, color.RGBA{255, 170, 60, 255})
	}
	black := color.RGBA{10, 12, 16, 255}
	for _, l := range []float64{.12, .29, .53, .78} {
		box(l, .70, l+.14, 1, black)
	}
	box(.14, .74, .23, .85, color.RGBA{60, 170, 235, 255}) // the horizon
	box(.14, .85, .23, .96, color.RGBA{150, 90, 40, 255})
	box(.355, .74, .365, .96, color.RGBA{90, 220, 120, 255})
	box(.31, .845, .41, .865, color.RGBA{90, 220, 120, 255})
	for _, l := range []float64{.555, .605} {
		box(l, .75, l+.03, .83, color.RGBA{90, 220, 120, 255})
	}
	box(.555, .89, .645, .91, color.RGBA{60, 170, 235, 255})
	box(.80, .74, .90, .77, color.RGBA{90, 220, 120, 255})
}
