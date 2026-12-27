package main

// HomePit as one of its own pages: reads and sets values of the aircraft for the voice assistant and for the calls.

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var errNoFlight = errors.New("the simulator is not connected to HomePit, the flight has to be loaded first")

type simLink struct {
	ws      *websocket.Conn
	writeMu sync.Mutex

	mu     sync.Mutex
	sim    bool
	vals   map[string]float64
	broken bool
	done   float64 // the last answer to arrive
	ref    float64
	change chan struct{} // closed and renewed whenever something new arrives
}

// link connects like a page of this PC does. While it is open, the simulator reads the values it was asked for.
func (s *server) link() (*simLink, error) {
	key, _ := s.secrets()
	header := http.Header{"Origin": {s.base()}, "Cookie": {"flypad=" + key}, "X-FlyPad-Own": {"1"}}
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second} // no proxy, it is this PC
	ws, res, err := dialer.Dial(strings.Replace(s.base(), "http", "ws", 1)+"/ws", header)
	if err != nil {
		return nil, err
	}
	res.Body.Close()
	l := &simLink{ws: ws, vals: map[string]float64{}, change: make(chan struct{})}
	go l.listen()
	return l, nil
}

func (l *simLink) close() { l.ws.Close() }

func (l *simLink) listen() {
	for {
		var m struct {
			T  string
			ID float64
			V  any
			On bool
		}
		err := l.ws.ReadJSON(&m)
		l.mu.Lock()
		if err != nil {
			l.broken, l.sim = true, false
		}
		switch m.T {
		case "sim":
			if l.sim = m.On; !m.On {
				clear(l.vals)
			}
		case "r":
			l.done = max(l.done, m.ID)
		case "v":
			list, _ := m.V.([]any)
			for _, p := range list {
				if kv, ok := p.([]any); ok && len(kv) == 2 {
					id, _ := kv[0].(string)
					if part := strings.Split(id, "|"); len(part) == 3 {
						l.vals[part[1]] = number(kv[1])
					}
				}
			}
		}
		close(l.change)
		l.change = make(chan struct{})
		l.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func number(v any) float64 {
	switch v := v.(type) {
	case float64:
		return v
	case bool:
		if v {
			return 1
		}
		return 0
	}
	return math.NaN()
}

func (l *simLink) write(m any) error {
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	l.ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return l.ws.WriteJSON(m)
}

// get is not a number as long as the value is unknown.
func (l *simLink) get(n string) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if v, ok := l.vals[n]; ok {
		return v
	}
	return math.NaN()
}

// until waits for a condition that depends on the values.
func (l *simLink) until(limit time.Duration, ok func() bool) bool {
	end := time.After(limit)
	for {
		l.mu.Lock()
		next, broken := l.change, l.broken
		l.mu.Unlock()
		if ok() {
			return true
		}
		if broken {
			return false
		}
		select {
		case <-next:
		case <-end:
			return ok()
		}
	}
}

func (l *simLink) online() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sim
}

// want has these values read (name to unit).
func (l *simLink) want(vars map[string]string) error {
	list := []msg{}
	for n, u := range vars {
		list = append(list, msg{"id": "S|" + n + "|" + u, "k": "S", "n": n, "u": u})
	}
	return l.write(msg{"t": "sub", "v": list})
}

// read asks for values and waits until all of them are there.
func (l *simLink) read(vars map[string]string) error {
	if err := l.want(vars); err != nil {
		return err
	}
	if !l.until(2*time.Second, l.online) {
		return errNoFlight
	}
	l.until(3*time.Second, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		for n := range vars {
			if _, ok := l.vals[n]; !ok {
				return false
			}
		}
		return true
	})
	return nil
}

func (l *simLink) run(steps []step) error {
	for _, s := range steps {
		var err error
		if s.two {
			err = l.write(msg{"t": "call", "id": 0, "n": "TRIGGER_KEY_EVENT", "a": []any{s.n, false, s.a, s.b, 0}})
		} else {
			err = l.write(msg{"t": "set", "n": s.n, "u": s.u, "v": s.a})
		}
		if err != nil {
			return fmt.Errorf("the connection to the simulator broke: %w", err)
		}
		time.Sleep(s.wait)
	}
	// The simulator answers in order, even to a call that does not exist. So everything before it has been carried out,
	// and closing the connection cannot cut anything off.
	l.ref++
	if err := l.write(msg{"t": "call", "id": l.ref, "n": "FLYPAD_DONE", "a": []any{}}); err != nil {
		return fmt.Errorf("the connection to the simulator broke: %w", err)
	}
	l.until(2*time.Second, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.done >= l.ref
	})
	return nil
}
