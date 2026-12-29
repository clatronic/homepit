// HomePit shows the FlyByWire A32NX flyPad on a real tablet.
// SPDX-License-Identifier: GPL-3.0
package main

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"flypadremote/leer"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"rsc.io/qr"
)

// goodNews stands in the place of a problem once the aircraft is ready.
const goodNews = "Der A32NX ist jetzt erweitert. Du kannst den Simulator starten."

const version = "0.46"
const versionLine = "flypad-remote " + version

//go:embed web
var webFiles embed.FS

//go:embed sim/agent.js
var agentScript string

//go:embed sim/failures.js
var failuresScript string

//go:embed setup.html
var setupPage string

//go:embed winres/icon.svg
var iconFile string

// mark is the drawing inside icon.svg. The PIN page carries it along, because it may not load any files yet.
var mark = template.HTML(iconFile[strings.Index(iconFile, "<defs>"):strings.Index(iconFile, "</svg>")])

//go:embed pin.html
var pinPage string

// loadSecret reads a secret from the user's settings, or creates it on the first start.
func loadSecret(name string, valid *regexp.Regexp, create func() (string, error)) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, "FlyPadRemote", name)
	data, err := readFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err // a new one would sign all devices out
	}
	if valid.MatchString(strings.TrimSpace(string(data))) {
		return strings.TrimSpace(string(data)), nil
	}
	secret, err := create()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", err
	}
	return secret, saveError(os.WriteFile(file, []byte(secret), 0o600))
}

func newKey() (string, error) {
	raw := make([]byte, 8)
	_, err := rand.Read(raw)
	return hex.EncodeToString(raw), err
}

func newPIN() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n), nil
}

// pinGuard allows a few wrong PINs a minute for all devices together. Trying all of them would take months.
type pinGuard struct {
	mu    sync.Mutex
	wrong []time.Time
}

func (g *pinGuard) check(got, pin string) (ok, blocked bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for len(g.wrong) > 0 && time.Since(g.wrong[0]) > time.Minute {
		g.wrong = g.wrong[1:]
	}
	if len(g.wrong) >= 5 {
		return false, true
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(pin)) != 1 {
		g.wrong = append(g.wrong, time.Now())
		return false, false
	}
	return true, false
}

// lanAddresses lists this PC's private addresses, the one used for outgoing traffic first.
func lanAddresses() []string {
	var out []string
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		out = append(out, c.LocalAddr().(*net.UDPAddr).IP.String())
		c.Close()
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() && (len(out) == 0 || out[0] != n.IP.String()) {
			out = append(out, n.IP.String())
		}
	}
	return out
}

// Services the flyPad talks to. The proxy refuses everything else.
var proxyHosts = []string{"simbrief.com", "navigraph.com", "flybywiresim.com", "chartfox.org", "checkwx.com", "hoppie.nl", "sayintentions.ai"}

func proxyAllowed(u *url.URL) bool {
	if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	for _, h := range proxyHosts {
		if u.Hostname() == h || strings.HasSuffix(u.Hostname(), "."+h) {
			return true
		}
	}
	return false
}

func proxy(w http.ResponseWriter, r *http.Request) {
	u, err := url.Parse(r.URL.Query().Get("u"))
	if err != nil {
		http.Error(w, "bad url", http.StatusBadRequest)
		return
	}
	if u.Scheme == "http" && u.Host == "localhost:8380" {
		// SimBridge on this PC: local charts and company routes.
		(&httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL = u
			p.Out.Host = u.Host
			p.Out.Header.Del("Cookie")
		}}).ServeHTTP(w, r)
		return
	}
	if !proxyAllowed(u) {
		http.Error(w, "host not allowed", http.StatusForbidden)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, u.String(), r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	for _, h := range []string{"Accept", "Authorization", "Content-Type", "X-Api-Key"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) > 5 || !proxyAllowed(next.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		http.Error(w, "service not reachable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}

// simBridge passes the original remote MCDU of SimBridge through, page and WebSocket.
func simBridge(lang func() string) http.Handler {
	target := &url.URL{Scheme: "http", Host: "localhost:8380"}
	return &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.Out.Header.Del("Cookie")
			p.Out.Header.Del("Origin")
		},
		ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, _ error) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			// Looks for SimBridge in the background, so the page itself stays still.
			l := lang()
			fmt.Fprintf(w, `<!doctype html><html lang="%s"><script>setInterval(() => fetch(location.href).then((r) => { if (r.ok) location.reload(); }).catch(() => {}), 5000)</script><meta name="viewport" content="width=device-width"><body style="background:#000;color:#fff;font:18px/1.5 system-ui;padding:24px">%s<br>%s`,
				map[bool]string{true: "zh-Hans", false: l}[l == "zh"], say(l, "Das MCDU kommt von SimBridge, und SimBridge läuft gerade nicht."), say(l, "Starte es auf dem PC, zum Beispiel über den FlyByWire Installer. Diese Seite versucht es von selbst wieder."))
		},
	}
}

