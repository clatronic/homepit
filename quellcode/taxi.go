package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Taxiways and parking positions come from the simulator through SimConnect, so they match the airports that are really
// installed. The few messages needed are written here directly, which saves SimConnect.dll. The message layout follows
// node-simconnect, the meaning of the fields follows Little Navmap (atools).

// simStream is a connection to the simulator that can give up after a while.
type simStream interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
}

const (
	scProtocol = 5 // MSFS 2020, also understood by 2024
	scOpen     = 0x01
	scAddField = 0x45
	scRequest  = 0x46

	recvException = 1
	recvOpen      = 2
	recvQuit      = 3
	recvFacility  = 28
	recvEnd       = 29

	kindAirport = 0
	kindRunway  = 1
	kindPoint   = 14
	kindParking = 15
	kindPath    = 16
	kindName    = 17
)

type (
	scAirport struct{ Lat, Lon float64 }
	scRunway  struct {
		Lat, Lon               float64
		Heading, Length, Width float32
		N1, D1, N2, D2         int32
	}
	scPoint   struct{ X, Z float32 }
	scParking struct {
		Type, Name, Suffix int32
		Number             uint32
		Heading, Radius    float32
		X, Z               float32
	}
	scPath struct {
		Type       int32
		Width      float32
		Start, End int32
		Name       uint32
	}
)

// The simulator packs the values without gaps in the order they are asked for. The order here matches the structs above.
var taxiFields = strings.Fields(`OPEN:AIRPORT LATITUDE LONGITUDE
	OPEN:RUNWAY LATITUDE LONGITUDE HEADING LENGTH WIDTH PRIMARY_NUMBER PRIMARY_DESIGNATOR SECONDARY_NUMBER SECONDARY_DESIGNATOR CLOSE:RUNWAY
	OPEN:TAXI_POINT BIAS_X BIAS_Z CLOSE:TAXI_POINT
	OPEN:TAXI_PARKING TYPE NAME SUFFIX NUMBER HEADING RADIUS BIAS_X BIAS_Z CLOSE:TAXI_PARKING
	OPEN:TAXI_PATH TYPE WIDTH START END NAME_INDEX CLOSE:TAXI_PATH
	OPEN:TAXI_NAME NAME CLOSE:TAXI_NAME
	CLOSE:AIRPORT`)

