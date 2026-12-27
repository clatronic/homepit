package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Real flights: arrivals and departures of an airport, to pick one and fly it again.
// OpenSky has every finished day, AeroDataBox (optional, own key) adds today.

//go:embed data/airports.csv
var airportsCSV string

//go:embed data/a320.csv
var a320CSV string

// Variables, so that the test can point them at pretend services.
var (
	openSkyURL     = "https://opensky-network.org/api"
	openSkyAuthURL = "https://auth.opensky-network.org/auth/realms/opensky-network/protocol/openid-connect/token"
	aeroDataBoxURL = "https://aerodatabox.p.rapidapi.com"
)

type airport struct {
	ICAO    string  `json:"icao,omitempty"`
	IATA    string  `json:"iata,omitempty"`
	City    string  `json:"city,omitempty"`
	Name    string  `json:"name,omitempty"`
	Country string  `json:"country,omitempty"`
	Lat     float64 `json:"lat,omitempty"`
	Lon     float64 `json:"lon,omitempty"`
	big     bool
	search  string
}

type realFlight struct {
	Callsign  string   `json:"callsign,omitempty"`
	Number    string   `json:"number,omitempty"`
	Airline   string   `json:"airline,omitempty"`
	From      *airport `json:"from,omitempty"`
	To        *airport `json:"to,omitempty"`
	Dep       int64    `json:"dep,omitempty"`
	Arr       int64    `json:"arr,omitempty"`
	Hex       string   `json:"hex,omitempty"`
	Reg       string   `json:"reg,omitempty"`
	Type      string   `json:"type,omitempty"`
	Gate      string   `json:"gate,omitempty"`
	Runway    string   `json:"runway,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
}

type flightKeys struct {
	OpenSkyID     string `json:"openskyId"`
	OpenSkySecret string `json:"openskySecret"`
	AeroDataBox   string `json:"aerodatabox"`
}

type cached struct {
	until time.Time
	body  []byte
}

type flights struct {
	airports []*airport
	byICAO   map[string]*airport
	aircraft map[string][2]string // 24-bit address: registration, type
	file     string
	client   http.Client

	mu         sync.Mutex
	keys       flightKeys
	token      string
	tokenUntil time.Time
	cache      map[string]cached
}

// problem is an error with a text for the pilot.
type problem struct {
	status int
	text   string
}

func (p problem) Error() string { return p.text }

var folding = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "é", "e", "è", "e", "á", "a", "à", "a", "ó", "o", "ã", "a", "ñ", "n", "ç", "c", "í", "i", "ø", "o", "å", "a", "i̇", "i", "ı", "i", "ú", "u", "-", " ", "–", " ")

func fold(s string) string { return folding.Replace(strings.ToLower(s)) }

func newFlights(configDir string) *flights {
	f := &flights{byICAO: map[string]*airport{}, aircraft: map[string][2]string{}, cache: map[string]cached{}, file: filepath.Join(configDir, "flights.json")}
	f.client.Timeout = 30 * time.Second
	for line := range strings.Lines(airportsCSV) {
		c := strings.Split(strings.TrimSpace(line), ";")
		if len(c) < 9 {
			continue
		}
		lat, _ := strconv.ParseFloat(c[5], 64)
		lon, _ := strconv.ParseFloat(c[6], 64)
		a := &airport{ICAO: c[0], IATA: c[1], City: c[2], Name: c[3], Country: c[4], Lat: lat, Lon: lon, big: c[7] == "1", search: " " + fold(c[2]+" "+c[3]+" "+c[8])}
		f.airports = append(f.airports, a)
		f.byICAO[a.ICAO] = a
	}
	for line := range strings.Lines(a320CSV) {
		if c := strings.Split(strings.TrimSpace(line), ";"); len(c) == 3 {
			f.aircraft[c[0]] = [2]string{c[1], c[2]}
		}
	}
	if data, err := os.ReadFile(f.file); err == nil {
		json.Unmarshal(data, &f.keys)
	}
	return f
}

// German names the airport list lacks, and the main airport where a city has several.
var cities = map[string]string{
	"athen": "LGAV", "breslau": "EPWR", "brussel": "EBBR", "bukarest": "LROP", "chicago": "KORD", "danzig": "EPGD", "florenz": "LIRQ", "genf": "LSGG", "istanbul": "LTFM",
	"kairo": "HECA", "kopenhagen": "EKCH", "korfu": "LGKR", "krakau": "EPKK", "kreta": "LGIR", "lissabon": "LPPT", "london": "EGLL", "mailand": "LIMC", "mallorca": "LEPA",
	"milan": "LIMC", "moskau": "UUEE", "neapel": "LIRN", "new york": "KJFK", "nizza": "LFMN", "oslo": "ENGM", "paris": "LFPG", "posen": "EPPO", "prag": "LKPR", "rhodos": "LGRP",
	"rom": "LIRF", "rome": "LIRF", "stockholm": "ESSA", "strassburg": "LFST", "teneriffa": "GCTS", "venedig": "LIPZ", "warschau": "EPWA", "wien": "LOWW", "zypern": "LCLK",
}

// find returns airports by code, city or name, the best match first.
func (f *flights) find(q string) []*airport {
	q = strings.TrimSpace(q)
	code, text := strings.ToUpper(q), fold(q)
	main := map[string]bool{}
	for name, icao := range cities {
		if len(text) >= 3 && strings.HasPrefix(name, text) {
			main[icao] = true
		}
	}
	rank := func(a *airport) int {
		r := 0
		switch {
		case len(text) < 2:
		case a.ICAO == code:
			return 100
		case a.IATA == code:
			return 90
		case main[a.ICAO]:
			return 80
		case strings.HasPrefix(a.search, " "+text):
			r = 40
		case strings.Contains(a.search, " "+text):
			r = 20
		}
		if r > 0 && a.big {
			r += 30
		}
		return r
	}
	var out []*airport
	for _, a := range f.airports {
		if rank(a) > 0 {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b *airport) int { return rank(b) - rank(a) })
	return out[:min(len(out), 8)]
}

func (f *flights) lookup(icao string) *airport {
	if a := f.byICAO[icao]; a != nil {
		return a
	}
	if icao == "" {
		return nil
	}
	return &airport{ICAO: icao}
}

func (f *flights) remember(key string, ttl time.Duration, load func() (any, error)) ([]byte, error) {
	f.mu.Lock()
	c, ok := f.cache[key]
	f.mu.Unlock()
	if ok && time.Now().Before(c.until) {
		return c.body, nil
	}
	v, err := load()
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cache) >= 200 {
		clear(f.cache)
	}
	f.cache[key] = cached{time.Now().Add(ttl), body}
	return body, nil
}

// get fetches JSON. An empty answer or 404 leaves v as it is.
func (f *flights) get(ctx context.Context, service, address string, header http.Header, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header = header
	res, err := f.client.Do(req)
	if err != nil {
		return problem{http.StatusBadGateway, service + " ist gerade nicht erreichbar."}
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		err := json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(v)
		if err != nil && !errors.Is(err, io.EOF) {
			return problem{http.StatusBadGateway, service + " hat eine unlesbare Antwort geschickt."}
		}
		return nil
	case http.StatusNoContent, http.StatusNotFound:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return problem{http.StatusUnauthorized, service + " lehnt den Zugang ab. Prüfe die Zugangsdaten unten auf der Seite."}
	case http.StatusTooManyRequests:
		text := "Das Kontingent bei " + service + " ist aufgebraucht."
		if s, err := strconv.Atoi(res.Header.Get("X-Rate-Limit-Retry-After-Seconds")); err == nil && s > 0 {
			text += fmt.Sprintf(" Es geht in etwa %d Minuten weiter.", max(2, s/60+1))
		}
		return problem{http.StatusTooManyRequests, text}
	}
	return problem{http.StatusBadGateway, fmt.Sprintf("%s meldet einen Fehler (%d).", service, res.StatusCode)}
}

func (f *flights) openSkyToken(ctx context.Context) (string, error) {
	f.mu.Lock()
	keys, token, until := f.keys, f.token, f.tokenUntil
	f.mu.Unlock()
	if keys.OpenSkyID == "" || keys.OpenSkySecret == "" {
		return "", nil
	}
	if token != "" && time.Now().Before(until) {
		return token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {keys.OpenSkyID}, "client_secret": {keys.OpenSkySecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openSkyAuthURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := f.client.Do(req)
	if err != nil {
		return "", problem{http.StatusBadGateway, "OpenSky ist gerade nicht erreichbar."}
	}
	defer res.Body.Close()
	var answer struct {
		Token   string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&answer)
	if answer.Token == "" {
		if res.StatusCode >= 500 {
			return "", problem{http.StatusBadGateway, "Die Anmeldung bei OpenSky ist gerade gestört."}
		}
		return "", problem{http.StatusUnauthorized, "OpenSky lehnt die Zugangsdaten ab. Prüfe sie unten auf der Seite."}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.keys == keys {
		f.token, f.tokenUntil = answer.Token, time.Now().Add(time.Duration(max(answer.Expires-60, 0))*time.Second)
	}
	return answer.Token, nil
}

func (f *flights) openSky(ctx context.Context, address string, v any) error {
	token, err := f.openSkyToken(ctx)
	if err != nil {
		return err
	}
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	err = f.get(ctx, "OpenSky", openSkyURL+address, header, v)
	if p, ok := err.(problem); ok && token == "" && p.status == http.StatusUnauthorized {
		return problem{p.status, "OpenSky verlangt ein kostenloses Konto. Wie du es einträgst, steht unten bei „Zugangsdaten“."}
	}
	return err
}

func (f *flights) pastBoard(ctx context.Context, a *airport, arrivals bool, from, to int64) ([]realFlight, error) {
	kind := "departure"
	if arrivals {
		kind = "arrival"
	}
	var list []struct {
		ICAO24    string
		FirstSeen int64
		LastSeen  int64
		From      string `json:"estDepartureAirport"`
		To        string `json:"estArrivalAirport"`
		Callsign  string
	}
	if err := f.openSky(ctx, fmt.Sprintf("/flights/%s?airport=%s&begin=%d&end=%d", kind, a.ICAO, from, to), &list); err != nil {
		return nil, err
	}
	out := []realFlight{}
	for _, x := range list {
		hex := strings.ToLower(x.ICAO24)
		known := f.aircraft[hex]
		out = append(out, realFlight{Callsign: strings.TrimSpace(x.Callsign), From: f.lookup(x.From), To: f.lookup(x.To), Dep: x.FirstSeen, Arr: x.LastSeen, Hex: hex, Reg: known[0], Type: known[1]})
	}
	return out, nil
}

type adbTime struct{ UTC string }

func (t *adbTime) unix() int64 {
	if t == nil {
		return 0
	}
	for _, layout := range []string{"2006-01-02 15:04Z07:00", "2006-01-02T15:04Z07:00", time.RFC3339} {
		if v, err := time.Parse(layout, t.UTC); err == nil {
			return v.Unix()
		}
	}
	return 0
}

type adbMovement struct {
	Airport *struct {
		ICAO, IATA, Name string
		City             string `json:"municipalityName"`
	}
	Scheduled *adbTime `json:"scheduledTime"`
	Revised   *adbTime `json:"revisedTime"`
	OnRunway  *adbTime `json:"runwayTime"`
	Gate      string
	Runway    string
}

func (m *adbMovement) time() int64 {
	for _, t := range []*adbTime{m.OnRunway, m.Revised, m.Scheduled} {
		if v := t.unix(); v != 0 {
			return v
		}
	}
	return 0
}

type adbFlight struct {
	Departure, Arrival adbMovement
	Number             string
	Callsign           string
	Status             string
	Aircraft           struct{ Reg, ModeS, Model string }
	Airline            struct{ Name, ICAO string }
}

var family = regexp.MustCompile(`(?i)\bA\s?3(18|19|20|21)(.*)`)

var neoVariant = regexp.MustCompile(`^-?2\d\dN`)

// typeCode turns a model name such as "Airbus A320 NEO" into the ICAO code. Other aircraft keep their name.
func typeCode(model string) string {
	m := family.FindStringSubmatch(model)
	if m == nil {
		return model
	}
	if strings.Contains(strings.ToLower(m[2]), "neo") || neoVariant.MatchString(m[2]) {
		return "A" + m[1] + "N"
	}
	return "A3" + m[1]
}

func (f *flights) todayBoard(ctx context.Context, a *airport) (map[string][]realFlight, error) {
	f.mu.Lock()
	key := f.keys.AeroDataBox
	f.mu.Unlock()
	if key == "" {
		return nil, problem{http.StatusPreconditionRequired, "Für heute brauchst du einen Schlüssel von AeroDataBox. Du kannst ihn unten auf der Seite eintragen."}
	}
	u, _ := url.Parse(aeroDataBoxURL)
	var board struct{ Departures, Arrivals []adbFlight }
	address := aeroDataBoxURL + "/flights/airports/icao/" + a.ICAO + "?offsetMinutes=-360&durationMinutes=720&withLeg=true&withCodeshared=false&withPrivate=false"
	if err := f.get(ctx, "AeroDataBox", address, http.Header{"X-Rapidapi-Key": {key}, "X-Rapidapi-Host": {u.Host}}, &board); err != nil {
		return nil, err
	}
	place := func(m adbMovement) *airport {
		if m.Airport == nil || m.Airport.ICAO == "" && m.Airport.Name == "" {
			return nil
		}
		if known := f.byICAO[m.Airport.ICAO]; known != nil {
			return known
		}
		return &airport{ICAO: m.Airport.ICAO, IATA: m.Airport.IATA, City: m.Airport.City, Name: m.Airport.Name}
	}
	convert := func(list []adbFlight, arrivals bool) []realFlight {
		out := []realFlight{}
		for _, x := range list {
			hex := strings.ToLower(x.Aircraft.ModeS)
			r := realFlight{Callsign: x.Callsign, Number: x.Number, Airline: x.Airline.Name, From: place(x.Departure), To: place(x.Arrival), Dep: x.Departure.time(), Arr: x.Arrival.time(),
				Hex: hex, Reg: x.Aircraft.Reg, Type: typeCode(x.Aircraft.Model), Gate: x.Departure.Gate, Runway: x.Departure.Runway, Cancelled: strings.HasPrefix(x.Status, "Cancel")}
			// The aircraft list knows neo and ceo apart, the model name does not always.
			if known, ok := f.aircraft[hex]; ok {
				r.Type = known[1]
			}
			if arrivals {
				r.To = a
			} else {
				r.From = a
			}
			out = append(out, r)
		}
		return out
	}
	return map[string][]realFlight{"arrival": convert(board.Arrivals, true), "departure": convert(board.Departures, false)}, nil
}

func (f *flights) board(ctx context.Context, q url.Values) ([]byte, error) {
	a := f.byICAO[strings.ToUpper(q.Get("airport"))]
	if a == nil {
		return nil, problem{http.StatusBadRequest, "Diesen Flughafen kenne ich nicht."}
	}
	if q.Get("day") == "today" {
		return f.remember("today "+a.ICAO, 5*time.Minute, func() (any, error) { return f.todayBoard(ctx, a) })
	}
	from, err1 := strconv.ParseInt(q.Get("from"), 10, 64)
	to, err2 := strconv.ParseInt(q.Get("to"), 10, 64)
	dir := q.Get("dir")
	if err1 != nil || err2 != nil || to <= from || to-from > 26*3600 || dir != "arrival" && dir != "departure" {
		return nil, problem{http.StatusBadRequest, "Dieser Zeitraum geht nicht."}
	}
	return f.remember(fmt.Sprint(a.ICAO, dir, from, to), 6*time.Hour, func() (any, error) {
		list, err := f.pastBoard(ctx, a, dir == "arrival", from, to)
		if err == nil && len(list) == 0 {
			// Not kept: OpenSky adds a day only during the night after it.
			return nil, problem{http.StatusNotFound, "OpenSky hat für diesen Tag keine Flüge von hier. Der letzte Tag kommt erst in der Nacht dazu."}
		}
		return map[string][]realFlight{dir: list}, err
	})
}

var hexAddress = regexp.MustCompile(`^[0-9a-f]{6}$`)

// track returns the flown path as [time, lat, lon, altitude in metres].
func (f *flights) track(ctx context.Context, q url.Values) ([]byte, error) {
	at, err := strconv.ParseInt(q.Get("time"), 10, 64)
	hex := q.Get("hex")
	if err != nil || at <= 0 || !hexAddress.MatchString(hex) {
		return nil, problem{http.StatusBadRequest, "Dieser Flug hat keine Flugspur."}
	}
	return f.remember(fmt.Sprint("track", hex, at), 10*time.Minute, func() (any, error) {
		var t struct{ Path [][]any }
		if err := f.openSky(ctx, fmt.Sprintf("/tracks/all?icao24=%s&time=%d", hex, at), &t); err != nil {
			return nil, err
		}
		out := [][4]float64{}
		for _, p := range t.Path {
			if len(p) < 4 {
				continue
			}
			when, ok1 := p[0].(float64)
			lat, ok2 := p[1].(float64)
			lon, ok3 := p[2].(float64)
			alt, _ := p[3].(float64)
			if ok1 && ok2 && ok3 {
				out = append(out, [4]float64{when, lat, lon, alt})
			}
		}
		return out, nil
	})
}

func (f *flights) save(next flightKeys) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f.file, data, 0o600)
}

// config tells the page which services are set up, never the keys themselves. POST changes the fields it names.
func (f *flights) config(r *http.Request) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			return nil, problem{http.StatusForbidden, "Nicht erlaubt."}
		}
		var change struct{ OpenSkyID, OpenSkySecret, AeroDataBox *string }
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&change) != nil {
			return nil, problem{http.StatusBadRequest, "Das konnte ich nicht lesen."}
		}
		next := f.keys
		for from, to := range map[*string]*string{change.OpenSkyID: &next.OpenSkyID, change.OpenSkySecret: &next.OpenSkySecret, change.AeroDataBox: &next.AeroDataBox} {
			if from == nil {
				continue
			}
			if *to = strings.TrimSpace(*from); strings.ContainsAny(*to, "\r\n") {
				return nil, problem{http.StatusBadRequest, "Der Schlüssel darf nur eine Zeile lang sein."}
			}
		}
		if err := f.save(next); err != nil {
			return nil, problem{http.StatusInternalServerError, "Die Zugangsdaten konnten auf dem PC nicht gespeichert werden."}
		}
		f.keys, f.token = next, ""
	}
	return json.Marshal(map[string]bool{"opensky": f.keys.OpenSkyID != "" && f.keys.OpenSkySecret != "", "aerodatabox": f.keys.AeroDataBox != ""})
}

func (f *flights) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body []byte
	var err error
	switch strings.TrimPrefix(r.URL.Path, "/flights/") {
	case "airports":
		body, err = json.Marshal(append([]*airport{}, f.find(r.URL.Query().Get("q"))...))
	case "board":
		body, err = f.board(r.Context(), r.URL.Query())
	case "track":
		body, err = f.track(r.Context(), r.URL.Query())
	case "config":
		body, err = f.config(r)
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		p := problem{http.StatusInternalServerError, "Das hat nicht geklappt."}
		errors.As(err, &p)
		w.WriteHeader(p.status)
		json.NewEncoder(w).Encode(map[string]string{"error": p.text})
		return
	}
	w.Write(body)
}
