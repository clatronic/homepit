package blick

import (
	"encoding/binary"
	"errors"
	"math"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

const (
	port     = 48320
	question = "KOPF?1"
	answer   = "KOPF!1"
	size     = 59       // of a pose
	middle   = "KOPF!M" // the pilot has asked the phone for the middle, a number follows that is new with each wish
)

// A Finder looks for the phone with the app and hears its poses. The Kopfkamera on another PC speaks the same, see kopf/funk.go.
// Both send them only to the one that asks first.
type Finder struct {
	conn *net.UDPConn
	got  func(p Pose, face bool)
	mid  func()
	wish uint32

	mu    sync.Mutex
	phone netip.AddrPort
	heard time.Time
	posed time.Time
	face  time.Time
	last  uint32
	ended atomic.Bool
}

// Find starts looking. got hears every pose, mid that the pilot has set the middle on the phone.
func Find(got func(p Pose, face bool), mid func()) (*Finder, error) {
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	f := &Finder{conn: c, got: got, mid: mid}
	go f.hear()
	go f.search()
	return f, nil
}

func unpack(b []byte) (p Pose, n uint32, face, ok bool) {
	if len(b) != size || string(b[:6]) != answer {
		return
	}
	face, n = b[6] == 1, binary.LittleEndian.Uint32(b[7:])
	for i, v := range [6]*float64{&p.x, &p.y, &p.z, &p.pitch, &p.yaw, &p.roll} {
		*v = math.Float64frombits(binary.LittleEndian.Uint64(b[11+i*8:]))
		if !(math.Abs(*v) < 1000) { // also what is no number
			return Pose{}, n, false, false
		}
	}
	return p, n, face, true
}

func (f *Finder) hear() {
	b := make([]byte, 256)
	for {
		n, from, err := f.conn.ReadFromUDPAddrPort(b)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(time.Millisecond) // on Windows each address where nobody listens may report itself here
			continue
		}
		if n == len(middle)+4 && string(b[:len(middle)]) == middle {
			w := binary.LittleEndian.Uint32(b[len(middle):])
			f.mu.Lock()
			fresh := f.phone == from && f.wish != w // it comes several times, one may get lost
			if fresh {
				f.wish = w
			}
			f.mu.Unlock()
			if fresh {
				f.mid()
			}
			continue
		}
		p, i, face, isPose := unpack(b[:n])
		if from.Port() != port || !isPose && string(b[:n]) != answer {
			continue
		}
		now := time.Now()
		f.mu.Lock()
		if f.phone != from && now.Sub(f.heard) < 4*time.Second { // the first one keeps it
			f.mu.Unlock()
			continue
		}
		if f.phone != from {
			f.phone, f.last = from, i-1
		}
		f.heard = now
		fresh := isPose && (int32(i-f.last) > 0 || f.last-i > 100) // late ones do not count, a new start does
		if fresh {
			f.last, f.posed = i, now
			if face {
				f.face = now
			}
		}
		f.mu.Unlock()
		if fresh {
			f.got(p, face)
		}
	}
}

// search asks the phone once a second, or everybody as long as it is not known.
func (f *Finder) search() {
	ask := func(a netip.AddrPort) { f.conn.WriteToUDPAddrPort([]byte(question), a) }
	for ; !f.ended.Load(); time.Sleep(time.Second) {
		f.mu.Lock()
		phone, known := f.phone, time.Since(f.heard) < 4*time.Second
		f.mu.Unlock()
		if known {
			ask(phone)
			continue
		}
		for i, a := range everybody(addresses()) {
			ask(netip.AddrPortFrom(a, port))
			if i%16 == 15 {
				time.Sleep(10 * time.Millisecond) // not all at once
			}
		}
	}
}

// Close ends it. Nothing is heard any more once it returns, except what is on its way.
func (f *Finder) Close() {
	f.ended.Store(true)
	f.conn.Close()
}

// Sees tells whether a phone answers, and whether it sees a face.
func (f *Finder) Sees(now time.Time) (found, face bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	found = now.Sub(f.heard) < 4*time.Second
	return found, found && now.Sub(f.face) < 2*time.Second
}

func addresses() (out []netip.Prefix) {
	all, _ := net.InterfaceAddrs()
	for _, a := range all {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			ones, _ := n.Mask.Size()
			ip, _ := netip.AddrFromSlice(n.IP.To4())
			out = append(out, netip.PrefixFrom(ip, ones))
		}
	}
	return out
}

// everybody lists the neighbours of these addresses, at most 254 for each. iOS may hide calls to all at once from an app.
func everybody(own []netip.Prefix) (out []netip.Addr) {
	out = append(out, netip.AddrFrom4([4]byte{127, 0, 0, 1})) // a webcam here, with HomePit's Kopfkamera
	seen := map[netip.Addr]bool{}
	for _, p := range own {
		seen[p.Addr()] = true
	}
	for _, p := range own {
		net := netip.PrefixFrom(p.Addr(), max(p.Bits(), 24)).Masked()
		for a := net.Addr().Next(); net.Contains(a) && net.Contains(a.Next()); a = a.Next() {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}
