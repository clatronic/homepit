package main

// The transparent windows above the simulator. Clicks go through them, and they never take the keyboard.

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"log"
	"maps"
	"math"
	"reflect"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"cockpitfenster/cockpit"
	"cockpitfenster/effekte"
	"cockpitfenster/kopf"
)

var (
	createWindow   = user32.NewProc("CreateWindowExW")
	destroyWindow  = user32.NewProc("DestroyWindow")
	defWindowProc  = user32.NewProc("DefWindowProcW")
	registerClass  = user32.NewProc("RegisterClassExW")
	updateLayered  = user32.NewProc("UpdateLayeredWindowIndirect")
	showWindow     = user32.NewProc("ShowWindow")
	setWindowPos   = user32.NewProc("SetWindowPos")
	getWindow      = user32.NewProc("GetWindow")
	getWindowRect  = user32.NewProc("GetWindowRect")
	windowVisible  = user32.NewProc("IsWindowVisible")
	peekMessage    = user32.NewProc("PeekMessageW")
	dispatch       = user32.NewProc("DispatchMessageW")
	waitMessages   = user32.NewProc("MsgWaitForMultipleObjectsEx")
	registerHotKey = user32.NewProc("RegisterHotKey")
	setAwareness   = user32.NewProc("SetProcessDpiAwarenessContext")
	createCompat   = gdi32.NewProc("CreateCompatibleDC")
	createDIB      = gdi32.NewProc("CreateDIBSection")
	selectObject   = gdi32.NewProc("SelectObject")
	deleteObject   = gdi32.NewProc("DeleteObject")
)

const (
	exTopmost, exTransparent, exTool, exLayered, exNoActivate  = 0x8, 0x20, 0x80, 0x80000, 0x08000000
	popup                                                      = 0x80000000
	wmHotKey                                                   = 0x312
	keyFrames, keyRain, keySliders, keyView, keyHead, keyAlign = 1, 2, 3, 4, 5, 6
	keyTrack, keyCentre, keyHigher, keyLower                   = 7, 8, 9, 10
)

type rect struct{ left, top, right, bottom int32 }

type message struct {
	hwnd           uintptr
	id             uint32
	wParam, lParam uintptr
	time           uint32
	pt             point
	private        uint32
}

type layeredInfo struct {
	size    uint32
	hdcDst  uintptr
	dst     *point
	extent  *point
	hdcSrc  uintptr
	src     *point
	key     uint32
	blend   *[4]byte
	flags   uint32
	changed *rect
}

// layer is one window above one monitor.
type layer struct {
	place         string
	at            display
	hwnd, dc, bmp uintptr
	pic           *picture
	room, down    int   // see effects_windows.go
	flash         flash // above it
	aside         bool  // hidden for a menu, see menus.go
	off           bool  // not wanted on this monitor
	rain          float64
	flashOf       int // the state of the glass in its picture, -1 for none
}