// server is what the pages and the settings share. The settings can change key, PIN and aircraft while it runs.
type server struct {
	hub   *hub
	coach *coach
	desk  *desk
	dir   string // settings folder
	port  int
	short bool         // port 80 works too
	menu  atomic.Int64 // the number of the newest window with the menu, see menu.go
	quit  chan struct{}

	mu       sync.Mutex
	key, pin string
	aircraft http.Handler
	folder   string
	pkgs     []string
	problem  string
	seat     string   // what became of the view from the seat
	update   *release // a newer version, see update.go
	updating sync.Mutex
	agentKey string            // lets a page with the origin "null" in as the simulator, see /agent
	before   *undoing          // the last change on the page of the setups, see lineup.go
	waiting  bool              // the aircraft gets extended once the simulator has ended
	broken   bool              // the aircraft could not be extended, watch tries again
	troubles map[string]string // the last error in the log for each folder, under useMu

	useMu      sync.Mutex // one change of the aircraft at a time
	monitorsMu sync.Mutex // one change of the simulator's windows at a time
	assistant  *assistant
	voice      chan string // calls to speak
	previewMu  sync.Mutex
	preview    preview
}

func (s *server) secrets() (key, pin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.key, s.pin
}

func (s *server) base() string { return fmt.Sprintf("http://localhost:%d", s.port) }

