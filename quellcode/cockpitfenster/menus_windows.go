package main

import (
	"log"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cursorPos     = user32.NewProc("GetCursorPos")
	windowAt      = user32.NewProc("WindowFromPoint")
	ancestor      = user32.NewProc("GetAncestor")
	windowText    = user32.NewProc("GetWindowTextW")
	windowClass   = user32.NewProc("GetClassNameW")
	windowLong    = user32.NewProc("GetWindowLongW")
	setWindowLong = user32.NewProc("SetWindowLongW")
	keyState      = user32.NewProc("GetAsyncKeyState")
	inFront       = user32.NewProc("GetForegroundWindow")
	topWindow     = user32.NewProc("GetTopWindow")
	setForeground = user32.NewProc("SetForegroundWindow")
	allowFront    = user32.NewProc("AllowSetForegroundWindow")
	ownPageNames  = []string{"HomePit Menu", "Cockpitfenster", "Monitore einrichten"}
)

// nameOf reads the title of a window or, with windowClass, its class.
func nameOf(what *windows.LazyProc, h uintptr) string {
	var b [256]uint16
	n, _, _ := what.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return windows.UTF16ToString(b[:min(int(n), len(b))])
}

// ownPage tells whether this is the browser's window with one of our pages.
func ownPage(h uintptr) bool {
	if !strings.HasPrefix(nameOf(windowClass, h), "Chrome_WidgetWin") {
		return false
	}
	title := nameOf(windowText, h)
	for _, name := range ownPageNames {
		if title == name {
			return true
		}
	}
	return false
}

// pages lists the browser's windows with one of our pages.
func pages() map[uintptr]bool {
	const next = 2
	all := map[uintptr]bool{}
	h, _, _ := topWindow.Call(0)
	for n := 0; h != 0 && n < 2000; n++ {
		if ok, _, _ := windowVisible.Call(h); ok != 0 && ownPage(h) {
			all[h] = true
		}
		h, _, _ = getWindow.Call(h, next)
	}
	return all
}

// comeForward brings the page that opens next over the simulator. Windows lets only the program with the key do that, and
// the browser is another one, so its window would stay behind and only blink in the taskbar.
func comeForward(old map[uintptr]bool) {
	const noSize, noMove, noActivate = 1, 2, 0x10
	for end := time.Now().Add(12 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		for h := range pages() {
			if old[h] {
				continue
			}
			for _, after := range []uintptr{^uintptr(0), ^uintptr(1)} { // above all, then the first of the normal ones
				setWindowPos.Call(h, after, 0, 0, 0, 0, noSize|noMove|noActivate)
			}
			setForeground.Call(h)
			if now, _, _ := inFront.Call(); now != h {
				log.Print("Menü: liegt vorn, aber ohne Tastatur")
			}
			return
		}
	}
	log.Print("Menü: kein neues Fenster gefunden")
}

// raisePages keeps our own pages above the frames while there are any.
func (o *overlay) raisePages() {
	const next, exStyle, noSize, noMove, noActivate = 2, ^uintptr(19), 1, 2, 0x10
	h, _, _ := topWindow.Call(0)
	for n := 0; h != 0 && n < 2000; n++ {
		after, _, _ := getWindow.Call(h, next)
		if ok, _, _ := windowVisible.Call(h); ok != 0 && ownPage(h) {
			style, _, _ := windowLong.Call(h, exStyle)
			switch top := style&exTopmost != 0; {
			case (o.visible || o.beam.test != "") && (!top || o.above(h)):
				setWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, noSize|noMove|noActivate)
			case !o.visible && o.beam.test == "" && top: // without frames it is a window like any other
				setWindowPos.Call(h, ^uintptr(1), 0, 0, 0, 0, noSize|noMove|noActivate)
			}
		}
		h = after
	}
}

