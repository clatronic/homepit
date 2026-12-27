package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type msg map[string]any

type conn struct {
	ws  *websocket.Conn
	out chan []byte
	id  int
	// address of the device
	host string
	// values (with the way to read them) and generic data topics this page asked for
	subs  map[string]any
	gd    map[string]bool
	rest  bool   // the page is covered by another view and needs no values for now
	own   bool   // HomePit itself, not a device
	local bool   // on this PC
	page  device // what it shows, only from the page around the views
	// the higher, the later it said so
	pageNo int
}

// hub connects one simulator with any number of tablets and remembers the last known values for late joiners.
// langTopic tells the pages which language they should have.
const langTopic = "FLYPAD_LANG"

type hub struct {
	mu      sync.Mutex
	sim     *conn
	tablets map[*conn]bool
	nextID  int
	born    string // made up by the simulator's side when a flight loads
	subs    map[string]any
	values  map[string]any
	store   map[string]any
	events  map[string]msg
	topics  map[string]msg
	calls   map[int]call
	nextRef int
	pages   int
	// what the simulator needs for the cockpit start
	start func() any
	lang  func() string // the language of the pages
	// a landing, or the runways of an airport, from the simulator
	landing, runways func(msg)
}

type call struct {
	c  *conn
	id any
}

func newHub() *hub {
	return &hub{tablets: map[*conn]bool{}, subs: map[string]any{}, values: map[string]any{}, events: map[string]msg{}, topics: map[string]msg{}, calls: map[int]call{}}
}

// drop ends the connections of all pages. Pages that may still come in connect again by themselves.
func (h *hub) drop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.tablets {
		c.ws.Close()
	}
}

func (c *conn) send(m any) {
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	select {
	case c.out <- data:
	default:
		c.ws.Close() // too slow, it reconnects and gets a fresh snapshot
	}
}

func (h *hub) toSim(m any) {
	if h.sim != nil {
		h.sim.send(m)
	}
}

func (h *hub) toTablets(m any, except *conn) {
	for c := range h.tablets {
		if c != except {
			c.send(m)
		}
	}
}

// begin hands the plan for the cockpit start to the simulator, and with run it is carried out at once.
func (h *hub) begin(plan any, run bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sim == nil || h.store == nil {
		return false
	}
	h.toSim(msg{"t": "start", "plan": plan, "run": run})
	return true
}

// tell sends something to the simulator.
func (h *hub) tell(m any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.toSim(m)
}

// publish hands news from the PC program to the pages that asked for the topic.
func (h *hub) publish(topic string, d any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.tablets {
		if c.gd[topic] {
			c.send(msg{"t": "gd", "e": topic, "d": d})
		}
	}
}

// status counts devices, not connections: one device has several pages open at the same time.
func (h *hub) status() (sim bool, devices int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hosts := map[string]bool{}
	for c := range h.tablets {
		if c.own {
			continue
		}
		host := c.host
		if net.ParseIP(host).IsLoopback() {
			host = "this PC"
		}
		hosts[host] = true
	}
	return h.sim != nil && h.store != nil, len(hosts)
}

var upgrader = websocket.Upgrader{ReadBufferSize: 1 << 16, WriteBufferSize: 1 << 16, CheckOrigin: func(*http.Request) bool { return true }}

func (h *hub) serve(w http.ResponseWriter, r *http.Request, sim bool) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(16 << 20)
	c := &conn{ws: ws, out: make(chan []byte, 512), subs: map[string]any{}, gd: map[string]bool{}}
	c.host, _, _ = net.SplitHostPort(r.RemoteAddr)
	c.local = isLoopback(r)
	c.own = c.local && r.Header.Get("X-FlyPad-Own") != ""
	done := make(chan struct{})
	go func() {
		ping := time.NewTicker(10 * time.Second)
		defer ping.Stop()
		// A page never sees the ping of the protocol. It needs one of its own to notice that nobody is there any more.
		alive := time.NewTicker(3 * time.Second)
		defer alive.Stop()
		if sim {
			alive.Stop()
		}
		for {
			kind, data := websocket.PingMessage, []byte(nil)
			select {
			case data = <-c.out:
				kind = websocket.TextMessage
			case <-ping.C:
			case <-alive.C:
				kind, data = websocket.TextMessage, []byte(`{"t":"ping"}`)
			case <-done:
				return
			}
			ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if ws.WriteMessage(kind, data) != nil {
				ws.Close()
				return
			}
		}
	}()
	h.join(c, sim)
	for {
		if !sim {
			// A tablet that went to sleep never says goodbye.
			ws.SetReadDeadline(time.Now().Add(30 * time.Second))
			ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(30 * time.Second)) })
		}
		_, data, err := ws.ReadMessage()
		if err != nil {
			break
		}
		var m msg
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		h.mu.Lock()
		if sim && h.sim == c {
			h.fromSim(m)
		} else if !sim {
			h.fromTablet(c, m)
		}
		h.mu.Unlock()
	}
	close(done)
	ws.Close()
	h.leave(c, sim)
}

