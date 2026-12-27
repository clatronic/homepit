package main

// Landings: sim/agent.js records them, this side finds the runway, keeps the files and serves them to the page "Landung".

import (
	"encoding/json"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	keepLandings = 100
	landingTopic = "FLYPAD_LANDING"
	// The main wheels are 14 feet behind the point whose position the simulator reports (flight_model.cfg).
	wheelsBehind = 4.3
)

// runwayEnd is a runway seen from the side the aircraft came from. Lat and Lon are the landing threshold.
type runwayEnd struct {
	ICAO   string  `json:"icao"`
	Name   string  `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Course float64 `json:"course"` // true
	Length float64 `json:"length"` // metres from the threshold to the far end
	Width  float64 `json:"width"`
	Sim    bool    `json:"sim"` // from the simulator, otherwise from OurAirports and less exact
}

type contact struct {
	Lat float64  `json:"lat"`
	Lon float64  `json:"lon"`
	VS  float64  `json:"vs"`
	Sim *float64 `json:"sim"`
	G   float64  `json:"g"`
}

// landingInfo is what the list shows.
type landingInfo struct {
	ID      string     `json:"id"`
	Airport string     `json:"airport"`
	City    string     `json:"city"`
	Runway  *runwayEnd `json:"runway"`
	Rate    float64    `json:"rate"` // feet per minute, the hardest contact
	G       float64    `json:"g"`
	Along   float64    `json:"along"` // metres behind the threshold
	Side    float64    `json:"side"`  // metres right of the centre line
}

type landingFile struct {
	landingInfo
	Data json.RawMessage `json:"data"`
}

type landings struct {
	mu   sync.Mutex
	dir  string
	hub  *hub
	wait string // the landing that waits for the simulator's runways
}

func newLandings(dir string, h *hub) *landings {
	l := &landings{dir: filepath.Join(dir, "landings"), hub: h}
	h.landing, h.runways = l.add, l.refine
	return l
}

// offset is the way from a to b in metres east and north.
func offset(aLat, aLon, bLat, bLon float64) (east, north float64) {
	p := (aLat + bLat) / 2 * math.Pi / 180
	return (bLon - aLon) * (111412.84*math.Cos(p) - 93.5*math.Cos(3*p)), (bLat - aLat) * (111132.92 - 559.82*math.Cos(2*p) + 1.175*math.Cos(4*p))
}

// place tells where a point lies on a runway.
func (r runwayEnd) place(lat, lon float64) (along, side float64) {
	e, n := offset(r.Lat, r.Lon, lat, lon)
	sin, cos := math.Sincos(r.Course * math.Pi / 180)
	return e*sin + n*cos, e*cos - n*sin
}

// matchRunway picks the runway under the touchdown. The heading rules out crossing ones and the other direction.
func matchRunway(ends []runwayEnd, lat, lon, heading float64) *runwayEnd {
	var best *runwayEnd
	least := 150.0
	for i, r := range ends {
		along, side := r.place(lat, lon)
		turn := math.Abs(math.Mod(heading-r.Course+540, 360) - 180)
		if turn < 45 && along > -1500 && along < r.Length+300 && math.Abs(side) < least {
			best, least = &ends[i], math.Abs(side)
		}
	}
	return best
}

type navAirport struct {
	ident, name, city string
	away              float64
	ends              []runwayEnd
}

// airportsNear lists the airports around a point from web/map-nav.json, the closest first.
func airportsNear(lat, lon float64) []navAirport {
	data, err := fs.ReadFile(webFiles, "web/map-nav.json")
	var file struct{ A [][]any }
	if err != nil || json.Unmarshal(data, &file) != nil {
		return nil
	}
	var out []navAirport
	num := func(v any) float64 { f, _ := v.(float64); return f }
	text := func(v any) string { s, _ := v.(string); return s }
	for _, a := range file.A {
		if len(a) < 9 || math.Abs(num(a[5])-lat) > 0.1 || math.Abs(num(a[6])-lon) > 0.3 {
			continue
		}
		e, n := offset(lat, lon, num(a[5]), num(a[6]))
		p := navAirport{ident: text(a[0]), name: text(a[2]), city: text(a[3]), away: math.Hypot(e, n)}
		if p.away > 8000 {
			continue
		}
		list, _ := a[8].([]any)
		for _, v := range list {
			w, _ := v.([]any)
			if len(w) < 9 {
				continue
			}
			for _, k := range [][3]int{{0, 5, 7}, {1, 7, 5}} {
				r := runwayEnd{ICAO: p.ident, Name: text(w[k[0]]), Lat: num(w[k[1]]), Lon: num(w[k[1]+1]), Width: num(w[3])}
				e, n := offset(r.Lat, r.Lon, num(w[k[2]]), num(w[k[2]+1]))
				r.Course, r.Length = math.Mod(math.Atan2(e, n)*180/math.Pi+360, 360), math.Round(math.Hypot(e, n))
				p.ends = append(p.ends, r)
			}
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b navAirport) int { return int(a.away - b.away) })
	return out
}

// touchdown reads the parts of a recording that are needed here.
func touchdown(data []byte) (hits []contact, heading float64, ok bool) {
	var d struct {
		Cols     []string
		S        [][]*float64
		Contacts []contact
	}
	if json.Unmarshal(data, &d) != nil || len(d.Contacts) == 0 || len(d.S) < 10 {
		return nil, 0, false
	}
	at, col := slices.Index(d.Cols, "t"), slices.Index(d.Cols, "agl")
	h := slices.Index(d.Cols, "hdg")
	if at < 0 || col < 0 || h < 0 {
		return nil, 0, false
	}
	for _, r := range d.S {
		if len(r) != len(d.Cols) {
			return nil, 0, false
		}
		// The last heading close to the ground is the one at the touchdown or right after it.
		if r[h] != nil {
			heading = *r[h]
		}
		if r[col] != nil && *r[col] < 0.5 {
			break
		}
	}
	return d.Contacts, heading, true
}

func (f *landingFile) measure(hits []contact) {
	f.Rate, f.G = 0, 0
	for _, c := range hits {
		f.Rate, f.G = math.Max(f.Rate, sinkRate(c)), math.Max(f.G, c.G)
	}
	if f.Runway != nil {
		along, side := f.Runway.place(hits[0].Lat, hits[0].Lon)
		f.Along, f.Side = math.Round(along-wheelsBehind), math.Round(side*10)/10
	}
}

// sinkRate prefers the simulator's own measurement. It counts only if it fits the last reading before the touchdown.
func sinkRate(c contact) float64 {
	own := math.Max(0, -c.VS)
	if c.Sim != nil && *c.Sim > 0 && math.Abs(*c.Sim-own) < 150 {
		return *c.Sim
	}
	return own
}

var landingID = regexp.MustCompile(`^\d{10,16}$`)

func (l *landings) add(m msg) {
	d, _ := m["d"].(map[string]any)
	id, _ := d["id"].(string)
	data, err := json.Marshal(d)
	if err != nil || !landingID.MatchString(id) {
		return
	}
	hits, heading, ok := touchdown(data)
	if !ok {
		log.Print("Landung nicht auswertbar")
		l.hub.tell(msg{"t": "landed", "id": id})
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := os.Stat(l.file(id)); err != nil {
		f := landingFile{landingInfo: landingInfo{ID: id}, Data: data}
		ask := ""
		for _, a := range airportsNear(hits[0].Lat, hits[0].Lon) {
			r := matchRunway(a.ends, hits[0].Lat, hits[0].Lon, heading)
			if ask == "" || r != nil {
				ask, f.Airport, f.City, f.Runway = a.ident, a.name, a.city, r
			}
			if r != nil {
				break
			}
		}
		f.measure(hits)
		if err := l.write(&f); err != nil {
			log.Printf("Landung nicht gespeichert: %v", err)
			return
		}
		log.Printf("Landung in %s aufgezeichnet, %.0f Fuß pro Minute", ask, f.Rate)
		if ask != "" {
			l.wait = id
			l.hub.tell(msg{"t": "airport", "icao": ask})
		}
		l.tidy()
	}
	l.hub.tell(msg{"t": "landed", "id": id})
	l.hub.publish(landingTopic, id)
}

// refine takes over the runway as it lies in the simulator.
func (l *landings) refine(m msg) {
	raw, _ := json.Marshal(m["v"])
	icao, _ := m["icao"].(string)
	var list []struct {
		N         string
		D         []int32
		Lat, Lon  float64
		Dir, L, W float64
		S         []float64
	}
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	var ends []runwayEnd
	for _, r := range list {
		names := strings.Split(r.N, "-")
		if len(names) != 2 || len(r.D) != 2 || len(r.S) != 2 || r.L <= 0 {
			continue
		}
		for i, name := range names {
			n, err := strconv.Atoi(strings.TrimSpace(name))
			if err != nil {
				continue
			}
			course := math.Mod(r.Dir+float64(i)*180, 360)
			// The position is the middle of the runway.
			back := r.L/2 - r.S[i]
			sin, cos := math.Sincos(course * math.Pi / 180)
			e, nn := offset(r.Lat, r.Lon, r.Lat+0.01, r.Lon+0.01)
			ends = append(ends, runwayEnd{ICAO: icao, Name: runwayName(int32(n), r.D[i]), Lat: r.Lat - back*cos/nn*0.01, Lon: r.Lon - back*sin/e*0.01,
				Course: course, Length: math.Round(r.L - r.S[i]), Width: math.Round(r.W), Sim: true})
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	wait := l.wait
	l.wait = ""
	// Earlier landings there whose question stayed without an answer profit as well.
	for _, id := range l.ids() {
		f, err := l.read(id)
		if err != nil || id != wait && (f.Runway == nil || f.Runway.Sim || f.Runway.ICAO != icao) {
			continue
		}
		hits, heading, ok := touchdown(f.Data)
		if !ok {
			continue
		}
		if r := matchRunway(ends, hits[0].Lat, hits[0].Lon, heading); r != nil {
			f.Runway = r
			f.measure(hits)
			if l.write(f) == nil {
				l.hub.publish(landingTopic, f.ID)
			}
		}
	}
}

func (l *landings) file(id string) string { return filepath.Join(l.dir, id+".json") }

func (l *landings) read(id string) (*landingFile, error) {
	if !landingID.MatchString(id) {
		return nil, os.ErrNotExist
	}
	data, err := os.ReadFile(l.file(id))
	if err != nil {
		return nil, err
	}
	f := &landingFile{}
	return f, json.Unmarshal(data, f)
}

func (l *landings) write(f *landingFile) error {
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	return writeFile(l.file(f.ID), data)
}

// ids lists the landings, the newest first.
func (l *landings) ids() []string {
	entries, _ := os.ReadDir(l.dir)
	var out []string
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok && landingID.MatchString(id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

func (l *landings) tidy() {
	for i, id := range l.ids() {
		if i >= keepLandings {
			os.Remove(l.file(id))
		}
	}
}

// ServeHTTP: /landings/ is the list, /landings/<id> one landing with all its values, DELETE removes one.
func (l *landings) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/landings/")
	l.mu.Lock()
	defer l.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	var out any
	switch {
	case r.Method == http.MethodDelete:
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !landingID.MatchString(id) || os.Remove(l.file(id)) != nil {
			http.NotFound(w, r)
			return
		}
		out = true
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	case id == "":
		list := []landingInfo{}
		for _, id := range l.ids() {
			if f, err := l.read(id); err == nil {
				list = append(list, f.landingInfo)
			}
		}
		out = list
	default:
		if id == "last" {
			id = append(l.ids(), "")[0]
		}
		f, err := l.read(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		out = f
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