// above tells whether one of the frames lies over this window.
func (o *overlay) above(h uintptr) bool {
	const previous = 3
	for n := 0; n < 200; n++ {
		if h, _, _ = getWindow.Call(h, previous); h == 0 {
			return false
		}
		for _, l := range o.layers {
			if h == l.hwnd && !l.aside && !l.off {
				return true
			}
		}
		if o.align != nil {
			for _, l := range o.align.glass {
				if h == l.hwnd {
					return true
				}
			}
		}
		for _, l := range o.signs {
			if h == l.hwnd && o.beam.test != "" { // the picture for aligning is not transparent
				return true
			}
		}
	}
	return false
}

func (o *overlay) touched() touch {
	var t touch
	cursorPos.Call(uintptr(unsafe.Pointer(&t.at)))
	for _, l := range o.layers {
		if x, y := int(t.at.x), int(t.at.y); x >= l.at.X && x < l.at.X+l.at.W && y >= l.at.Y && y < l.at.Y+l.at.H {
			t.on = l.place
		}
	}
	if t.on != "" {
		const root = 2
		h, _, _ := windowAt.Call(uintptr(uint32(t.at.x)) | uintptr(uint32(t.at.y))<<32)
		if h, _, _ = ancestor.Call(h, root); h != 0 && ownPage(h) {
			t.on = ""
		}
	}
	pressed := func(key uintptr) bool { v, _, _ := keyState.Call(key); return v&0x8001 != 0 }
	left, right := pressed(1), pressed(2)
	t.down = left || right
	if pressed(0x1b) {
		h, _, _ := inFront.Call()
		t.escape = strings.Contains(nameOf(windowText, h), "Flight Simulator")
	}
	if m := o.middle(); m != nil {
		t.simulator = m.place
	}
	return t
}

// giveWay hides the frames that are in the way of a menu and brings them back afterwards.
func (o *overlay) giveWay() {
	var now map[string]bool
	if m := o.opt.mode("menus"); m > 0 && o.visible && o.align == nil {
		now = o.menus.step(time.Now(), o.touched(), func(place string) bool {
			if m != 1 {
				return false
			}
			l := o.layer(place)
			return l != nil && (l == o.middle() && o.paused != nil && o.paused() || o.eye.menu(l))
		})
		if time.Since(o.menus.looked) > 300*time.Millisecond {
			o.menus.looked, o.menus.covered = time.Now(), o.covered()
		}
		for place, yes := range o.menus.covered {
			now[place] = now[place] || yes && time.Now().After(o.menus.hold)
		}
	} else {
		o.menus.till = nil
	}
	for _, l := range o.layers {
		if now[l.place] && !o.opt.onAt(l.place, "menus") {
			now[l.place] = false
		}
		if l.aside == now[l.place] {
			continue
		}
		l.aside = !l.aside
		if !o.visible || l.off {
			continue
		}
		if l.aside {
			showWindow.Call(l.hwnd, 0)
			l.placeFlash(false)
		} else {
			showWindow.Call(l.hwnd, 8)
			o.lift(l)
			o.raisePages()
		}
		log.Printf("Rahmen %s tritt zurück: %v", l.place, l.aside)
	}
}

func (o *overlay) layer(place string) *layer {
	for _, l := range o.layers {
		if l.place == place {
			return l
		}
	}
	return nil
}

// menu looks whether one of the simulator's menus shows on this monitor.
func (e *eye) menu(l *layer) bool {
	if e.menuPx == nil {
		if e.menuDC, e.menuBmp, e.menuPx = bitmap(menuW, menuH); e.menuPx == nil {
			return false
		}
		const singlePoints = 3
		stretchMode.Call(e.menuDC, singlePoints)
	}
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return false
	}
	defer releaseDC.Call(0, screen)
	const copyPixels = 0x00CC0020
	if done, _, _ := stretch.Call(e.menuDC, 0, 0, menuW, menuH, screen, uintptr(int32(l.at.X)), uintptr(int32(l.at.Y)), uintptr(l.at.W), uintptr(l.at.H), copyPixels); done == 0 {
		return false
	}
	flush.Call()
	return menuIn(e.menuPx, menuW, menuH)
}