func (h *hub) join(c *conn, sim bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sim {
		if h.sim != nil {
			h.sim.ws.Close()
		}
		h.sim, h.store, h.values, h.topics, h.born = c, nil, map[string]any{}, map[string]msg{}, ""
		return
	}
	h.nextID++
	c.id = h.nextID
	h.tablets[c] = true
	h.toSim(msg{"t": "active", "on": true})
	if h.sim != nil && h.store != nil {
		h.snapshot(c)
	} else {
		c.send(msg{"t": "sim", "on": false})
	}
}

func (h *hub) leave(c *conn, sim bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sim {
		if h.sim == c {
			h.sim, h.store = nil, nil
			h.toTablets(msg{"t": "sim", "on": false}, nil)
			log.Print("Simulator getrennt")
		}
		return
	}
	delete(h.tablets, c)
	for id, k := range h.calls {
		if k.c == c {
			delete(h.calls, id)
		}
	}
	h.release(c)
	if len(h.tablets) == 0 {
		h.toSim(msg{"t": "active", "on": false})
	}
}

// release stops reading values that no other page needs right now.
func (h *hub) release(c *conn) {
	var unused []string
	for id := range c.subs {
		if _, read := h.subs[id]; !read {
			continue
		}
		used := false
		for other := range h.tablets {
			if other != c && !other.rest && other.subs[id] != nil {
				used = true
				break
			}
		}
		if !used {
			unused = append(unused, id)
			delete(h.subs, id)
			delete(h.values, id)
		}
	}
	if len(unused) > 0 {
		h.toSim(msg{"t": "unsub", "v": unused})
	}
}

func (h *hub) snapshot(c *conn) {
	c.send(msg{"t": "store", "all": h.store})
	known := map[string]any{}
	for id := range c.subs {
		if v, ok := h.values[id]; ok {
			known[id] = v
		}
	}
	c.send(msg{"t": "v", "v": pairs(known)})
	for topic := range c.gd {
		if m, ok := h.topics[topic]; ok {
			c.send(m)
		}
	}
	c.send(msg{"t": "sim", "on": true, "flight": h.born})
	c.send(msg{"t": "ready"})
}

func pairs(values map[string]any) []any {
	out := make([]any, 0, len(values))
	for id, v := range values {
		out = append(out, []any{id, v})
	}
	return out
}

func (h *hub) remember(m msg) {
	if m["e"] != "FBW_NXDATASTORE_UPDATE" || h.store == nil {
		return
	}
	if a, ok := m["a"].([]any); ok && len(a) > 1 {
		if key, ok := a[0].(string); ok {
			h.store["A32NX_"+key] = a[1]
		}
	}
}

