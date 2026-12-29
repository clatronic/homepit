// Cockpitfenster lays the window frames of the aircraft over the simulator, on each monitor from its own point of view.
// SPDX-License-Identifier: GPL-3.0
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"

	"cockpitfenster/cockpit"
	"cockpitfenster/effekte"
	"cockpitfenster/simconnect"
)

//go:embed flypad.ico
var trayIcon []byte

func tell(text string) {
	log.Print(text)
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("HomePit")
	windows.MessageBox(0, t, c, windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
}

func main() {
	test := flag.String("monitore", "", "nur zum Testen: Breite,Höhe,X,Y;...")
	quiet := flag.Bool("still", false, "ohne Begrüßung")
	remote := flag.String("flypad", "http://localhost:8390", "nur zum Testen: Adresse von flyPad Remote")
	film := flag.String("film", "", "nur zum Testen: Video statt Webcam")
	bakeOne := flag.String("rahmen", "", "intern: Rahmen für dieses Flugzeug erzeugen")
	title := flag.String("lackierung", "", "intern")
	table := flag.String("tisch", "", "intern")
	sim2020 := flag.String("simulator", "", "nur zum Testen: Ordner mit Community und Official")
	leave := flag.Bool("abmelden", false, "intern: Headtracking aus Windows austragen, beim Deinstallieren")
	flag.Parse()
	if exe, err := os.Executable(); err == nil && headCamera(exe) {
		runHeadCamera(*film, *quiet)
		return
	}
	roots, cache := packages(*sim2020)
	if *bakeOne != "" {
		bakeHere(roots, cache, *bakeOne, *title, *table)
		return
	}
	perMonitor := ^uintptr(3) // -4: real pixels on every monitor
	setAwareness.Call(perMonitor)

	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "FlyPadRemote")
	if *leave {
		forgetTrack(filepath.Join(dir, "trackir"))
		return
	}
	os.MkdirAll(dir, 0o755)
	name, _ := windows.UTF16PtrFromString("CockpitfensterLaeuft")
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS && replaceOther() {
		windows.CloseHandle(h)
		h, err = windows.CreateMutex(nil, false, name)
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(h) // this message must not count as running
		if *quiet {            // flyPad Remote starts it, and it need not know whether it runs
			return
		}
		tell(say(language(dir, windowsLanguage()), "HomePit läuft schon. Du findest es unten rechts neben der Uhr."))
		return
	}
	if f, err := os.Create(filepath.Join(dir, "cockpitfenster.txt")); err == nil {
		log.SetOutput(io.Writer(f))
	}

	o := &overlay{dir: dir, plane: cockpit.Plain, press: map[string]func(*overlay){}, opt: loadOptions(dir), do: make(chan func(*overlay), 16)}
	o.head.film = *film
	defer tracker.quit()
	sim := &simulator{base: *remote, dir: dir, news: func(f flight) { o.do <- func(o *overlay) { o.remote = f; o.board() } }}
	o.paused, o.freeZoom = sim.paused, sim.freeZoom
	o.press["wheel"] = func(*overlay) { sim.zoomBack() }
	o.spot = newSpotter(&spotter{roots: roots, cache: cache, dial: simconnect.Dial, bake: bakeApart(*sim2020), calm: 1500 * time.Millisecond,
		news: func(c craft, f flight) { o.do <- func(o *overlay) { o.craft, o.own = c, f; o.board() } }})
	o.view = func(outside bool, original string) {
		if o.spot.other() {
			o.spot.view(outside)
		} else {
			sim.view(outside, original)
		}
	}
	o.latest = func() effekte.Sim {
		if o.craft.other() { // only the windows' own thread asks
			return o.spot.latest()
		}
		return sim.latest()
	}
	in := func(text string) string { return say(language(dir, windowsLanguage()), text) }
	o.press["plane"] = func(o *overlay) {
		height := o.height
		go func() { // looks for a free view, that takes some seconds
			if err := o.spot.setUp(height); err != nil {
				tell(say(language(dir, windowsLanguage()), "Der Blick nach draußen ließ sich nicht einrichten: {0}", in(err.Error())))
			}
		}()
	}
	for i, one := range strings.Split(*test, ";") {
		d := display{Name: fmt.Sprintf("TEST%d", i+1)}
		if n, _ := fmt.Sscanf(one, "%d,%d,%d,%d", &d.W, &d.H, &d.X, &d.Y); n == 4 {
			o.fixed = append(o.fixed, d)
		}
	}
	ended := make(chan struct{}, 1)
	run := systray.Run
	if *quiet {
		run = func(ready, _ func()) { ready(); <-ended }
	}
	o.press["end"] = func(*overlay) { // HomePit ends
		if *quiet {
			select {
			case ended <- struct{}{}:
			default:
			}
		}
	}
	run(func() {
		// HomePit already has a symbol next to the clock when it starts this program. Two of them with different menus confuse.
		var sliders, monitors *systray.MenuItem
		ticks := func(*overlay) {}
		if !*quiet {
			systray.SetIcon(trayIcon)
			systray.SetTooltip("HomePit")
			sliders = systray.AddMenuItem(in(menuSettings), "")
			monitors = systray.AddMenuItem(in(menuScreens), "")
			align := systray.AddMenuItem(in(menuAlign), "")
			view := systray.AddMenuItem(in(menuView), "")
			systray.AddSeparator()
			on := systray.AddMenuItemCheckbox(in(menuFrames), "", o.opt.on("frames"))
			rain := systray.AddMenuItemCheckbox(in(menuRain), "", false)
			systray.AddSeparator()
			end := systray.AddMenuItem(in(menuEnd), "")

			tick := func(m *systray.MenuItem, v bool) {
				if v {
					m.Check()
				} else {
					m.Uncheck()
				}
			}
			o.named = func() { // after another language
				for m, text := range map[*systray.MenuItem]string{sliders: menuSettings, monitors: menuScreens, align: menuAlign, view: menuView, on: menuFrames, rain: menuRain, end: menuEnd} {
					m.SetTitle(in(text))
				}
			}
			go func() { // the language may also be chosen in the rest of HomePit
				for shown := language(dir, windowsLanguage()); ; {
					time.Sleep(2 * time.Second)
					if l := language(dir, windowsLanguage()); l != shown {
						shown = l
						o.named()
					}
				}
			}()
			ticks = func(o *overlay) { tick(on, o.visible); tick(rain, o.rain > 0) }
			each := func(m *systray.MenuItem, f func(*overlay)) {
				go func() {
					for range m.ClickedCh {
						o.do <- f
					}
				}()
			}
			each(on, func(o *overlay) { o.toggleFrames() })
			each(view, func(o *overlay) { o.turn(!o.sim.Outside) })
			each(align, (*overlay).toggleAlign)
			each(rain, func(o *overlay) { o.toggleRain() })
			go func() { <-end.ClickedCh; systray.Quit() }()
		}
		saved, failed, tried := o.opt.copy(), o.opt.copy(), time.Time{}
		o.changed = func(o *overlay) {
			ticks(o)
			if !reflect.DeepEqual(saved, o.opt) && o.rough.IsZero() { // not at every step of a slider
				if time.Since(tried) < 30*time.Second && reflect.DeepEqual(failed, o.opt) { // saving waits for a locked file
					return
				}
				next := o.opt.copy()
				if err := next.save(dir); err != nil {
					failed, tried = next, time.Now()
					log.Printf("Einstellungen: %v", err)
				} else {
					saved = next
				}
			}
		}
		address, err := control(func(v wish) state {
			back := make(chan state, 1)
			o.do <- func(o *overlay) { back <- o.wish(v) }
			return <-back
		}, setupper{flypad{*remote, dir}, func(f func(*overlay)) { o.do <- f }})
		if err != nil {
			log.Printf("Regler: %v", err)
			o.sliders, o.setup = func() {}, func() {}
			go o.run()
			go sim.run()
			go o.spot.run()
			return
		}
		// flyPad Remote shows the same pages, also on the tablet.
		if err := os.WriteFile(filepath.Join(dir, "cockpitfenster.url"), []byte(address), 0o600); err != nil {
			log.Printf("Adresse für flyPad Remote: %v", err)
		}
		cache, err := os.UserCacheDir()
		if err != nil {
			cache = os.TempDir()
		}
		open := func(name, view string, w, h int) {
			where, number := make(chan display, 1), make(chan int, 1)
			o.do <- func(o *overlay) { o.page++; number <- o.page; where <- o.front() }
			on, n := <-where, <-number
			old := pages()
			allowFront.Call(uintptr(^uint32(0))) // any program, here the browser
			go comeForward(old)
			if (flypad{*remote, dir}).menu(view, on) == nil { // the same menu as everywhere, with this page in it
				return
			}
			openPage(fmt.Sprintf("%s%s#%d", address, name, n), filepath.Join(cache, "FlyPadRemote"), on, w, h)
		}
		show := func() { open("", "win", 900, 860) }
		o.setup = func() { open("aufbau", "win-aufbau", 860, 1000) }
		first := o.opt.Desk == nil
		o.sliders = show
		go o.run()
		go sim.run()
		go o.spot.run()
		if !*quiet {
			systray.SetOnTapped(func() { go show() })
			go func() {
				for range sliders.ClickedCh {
					show()
				}
			}()
			go func() {
				for range monitors.ClickedCh {
					o.setup()
				}
			}()
		}
		if *test != "" {
			log.Print(address)
		}
		if !*quiet && first {
			go o.setup()
		} else if !*quiet {
			go show()
		}
	}, nil)
}