// taxiChart is what the map gets. Positions are metres east and north of the airport's reference point.
type taxiChart struct {
	Lat     float64       `json:"lat"`
	Lon     float64       `json:"lon"`
	Runways []chartRunway `json:"runways"`
	Paths   []chartPath   `json:"paths"`
	Stands  []chartStand  `json:"stands"`
}
type chartRunway struct {
	Name    [2]string `json:"n"`
	Lat     float64   `json:"lat"`
	Lon     float64   `json:"lon"`
	Heading float64   `json:"h"`
	Length  float64   `json:"l"`
	Width   float64   `json:"w"`
}
type chartPath struct {
	Kind  string     `json:"k"` // "taxi", "stand" (leads to a parking position) or "closed"
	Name  string     `json:"n,omitempty"`
	Width float64    `json:"w"`
	Line  [4]float64 `json:"p"`
}
type chartStand struct {
	Name    string  `json:"n"`
	Gate    bool    `json:"g,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Heading float64 `json:"h"`
	Radius  float64 `json:"r"`
}

var (
	errNoSim     = errors.New("simulator not reachable")
	errNoAirport = errors.New("airport unknown to the simulator")
)

func scMessage(kind, id uint32, parts ...any) []byte {
	var b bytes.Buffer
	b.Write(make([]byte, 16))
	for _, p := range parts {
		binary.Write(&b, binary.LittleEndian, p)
	}
	data := b.Bytes()
	for i, v := range []uint32{uint32(len(data)), scProtocol, 0xf0000000 | kind, id} {
		binary.LittleEndian.PutUint32(data[4*i:], v)
	}
	return data
}

func scText(s string, size int) []byte {
	b := make([]byte, size)
	copy(b, s)
	return b
}

func scReceive(r io.Reader) (kind uint32, data []byte, err error) {
	var head [12]byte
	if _, err = io.ReadFull(r, head[:]); err != nil {
		return
	}
	size := binary.LittleEndian.Uint32(head[:])
	if size < 12 || size > 1<<20 {
		return 0, nil, fmt.Errorf("SimConnect: message of %d bytes", size)
	}
	data = make([]byte, size-12)
	_, err = io.ReadFull(r, data)
	return binary.LittleEndian.Uint32(head[8:]), data, err
}

// put stores a list item at its place. The simulator says how long the list is.
func put[T any](list *[]T, index, size uint32, data []byte) error {
	if size > 1<<16 || index >= size {
		return fmt.Errorf("SimConnect: item %d of %d", index, size)
	}
	if len(*list) < int(size) {
		*list = append(*list, make([]T, int(size)-len(*list))...)
	}
	return binary.Read(bytes.NewReader(data), binary.LittleEndian, &(*list)[index])
}

// readChart asks the simulator for one airport.
func readChart(c simStream, icao string) (*taxiChart, error) {
	c.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := c.Write(scMessage(scOpen, 0, scText("HomePit", 256), uint32(0), []byte{0, 'H', 'K', 0}, uint32(11), uint32(0), uint32(62651), uint32(3))); err != nil {
		return nil, err
	}
	for {
		kind, _, err := scReceive(c)
		if err != nil {
			return nil, err
		}
		if kind == recvOpen {
			break
		}
		if kind == recvException || kind == recvQuit {
			return nil, errNoSim
		}
	}
	id := uint32(1)
	var ask bytes.Buffer
	for _, f := range taxiFields {
		ask.Write(scMessage(scAddField, id, uint32(1), scText(strings.ReplaceAll(f, ":", " "), 256)))
		id++
	}
	request := id
	ask.Write(scMessage(scRequest, request, uint32(1), uint32(1), scText(icao, 16), scText("", 4)))
	if _, err := c.Write(ask.Bytes()); err != nil {
		return nil, err
	}

	var airport *scAirport
	var runways []scRunway
	var points []scPoint
	var stands []scParking
	var paths []scPath
	var names [][32]byte
	for {
		kind, data, err := scReceive(c)
		if err != nil {
			return nil, err
		}
		switch kind {
		case recvException:
			if len(data) >= 8 && binary.LittleEndian.Uint32(data[4:]) == request {
				return nil, errNoAirport
			}
			// Without one of the fields every value behind it would be read from the wrong place.
			return nil, fmt.Errorf("SimConnect: exception % x", data)
		case recvQuit:
			return nil, errNoSim
		case recvFacility:
			if len(data) < 28 {
				return nil, errors.New("SimConnect: short facility message")
			}
			field := func(i int) uint32 { return binary.LittleEndian.Uint32(data[4*i:]) }
			index, size, body := field(5), field(6), data[28:]
			switch field(3) {
			case kindAirport:
				airport = &scAirport{}
				err = binary.Read(bytes.NewReader(body), binary.LittleEndian, airport)
			case kindRunway:
				err = put(&runways, index, size, body)
			case kindPoint:
				err = put(&points, index, size, body)
			case kindParking:
				err = put(&stands, index, size, body)
			case kindPath:
				err = put(&paths, index, size, body)
			case kindName:
				err = put(&names, index, size, body)
			}
			if err != nil {
				return nil, err
			}
		case recvEnd:
			if airport == nil {
				return nil, errNoAirport
			}
			return buildChart(airport, runways, points, stands, paths, names), nil
		}
	}
}

func buildChart(airport *scAirport, runways []scRunway, points []scPoint, stands []scParking, paths []scPath, names [][32]byte) *taxiChart {
	tenth := func(f float32) float64 { return math.Round(float64(f)*10) / 10 }
	chart := &taxiChart{Lat: airport.Lat, Lon: airport.Lon, Runways: []chartRunway{}, Paths: []chartPath{}, Stands: []chartStand{}}
	for _, r := range runways {
		if r.Length > 0 {
			chart.Runways = append(chart.Runways, chartRunway{[2]string{runwayName(r.N1, r.D1), runwayName(r.N2, r.D2)}, r.Lat, r.Lon, tenth(r.Heading), tenth(r.Length), tenth(r.Width)})
		}
	}
	for _, s := range stands {
		// Positions for vehicles only are of no interest.
		if s.Type != 0 && s.Type != 13 {
			chart.Stands = append(chart.Stands, chartStand{standName(s), s.Type >= 8 && s.Type <= 10 || s.Type == 15, tenth(s.X), tenth(s.Z), tenth(s.Heading), tenth(s.Radius)})
		}
	}
	for _, p := range paths {
		kind := map[int32]string{1: "taxi", 3: "stand", 4: "taxi", 5: "closed"}[p.Type]
		if kind == "" || p.Start < 0 || p.End < 0 || int(p.Start) >= len(points) {
			continue
		}
		a, b := points[p.Start], scPoint{}
		if kind == "stand" {
			// Such a path ends at a parking position, not at a point.
			if int(p.End) >= len(stands) || stands[p.End].Type == 13 {
				continue
			}
			b = scPoint{stands[p.End].X, stands[p.End].Z}
		} else if int(p.End) < len(points) {
			b = points[p.End]
		} else {
			continue
		}
		name := ""
		if int(p.Name) < len(names) {
			raw := names[p.Name][:]
			if i := bytes.IndexByte(raw, 0); i >= 0 {
				raw = raw[:i]
			}
			name = strings.TrimSpace(strings.ToValidUTF8(string(raw), ""))
		}
		chart.Paths = append(chart.Paths, chartPath{kind, name, tenth(p.Width), [4]float64{tenth(a.X), tenth(a.Z), tenth(b.X), tenth(b.Z)}})
	}
	return chart
}

func runwayName(number, designator int32) string {
	name := map[int32]string{37: "N", 38: "NE", 39: "E", 40: "SE", 41: "S", 42: "SW", 43: "W", 44: "NW"}[number]
	if number >= 1 && number <= 36 {
		name = fmt.Sprintf("%02d", number)
	}
	return name + map[int32]string{1: "L", 2: "R", 3: "C", 4: "W", 5: "A", 6: "B"}[designator]
}

func standName(s scParking) string {
	word := func(n int32) string {
		if n >= 12 && n <= 37 {
			return string(rune('A' + n - 12))
		}
		return map[int32]string{2: "N", 3: "NE", 4: "E", 5: "SE", 6: "S", 7: "SW", 8: "W", 9: "NW"}[n]
	}
	number := ""
	if s.Number > 0 {
		number = fmt.Sprint(s.Number)
	}
	return word(s.Name) + number + word(s.Suffix)
}

// taxiCharts keeps airports for a while. Another scenery can only appear with a restart of the simulator.
type taxiCharts struct {
	dial func() (simStream, error)
	mu   sync.Mutex
	seen map[string]seenChart
}
type seenChart struct {
	data []byte
	at   time.Time
}

var icaoCode = regexp.MustCompile(`^[A-Z0-9]{3,8}$`)

func (t *taxiCharts) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	icao := strings.TrimPrefix(r.URL.Path, "/taxi/")
	if !icaoCode.MatchString(icao) {
		http.Error(w, "bad airport", http.StatusBadRequest)
		return
	}
	data, err := t.get(icao)
	switch {
	case errors.Is(err, errNoAirport):
		http.Error(w, "unknown airport", http.StatusNotFound)
	case err != nil:
		http.Error(w, "simulator not reachable", http.StatusServiceUnavailable)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(data)
	}
}

func (t *taxiCharts) get(icao string) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c, ok := t.seen[icao]; ok && time.Since(c.at) < 30*time.Minute {
		return c.data, nil
	}
	c, err := t.dial()
	if err != nil {
		return nil, errNoSim
	}
	defer c.Close()
	chart, err := readChart(c, icao)
	if err != nil {
		log.Printf("Rollkarte %s: %v", icao, err)
		return nil, err
	}
	data, err := json.Marshal(chart)
	if err != nil {
		return nil, err
	}
	t.seen[icao] = seenChart{data, time.Now()}
	return data, nil
}
