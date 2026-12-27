// Package kopfkamera runs on the PC that has the webcam, a laptop for example. It finds the pilot's head and tells Cockpitfenster on
// the simulator's PC where it is. The picture never leaves this PC.
package kopfkamera

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"cockpitfenster/kopf"
)

//go:embed kopf.ico
var icon []byte

//go:embed page.html
var page []byte

type choice struct {
	Camera string // empty is the first one
	Off    bool
}

type app struct {
	mu     sync.Mutex
	set    choice
	file   string // of the settings
	film   string
	track  *kopf.Tracker
	send   *kopf.Sender
	stop   chan struct{}
	done   chan struct{}
	small  *image.RGBA // the newest picture
	face   bool
	asked  time.Time // when the page last wanted a picture
	drawn  time.Time
	list   []string
	listed time.Time
}

func tell(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("HomePit")
	windows.MessageBox(0, t, c, windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND)
}

// Run is the whole program. say puts a text into the pilot's language, words does it for the page.
func Run(dir, film string, quiet bool, say func(string, ...string) string, words func([]byte) []byte) {
	a := &app{file: filepath.Join(dir, "kopfkamera.json"), film: film, track: &kopf.Tracker{}}
	if data, err := os.ReadFile(a.file); err == nil {
		json.Unmarshal(data, &a.set)
	}
	a.set.Off = false
	var err error
	if a.send, err = kopf.Send(); errors.Is(err, windows.WSAEADDRINUSE) {
		tell(say("Die Kopfkamera läuft schon. Du findest sie unten rechts neben der Uhr."))
		return
	} else if err != nil {
		log.Print(err)
	}
	address, err := a.serve(words(page))
	if err != nil {
		tell(say("Die Kopfkamera kann nicht starten: {0}", err.Error()))
		return
	}
	if film != "" {
		log.Print(address)
	}
	a.run()
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip("HomePit")
		show := systray.AddMenuItem(say("Kamerabild und Einstellungen"), "")
		systray.AddSeparator()
		end := systray.AddMenuItem(say("Beenden"), "")
		systray.SetOnTapped(func() { go openPage(address, dir) })
		go func() {
			for range show.ClickedCh {
				openPage(address, dir)
			}
		}()
		go func() { <-end.ClickedCh; systray.Quit() }()
		if !quiet {
			go openPage(address, dir)
		}
	}, a.halt)
}

func (a *app) run() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop != nil || a.set.Off {
		return
	}
	stop, done := make(chan struct{}), make(chan struct{})
	a.stop, a.done = stop, done
	name := a.set.Camera
	go func() {
		defer close(done)
		a.track.Watch(name, a.film, stop, func(p kopf.Picture, o kopf.Pose) {
			a.send.Give(o)
			a.keep(p, o.OK)
		})
	}()
}

func (a *app) halt() {
	a.mu.Lock()
	stop, done := a.stop, a.done
	a.stop, a.small = nil, nil
	a.mu.Unlock()
	if stop != nil {
		close(stop)
		select {
		case <-done:
		case <-time.After(4 * time.Second):
		}
		a.mu.Lock()
		a.small = nil // the last one may have come after that
		a.mu.Unlock()
	}
}

// keep makes a small copy for the page, only while somebody looks at it.
func (a *app) keep(p kopf.Picture, face bool) {
	a.mu.Lock()
	a.face = face
	want := time.Since(a.asked) < 2*time.Second && time.Since(a.drawn) > 90*time.Millisecond
	a.mu.Unlock()
	if !want {
		return
	}
	w := min(p.W, 480)
	h := w * p.H / p.W
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w { // like in a mirror
			i, j := (y*p.H/h)*p.Stride+((w-1-x)*p.W/w)*4, y*m.Stride+x*4
			m.Pix[j], m.Pix[j+1], m.Pix[j+2], m.Pix[j+3] = p.Px[i+2], p.Px[i+1], p.Px[i], 255
		}
	}
	a.mu.Lock()
	a.small, a.drawn = m, time.Now()
	a.mu.Unlock()
}

type state struct {
	choice
	Cameras []string
	Running string // the camera in use
	Fault   string
	Face    bool
	To      string // the PC that listens
}

func (a *app) state() state {
	s := a.track.State()
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.listed) > 5*time.Second {
		a.list, a.listed = kopf.Cameras(), time.Now()
		slices.Sort(a.list)
		a.list = slices.Compact(a.list)
	}
	return state{a.set, a.list, s.Camera, s.Fault, a.face && s.Camera != "", a.send.To()}
}

func (a *app) serve(page []byte) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host, key := l.Addr().String(), rand.Text()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /"+key+"/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Write(page)
	})
	mux.HandleFunc("GET /"+key+"/bild", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		m := a.small
		a.asked = time.Now()
		a.mu.Unlock()
		if m == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var b bytes.Buffer
		jpeg.Encode(&b, m, &jpeg.Options{Quality: 75})
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(b.Bytes())
	})
	mux.HandleFunc("/"+key+"/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var c choice
			if r.Header.Get("Origin") != "http://"+host || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&c) != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			a.halt()
			a.mu.Lock()
			a.set = c
			a.mu.Unlock()
			data, _ := json.Marshal(c)
			if err := os.WriteFile(a.file, data, 0o600); err != nil {
				log.Print(err)
			}
			a.run()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.state())
	})
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	}))
	return "http://" + host + "/" + key + "/", nil
}

func openPage(address, dir string) {
	var cmd *exec.Cmd
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			file, _, err := k.GetStringValue("")
			k.Close()
			if _, there := os.Stat(file); err == nil && there == nil && cmd == nil {
				cmd = exec.Command(file, "--app="+address, "--user-data-dir="+filepath.Join(dir, "KopfkameraFenster"), "--no-first-run", "--no-default-browser-check",
					"--disable-background-mode", "--hide-crash-restore-bubble", fmt.Sprintf("--window-size=%d,%d", 520, 800))
			}
		}
	}
	if cmd == nil {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	}
	if err := cmd.Start(); err != nil {
		log.Print(err)
		return
	}
	go cmd.Wait()
}
