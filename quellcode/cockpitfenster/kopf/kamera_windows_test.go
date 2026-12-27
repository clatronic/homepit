package kopf

import (
	"os"
	"sync"
	"testing"
	"time"
)

// FILM names a video that takes the place of the camera.
func TestKamera(t *testing.T) {
	film := os.Getenv("FILM")
	if film == "" {
		t.Skip("FILM nennt kein Video")
	}
	t.Logf("Kameras: %q", Cameras())
	k, stop := &Tracker{}, make(chan struct{})
	n, faces, began, once := 0, 0, time.Now(), sync.Once{}
	end := func() { once.Do(func() { close(stop) }) }
	go func() {
		time.Sleep(2500 * time.Millisecond)
		t.Logf("%+v", k.State())
		time.Sleep(20 * time.Second)
		end()
	}()
	k.Watch("", film, stop, func(p Picture, o Pose) {
		if n++; o.OK {
			faces++
		}
		if n%50 == 1 {
			t.Logf("%d × %d, %v %.1f", p.W, p.H, o.OK, o.at)
		}
		if n == 200 {
			end()
		}
	})
	t.Logf("%d Bilder, %d Gesichter in %v", n, faces, time.Since(began))
	if faces < 190 {
		t.Fail()
	}
}

func TestOhneKamera(t *testing.T) {
	k, stop := &Tracker{}, make(chan struct{})
	go func() { time.Sleep(time.Second); t.Logf("%+v", k.State()); close(stop) }()
	k.Watch("gibt es nicht", "", stop, func(Picture, Pose) {})
}