type overlay struct {
	dir       string
	fixed     []display // instead of the real monitors, for tests
	opt       options
	plane     *cockpit.Plane
	planes    map[string]*cockpit.Plane // where a monitor has its own
	bare      *cockpit.Plane            // bareOf without its frames
	bareOf    *cockpit.Plane
	fx        effects
	latest    func() effekte.Sim        // newer than sim, for what is fast
	press     map[string]func(*overlay) // the buttons of the features
	visible   bool
	rain      float64 // that is falling on the glass now
	sim       flight  // the one of the two below that knows the loaded aircraft
	named     func()  // gives the menu beside the clock its texts
	remote    flight  // from flyPad Remote
	own       flight  // from the simulator itself
	craft     craft   // that is loaded
	spot      *spotter
	view      func(outside bool, original string) // has the simulator change its view
	freeZoom  func(bool)                          // whether the wheel of the mouse may zoom
	eye       *eye
	scenes    map[string]scene // what lies behind each window
	light     map[string]light // on each window now
	last      steady           // the looks before
	layers    []*layer
	shown     map[string]display
	height    float64             // of the simulator's picture in degrees
	rough     time.Time           // when a frame was last drawn quickly, zero once it is fine
	do        chan func(*overlay) // work for the thread that owns the windows
	changed   func(*overlay)
	sliders   func()   // opens the page
	signs     []*layer // the numbers on the monitors
	signsTill time.Time
	align     *aligning // while the pilot puts the frames right with the mouse
	head      headwork
	shift     kopf.Shift // of the eyes
	stale     bool       // it moved while the frames were hidden
	gentle    bool       // the fine picture can wait, the head may move again
	setup     func()     // opens the page for the monitors
	beam      beamwork
	menus     aside
	paused    func() bool // the simulator's clock stands still
	missing   bool        // the monitors are not those that were set up
	said      bool        // the page for the monitors has opened for that
	gone      time.Time   // since when one is missing
	page      int         // the number of the newest one, older ones close
}

var className, _ = windows.UTF16PtrFromString("CockpitfensterRahmen")

func (o *overlay) displays() []display {
	if o.fixed != nil {
		return o.fixed
	}
	return displays()
}

// newWindow opens an empty transparent window as large as a monitor, and room pixels more above and below. It stays hidden for now.
func newWindow(room int, name string, d display) (*layer, []byte, error) {
	l := &layer{place: name, at: d, room: room, flashOf: -1}
	h := d.H + 2*room
	var px []byte
	if l.dc, l.bmp, px = bitmap(d.W, h); px == nil {
		l.close()
		return nil, nil, errors.New("kein Speicher für das Bild")
	}
	title, _ := windows.UTF16PtrFromString("Cockpitfenster " + name)
	x, y := int32(d.X), int32(l.top())
	var err error
	l.hwnd, _, err = createWindow.Call(exTopmost|exTransparent|exTool|exLayered|exNoActivate, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		popup, uintptr(x), uintptr(y), uintptr(d.W), uintptr(h), 0, 0, 0, 0)
	if l.hwnd == 0 {
		l.close()
		return nil, nil, fmt.Errorf("kein Fenster: %w", err)
	}
	return l, px, nil
}

// top is where the window begins now.
func (l *layer) top() int { return l.at.Y - l.room + l.down }

func newLayer(place string, d display, room int) (*layer, error) {
	l, px, err := newWindow(room, place, d)
	if err == nil {
		l.pic = newPicture(place, d.W, d.H+2*room, px)
	}
	return l, err
}

func (l *layer) close() {
	l.flash.close()
	if l.hwnd != 0 {
		destroyWindow.Call(l.hwnd)
	}
	if l.dc != 0 {
		deleteDC.Call(l.dc)
	}
	if l.bmp != 0 {
		deleteObject.Call(l.bmp)
	}
}

// send hands a part of the picture to Windows.
func (l *layer) send(part image.Rectangle) error {
	at, extent, zero := point{int32(l.at.X), int32(l.top())}, point{int32(l.at.W), int32(l.at.H + 2*l.room)}, point{}
	blend := [4]byte{0, 0, 255, 1} // over, with the alpha of each pixel
	r := rect{int32(part.Min.X), int32(part.Min.Y), int32(part.Max.X), int32(part.Max.Y)}
	info := layeredInfo{dst: &at, extent: &extent, hdcSrc: l.dc, src: &zero, blend: &blend, flags: 2, changed: &r}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := updateLayered.Call(l.hwnd, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return err
	}
	return nil
}

func (l *layer) redraw() {
	l.pic.paint(l.pic.all())
	if err := l.send(l.pic.all()); err != nil {
		log.Printf("Bild %s: %v", l.place, err)
	}
}

