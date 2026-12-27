package kopf

// The camera may hang on another PC, a laptop for example. That one only sends six numbers, never a picture. The PC with the
// simulator asks for them in the local network, so it needs no opening in its firewall and nobody has to type an address.

import (
	"encoding/binary"
	"errors"
	"math"
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	port     = 48320
	question = "KOPF?1"
	answer   = "KOPF!1"
	size     = len(answer) + 1 + 4 + 6*8
)

func pack(o Pose, n uint32) []byte {
	b := append(make([]byte, 0, size), answer...)
	b = append(b, 0)
	if o.OK {
		b[len(b)-1] = 1
	}
	b = binary.LittleEndian.AppendUint32(b, n)
	for _, v := range []float64{o.at[0], o.at[1], o.at[2], o.pitch, o.yaw, o.roll} {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
	}
	return b
}

func unpack(b []byte) (o Pose, n uint32, ok bool) {
	if len(b) != size || string(b[:len(answer)]) != answer {
		return o, 0, false
	}
	b = b[len(answer):]
	o.OK, n, b = b[0] == 1, binary.LittleEndian.Uint32(b[1:]), b[5:]
	var v [6]float64
	for i := range v {
		v[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[i*8:]))
		if !(math.Abs(v[i]) < 1000) { // also what is no number
			return Pose{}, 0, false
		}
	}
	o.at, o.pitch, o.yaw, o.roll = vec{v[0], v[1], v[2]}, v[3], v[4], v[5]
	return o, n, !o.OK || o.at[2] > 5
}

func local(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast()
}

// A Sender gives the poses to the one PC that asked last.
type Sender struct {
	conn  *net.UDPConn
	mu    sync.Mutex
	to    netip.AddrPort
	asked time.Time
	n     uint32
}

func Send() (*Sender, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	s := &Sender{conn: c}
	go func() {
		b := make([]byte, 64)
		for {
			n, from, err := c.ReadFromUDPAddrPort(b)
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(10 * time.Millisecond) // Windows reports here that the other side was gone
				continue
			}
			if string(b[:n]) != question || !local(from.Addr()) {
				continue
			}
			s.mu.Lock()
			if s.to == from || time.Since(s.asked) > 3*time.Second { // the first one keeps it
				s.to, s.asked = from, time.Now()
			}
			s.mu.Unlock()
			c.WriteToUDPAddrPort([]byte(answer), from) // so that the other side knows the address even without a camera
		}
	}()
	return s, nil
}

// To is the PC that listens, or empty.
func (s *Sender) To() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.asked) > 3*time.Second {
		return ""
	}
	return s.to.Addr().Unmap().String()
}

func (s *Sender) Give(o Pose) {
	if s == nil {
		return
	}
	s.mu.Lock()
	to, on := s.to, time.Since(s.asked) < 3*time.Second
	s.n++
	n := s.n
	s.mu.Unlock()
	if on {
		s.conn.WriteToUDPAddrPort(pack(o, n), to)
	}
}

func (s *Sender) Close() { s.conn.Close() }

// Listen looks for a camera in the local network until stop closes. got receives each pose.
func (t *Tracker) Listen(stop <-chan struct{}, got func(Pose)) {
	defer t.report("", "")
	for {
		t.report("", "Suche im WLAN nach der Kopfkamera.")
		if c, err := net.ListenUDP("udp4", nil); err == nil {
			done := make(chan struct{})
			go func() {
				select {
				case <-stop:
				case <-done:
				}
				c.Close()
			}()
			t.hear(c, got)
			close(done)
		}
		select {
		case <-stop:
			return
		case <-time.After(time.Second):
		}
	}
}

func (t *Tracker) hear(c *net.UDPConn, got func(Pose)) {
	var from netip.AddrPort
	var asked, heard, posed time.Time
	var last uint32
	b := make([]byte, 256)
	for {
		now := time.Now()
		if now.Sub(heard) > 4*time.Second && from.IsValid() {
			from, last = netip.AddrPort{}, 0
			t.report("", "Die Kopfkamera im WLAN ist weg.")
		}
		if now.Sub(posed) > 500*time.Millisecond {
			posed = now
			got(Pose{}) // nobody there: the frames have to go home
		}
		if now.Sub(asked) > time.Second {
			asked = now
			if from.IsValid() {
				c.WriteToUDPAddrPort([]byte(question), from)
			} else {
				for _, to := range everybody() {
					c.WriteToUDPAddrPort([]byte(question), netip.AddrPortFrom(to, port))
				}
			}
		}
		c.SetReadDeadline(now.Add(250 * time.Millisecond))
		n, who, err := c.ReadFromUDPAddrPort(b)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
				time.Sleep(20 * time.Millisecond)
			}
			continue
		}
		if !local(who.Addr()) || who.Port() != port || from.IsValid() && who != from {
			continue
		}
		o, i, ok := unpack(b[:n])
		if !ok && string(b[:n]) != answer {
			continue
		}
		heard = time.Now()
		if from != who {
			from = who
			t.report("im WLAN, "+who.Addr().Unmap().String(), "")
		}
		if ok && (int32(i-last) > 0 || last-i > 100) { // late ones do not count, a new start does
			last, posed = i, heard
			got(o)
		}
	}
}

// everybody returns the addresses that reach all devices of the local networks.
func everybody() []netip.Addr {
	out := []netip.Addr{netip.AddrFrom4([4]byte{255, 255, 255, 255}), netip.AddrFrom4([4]byte{127, 0, 0, 1})}
	all, _ := net.InterfaceAddrs()
	for _, a := range all {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() || len(n.Mask) != 4 {
			continue
		}
		ip := [4]byte(n.IP.To4())
		for i := range ip {
			ip[i] |= ^n.Mask[i]
		}
		out = append(out, netip.AddrFrom4(ip))
	}
	return out
}