func (h *hub) fromSim(m msg) {
	switch m["t"] {
	case "hello":
		h.born, _ = m["id"].(string)
	case "store":
		all, _ := m["all"].(map[string]any)
		if all == nil {
			all = map[string]any{}
		}
		first := h.store == nil
		h.store = all
		if !first {
			return
		}
		log.Printf("Simulator verbunden (%d Einstellungen gelesen)", len(all))
		subs := make([]any, 0, len(h.subs))
		for _, s := range h.subs {
			subs = append(subs, s)
		}
		h.toSim(msg{"t": "sub", "v": subs})
		for _, e := range h.events {
			h.toSim(e)
		}
		h.toSim(msg{"t": "active", "on": len(h.tablets) > 0})
		if h.start != nil {
			h.toSim(msg{"t": "start", "plan": h.start()})
		}
		for c := range h.tablets {
			h.snapshot(c)
		}
	case "v":
		list, _ := m["v"].([]any)
		for _, p := range list {
			if kv, ok := p.([]any); ok && len(kv) == 2 {
				if id, ok := kv[0].(string); ok {
					h.values[id] = kv[1]
				}
			}
		}
		for c := range h.tablets {
			if c.rest {
				continue
			}
			own := make([]any, 0, len(list))
			for _, p := range list {
				if kv, ok := p.([]any); ok && len(kv) == 2 {
					if id, ok := kv[0].(string); ok && c.subs[id] != nil {
						own = append(own, p)
					}
				}
			}
			if len(own) > 0 {
				c.send(msg{"t": "v", "v": own})
			}
		}
	case "gd":
		topic, _ := m["e"].(string)
		h.topics[topic] = m
		for c := range h.tablets {
			if c.gd[topic] && !c.rest {
				c.send(m)
			}
		}
	case "landing":
		if h.landing != nil {
			go h.landing(m)
		}
	case "runways":
		if h.runways != nil {
			go h.runways(m)
		}
	case "h":
		h.toTablets(m, nil)
	case "ev":
		h.remember(m)
		h.toTablets(m, nil)
	case "r":
		ref, _ := m["id"].(float64)
		if k, ok := h.calls[int(ref)]; ok {
			delete(h.calls, int(ref))
			k.c.send(msg{"t": "r", "id": k.id, "ok": m["ok"], "v": m["v"]})
		}
	}
}

// read has the simulator read these values for a page, and hands over at once what is already known.
func (h *hub) read(c *conn, subs map[string]any) {
	var fresh []any
	known := map[string]any{}
	for id, sub := range subs {
		if v, ok := h.values[id]; ok {
			known[id] = v
		}
		if _, ok := h.subs[id]; !ok {
			h.subs[id] = sub
			fresh = append(fresh, sub)
		}
	}
	if len(known) > 0 {
		c.send(msg{"t": "v", "v": pairs(known)})
	}
	if len(fresh) > 0 {
		h.toSim(msg{"t": "sub", "v": fresh})
	}
}

func (h *hub) fromTablet(c *conn, m msg) {
	switch m["t"] {
	case "page":
		c.page.ID, _ = m["id"].(string)
		c.page.Kind, _ = m["kind"].(string)
		c.page.View, _ = m["view"].(string)
		h.pages++
		c.pageNo = h.pages
	case "sub":
		list, _ := m["v"].([]any)
		wanted := map[string]any{}
		for _, s := range list {
			sub, _ := s.(map[string]any)
			if id, _ := sub["id"].(string); id != "" {
				c.subs[id], wanted[id] = sub, sub
			}
		}
		if !c.rest {
			h.read(c, wanted)
		}
	case "rest":
		// Every value costs the simulator time, so a covered page gets none until it is in front again.
		on := m["on"] == true
		if on == c.rest {
			return
		}
		c.rest = on
		if on {
			h.release(c)
			return
		}
		h.read(c, c.subs)
		for topic := range c.gd {
			if last, ok := h.topics[topic]; ok {
				c.send(last)
			}
		}
	case "gd":
		topic, _ := m["e"].(string)
		c.gd[topic] = true
		if last, ok := h.topics[topic]; ok && !c.rest {
			c.send(last)
		}
		if topic == langTopic && h.lang != nil {
			c.send(msg{"t": "gd", "e": topic, "d": h.lang()})
		}
	case "on":
		l, _ := m["l"].(string)
		e, _ := m["e"].(string)
		if _, ok := h.events[l+"|"+e]; !ok {
			h.events[l+"|"+e] = m
			h.toSim(m)
		}
	case "call":
		h.nextRef++
		h.calls[h.nextRef] = call{c, m["id"]}
		if h.sim == nil {
			delete(h.calls, h.nextRef)
			c.send(msg{"t": "r", "id": m["id"], "ok": false, "v": "Simulator nicht verbunden"})
			return
		}
		m["id"] = h.nextRef
		h.toSim(m)
	case "ss":
		if h.store != nil {
			if key, ok := m["key"].(string); ok && (h.store[key] == nil || h.store[key] == "" || m["user"] == true) {
				h.store[key] = m["val"]
			}
		}
		h.toSim(m)
	case "trig":
		h.toSim(m)
		h.toTablets(msg{"t": "ev", "l": "", "e": m["e"], "a": m["a"]}, c)
	case "set", "reg":
		h.toSim(m)
	}
}

func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(host).IsLoopback()
}

// sameOrigin rejects WebSockets opened by other web pages in the tablet's browser.
func sameOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && strings.EqualFold(u.Host, r.Host)
}