// covered tells whether another window as large as the monitor lies above this one. After a click the simulator could do that.
func (l *layer) covered() bool {
	const previous = 3
	for h, _, _ := getWindow.Call(l.hwnd, previous); h != 0; h, _, _ = getWindow.Call(h, previous) {
		var r rect
		if ok, _, _ := windowVisible.Call(h); ok == 0 || h == l.flash.hwnd {
			continue
		}
		getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		part := image.Rect(int(r.left), int(r.top), int(r.right), int(r.bottom)).Intersect(image.Rect(l.at.X, l.at.Y, l.at.X+l.at.W, l.at.Y+l.at.H))
		if part.Dx()*part.Dy() > l.at.W*l.at.H*9/10 {
			return true
		}
	}
	return false
}

func (o *overlay) lift(l *layer) {
	const noSize, noMove, noActivate = 1, 2, 0x10
	setWindowPos.Call(l.hwnd, ^uintptr(0), 0, 0, 0, 0, noSize|noMove|noActivate) // -1: above all
}

// front is where the pages open.
func (o *overlay) front() display {
	if d, ok := o.shown["mitte"]; ok {
		return d
	}
	all := o.displays()
	if i := slices.IndexFunc(all, func(d display) bool { return d.Main }); i >= 0 {
		return all[i]
	}
	return display{W: 1920, H: 1080}
}

// arrange opens a window on each monitor of the cockpit. It does nothing while the monitors stay the same.
func (o *overlay) arrange() {
	names, height := chosen(o.dir)
	all := o.displays()
	if d := o.opt.Desk; d != nil {
		names = d.names()
	}
	o.missing = o.opt.Desk != nil && !o.opt.Desk.fits(all)
	switch {
	case !o.missing || len(all) == 0:
		o.gone = time.Time{}
	case o.gone.IsZero():
		log.Print("Andere Monitore als beim Einrichten")
		o.gone = time.Now()
	case !o.said && time.Since(o.gone) > 30*time.Second: // not only asleep, and only once
		o.said = true
		go o.setup()
	}
	now := map[string]display{}
	if o.opt.Desk == nil || there(names, all) { // the others keep their places, and none that was not chosen gets a window
		now = spots(all, names, o.opt.Swap)
	}
	if reflect.DeepEqual(now, o.shown) {
		if height != o.height {
			o.height = height
			o.look(true)
		}
		return
	}
	o.height = height
	o.endAlign()
	for _, l := range o.layers {
		l.close()
	}
	o.layers, o.shown = nil, now
	o.fx.up, o.fx.flash = 0, 0
	for _, place := range allPlaces {
		d, ok := now[place]
		if !ok {
			continue
		}
		l, err := newLayer(place, d, room(d, all))
		if err != nil {
			log.Printf("Fenster %s: %v", place, err)
			continue
		}
		log.Printf("Fenster %s auf %s, %d × %d bei %d, %d", place, d.Name, d.W, d.H, d.X, d.Y)
		l.pic.light = o.shine(place).brighter(o.opt.light(place))
		l.pic.flow = o.flow()
		l.pic.glow = o.glow(place)
		l.pic.look(o.planeAt(place), taller(o.viewOf(place), l), true)
		o.dress(l)
		l.pic.running = o.wipers(place)
		l.rain = o.rainAt(place)
		l.pic.setRain(l.rain)
		l.redraw()
		o.layers = append(o.layers, l)
	}
	o.show(o.visible)
	if o.spot != nil {
		o.spot.monitors(shape(now, o.opt.Desk))
	}
}

func (o *overlay) show(on bool) {
	o.visible = on
	if on && o.stale {
		o.look(true)
	}
	for _, l := range o.layers {
		l.off = o.offAt(l.place)
		how, here := uintptr(0), on && !l.aside && !l.off
		if here {
			how = 8 // without taking the keyboard
		}
		showWindow.Call(l.hwnd, how)
		if !here {
			l.placeFlash(false)
		} else {
			o.lift(l)
		}
	}
}

