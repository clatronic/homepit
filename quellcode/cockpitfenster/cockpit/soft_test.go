package cockpit

import (
	"image"
	"image/png"
	"os"
	"testing"
)

func save(t *testing.T, name string, pix []byte, w, h int, part image.Rectangle) {
	m := image.NewNRGBA(image.Rect(0, 0, part.Dx(), part.Dy()))
	for y := range part.Dy() {
		for x := range part.Dx() {
			i, j := ((y+part.Min.Y)*w+x+part.Min.X)*4, y*m.Stride+x*4
			k := 255 - int(pix[i+3])
			m.Pix[j], m.Pix[j+1], m.Pix[j+2], m.Pix[j+3] = byte(int(pix[i+2])+k*150/255), byte(int(pix[i+1])+k*200/255), byte(int(pix[i])+k*240/255), 255
		}
	}
	f, _ := os.Create(name)
	png.Encode(f, m)
	f.Close()
}

// The quick picture has to come close to the fine one along the edges.
func TestSoften(t *testing.T) {
	v := Plain.Look("mitte", Usual)
	w, h := 1720, 720
	fine, _ := Plain.Model().Deep(v, w, h, image.Rectangle{}, true)
	raw, _ := Plain.Model().Deep(v, w, h, image.Rectangle{}, false)
	soft, _ := Plain.Model().DeepOn(&Canvas{}, v, w, h, image.Rectangle{}, false)
	var a, b float64
	for i := 3; i < len(fine); i += 4 {
		d, e := float64(raw[i])-float64(fine[i]), float64(soft[i])-float64(fine[i])
		a, b = a+d*d, b+e*e
		if soft[i-1] > soft[i] || soft[i-2] > soft[i] || soft[i-3] > soft[i] {
			t.Fatal("Farbe über Deckkraft")
		}
	}
	t.Logf("Abweichung roh %.0f, geglättet %.0f", a, b)
	if b > a*.6 {
		t.Fail()
	}
	if dir := os.Getenv("BILDER"); dir != "" {
		p := image.Rect(1510, 470, 1610, 540)
		save(t, dir+"/fein.png", fine, w, h, p)
		save(t, dir+"/roh.png", raw, w, h, p)
		save(t, dir+"/weich.png", soft, w, h, p)
		save(t, dir+"/ganz.png", soft, w, h, image.Rect(0, 0, w, h))
	}
}

func BenchmarkQuick(b *testing.B) {
	v := Plain.Look("mitte", Usual)
	c := &Canvas{}
	for range b.N {
		Plain.Model().DeepOn(c, v, 3440, 1440, image.Rectangle{}, false)
	}
}

func BenchmarkRaw(b *testing.B) {
	v := Plain.Look("mitte", Usual)
	for range b.N {
		Plain.Model().Deep(v, 3440, 1440, image.Rectangle{}, false)
	}
}
