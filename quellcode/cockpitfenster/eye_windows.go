package main

// The eye looks at what the simulator shows behind the glass, a few hundred single points once in a while.

import "unsafe"

var (
	stretch     = gdi32.NewProc("StretchBlt")
	stretchMode = gdi32.NewProc("SetStretchBltMode")
	getDC       = user32.NewProc("GetDC")
	releaseDC   = user32.NewProc("ReleaseDC")
)

type eye struct {
	dc, bmp uintptr
	px      []byte

	menuDC, menuBmp uintptr // see menus_windows.go
	menuPx          []byte
}

func newEye() *eye {
	e := &eye{}
	e.dc, e.bmp, e.px = bitmap(eyeW, eyeH)
	const singlePoints = 3
	stretchMode.Call(e.dc, singlePoints)
	return e
}

// look returns the mean colours behind the glass of this window.
func (e *eye) look(l *layer) (s scene, ok bool) {
	if e.px == nil {
		return s, false
	}
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return s, false
	}
	defer releaseDC.Call(0, screen)
	const copyPixels = 0x00CC0020
	// Only what the monitor itself shows. The window is a little taller, but above the monitor there is nothing to copy.
	x, y := int32(l.at.X), int32(l.at.Y)
	if done, _, _ := stretch.Call(e.dc, 0, 0, eyeW, eyeH, screen, uintptr(x), uintptr(y), uintptr(l.at.W), uintptr(l.at.H), copyPixels); done == 0 {
		return s, false
	}
	flush.Call()
	return l.pic.outside(e.px, eyeW, eyeH)
}

// glance returns how bright the sky is in a small strip of the picture. It is quick, so that it can follow lightning.
func (e *eye) glance(l *layer) (bright float64, ok bool) {
	if e.px == nil || l == nil {
		return 0, false
	}
	screen, _, _ := getDC.Call(0)
	if screen == 0 {
		return 0, false
	}
	defer releaseDC.Call(0, screen)
	const copyPixels = 0x00CC0020
	w, h := l.at.W/4, l.at.H/40
	x, y := l.at.X+l.at.W/2-w/2, l.at.Y+l.at.H*3/10
	if done, _, _ := stretch.Call(e.dc, 0, 0, eyeW, eyeH, screen, uintptr(int32(x)), uintptr(int32(y)), uintptr(w), uintptr(h), copyPixels); done == 0 {
		return 0, false
	}
	flush.Call()
	for i := 0; i+3 < len(e.px); i += 4 {
		bright += tone{float64(e.px[i]), float64(e.px[i+1]), float64(e.px[i+2])}.value()
	}
	return bright / 255 / (eyeW * eyeH), true
}

var flush = gdi32.NewProc("GdiFlush")

func bitmap(w, h int) (dc, bmp uintptr, px []byte) {
	dc, _, _ = createCompat.Call(0)
	head := struct {
		size                 uint32
		w, h                 int32
		planes, bits         uint16
		compression, image   uint32
		perX, perY           int32
		used, important, pad uint32
	}{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ = createDIB.Call(dc, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return dc, bmp, nil
	}
	selectObject.Call(dc, bmp)
	return dc, bmp, unsafe.Slice((*byte)(bits), w*h*4)
}