// look draws all frames anew. While a slider moves a rough picture will do, the fine one follows by itself.
func (o *overlay) look(fine bool) {
	o.gentle, o.stale = false, false
	if o.rough = time.Now(); fine {
		o.rough = time.Time{}
	}
	for _, l := range o.layers {
		p := o.planeAt(l.place)
		l.pic.light = o.shine(l.place).brighter(o.opt.light(l.place))
		if v := taller(o.viewOf(l.place), l); fine {
			l.pic.slip(p, v)
			l.pic.inside = nil // it is from the old point of view
			l.pic.look(p, v, true)
			o.dress(l)
		} else {
			l.pic.follow(p, v, o.fx.inside[p])
		}
		l.redraw()
	}
}

// turn has the simulator show the view outside, or the cockpit.
func (o *overlay) turn(outside bool) { go o.view(outside, o.camera()) }

// simCockpit says whether the pilot wants the simulator's own cockpit on all monitors.
func (o *overlay) simCockpit() bool {
	return !o.craft.other() && o.opt.simCockpit()
}

// camera is the one for the view outside. The simulator's own cockpit is only there for the A320.
func (o *overlay) camera() string {
	chair := o.opt.chair() - 1
	switch m := o.opt.mode("view"); {
	case o.craft.other():
		return noseCameras[0]
	case m == viewOriginal:
		return glassCameras[chair]
	case m == viewCockpit:
		return panelCameras[chair]
	case o.sim.Seat:
		return seatCameras[chair]
	}
	return noseCameras[chair]
}

// wanted is what the pilot has set, or what the simulator says.
func (o *overlay) wanted() (visible bool, rain float64) {
	visible = o.sim.Outside // without HomePit nothing is known, and frames over the desktop would be in the way
	if m := o.opt.mode("frames"); m != 1 {
		visible = m == 2
	}
	if o.sim.Original != "" || o.simCockpit() {
		visible = false
	}
	rain = o.sim.Rain
	if m := o.opt.mode("drops"); m != 1 {
		rain = float64(m) / 2
	}
	return visible, rain
}

// neutralSeat has the settings for the neutral frames when the pilot wants them in every aircraft.
const neutralSeat = "neutral"

// seatName says for which aircraft the sliders are.
func (o *overlay) seatName() string {
	if o.opt.framesMode("") != framesPlain && o.craft.Name != "" {
		return o.craft.Name
	}
	return o.plane.Name
}

// board takes the frames and the view of the loaded aircraft.
func (o *overlay) board() {
	if o.sim = o.remote; o.craft.other() {
		o.sim = o.own
	}
	of := neutralSeat
	if o.opt.framesMode("") != framesPlain {
		of = o.craft.seat // empty as long as none is known, then the last ones stay
	}
	p, own, anew := o.framesFor(o.opt.framesMode(""), o.plane), map[string]*cockpit.Plane{}, false
	for _, place := range allPlaces {
		if m := o.opt.framesMode(place); m != o.opt.framesMode("") {
			own[place] = o.framesFor(m, o.planeAt(place))
		}
		if now := cmp.Or(own[place], p); now != o.planeAt(place) {
			anew = true
			log.Printf("Rahmen %s: %s", place, now.Name)
		}
	}
	o.plane, o.planes = p, own
	if o.opt.sit(o.opt.seatOf(of)) || anew {
		o.look(true)
	}
	o.follow()
	o.followTrack()
}

// framesFor returns the frames for a mode of "plane". last are those that show until now.
func (o *overlay) framesFor(mode int, last *cockpit.Plane) *cockpit.Plane {
	p := cockpit.Plain
	if mode == framesPlain {
		return p
	}
	if o.craft.Plane != nil {
		p = o.craft.Plane
	} else if o.craft.Busy && mode == framesOfCraft {
		p = last
	}
	if mode == framesNone {
		if o.bareOf != p {
			o.bare, o.bareOf = p.Bare(), p
		}
		p = o.bare
	}
	return p
}

