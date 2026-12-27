package main

// The page of Cockpitfenster, the program that draws window frames over the simulator on this PC. It has its own small
// server there and says where in a file next to our settings.

import (
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var frameAddress = regexp.MustCompile(`^http://127\.0\.0\.1:\d{1,5}/[A-Z2-7]{10,60}/$`)

// frameTarget is where Cockpitfenster answers, nil if it has never run.
func (s *server) frameTarget() *url.URL {
	data, err := os.ReadFile(filepath.Join(s.dir, "cockpitfenster.url"))
	if text := strings.TrimSpace(string(data)); err == nil && frameAddress.MatchString(text) {
		u, _ := url.Parse(text)
		return u
	}
	return nil
}

// frameProgram is installed next to this program.
func frameProgram() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(exe), "Cockpitfenster.exe")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func startFrames() error {
	p := frameProgram()
	if p == "" {
		return os.ErrNotExist
	}
	cmd := exec.Command(p, "-still")
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (s *server) frames(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/fenster/")
	target := s.frameTarget()
	if rest == "start" && r.Method == http.MethodPost {
		if err := startFrames(); err != nil {
			log.Printf("Cockpitfenster: %v", err)
			http.Error(w, "Das Programm ließ sich nicht starten.", http.StatusInternalServerError)
		}
		return
	}
	if target == nil && frameProgram() == "" {
		http.NotFound(w, r) // the bar leaves the page out
		return
	}
	if r.Method == http.MethodHead {
		return
	}
	asleep := func(w http.ResponseWriter, r *http.Request, _ error) {
		if rest != "" && rest != "aufbau" && rest != "beamer" && rest != "planer" {
			http.Error(w, "läuft nicht", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		l, button := s.lang(), ""
		if frameProgram() != "" {
			button = `<p><button onclick="this.disabled=true;fetch('/fenster/start',{method:'POST'})">` + say(l, "Jetzt starten") + `</button>`
		}
		io.WriteString(w, `<!doctype html><html lang="`+l+`"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>HomePit</title><style>body{margin:0;background:#171e2b;color:#fff;font:17px/1.5 system-ui,sans-serif;display:grid;place-items:center;min-height:100vh;text-align:center}main{padding:24px;max-width:460px}h1{font-size:20px}p{color:#a9b6cc}button{font:600 16px system-ui;color:#06202e;background:#7fd5ff;border:0;border-radius:8px;min-height:44px;padding:8px 20px}button:disabled{opacity:.6}</style><main><h1>`+say(l, "Der Blick ist gerade ausgeschaltet")+`</h1><p>`+say(l, "Dieser Teil von HomePit steuert, was deine Monitore zeigen, und zeichnet Fensterrahmen und Regen.")+button+`</main><script>if(parent!==window)parent.postMessage({flypad:'online'},location.origin);setInterval(()=>fetch('/fenster/state').then(r=>{if(r.ok)location.reload()}).catch(()=>{}),2000)</script>`)
	}
	if target == nil {
		asleep(w, r, nil)
		return
	}
	(&httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme, p.Out.URL.Host, p.Out.URL.Path, p.Out.URL.RawPath = target.Scheme, target.Host, target.Path+rest, ""
			p.Out.Host = target.Host
			p.Out.Header.Del("Cookie")
			p.Out.Header.Set("Origin", target.Scheme+"://"+target.Host)
		},
		ErrorLog:     log.New(io.Discard, "", 0),
		ErrorHandler: asleep,
	}).ServeHTTP(w, r)
}