// use extends the aircraft in the given folders and shows the displays of the first one.
func (s *server) use(pkgs []string) {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	problem, folder := "", ""
	var aircraft http.Handler
	if len(pkgs) == 0 {
		problem = "Der FlyByWire A32NX wurde nicht gefunden. Trag unten unter „Mehr Einstellungen“ seinen Ordner ein."
	}
	zoom, bare, seat := "", false, ""
	if s.desk != nil {
		zoom, bare = s.desk.get().Monitors.Zoom, !s.desk.get().NoSeat
	}
	busy, waiting, broken := simRunning(), false, false
	agent := strings.NewReplacer("__PORT__", fmt.Sprint(s.port), "__TOKEN__", s.agentKey).Replace(agentScript)
	for i, p := range pkgs {
		block, first := cameras(p, zoom)
		scripts := func(bare bool) map[string]string {
			files := map[string]string{hostScript: strings.NewReplacer("__CAMERA__", fmt.Sprint(first), "__CAMERAS__", cameraIDs(bare), "__LENS__", cmp.Or(zoom, usualZoom)).Replace(agent), padScript: failuresScript}
			if first >= 0 {
				files[cameraFile] = block
			}
			return files
		}
		// The simulator has read the sizes in layout.json when it started. It may crash if the files change under it.
		changed, failed, err := extend(!busy, s.dir, p, scripts, bare, first)
		if err == nil && changed && busy {
			waiting = true
			problem = "Der Simulator läuft noch. Beende ihn, dann wird der A32NX von selbst erweitert. Starte den Simulator erst, wenn dieser Hinweis weg ist. Hängt er nach dem Beenden im Hintergrund, dauert das etwa zwei Minuten."
		} else if err != nil {
			broken = true
			if problem = "Der A32NX konnte nicht erweitert werden. Ist die Festplatte voll, oder hält ein anderes Programm seine Dateien fest? HomePit versucht es jede Minute noch einmal."; errors.Is(err, os.ErrPermission) {
				problem = "Windows lässt HomePit den A32NX nicht ändern. Prüfe, ob sein Ordner schreibgeschützt ist oder der Ordnerschutz von Windows HomePit sperrt. HomePit versucht es jede Minute noch einmal."
			}
		} else if changed {
			log.Printf("A32NX erweitert: %s", p)
			if problem == "" {
				problem = goodNews
			}
		}
		if err == nil && !waiting && s.desk != nil && !slices.Contains(s.desk.get().Extended, p) {
			s.desk.change(func(c *settings) error { c.Extended = append(slices.Clone(c.Extended), p); return nil })
		}
		trouble := ""
		if err != nil {
			trouble = fmt.Sprintf("Der A32NX konnte nicht erweitert werden (%s): %v", p, err)
		} else if failed != nil {
			trouble = fmt.Sprintf("Blick vom Pilotensitz, %s: %v", p, failed)
		}
		if trouble != "" && s.troubles[p] != trouble { // once, not every minute
			log.Print(trouble)
		}
		if s.troubles == nil {
			s.troubles = map[string]string{}
		}
		s.troubles[p] = trouble
		if i == 0 {
			seat = seatState(bare, busy && changed, cmp.Or(failed, err))
		}
		if i == 0 {
			if root, err := os.OpenRoot(p); err != nil {
				if problem = fmt.Sprintf("Der Ordner des A32NX ist nicht lesbar: %v", err); errors.Is(err, os.ErrNotExist) {
					problem = "Den Ordner des A32NX gibt es nicht mehr. Trag unten unter „Mehr Einstellungen“ den neuen ein, oder leere das Feld, dann sucht HomePit selbst."
				}
			} else {
				aircraft, folder = http.FileServerFS(root.FS()), p
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if waiting && !s.waiting {
		log.Print("Der Simulator läuft, der A32NX wird nach dem Beenden erweitert")
	}
	s.aircraft, s.folder, s.pkgs, s.problem, s.waiting, s.broken, s.seat = aircraft, folder, pkgs, problem, waiting, broken, seat
}

// simWatch tells a simulator that is up from one whose process hangs without a window after it has ended or crashed.
type simWatch struct {
	mu    sync.Mutex
	since time.Time // without a window
}

var theSim simWatch

const hangs = 2 * time.Minute // starting and ending take less without a window

func (w *simWatch) running(process, window bool, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !process || window {
		w.since = time.Time{}
		return process
	}
	if w.since.IsZero() {
		w.since = now
	}
	return now.Sub(w.since) < hangs
}

// useLater extends the aircraft as soon as the simulator has ended, if that had to wait.
func (s *server) useLater(every time.Duration) {
	for range time.Tick(every) {
		running := simRunning() // always, because it has to notice since when the simulator has no window
		s.mu.Lock()
		waiting, pkgs := s.waiting, s.pkgs
		s.mu.Unlock()
		if waiting && !running {
			s.use(pkgs)
		}
	}
}

// watch extends the aircraft again after FlyByWire's installer has renewed it. It waits until the files have been still
// for a while, so it does not get in the way of the installer.
func (s *server) watch(every time.Duration) {
	last, still, lost := "", 0, 0
	gone := func(folder string) bool {
		_, err := os.Stat(filepath.Join(folder, "layout.json"))
		return errors.Is(err, os.ErrNotExist)
	}
	for range time.Tick(every) {
		s.mu.Lock()
		folder, broken, pkgs := s.folder, s.broken, s.pkgs
		s.mu.Unlock()
		list, fresh := []string{folder}, false
		if folder != "" && !gone(folder) {
			lost = 0
		} else if lost++; folder != "" && lost < 4 {
			continue // the installer empties the folder for a moment
		} else {
			// Installed or moved since the start.
			list = findPackages()
			if s.desk != nil && s.desk.get().Folder != "" {
				list = slices.DeleteFunc([]string{s.desk.get().Folder}, gone)
			}
			if len(list) == 0 {
				if last, still = "", 0; folder != "" {
					log.Print("Der A32NX ist nicht mehr da")
					s.use(nil)
				}
				continue
			}
			folder, fresh = list[0], true
		}
		now, missing := "", fresh
		names := []string{hostScript, padScript, cameraFile, "layout.json"}
		if s.desk != nil && !s.desk.get().NoSeat {
			names = append(names, modelFolder+"/A320_NEO.xml")
		}
		for _, name := range names {
			file := filepath.Join(folder, filepath.FromSlash(name))
			info, err := os.Stat(file)
			if (name == cameraFile || strings.HasPrefix(name, modelFolder)) && os.IsNotExist(err) {
				continue
			}
			if err != nil {
				now = ""
				break
			}
			now += fmt.Sprint(info.Size(), info.ModTime(), ";")
			if name != "layout.json" {
				data, err := os.ReadFile(file)
				begin, _ := marks(name)
				missing = missing || err == nil && !strings.Contains(string(data), begin) && !leer.Changed(data)
			}
		}
		if now == "" || now != last {
			last, still = now, 0
			continue
		}
		if still++; missing && still == 2 {
			log.Print(map[bool]string{true: "Der A32NX wurde gefunden", false: "Der A32NX wurde erneuert"}[fresh])
			s.use(list)
		} else if broken && !fresh && still%2 == 0 {
			s.use(pkgs)
		}
	}
}

func (s *server) handler() (http.Handler, error) {
	h, port := s.hub, s.port
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, err
	}
	app := http.StripPrefix("/_app/", http.FileServerFS(web))
	setup := template.Must(template.New("setup").Funcs(template.FuncMap{"say": say}).Parse(setupPage))
	login := template.Must(template.New("pin").Funcs(template.FuncMap{"say": say}).Parse(pinPage))
	guard := &pinGuard{}
	visits := &visitLog{}
	suffix := fmt.Sprintf(":%d", port)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.serve(w, r, false)
	})
	mux.HandleFunc("/proxy", proxy)
	mux.HandleFunc("/window", s.window)
	mux.HandleFunc("/fenster/", s.frames)
	mux.HandleFunc("/monitors", s.monitors)
	mux.HandleFunc("/preview", s.previewState)
	mux.HandleFunc("/callouts", s.calloutsOn)
	mux.HandleFunc("/start", s.start)
	mux.HandleFunc("/ready", s.ready)
	mux.Handle("/flights/", newFlights(s.dir))
	s.coach = newCoach(s.dir)
	mux.Handle("/coach/", s.coach)
	mux.Handle("/landings/", newLandings(s.dir, h))
	mux.Handle("/taxi/", &taxiCharts{dial: dialSim, seen: map[string]seenChart{}})
	mcdu := simBridge(s.lang)
	mux.Handle("/interfaces/mcdu/", mcdu)
	mux.HandleFunc("/interfaces/v1/mcdu", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mcdu.ServeHTTP(w, r)
	})
	mux.Handle("/_app/", app)
	mux.HandleFunc("/_app/sprache.js", s.words)
	mux.HandleFunc("/_app/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		key, _ := s.secrets()
		w.Header().Set("Content-Type", "application/manifest+json")
		fmt.Fprintf(w, `{"name":"flyPad","short_name":"flyPad","display":"fullscreen","orientation":"landscape","background_color":"#000","theme_color":"#000","start_url":"/?k=%s","icons":[{"src":"/_app/icon.png","sizes":"512x512","type":"image/png"}]}`, key)
	})
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		visits.add(r, "Oberfläche")
		w.Header().Set("Cache-Control", "no-cache")
		r.URL.Path = "/_app/"
		app.ServeHTTP(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean(r.URL.Path)
		if rest, ok := strings.CutPrefix(p, "/VFS/"); ok {
			r.URL.Path = "/" + rest
		} else {
			r.URL.Path = "/html_ui" + p
		}
		w.Header().Set("Cache-Control", "no-cache")
		s.mu.Lock()
		aircraft := s.aircraft
		s.mu.Unlock()
		if aircraft == nil {
			http.Error(w, "A32NX not found", http.StatusNotFound)
			return
		}
		aircraft.ServeHTTP(w, r)
	})

	// The overview and the settings are the same everywhere. Only the PC itself gets what opens the cockpit to others.
	connect := func(w http.ResponseWriter, here bool) {
		key, pin := s.secrets()
		var a address
		if list := addressesOf(suffix, key); len(list) > 0 {
			a = list[0]
		}
		s.mu.Lock()
		problem := s.problem
		s.mu.Unlock()
		v := map[string]any{"Here": here, "URL": a.URL, "Name": nameAddress(suffix), "Problem": problem, "Good": problem == goodNews, "Langs": languageNames, "Update": s.updateNews()}
		if here {
			v["PIN"], v["QR"] = pin, a.QR
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(v)
	}
	settings := func(w http.ResponseWriter, here bool) {
		key, pin := s.secrets()
		list := addressesOf(suffix, key)
		short := ""
		if s.short && len(list) > 0 {
			short = strings.TrimSuffix(list[0].URL, suffix) // port 80 needs no number behind the address
		}
		sim, _ := h.status()
		devices := h.others()
		s.mu.Lock()
		folder, problem, seat := s.folder, s.problem, s.seat
		s.mu.Unlock()
		open := "/?k=" + key
		if !here {
			pin, folder, open = "", "", "/"
			for i := range list {
				list[i].Link, list[i].QR = "", ""
			}
		}
		set := s.desk.get()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		setup.Execute(w, map[string]any{"Here": here, "Open": open, "Version": version, "Mark": mark, "Folder": folder, "Problem": problem, "Good": problem == goodNews, "Autostart": autostart(), "CanDesktop": canDesktop(), "Desktop": onDesktop(), "Port": port, "Manual": set.Manual, "CanFrame": frameProgram() != "", "Frames": !set.NoFrames, "Bare": !set.NoSeat, "Seat": seat, "SeatClass": seatClass(seat), "Silent": set.Silent, "Headset": set.Headset, "Assistant": s.assistant.state(), "Windows": s.rows(), "Views": s.viewRows(), "Lang": s.lang(), "Langs": languageNames, "Addresses": list, "Short": short, "PIN": pin, "Name": nameAddress(suffix), "Sim": sim, "Devices": devices, "Update": s.updateNews(), "CanUpdate": updateURL != "", "Updates": !set.NoUpdates})
	}
	mux.HandleFunc("GET /setup", func(w http.ResponseWriter, _ *http.Request) { settings(w, false) })
	mux.HandleFunc("GET /setup/connect", func(w http.ResponseWriter, _ *http.Request) { connect(w, false) })
	mux.HandleFunc("GET /setup/version", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, versionLine) })
	mux.HandleFunc("/setup/do", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		s.do(w, r, false)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/agent" {
			// Only the simulator on this PC. A web page sends its http(s) origin, or "null" from a frame in a sandbox. Nobody knows
			// whether some simulator does so, too, that one shows the key from its script.
			origin, known := r.Header.Get("Origin"), s.agentKey != "" && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(s.agentKey)) == 1
			if !isLoopback(r) || strings.HasPrefix(origin, "http") || origin == "null" && !known {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			h.serve(w, r, true)
			return
		}
		if r.URL.Path == "/setup/proof" { // before the PIN, it gives nothing away
			s.proof(w, r)
			return
		}
		if r.URL.Path == "/mcp" {
			s.assistant.ServeHTTP(w, r)
			return
		}
		key, pin := s.secrets()
		local := isLoopback(r) && r.Host == fmt.Sprintf("localhost:%d", port)
		switch {
		case !local:
		case r.URL.Path == "/_app/sprache.js": // the settings page needs it before anybody has typed the PIN
			s.words(w, r)
			return
		case r.URL.Path == "/setup/version":
			io.WriteString(w, versionLine)
			return
		case r.URL.Path == "/setup/quit":
			// Only another HomePit of the same user knows the key. A web page always sends its origin with a POST.
			if r.Method != http.MethodPost || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-FlyPad-Key")), []byte(key)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if r.Header.Get("X-FlyPad-Close") != "" {
				s.desk.closeAll(8 * time.Second)
			}
			io.WriteString(w, "ok")
			s.stop()
			return
		case r.URL.Path == "/setup/report": // the pilot sees it before saving it
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			io.WriteString(w, s.report(visits.recent()))
			return
		case r.URL.Path == "/setup/do":
			if r.Method != http.MethodPost || !sameOrigin(r) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			s.do(w, r, true)
			return
		case r.URL.Path == "/setup/menu":
			s.menuWindow(w, r)
			return
		case r.URL.Path == "/setup/connect":
			connect(w, true)
			return
		case r.URL.Path == "/setup":
			settings(w, true)
			return
		}
		allow := func() {
			http.SetCookie(w, accessCookie(key))
		}
		problem := ""
		if r.URL.Path == "/pin" && r.Method == http.MethodPost && sameOrigin(r) {
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			ok, blocked := guard.check(strings.ReplaceAll(r.FormValue("pin"), " ", ""), pin)
			if ok {
				allow()
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			problem = "Die PIN stimmt nicht."
			if blocked {
				problem = "Zu viele falsche Versuche. Warte eine Minute."
			}
		}
		if k := r.URL.Query().Get("k"); k != "" && subtle.ConstantTimeCompare([]byte(k), []byte(key)) == 1 {
			allow()
		} else if c, err := r.Cookie("flypad"); err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(key)) != 1 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			// Some phone browsers take an error status for a failed page and load it again and again.
			if r.URL.Path != "/pin" && (r.URL.Path != "/" || r.Method != http.MethodGet) {
				w.WriteHeader(http.StatusForbidden)
			}
			visits.add(r, "PIN-Seite")
			login.Execute(w, map[string]any{"Problem": problem, "Mark": mark, "Lang": s.lang()})
			return
		}
		if r.URL.Path == "/pin" {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}