func (o *overlay) planeAt(place string) *cockpit.Plane { return cmp.Or(o.planes[place], o.plane) }

// offAt tells whether nothing is to show on that monitor, or nothing yet.
func (o *overlay) offAt(place string) bool {
	return !o.opt.onAt(place, "frames") && o.opt.on("frames") ||
		o.craft.Busy && o.opt.framesMode(place) == framesOfCraft // those of the last aircraft would be wrong
}

func (o *overlay) rainAt(place string) float64 {
	if m := o.opt.modeAt(place, "drops"); m != 1 {
		return float64(m) / 2
	}
	return o.sim.Rain
}

// follow brings the windows to what is wanted.
func (o *overlay) follow() {
	visible, rain := o.wanted()
	o.rain = rain
	any, anew := len(o.layers) == 0, false
	for _, l := range o.layers {
		if r := o.rainAt(l.place); r != l.rain {
			l.rain = r
			l.pic.setRain(r)
			l.redraw()
		}
		l.pic.flow, l.pic.running = o.flow(), o.wipers(l.place)
		off := o.offAt(l.place)
		any, anew = any || !off, anew || off != l.off
	}
	if visible = visible && any; visible != o.visible || anew {
		o.show(visible)
	}
}

// wipers says how fast each one runs, left and right.
func (o *overlay) wipers(place string) [2]int {
	switch m := o.opt.modeAt(place, "wipers"); m {
	case 0:
		return [2]int{-1, -1} // they are not even there
	case 1:
		return o.sim.Wipers
	default:
		return [2]int{m - 1, m - 1}
	}
}

// moves tells whether something on the glass changes by itself.
func (o *overlay) moves() (wiping, any bool) {
	for _, l := range o.layers {
		if l.off {
			continue
		}
		wiping = wiping || l.pic.wiping()
		any = any || len(l.pic.films) > 0 || l.rain > 0
	}
	return wiping, any || wiping
}

// flow is how hard the air blows over the glass.
func (o *overlay) flow() float64 { return min(max((o.sim.Speed-40)/90, 0), 1) }

// toggle turns the frames or the rain on or off by hand. When that is what the simulator wants too, it decides again.
func (o *overlay) toggle(key string, is func() bool) {
	was := is()
	if o.opt.set(key, 1); is() == was {
		if o.opt.set(key, 2); was {
			o.opt.set(key, 0)
		}
	}
	o.follow()
}

func (o *overlay) toggleFrames() {
	if o.sim.Original != "" || o.simCockpit() { // nothing is drawn there, it would only show later
		return
	}
	o.menus.till = nil // now they are wanted
	o.toggle("frames", func() bool { v, _ := o.wanted(); return v })
}

func (o *overlay) toggleRain() {
	o.toggle("drops", func() bool { _, r := o.wanted(); return r > 0 })
}

// shine is the light on a window without the pilot's correction.
func (o *overlay) shine(place string) light {
	if m := o.opt.modeAt(place, "light"); m > 1 {
		return lights[m-2].light
	}
	if l, ok := o.light[place]; ok {
		return l
	}
	return lights[0].light
}

func (o *overlay) shineAnew() {
	if m := o.middle(); m != nil && !o.watching() {
		o.fx.daylight = o.daylightAt(m.place)
	}
	o.watch(true)
	for _, l := range o.layers {
		l.pic.setLight(o.shine(l.place).brighter(o.opt.light(l.place)))
		l.redraw()
	}
}

// watching tells whether the light on any window goes by the world outside.
func (o *overlay) watching() bool {
	for _, place := range allPlaces {
		if o.opt.modeAt(place, "light") == 1 {
			return true
		}
	}
	return false
}

