package main

// The menu: the same page that tablets and phones show, on this PC in a window of its own without tabs and address line. The
// symbol next to the clock, the start menu and Ctrl+Alt+E over the simulator all open this one window.

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"
)

const menuWidth, menuHeight = 1180, 900

// openMenu shows a view in the middle of a monitor. A window that is already open closes itself, see index.html.
func (s *server) openMenu(view string, on display) {
	key, _ := s.secrets()
	link := s.base() + "/?k=" + key
	browser := s.desk.browser
	if browser == "" {
		browser = findBrowser()
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "FlyPadRemote", "Regler")
	if browser == "" || os.MkdirAll(dir, 0o755) != nil {
		openPage(link + "#" + view)
		return
	}
	n := time.Now().UnixMilli()
	s.menu.Store(n)
	cmd := exec.Command(browser, menuArgs(fmt.Sprintf("%s&menu=%d#%s", link, n, view), dir, on)...)
	if err := cmd.Start(); err != nil {
		log.Printf("Menü: %v", err)
		openPage(link + "#" + view)
		return
	}
	go cmd.Wait()
}

func menuArgs(address, profile string, on display) []string {
	args := []string{"--app=" + address, "--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--hide-crash-restore-bubble"}
	if on.W <= 0 || on.H <= 0 {
		return args
	}
	k := max(on.Scale, 1)
	w, h := min(menuWidth, float64(on.W)/k), min(menuHeight, float64(on.H)/k-48) // the taskbar
	x, y := float64(on.X)/k+(float64(on.W)/k-w)/2, float64(on.Y)/k+max((float64(on.H)/k-48-h)/2, 0)
	return append(args, fmt.Sprintf("--window-position=%d,%d", int(x), int(y)), fmt.Sprintf("--window-size=%d,%d", int(w), int(h)))
}

// mainDisplay is the one with the taskbar.
func mainDisplay() display {
	list := displays()
	if i := slices.IndexFunc(list, func(d display) bool { return d.Main }); i >= 0 {
		return list[i]
	}
	return display{}
}

// menuWindow tells an open window which one is the newest. Cockpitfenster has the key and may open a new one.
func (s *server) menuWindow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, strconv.FormatInt(s.menu.Load(), 10))
		return
	}
	key, _ := s.secrets()
	var v struct {
		View string
		On   display
	}
	if r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-FlyPad-Key")), []byte(key)) != 1 ||
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&v) != nil || !menuView.MatchString(v.View) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.openMenu(v.View, v.On)
}

// askMenu has the program that already runs show its menu.
func askMenu(base, key, view string) {
	body, _ := json.Marshal(map[string]any{"View": view, "On": mainDisplay()})
	r, err := http.NewRequest(http.MethodPost, base+"/setup/menu", bytes.NewReader(body))
	if err != nil {
		return
	}
	r.Header.Set("X-FlyPad-Key", key)
	if answer, err := (&http.Client{Timeout: 5 * time.Second, CheckRedirect: stay}).Do(r); err == nil {
		answer.Body.Close()
	}
}

var menuView = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