// visitLog remembers which devices opened a page. It helps to find out why a device has trouble.
type visitLog struct {
	mu   sync.Mutex
	list []string
}

func (l *visitLog) add(r *http.Request, page string) {
	if r.Method == http.MethodHead || r.URL.Path != "/" && r.URL.Path != "/pin" {
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	agent := r.UserAgent()
	line := fmt.Sprintf("%s  %s  %s  %s", time.Now().Format("15:04:05"), page, host, agent[:min(len(agent), 220)])
	l.mu.Lock()
	defer l.mu.Unlock()
	l.list = append(l.list, line)
	l.list = l.list[max(0, len(l.list)-20):]
}

func (l *visitLog) recent() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.list)
}

// nameAddress is the address with the PC's name. Apple devices and Windows find it, Android not always.
type address struct {
	URL  string
	Link string
	QR   template.URL
}

// addressesOf lists where other devices reach this PC. The code holds the key, so that nobody has to type the PIN.
func addressesOf(suffix, key string) []address {
	var list []address
	for _, ip := range lanAddresses() {
		base := "http://" + ip + suffix
		link := base + "/?k=" + key
		if code, err := qr.Encode(link, qr.M); err == nil {
			list = append(list, address{base, link, template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()))})
		}
	}
	return list
}

func nameAddress(suffix string) string {
	name, err := os.Hostname()
	if err != nil || !regexp.MustCompile(`^[A-Za-z0-9-]+$`).MatchString(name) {
		return ""
	}
	return "http://" + strings.ToLower(name) + ".local" + suffix
}