// watch looks outside and lets the light follow. It goes there in steps, like the eye gets used to it.
func (o *overlay) watch(atOnce bool) {
	if !o.watching() || !o.visible || len(o.layers) == 0 {
		return
	}
	if o.light == nil {
		o.scenes, o.light, o.last = map[string]scene{}, map[string]light{}, steady{}
	}
	if atOnce {
		clear(o.last)
	}
	seen := map[string]scene{}
	for _, l := range o.layers {
		if l.aside { // a menu is not the world outside
			return
		}
		s, ok := o.eye.look(l)
		if !ok {
			continue
		}
		s = o.last.see(l.place, s, o.somewhere("flash") && (o.sim.Fx.Rain > .5 || o.sim.Fx.Cloud))
		if len(o.scenes) < len(o.layers) {
			log.Printf("Draußen %s: oben %.2f, unten %.2f", l.place, s.sky, s.ground)
		}
		o.scenes[l.place], seen[l.place] = s, s
	}
	dropBlack(seen)
	var all scene
	n := 0.
	for place := range o.scenes {
		s, ok := seen[place]
		if !ok {
			delete(o.scenes, place)
			continue
		}
		n++
		all.sky, all.ground = all.sky.mix(s.sky, 1/n), all.ground.mix(s.ground, 1/n)
	}
	if n == 0 {
		return
	}
	o.fx.daylight = daylight(all.sky.mix(all.ground, .4))
	for _, l := range o.layers {
		s, ok := o.scenes[l.place]
		if !ok {
			s = all
		}
		to, now := lightOf(all, s), o.shine(l.place)
		if _, known := o.light[l.place]; !to.far(now) && known {
			continue
		} else if known && !atOnce {
			to = now.mix(to, .4)
		}
		o.light[l.place] = to
		if o.opt.modeAt(l.place, "light") != 1 {
			continue
		}
		l.pic.setLight(to.brighter(o.opt.light(l.place)))
		l.redraw()
	}
}

// wish does what the page asks for.
func (o *overlay) wish(v wish) state {
	changed := maps.Clone(v.Choice)
	if changed == nil {
		changed = map[string]int{}
	}
	for key, m := range v.Choice {
		o.opt.set(key, m)
	}
	for key, l := range v.Level {
		o.opt.setLevel(key, l)
	}
	for place, w := range v.Own {
		o.opt.setAt(place, w)
		for key, m := range w.Choice {
			changed[key] = m
		}
	}
	if v.Own != nil || v.Choice != nil || v.Level != nil {
		o.fx.flash, o.fx.up = -1, math.NaN() // both are placed anew
	}
	o.followHead()
	if v.Track != nil {
		o.changeTrack(func(t *track) { *t = t.with(v.Track) })
	}
	if f := o.press[v.Press]; f != nil {
		f(o)
	}
	o.board()
	o.freeZoom(o.opt.zooms())
	_, glow := changed["glow"]
	if _, head := changed["head"]; glow || head {
		o.look(true)
	}
	_, view := v.Choice["view"]
	if _, chair := v.Choice["chair"]; (view || chair) && (o.sim.Outside || slices.Contains(cabinCameras, o.sim.Camera)) && o.camera() != o.sim.Camera && v.Outside == nil && v.Cabin == "" {
		o.turn(true)
	}
	if _, ok := changed["light"]; ok {
		o.shineAnew()
	}
	if v.Outside != nil {
		o.turn(*v.Outside)
	}
	if v.Lang != "" {
		if err := setLanguage(o.dir, v.Lang); err != nil {
			log.Printf("Sprache: %v", err)
		}
		if o.named != nil {
			go o.named()
		}
	}
	if slices.Contains(cabinCameras, v.Cabin) {
		go o.view(true, v.Cabin)
	}
	if v.All != nil || v.Level != nil || v.Choice != nil || v.Own != nil {
		o.menus.hold = time.Now().Add(4 * time.Second) // to see what it does
	}
	if v.All != nil && (v.Of == "" || v.Of == o.opt.Of) { // not when another one has come in between
		o.opt.All = v.All.Within()
		o.opt.Each = map[string]cockpit.Adjust{}
		for _, place := range allPlaces {
			if a := v.Each[place].Within(); a != (cockpit.Adjust{}) {
				o.opt.Each[place] = a
			}
		}
		o.look(false)
	}
	s := state{options: o.opt.copy(), Visible: o.visible, Rain: o.rain > 0, Sim: o.sim, Height: o.height, Most: cockpit.Most, Page: o.page, Missing: o.missing, Features: featuresNow(o.craft, o.opt.mode("plane")), Plane: o.seatName(), Cabin: o.sim.Sim && !o.craft.other(), Nose: o.sim.Sim && !o.sim.Seat && !o.craft.other()}
	s.Aligning = o.align != nil
	s.Track = tracker.state(o.opt.track())
	s.Notes = map[string]string{"head": o.headNote()}
	form := shape(o.shown, o.opt.Desk)
	for _, place := range allPlaces {
		if _, ok := o.shown[place]; ok {
			s.Places = append(s.Places, place)
		}
	}
	s.Shape = fmt.Sprintf("%d %.2f %.1f", len(o.shown), form, o.height)
	if v.Pictures {
		s.Pictures = previews(o.opt, o.framesFor(o.opt.mode("plane"), o.plane), form, o.shown, o.height)
	}
	s.Choice, s.Level = map[string]int{}, map[string]float64{}
	for _, f := range features {
		s.Choice[f.Key] = o.opt.mode(f.Key)
		if f.Level != nil {
			s.Level[f.Key] = o.opt.level(f.Key)
		}
	}
	if s.Each == nil {
		s.Each = map[string]cockpit.Adjust{}
	}
	return s
}

