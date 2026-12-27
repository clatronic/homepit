package main

// A file for asking for help: what the program knows about itself and this PC, without anything private. The pilot reads
// it before saving it, and nothing is sent.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

var (
	ipPattern      = regexp.MustCompile(`(?:[A-Za-z]/)?\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)
	ip6Pattern     = regexp.MustCompile(`(?i)\b[0-9a-f]{1,4}(?::[0-9a-f]{0,4}){2,7}(?:%\w+)?`)
	mailPattern    = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`)
	secretPattern  = regexp.MustCompile(`\b(?:sk-[\w-]+|[A-Za-z0-9+=]{26,}|[0-9a-f]{20,})`)
	addressPattern = regexp.MustCompile(`(https?://[^/\s"?]+)[^\s"]*`)
	homePattern    = regexp.MustCompile(`(?i)([a-z]:\\users\\|/home/)[^\\/\r\n"]+`)
	codePattern    = regexp.MustCompile(`\b\d{6}\b`)
)

// private takes out names, addresses, keys and everything in secrets.
func private(text string, secrets ...string) string {
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	text = homePattern.ReplaceAllString(text, "${1}…")
	for _, s := range secrets {
		if len(s) > 2 {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(s)).ReplaceAllString(text, "…")
		}
	}
	text = addressPattern.ReplaceAllString(text, "$1/…")
	text = mailPattern.ReplaceAllString(text, "…")
	text = secretPattern.ReplaceAllString(text, "…")
	text = ipPattern.ReplaceAllStringFunc(text, func(a string) string {
		if a[0] > '9' { // as in Chrome/141.0.0.0
			return a
		}
		if ip := net.ParseIP(a); ip != nil && ip.IsLoopback() {
			return a
		}
		return "x.x.x.x"
	})
	text = codePattern.ReplaceAllString(text, "…") // it could be a PIN
	return ip6Pattern.ReplaceAllStringFunc(text, func(a string) string {
		if strings.Count(a, ":") == 2 && regexp.MustCompile(`^\d\d:\d\d:\d\d$`).MatchString(a) {
			return a // the time in the log
		}
		return "x:x"
	})
}

// lastLines reads the end of a log.
func lastLines(file string, n int) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return "-"
	}
	lines := strings.Split(strings.TrimSpace(strings.ToValidUTF8(string(data), "")), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

func (s *server) report(visits []string) string {
	set, key, pin := s.desk.get(), "", ""
	key, pin = s.secrets()
	connected, devices := s.hub.status()
	s.mu.Lock()
	folder, problem, seat, waiting := s.folder, s.problem, s.seat, s.waiting
	s.mu.Unlock()
	var b strings.Builder
	line := func(name string, v any) { fmt.Fprintf(&b, "%-22s %v\n", name+":", v) }
	yes := func(v bool) string { return map[bool]string{true: "yes", false: "no"}[v] }
	b.WriteString("HomePit report\n\n")
	line("HomePit", version)
	line("Date", time.Now().Format("2006-01-02 15:04"))
	line("System", cmp.Or(systemVersion(), runtime.GOOS))
	line("Language", s.lang()+" / "+windowsLanguage())
	line("Browser", strings.TrimSuffix(filepath.Base(cmp.Or(findBrowser(), "none")), ".exe"))
	b.WriteString("\nAircraft\n")
	line("A32NX found", yes(folder != ""))
	if folder != "" {
		var m struct {
			Version string `json:"package_version"`
		}
		data, _ := os.ReadFile(filepath.Join(folder, "manifest.json"))
		json.Unmarshal(data, &m)
		line("A32NX version", cmp.Or(m.Version, "?"))
	}
	if problem == goodNews {
		problem = "ok, installed"
	}
	line("Extension", cmp.Or(say("en", problem), "ok"))
	line("Waits for the end", yes(waiting))
	line("View from the seat", cmp.Or(say("en", seat), "-"))
	b.WriteString("\nSimulator\n")
	line("Running", yes(simRunning()))
	line("Connected", yes(connected))
	line("Devices", devices)
	b.WriteString("\nMonitors\n")
	state, _ := s.monitorState()
	line("Setup", cmp.Or(state, "none"))
	for i, d := range displays() {
		line(fmt.Sprintf("Monitor %d", i+1), fmt.Sprintf("%d x %d at %d, %d, %v inch, main %s", d.W, d.H, d.X, d.Y, d.Inch, yes(d.Main)))
	}
	line("View program", yes(s.look() != nil))
	b.WriteString("\nSettings\n")
	line("Start with Windows", yes(autostart()))
	line("Windows on the PC", len(set.Windows))
	line("Saved setups", len(set.Start.Lineups))
	line("Voice assistant", yes(!set.Assistant.IsZero()))
	b.WriteString("\nLast opened\n")
	for _, v := range visits {
		b.WriteString(v + "\n")
	}
	b.WriteString("\nLog of HomePit\n" + lastLines(filepath.Join(s.dir, "protokoll.txt"), 120) + "\n")
	b.WriteString("\nLog of the view\n" + lastLines(filepath.Join(s.dir, "cockpitfenster.txt"), 80) + "\n")
	host, _ := os.Hostname()
	secrets := []string{key, pin, host, os.Getenv("USERNAME"), os.Getenv("USERDOMAIN")}
	if home, err := os.UserHomeDir(); err == nil && runtime.GOOS == "windows" {
		secrets = append(secrets, filepath.Base(home))
	}
	for _, l := range set.Start.Lineups {
		secrets = append(secrets, l.Name)
	}
	return private(b.String(), secrets...)
}
