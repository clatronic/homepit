package kopf

import (
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

func load(t testing.TB, file string) Picture {
	f, err := os.Open(file)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	m := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(m, m.Bounds(), src, src.Bounds().Min, draw.Src)
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+2] = m.Pix[i+2], m.Pix[i]
	}
	return Picture{m.Rect.Dx(), m.Rect.Dy(), m.Stride, m.Pix}
}

func TestFind(t *testing.T) {
	file := os.Getenv("GESICHT")
	if file == "" {
		t.Skip("GESICHT nennt kein Bild")
	}
	p := load(t, file)
	f := &finder{}
	for range 3 {
		got, ok := f.find(p)
		t.Logf("%v %.1f", ok, got)
		where, miss := solve(got, float64(p.W)/2, float64(p.H)/2, 1.37*float64(p.H), nil)
		t.Logf("%.2f, daneben %.2f", where, miss)
	}
}

func BenchmarkFind(b *testing.B) {
	p := load(b, os.Getenv("GESICHT"))
	f := &finder{}
	b.Run("ganz", func(b *testing.B) {
		for range b.N {
			f.last = nil
			f.find(p)
		}
	})
	b.Run("nah", func(b *testing.B) {
		for range b.N {
			f.find(p)
		}
	})
}

// A head that is looked at from a known place has to be found there.
func TestSolve(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		z := 45 + rng.Float64()*60
		is := place{vec{(rng.Float64() - .5) * z * .8, (rng.Float64() - .5) * z * .4, z}, (rng.Float64() - .5) * .7, (rng.Float64() - .5) * 1.4, (rng.Float64() - .5) * .6}
		const focus = 493.
		px := is.seen(focus)
		f := face{h: 13 * focus / z}
		for i := range f.at {
			f.at[i] = [2]float64{px[i*2] + 320, px[i*2+1] + 180}
		}
		got, miss := solve(f, 320, 180, focus, nil)
		if d := got.at.sub(is.at).len(); d > 5 || miss > 2 {
			t.Fatalf("%.2f statt %.2f, %.2f cm, daneben %.2f", got, is, d, miss)
		}
	}
	_ = math.Pi
}