// run owns the windows. Windows sends their messages only to the thread that made them.
func (o *overlay) run() {
	runtime.LockOSThread()
	class := struct {
		size, style                        uint32
		proc                               uintptr
		clsExtra, wndExtra                 int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		small                              uintptr
	}{proc: defWindowProc.Addr(), name: className}
	class.size = uint32(unsafe.Sizeof(class))
	if ok, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		log.Printf("Fensterklasse: %v", err)
	}
	const controlAlt = 1 | 2 | 0x4000 // once per press
	for id, key := range map[uintptr]uintptr{keyFrames: 'F', keyRain: 'R', keySliders: 'E', keyView: 'A', keyHead: 'K', keyAlign: 'J'} {
		if ok, _, err := registerHotKey.Call(0, id, controlAlt, key); ok == 0 {
			log.Printf("Strg+Alt+%c ist schon vergeben: %v", rune(key), err)
		}
	}
	const again = controlAlt &^ 0x4000 // also while it is held down
	for _, k := range []struct {
		id, how, key uintptr
		name         string
	}{{keyTrack, controlAlt, 'H', "H"}, {keyCentre, controlAlt, 'M', "M"}, {keyHigher, again, 0x21, "Bild auf"}, {keyLower, again, 0x22, "Bild ab"}} {
		if ok, _, err := registerHotKey.Call(0, k.id, k.how, k.key); ok == 0 {
			log.Printf("Strg+Alt+%s ist schon vergeben: %v", k.name, err)
		}
	}
	o.visible, o.rain = o.wanted()
	o.freeZoom(o.opt.zooms())
	o.arrange()
	o.changed(o)
	o.eye, o.fx.daylight = newEye(), 1
	o.shineAnew()
	o.head.wake, _ = windows.CreateEvent(nil, 0, 0, nil)
	o.press["head"] = func(o *overlay) {
		if t := o.head.track; t != nil {
			t.Center()
		}
	}
	o.press["align"] = (*overlay).toggleAlign
	o.press["centre"] = func(*overlay) { tracker.center() }
	o.press["opentrack"] = func(*overlay) { go tracker.fetch() }
	o.followHead()
	o.followTrack()
	frame := 66 * time.Millisecond
	last, looked, seen := time.Now(), time.Now(), time.Time{}
	for {
		pause := 250 * time.Millisecond
		wiping, moves := o.moves()
		if frame = 66 * time.Millisecond; wiping { // 15 pictures a second are enough for drops, not for a wiper
			frame = 33 * time.Millisecond
		}
		if moves && o.visible {
			pause = max(frame-time.Since(last), time.Millisecond)
		}
		if o.rough.IsZero() || o.gentle {
			o.live()
			pause = max(min(pause, o.fx.next), time.Millisecond)
		}
		if o.visible && o.opt.on("menus") || o.align != nil {
			pause = min(pause, 100*time.Millisecond)
		}
		waitMessages.Call(1, uintptr(unsafe.Pointer(&o.head.wake)), uintptr(pause.Milliseconds()), 0x4ff, 4)
		var m message
		for {
			if ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); ok == 0 {
				break
			}
			if m.id == wmHotKey {
				switch m.wParam {
				case keyFrames:
					o.toggleFrames()
				case keyRain:
					o.toggleRain()
				case keyView:
					o.turn(!o.sim.Outside)
				case keyHead:
					if o.opt.on("head") {
						o.opt.set("head", 0)
					} else {
						o.opt.set("head", cmp.Or(o.opt.Head, 2))
					}
					o.followHead()
					o.followTrack()
				case keyTrack:
					o.changeTrack(func(t *track) { t.On = !t.On })
				case keyCentre:
					tracker.center()
				case keyHigher:
					o.changeTrack(func(t *track) { t.High++ })
				case keyLower:
					o.changeTrack(func(t *track) { t.High-- })
				case keyAlign:
					o.toggleAlign()
				case keySliders:
					go o.sliders()
				}
				o.changed(o)
			}
			o.alignMouse(&m)
			dispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
		for more := true; more; {
			select {
			case f := <-o.do:
				f(o)
				o.changed(o)
			default:
				more = false
			}
		}
		if passed := time.Since(last); o.headMoved(passed) {
			last = time.Now()
		}
		o.alignStep()
		o.giveWay()
		still := 300 * time.Millisecond
		if o.gentle {
			still = 900 * time.Millisecond
		}
		if !o.rough.IsZero() && time.Since(o.rough) > still {
			o.look(true)
			o.changed(o)
		}
		if passed := time.Since(last); passed >= frame {
			if moves && o.visible {
				for _, l := range o.layers {
					if l.off {
						continue
					}
					parts := l.pic.move(min(passed.Seconds(), .2))
					var all image.Rectangle
					for _, r := range parts {
						l.pic.paint(r)
						if all = all.Union(r); len(parts) <= 60 {
							l.send(r)
						}
					}
					if len(parts) > 60 { // one large part is cheaper than very many small ones
						l.send(all)
					}
				}
			}
			last = time.Now()
		}
		if (o.rough.IsZero() || o.gentle) && o.visible && time.Since(seen) >= 1500*time.Millisecond {
			seen = time.Now()
			first := len(o.light) == 0
			o.watch(first)
			if first && len(o.light) > 0 {
				log.Printf("Licht in %v angepasst", time.Since(seen))
			}
		}
		if time.Since(looked) >= time.Second {
			looked = time.Now()
			o.arrange()
			o.cover()
			o.raisePages()
			if o.signs != nil && looked.After(o.signsTill) {
				o.clearNumbers()
			}
			for _, l := range o.layers {
				if o.visible && !l.aside && !l.off && o.align == nil && o.beam.test == "" && l.covered() {
					o.lift(l)
					if o.fx.flash > 0 && o.opt.onAt(l.place, "flash") {
						l.placeFlash(true)
					}
				}
			}
		}
	}
}
