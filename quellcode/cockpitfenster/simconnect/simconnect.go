// Package simconnect talks to the simulator without its library: which aircraft is loaded, which camera shows it, how fast
// it flies and how hard it rains. The form of the messages follows node-simconnect (LGPL-3.0), nothing is copied from it.
package simconnect

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"path"
	"strings"
	"sync"
	"time"
)

const Pipe = `\\.\pipe\Microsoft Flight Simulator\SimConnect`

// A State is what the simulator said last.
type State struct {
	Folder, Title         string // of the loaded aircraft, empty in the menu
	Camera, View, Index   int    // CAMERA STATE, CAMERA VIEW TYPE AND INDEX
	Speed, Water, WaterBy float64
	More                  [12]float64 // what else Start was asked for
}

const (
	askOpen, askDefine, askData, askSet, askEvent, askState     = 0x01, 0x0c, 0x0e, 0x10, 0x17, 0x35
	gotException, gotQuit, gotEvent, gotFile, gotData, gotState = 1, 3, 4, 6, 8, 15
	numbers, title, camera, extra                               = 1, 2, 3, 4 // definitions
	float64Type, string256Type                                  = 4, 9
	once, everySecond, onlyChanged                              = 1, 4, 1
	protocol                                                    = 5
)

var watched = [][2]string{{"CAMERA STATE", "Enum"}, {"CAMERA VIEW TYPE AND INDEX:0", "Enum"}, {"CAMERA VIEW TYPE AND INDEX:1", "Number"},
	{"AIRSPEED INDICATED", "knots"}, {"AMBIENT PRECIP STATE", "mask"}, {"AMBIENT PRECIP RATE", "millimeters of water"}}

type Link struct {
	rw   io.ReadWriteCloser
	mu   sync.Mutex
	sent uint32
	now  State
	news func(State)
	more int
}

func text(s string, n int) []byte {
	b := make([]byte, n)
	copy(b[:n-1], s)
	return b
}

func (l *Link) ask(kind uint32, parts ...any) error {
	var b bytes.Buffer
	for _, p := range parts {
		binary.Write(&b, binary.LittleEndian, p)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	head := binary.LittleEndian.AppendUint32(nil, uint32(16+b.Len()))
	for _, v := range []uint32{protocol, 0xf0000000 | kind, l.sent} {
		head = binary.LittleEndian.AppendUint32(head, v)
	}
	l.sent++
	_, err := l.rw.Write(append(head, b.Bytes()...))
	return err
}

// Start greets the simulator. more are further values, at most as many as State.More holds, with their units. They have a
// definition of their own, so that one that the simulator does not know cannot shift the others. news is called from Run at
// each change.
func Start(rw io.ReadWriteCloser, name string, more [][2]string, news func(State)) (*Link, error) {
	l := &Link{rw: rw, news: news, more: len(more)}
	const unused = uint32(0xffffffff)
	err := l.ask(askOpen, text(name, 256), uint32(0), byte(0), text("HK", 3), uint32(11), uint32(0), uint32(62651), uint32(3))
	define := func(id uint32, name, unit string, kind uint32) {
		if err == nil {
			err = l.ask(askDefine, id, text(name, 256), text(unit, 256), kind, float32(0), unused)
		}
	}
	for _, v := range watched {
		define(numbers, v[0], v[1], float64Type)
	}
	define(title, "TITLE", "", string256Type)
	for _, v := range watched[:3] {
		define(camera, v[0], v[1], float64Type)
	}
	for _, id := range []uint32{numbers, title} {
		if err == nil {
			err = l.ask(askData, id, id, uint32(0), uint32(everySecond), uint32(onlyChanged), uint32(0), uint32(0), uint32(0))
		}
	}
	for _, v := range more {
		define(extra, v[0], v[1], float64Type)
	}
	if err == nil && len(more) > 0 {
		err = l.ask(askData, uint32(extra), uint32(extra), uint32(0), uint32(everySecond), uint32(onlyChanged), uint32(0), uint32(0), uint32(0))
	}
	if err == nil {
		err = l.ask(askEvent, uint32(1), text("AircraftLoaded", 256))
	}
	if err == nil {
		err = l.ask(askState, uint32(1), text("AircraftLoaded", 256))
	}
	return l, err
}

// folder is the aircraft's folder in "...\SimObjects\Airplanes\Asobo_C172\aircraft.CFG".
func folder(file string) string {
	p := strings.Split(strings.ReplaceAll(file, `\`, "/"), "/")
	for i, s := range p {
		if strings.EqualFold(s, "airplanes") && i+1 < len(p)-1 {
			return p[i+1]
		}
	}
	if len(p) > 1 && strings.EqualFold(p[len(p)-1], "aircraft.cfg") {
		return path.Base(path.Dir(strings.Join(p, "/")))
	}
	return ""
}

func cut(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// Run reads until the simulator ends.
func (l *Link) Run() error {
	defer l.rw.Close()
	le := binary.LittleEndian
	head := make([]byte, 12)
	for {
		if _, err := io.ReadFull(l.rw, head); err != nil {
			return err
		}
		size := le.Uint32(head)
		if size < 12 || size > 1<<20 {
			return errors.New("unverständliche Antwort des Simulators")
		}
		d := make([]byte, size-12)
		if _, err := io.ReadFull(l.rw, d); err != nil {
			return err
		}
		was := l.now
		switch le.Uint32(head[8:]) {
		case gotQuit:
			return io.EOF
		case gotFile: // group, event, data, name
			if len(d) > 12 {
				l.now.Folder = folder(cut(d[12:]))
			}
		case gotState: // request, number, number, name
			if len(d) > 12 {
				l.now.Folder = folder(cut(d[12:]))
			}
		case gotData:
			if len(d) < 28 {
				continue
			}
			v := d[28:]
			switch le.Uint32(d) {
			case title:
				l.now.Title = cut(v)
			case extra:
				if len(v) == 8*l.more { // otherwise the simulator has left one out
					for i := range l.more {
						l.now.More[i] = math.Float64frombits(le.Uint64(v[i*8:]))
					}
				}
			case numbers:
				if len(v) < 8*len(watched) {
					continue
				}
				n := func(i int) float64 { return math.Float64frombits(le.Uint64(v[i*8:])) }
				l.now.Camera, l.now.View, l.now.Index = int(n(0)), int(n(1)), int(n(2))
				l.now.Speed, l.now.Water, l.now.WaterBy = n(3), n(4), n(5)
			}
		}
		if l.now != was {
			l.news(l.now)
		}
	}
}

// Show has the simulator show a camera: 2 is the cockpit, view 2 its instrument views, 1 the pilot's.
func (l *Link) Show(view, index int) error {
	return l.ask(askSet, uint32(camera), uint32(0), uint32(0), uint32(1), uint32(24), float64(2), float64(view), float64(index))
}

// Keep connects again and again. open opens the pipe.
func Keep(open func() (io.ReadWriteCloser, error), name string, more [][2]string, news func(*Link, State)) {
	for ; ; time.Sleep(5 * time.Second) {
		rw, err := open()
		if err != nil {
			continue
		}
		var l *Link
		l, err = Start(rw, name, more, func(s State) { news(l, s) })
		if err != nil {
			rw.Close()
			continue
		}
		l.Run()
		news(nil, State{})
	}
}
