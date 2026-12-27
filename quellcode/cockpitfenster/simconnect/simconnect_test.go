package simconnect

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math"
	"net"
	"os"
	"testing"
	"time"
)

type tape struct{ bytes.Buffer }

func (*tape) Close() error { return nil }

// The messages must be those of node-simconnect, which is proven against the simulator. testdata was made with it.
func TestSameAsNode(t *testing.T) {
	want, err := os.ReadFile("testdata/node.hex")
	if err != nil {
		t.Fatal(err)
	}
	var b tape
	l, err := Start(&b, "Cockpitfenster", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Show(2, 7)
	if got := hex.EncodeToString(b.Bytes()); got != string(bytes.TrimSpace(want)) {
		os.WriteFile("/tmp/got.hex", []byte(got), 0o644)
		t.Fatal("other bytes")
	}
}

func say(w io.Writer, kind uint32, parts ...any) {
	var b bytes.Buffer
	for _, p := range parts {
		binary.Write(&b, binary.LittleEndian, p)
	}
	binary.Write(w, binary.LittleEndian, []uint32{uint32(12 + b.Len()), protocol, kind})
	w.Write(b.Bytes())
}

func TestAnswers(t *testing.T) {
	a, b := net.Pipe()
	go io.Copy(io.Discard, b)
	got := make(chan State, 9)
	l, err := Start(a, "x", nil, func(s State) { got <- s })
	if err != nil {
		t.Fatal(err)
	}
	end := make(chan error, 1)
	go func() { end <- l.Run() }()
	next := func() State {
		select {
		case s := <-got:
			return s
		case <-time.After(3 * time.Second):
			t.Fatal("nothing came")
			return State{}
		}
	}
	say(b, gotState, uint32(1), uint32(0), float32(0), text(`SimObjects\Airplanes\Asobo_B747_8i\aircraft.CFG`, 260))
	if s := next(); s.Folder != "Asobo_B747_8i" {
		t.Error(s)
	}
	head := func(id uint32) []uint32 { return []uint32{id, 1, id, 0, 1, 1, 1} }
	say(b, gotData, head(title), text("Boeing 747-8i", 256))
	if s := next(); s.Title != "Boeing 747-8i" {
		t.Error(s)
	}
	say(b, gotData, head(numbers), []float64{2, 2, 7, 140, 4, 1.5})
	if s := next(); s.Camera != 2 || s.View != 2 || s.Index != 7 || s.Speed != 140 || math.Abs(s.WaterBy-1.5) > 1e-9 {
		t.Error(s)
	}
	say(b, gotFile, uint32(0), uint32(1), uint32(0), text(`C:\X\SimObjects\Airplanes\Asobo_C172\aircraft.CFG`, 260), uint32(0))
	if s := next(); s.Folder != "Asobo_C172" {
		t.Error(s)
	}
	say(b, gotQuit)
	if err := <-end; err != io.EOF {
		t.Error(err)
	}
}
