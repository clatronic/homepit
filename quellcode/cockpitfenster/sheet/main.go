// sheet draws views side by side over a landscape: sheet out.png scale "x,y,z,h,turn;x,..;x,.." ...
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"time"

	"cockpitfenster/cockpit"
	xdraw "golang.org/x/image/draw"
)

func main() {
	H := 300
	fmt.Sscan(os.Args[2], &H)
	w := [3]int{H * 16 / 9, H * 43 / 18, H * 16 / 9}
	W := w[0] + w[1] + w[2] + 2*H/30
	rows := os.Args[3:]
	out := image.NewRGBA(image.Rect(0, 0, W, len(rows)*(H+12)))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{20, 28, 43, 255}), image.Point{}, draw.Src)
	var land [3]*image.RGBA
	for i, k := range []string{"l", "m", "r"} {
		f, _ := os.Open("../sim/land-" + k + ".png")
		p, err := png.Decode(f)
		if err != nil {
			panic(err)
		}
		land[i] = image.NewRGBA(image.Rect(0, 0, w[i], H))
		xdraw.CatmullRom.Scale(land[i], land[i].Bounds(), p, p.Bounds(), draw.Src, nil)
	}
	cockpit.Plain.Model()
	for r, row := range rows {
		x := 0
		for i, s := range strings.Split(row, ";") {
			var v cockpit.View
			fmt.Sscanf(s, "%f,%f,%f,%f,%f", &v.X, &v.Y, &v.Z, &v.Height, &v.Turn)
			t := time.Now()
			pix := cockpit.Plain.Model().Frame(v, w[i], H, true)
			fmt.Println(time.Since(t))
			for j := 0; j < len(pix); j += 4 {
				pix[j], pix[j+2] = pix[j+2], pix[j]
			}
			at := image.Rect(x, r*(H+12), x+w[i], r*(H+12)+H)
			draw.Draw(out, at, land[i], image.Point{}, draw.Src)
			draw.Draw(out, at, &image.RGBA{Pix: pix, Stride: w[i] * 4, Rect: image.Rect(0, 0, w[i], H)}, image.Point{}, draw.Over)
			x += w[i] + H/30
		}
	}
	f, _ := os.Create(os.Args[1])
	png.Encode(f, out)
	f.Close()
}
