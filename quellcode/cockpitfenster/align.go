package main

// "Ausrichten": the pilot takes the frames of a monitor with the mouse and puts them where they belong.

import (
	"cmp"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"cockpitfenster/cockpit"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// A drag is what the mouse has done since the frames were last drawn: pixels to the right and down, steps of the wheel.
type drag struct{ right, down, wheel float64 }

// The frames are roughly this far from the eyes in cm. It makes them follow the mouse when they move up and down.
const framesAway = 90

// moved changes the sliders so that the frames follow. height is that of the view in degrees, tall that of the monitor in pixels.
func (d drag) moved(a cockpit.Adjust, height float64, tall int) cockpit.Adjust {
	perPixel := 2 * math.Tan(height*math.Pi/360) / float64(max(tall, 1)) // as a tangent, in the middle of the picture
	a.Turn -= d.right * perPixel * 180 / math.Pi
	a.High += d.down * perPixel * framesAway
	a.Near += d.wheel
	return a.Within()
}

// alignFont has the letters of that language. Those of Chinese and Japanese come with Windows.
func alignFont(l string) *opentype.Font {
	for _, name := range map[string][]string{"zh": {"msyh.ttc", "simsun.ttc"}, "ja": {"YuGothR.ttc", "msgothic.ttc", "meiryo.ttc"}}[l] {
		data, err := os.ReadFile(filepath.Join(cmp.Or(os.Getenv("WINDIR"), `C:\Windows`), "Fonts", name))
		if err != nil {
			continue
		}
		if c, err := opentype.ParseCollection(data); err == nil {
			if f, err := c.Font(0); err == nil {
				return f
			}
		}
	}
	if l == "zh" || l == "ja" {
		return nil
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil
	}
	return f
}

var alignHelp = []string{
	"Ausrichten",
	"Ziehen: Rahmen verschieben",
	"Mausrad: näher heran oder weiter weg",
	"Rechtsklick: diesen Monitor zurücksetzen",
	"Strg+Alt+J: fertig",
}

// drawAlign fills the window that catches the mouse. It is all but invisible, except for its edge and the help. px is in
// the order blue, green, red, alpha, multiplied by alpha.
func drawAlign(px []byte, w, h int, l string) {
	set := func(x, y int, b, g, r, a byte) {
		i := (y*w + x) * 4
		px[i], px[i+1], px[i+2], px[i+3] = b, g, r, a
	}
	edge := max(h/200, 3)
	for y := range h {
		for x := range w {
			if x < edge || y < edge || x >= w-edge || y >= h-edge {
				set(x, y, 0xff, 0xd5, 0x7f, 255)
			} else {
				set(x, y, 0, 0, 0, 1) // Windows gives the mouse only what is not quite transparent
			}
		}
	}
	f, help := alignFont(l), make([]string, len(alignHelp))
	if f == nil {
		f, l = alignFont("en"), "en" // better than empty boxes
	}
	if f == nil {
		return
	}
	for i, t := range alignHelp {
		help[i] = say(l, t)
	}
	size := float64(h) / 48
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return
	}
	defer face.Close()
	line, wide := int(size*1.5), 0
	for _, t := range help {
		wide = max(wide, font.MeasureString(face, t).Ceil())
	}
	pad := int(size)
	box := image.Rect(0, 0, wide+2*pad, line*len(alignHelp)+2*pad).Add(image.Pt((w-wide)/2-pad, h/12)).Intersect(image.Rect(0, 0, w, h))
	text := image.NewAlpha(box)
	d := font.Drawer{Dst: text, Src: image.Opaque, Face: face}
	for i, t := range help {
		d.Dot = fixed.P(box.Min.X+pad, box.Min.Y+pad+line*i+int(size*1.05))
		d.DrawString(strings.TrimSpace(t))
	}
	const back = 215 // of 255 is the board behind the text
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			a := int(text.AlphaAt(x, y).A)
			mix := func(paper, ink int) byte { return byte((paper*back/255*(255-a) + ink*a) / 255) }
			set(x, y, mix(0x2b, 0xff), mix(0x1e, 0xff), mix(0x17, 0xff), byte((back*(255-a)+255*a)/255))
		}
	}
}
