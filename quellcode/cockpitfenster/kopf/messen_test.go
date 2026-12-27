package kopf

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

// TestMessen reads raw pictures of 640 × 360 from a file and writes what was found, for the measurements in werkzeug.
func TestMessen(t *testing.T) {
	in, err := os.Open(os.Getenv("ROH"))
	if err != nil {
		t.Skip("ROH nennt keine Datei")
	}
	defer in.Close()
	out, _ := os.Create(os.Getenv("ROH") + ".csv")
	defer out.Close()
	r := bufio.NewReaderSize(in, 1<<20)
	p := Picture{640, 360, 640 * 4, make([]byte, 640*360*4)}
	f := &finder{}
	var was *place
	for {
		if _, err := io.ReadFull(r, p.Px); err != nil {
			return
		}
		got, ok := f.find(p)
		if !ok {
			was = nil
			fmt.Fprintln(out, "0,0,0,0,0,0,0,0,0,0")
			continue
		}
		at, miss := solve(got, 320, 180, 1.37*360, was)
		was = &at
		fmt.Fprintf(out, "1,%.3f,%.3f,%.3f,%.3f,%.3f,%.3f,%.2f,%.2f,%.2f\n", at.at[0], at.at[1], at.at[2], at.pitch, at.yaw, at.roll, miss, got.sure, got.h)
	}
}

// TestFolgen does the same with the whole tracker.
func TestFolgen(t *testing.T) {
	in, err := os.Open(os.Getenv("ROH"))
	if err != nil {
		t.Skip("ROH nennt keine Datei")
	}
	defer in.Close()
	out, _ := os.Create(os.Getenv("ROH") + ".shift.csv")
	defer out.Close()
	r := bufio.NewReaderSize(in, 1<<20)
	p := Picture{640, 360, 640 * 4, make([]byte, 640*360*4)}
	k := &Tracker{}
	now := time.Now()
	rate := 30.
	fmt.Sscan(os.Getenv("RATE"), &rate)
	for {
		if _, err := io.ReadFull(r, p.Px); err != nil {
			return
		}
		now = now.Add(time.Duration(float64(time.Second) / rate))
		s := k.Take(k.see(p), now)
		fmt.Fprintf(out, "%.3f,%.3f,%.3f\n", s.Right*100, s.Up*100, s.Ahead*100)
	}
}
