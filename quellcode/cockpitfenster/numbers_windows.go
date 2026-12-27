package main

import (
	"image"
	"log"
	"strconv"
	"strings"
	"time"
)

// number is the one that Windows shows in its settings, too.
func (d display) number() int {
	n, _ := strconv.Atoi(d.Name[strings.LastIndexFunc(d.Name, func(r rune) bool { return r < '0' || r > '9' })+1:])
	return n
}

// numbers shows for a few seconds on every monitor which one it is.
func (o *overlay) numbers() {
	o.clearNumbers()
	o.signsTill = time.Now().Add(6 * time.Second)
	for _, d := range o.displays() {
		l, px, err := newWindow(0, "Nummer", d)
		if err != nil {
			log.Printf("Nummer: %v", err)
			continue
		}
		drawNumber(px, d.W, d.H, d.number())
		if err := l.send(image.Rect(0, 0, d.W, d.H)); err != nil {
			log.Printf("Nummer: %v", err)
		}
		showWindow.Call(l.hwnd, 8)
		o.lift(l)
		o.signs = append(o.signs, l)
	}
}

func (o *overlay) clearNumbers() {
	for _, l := range o.signs {
		l.close()
	}
	o.signs, o.beam.test = nil, ""
}
