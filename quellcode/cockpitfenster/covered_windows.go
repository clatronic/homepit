package main

// Another program's window over the simulator is not to be framed.

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	windowThread = user32.NewProc("GetWindowThreadProcessId")
	minimized    = user32.NewProc("IsIconic")
	dwmAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
)

func processOf(h uintptr) (id uint32) {
	windowThread.Call(h, uintptr(unsafe.Pointer(&id)))
	return id
}

// covered returns the monitors on which another program lies over the simulator. Without a simulator there are none.
func (o *overlay) covered() map[string]bool {
	type one struct {
		h, process uintptr
		at         windows.Rect
	}
	var list []one // from the top
	sim, own := uint32(0), windows.GetCurrentProcessId()
	const next, exStyle, clickThrough, noActivate, tool = 2, ^uintptr(19), 0x20, 0x08000000, 0x80
	h, _, _ := topWindow.Call(0)
	for n := 0; h != 0 && n < 2000; n++ {
		if ok, _, _ := windowVisible.Call(h); ok != 0 {
			small, _, _ := minimized.Call(h)
			style, _, _ := windowLong.Call(h, exStyle)
			var hidden uint32 // on another desktop, or an app that sleeps
			const cloaked = 14
			dwmAttribute.Call(h, cloaked, uintptr(unsafe.Pointer(&hidden)), 4)
			id := processOf(h)
			if small == 0 && hidden == 0 && id != own && style&(clickThrough|noActivate|tool) == 0 && !ownPage(h) {
				w := one{h: h, process: uintptr(id)}
				getWindowRect.Call(h, uintptr(unsafe.Pointer(&w.at)))
				list = append(list, w)
			}
			if sim == 0 && id != own && strings.HasPrefix(nameOf(windowText, h), "Microsoft Flight Simulator") && !strings.HasPrefix(nameOf(windowClass, h), "Chrome_") {
				sim = id
			}
		}
		h, _, _ = getWindow.Call(h, next)
	}
	out := map[string]bool{}
	if sim == 0 {
		return out
	}
	for _, l := range o.layers {
		for _, w := range list {
			part := shared(w.at, l.at)
			if part < .3 {
				continue
			}
			out[l.place] = uint32(w.process) != sim
			break
		}
	}
	return out
}

// shared says how much of the monitor the window covers.
func shared(r windows.Rect, d display) float64 {
	w := min(int(r.Right), d.X+d.W) - max(int(r.Left), d.X)
	h := min(int(r.Bottom), d.Y+d.H) - max(int(r.Top), d.Y)
	if w <= 0 || h <= 0 || d.W*d.H == 0 {
		return 0
	}
	return float64(w*h) / float64(d.W*d.H)
}