// fail ends the program with a message in the language of the pilot.
func fail(text string, values ...string) {
	config, _ := os.UserConfigDir()
	tell(say(language(filepath.Join(config, "FlyPadRemote"), windowsLanguage()), text, values...), true)
	os.Exit(1)
}

// stay keeps a request that carries our key from being sent on to another address.
func stay(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// runningVersion asks the program that holds the port what it is.
func runningVersion(base string) string {
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: stay} // one that has just been started may still extend the aircraft
	res, err := client.Get(base + "/setup/version")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 100))
	if v, ok := strings.CutPrefix(string(data), "flypad-remote "); ok && res.StatusCode == http.StatusOK {
		return v
	}
	return ""
}

// quitRunning ends a HomePit that is already running, so that another version can take over. With closing it closes its windows, too.
func quitRunning(base, dir string, closing bool) bool {
	key, err := os.ReadFile(filepath.Join(dir, "key.txt"))
	if err != nil {
		return false
	}
	req, err := http.NewRequest(http.MethodPost, base+"/setup/quit", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-FlyPad-Key", strings.TrimSpace(string(key)))
	client := http.Client{Timeout: 3 * time.Second, CheckRedirect: stay}
	if closing {
		req.Header.Set("X-FlyPad-Close", "1")
		client.Timeout = 12 * time.Second
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func (s *server) stop() {
	select {
	case s.quit <- struct{}{}:
	default:
	}
}

func main() {
	log.SetFlags(log.Ltime)
	pkgFlag := flag.String("package", "", "Ordner flybywire-aircraft-a320-neo, falls er nicht gefunden wird")
	port := flag.Int("port", 8390, "Port für das Tablet")
	uninstall := flag.Bool("uninstall", false, "Erweiterung wieder aus dem A32NX entfernen")
	quit := flag.Bool("quit", false, "Ein laufendes HomePit beenden")
	closing := flag.Bool("close", false, "Auch die Fenster schließen (mit -quit)")
	force := flag.Bool("force", false, "Auch bei laufendem Simulator (mit -uninstall)")
	silent := flag.Bool("silent", false, "Keine Meldungen zeigen (mit -uninstall)")
	auto := flag.Bool("autostart", false, "Start mit Windows: Einrichtungsseite nicht öffnen")
	noBrowser := flag.Bool("no-browser", false, "Übersicht nicht öffnen")
	browser := flag.String("browser", "", "Browser für die Fenster auf diesem PC, sonst Edge oder Chrome")
	flag.Parse()

	config, err := os.UserConfigDir()
	if err != nil {
		fail("Kein Ordner für die Einstellungen: {0}", err.Error())
	}
	dir := filepath.Join(config, "FlyPadRemote")
	startLog(dir)
	s := &server{hub: newHub(), desk: newDesk(dir, *browser), dir: dir, port: *port, quit: make(chan struct{}, 1)}
	s.assistant = &assistant{s: s, asked: map[string]time.Time{}, wingman: "http://127.0.0.1:49111"}
	s.voice = make(chan string, 4)
	s.hub.lang = s.lang
	s.hub.start = func() any { return s.desk.get().Start.plan() }
	setupURL := s.base() + "/setup"
	// The overview says how to open it on other devices, and the settings are one of its views on this PC.
	overview := func() { s.openMenu("home", mainDisplay()) }

	if *quit {
		quitRunning(s.base(), dir, *closing)
		return
	}
	pkgs := findPackages()
	if folder := s.desk.get().Folder; folder != "" {
		pkgs = []string{folder}
	}
	if *pkgFlag != "" {
		pkgs = []string{*pkgFlag}
	}
	if *uninstall {
		if simRunning() && !*force { // it may crash if the files change under it
			if log.Print("Der Simulator läuft, der A32NX bleibt, wie er ist"); !*silent {
				tell(say(s.lang(), errRunning.Error()), true)
			}
			os.Exit(1)
		}
		quitRunning(s.base(), dir, true)
		text, bad := "", false
		// Also a copy that was used before another folder was chosen.
		for _, p := range s.desk.get().Extended {
			if _, err := os.Stat(filepath.Join(p, "layout.json")); err == nil && !slices.Contains(pkgs, p) {
				pkgs = append(pkgs, p)
			}
		}
		// An aircraft that is gone needs nothing.
		pkgs = slices.DeleteFunc(pkgs, func(p string) bool {
			_, err := os.Stat(filepath.Join(p, "layout.json"))
			return errors.Is(err, fs.ErrNotExist)
		})
		if len(pkgs) > 0 {
			s.folder = pkgs[0]
		}
		for _, p := range pkgs {
			files := map[string]string{hostScript: "", padScript: ""}
			if _, first := cameras(p, ""); first >= 0 {
				files[cameraFile] = ""
			}
			// What an update has taken away needs nothing, either.
			maps.DeleteFunc(files, func(name, _ string) bool {
				_, err := os.Stat(filepath.Join(p, filepath.FromSlash(name)))
				return errors.Is(err, fs.ErrNotExist)
			})
			changed, failed, err := extend(true, dir, p, func(bool) map[string]string { return files }, false, -1)
			err = cmp.Or(err, failed) // the model could not be brought back, its originals are still kept
			if err != nil {
				text += fmt.Sprintf("%s: %v\n", p, err)
				bad = true
				continue
			}
			text += p + ": " + say(s.lang(), map[bool]string{true: "entfernt, der A32NX ist wieder im Original", false: "war nicht installiert"}[changed]) + "\n"
		}
		// Only when the aircraft is done. Otherwise HomePit stays, and with it all that belongs to it.
		if !bad || *force {
			if _, err := s.takeBack(); err != nil && !errors.Is(err, errNoConfig) {
				text += "UserCfg.opt: " + say(s.lang(), err.Error()) + "\n"
				bad = true
			}
			// The cameras that Cockpitfenster has made for other aircraft. They would hide those of an update.
			for _, file := range userConfigs() {
				data, _ := os.ReadFile(file)
				if m := installPath.FindSubmatch(data); m != nil {
					for _, end := range []string{"", ".neu"} {
						if err := os.RemoveAll(filepath.Join(string(m[1]), "Community", "zz-cockpitfenster-aussensicht"+end)); err != nil {
							text += err.Error() + "\n"
							bad = true
						}
					}
				}
			}
		}
		if !bad || *force {
			if err := setAutostart(false); err != nil {
				log.Printf("Autostart: %v", err)
			}
		}
		if len(pkgs) == 0 {
			text += say(s.lang(), "Der A32NX wurde nicht gefunden, es gibt nichts zu entfernen.")
		}
		if *silent {
			log.Print(strings.TrimSpace(text))
		} else {
			tell(text, bad)
		}
		if bad {
			os.Exit(1)
		}
		return
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		switch running := runningVersion(s.base()); running {
		case "":
			fail("Ein anderes Programm benutzt den Anschluss {0}, den HomePit braucht. Starte den PC neu. Hilft das nicht, beende das andere Programm.", fmt.Sprint(*port))
		case version:
			if !*auto && !*noBrowser {
				if s.key, err = loadSecret("key.txt", regexp.MustCompile(`^\S{12,}$`), newKey); err == nil {
					askMenu(s.base(), s.key, "home")
				}
			}
			return
		default:
			log.Printf("Version %s wird abgelöst", running)
			quitRunning(s.base(), dir, false)
			for range 25 {
				time.Sleep(200 * time.Millisecond)
				if ln, err = net.Listen("tcp", fmt.Sprintf(":%d", *port)); err == nil {
					break
				}
			}
			if err != nil {
				fail("HomePit {0} läuft noch und lässt sich nicht beenden. Beende es über das Symbol neben der Uhr.", running)
			}
		}
	}
	if s.key, err = loadSecret("key.txt", regexp.MustCompile(`^\S{12,}$`), newKey); err != nil {
		fail("Zugangsschlüssel: {0}", say(s.lang(), err.Error()))
	}
	if s.pin, err = loadSecret("pin.txt", regexp.MustCompile(`^\d{6}$`), newPIN); err != nil {
		fail("{0}", err.Error())
	}
	if s.agentKey, err = loadSecret("agent.txt", regexp.MustCompile(`^\S{12,}$`), newKey); err != nil {
		log.Printf("agent.txt: %v", err)
	}
	s.use(pkgs)
	if autostart() {
		setAutostart(true) // the program may lie in another folder now
	}
	// Port 80 makes the address short enough to type. It is a bonus: another program may already use it.
	var short net.Listener
	if *port == 8390 {
		short, _ = net.Listen("tcp", ":80")
	}
	s.short = short != nil
	handler, err := s.handler()
	if err != nil {
		fail("{0}", err.Error())
	}
	if short != nil {
		go serve(short, handler)
	}
	go func() { fail("{0}", serve(ln, handler).Error()) }()
	log.Printf("HomePit %s läuft. Einstellungen: %s", version, setupURL)
	if !*auto && !*noBrowser {
		overview()
	}
	again := func() {
		key, _ := s.secrets()
		s.desk.openAll(s.base(), key)
	}
	if !s.desk.get().Manual {
		go again()
	}
	go s.watch(30 * time.Second)
	go s.useLater(time.Second)
	go s.watchUpdates(5*time.Second, 24*time.Hour)
	go s.callouts()
	go s.setUpLater(2 * time.Second)
	if frameProgram() != "" && !s.desk.get().NoFrames {
		if err := startFrames(); err != nil {
			log.Printf("Cockpitfenster: %v", err)
		}
	}
	// Its symbol next to the clock is gone, so it ends with this one. Not when another version takes over, that starts it anew.
	bye := func() { s.askFrames("state", []byte(`{"Press":"end"}`)) }
	wait(overview, func() { s.openMenu("set", mainDisplay()) }, again, s.quit, s.lang, func() string { return s.updateNews()["Version"] }, bye)
}

func accessCookie(key string) *http.Cookie {
	return &http.Cookie{Name: "flypad", Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 365 * 86400}
}

// serve does not wait for a device that never finishes its question. Without a limit anybody in the network could fill the memory.
func serve(ln net.Listener, h http.Handler) error {
	return (&http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}).Serve(ln)
}
