package main

// Looks once a day whether there is a newer release on GitHub, says so, and installs it when the pilot asks for it. Nothing
// is ever installed unasked. What counts is a file of our own repository over https with the size and the checksum that
// GitHub names for it. So whoever may publish there decides what gets installed.
//
// The address is set when the program is built, see installer/build.sh. Without it it asks nobody.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var updateURL string // https://api.github.com/repos/<owner>/<repository>/releases/latest

type release struct {
	Version string
	Notes   string // what is new, as it stands on GitHub
	File    string // address of the installer
	SHA256  string
	Size    int64
}

const largestInstaller = 200 << 20

var (
	versionPattern  = regexp.MustCompile(`^\d+(\.\d+){1,2}$`)
	installerName   = regexp.MustCompile(`^homepit-setup(-[\d.]+)?\.exe$`)
	errNotOurs      = errors.New("Die neue Version ließ sich nicht prüfen. Es wurde nichts installiert.")
	errUpdateFailed = errors.New("Die neue Version ließ sich nicht laden. Versuche es später noch einmal.")
)

// newer compares version numbers part by part.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			return n > m
		}
	}
	return false
}

// safeAddress is one that nobody on the way can change. A test may use this PC.
func safeAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" && u.Host != "" || u.Scheme == "http" && u.Hostname() == "127.0.0.1")
}

var updateClient = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 5 || !safeAddress(r.URL.String()) {
		return errNotOurs
	}
	return nil
}}

func fetchSmall(address string) ([]byte, error) {
	r, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "HomePit") // nothing about this PC
	res, err := updateClient.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

// readRelease reads the answer of GitHub about the latest release. files is where its files have to lie. nil without an error
// means that no installer is there yet.
func readRelease(data []byte, files string) (*release, error) {
	var a struct {
		Tag        string `json:"tag_name"`
		Body       string
		Draft      bool
		Prerelease bool
		Assets     []struct {
			Name, Digest, State string
			Size                int64
			URL                 string `json:"browser_download_url"`
		}
	}
	if json.Unmarshal(data, &a) != nil {
		return nil, errNotOurs
	}
	r := release{Version: strings.TrimPrefix(a.Tag, "v"), Notes: a.Body}
	if !versionPattern.MatchString(r.Version) {
		return nil, errNotOurs
	}
	if a.Draft || a.Prerelease {
		return nil, nil
	}
	for _, f := range a.Assets {
		if !installerName.MatchString(f.Name) || f.State != "uploaded" {
			continue
		}
		sum, known := strings.CutPrefix(f.Digest, "sha256:")
		if _, err := hex.DecodeString(sum); err != nil || !known || len(sum) != 64 || f.Size <= 0 || f.Size > largestInstaller || !safeAddress(f.URL) || !strings.HasPrefix(f.URL, files) {
			return nil, errNotOurs
		}
		r.File, r.SHA256, r.Size = f.URL, sum, f.Size
		return &r, nil
	}
	return nil, nil
}

// notesIn takes the lines with a dash from the part of the notes in the language of the pilot: German or else English.
func notesIn(l, notes string) string {
	want := map[bool]string{true: "deutsch", false: "english"}[l == "de"]
	var out []string
	on := false
	for line := range strings.Lines(notes) {
		line = strings.TrimSpace(line)
		head := strings.ToLower(strings.Trim(line, "#* "))
		if strings.HasPrefix(line, "**") || strings.HasPrefix(line, "#") {
			on = strings.HasPrefix(head, want)
		}
		if text, ok := strings.CutPrefix(line, "- "); on && ok && len(out) < 5 {
			out = append(out, strings.TrimSuffix(strings.NewReplacer("**", "", "`", "").Replace(text), ".")+".")
		}
	}
	return strings.Join(out, " ")
}

// lookForUpdate asks for a newer version. nil means there is none.
func lookForUpdate() (*release, error) {
	if updateURL == "" || !safeAddress(updateURL) {
		return nil, nil
	}
	data, err := fetchSmall(updateURL)
	if err != nil {
		return nil, err
	}
	files := strings.TrimSuffix(strings.Replace(updateURL, "https://api.github.com/repos/", "https://github.com/", 1), "/latest") + "/download/"
	r, err := readRelease(data, files)
	if err != nil || r == nil || !newer(r.Version, version) {
		return nil, err
	}
	return r, nil
}

// watchUpdates looks soon after the start and then once a day, unless the pilot has switched it off. Right after the PC has
// started there may be no network yet, so it tries again soon.
func (s *server) watchUpdates(first, every time.Duration) {
	if updateURL == "" {
		return
	}
	os.RemoveAll(filepath.Join(s.dir, "neue-version")) // the installer of this version has done its work
	asked := ""
	for wait, failed := first, 0; ; {
		time.Sleep(wait)
		wait = every
		if s.desk.get().NoUpdates {
			continue
		}
		if s.checkUpdate() != nil {
			if failed++; failed <= 5 {
				wait = min(time.Minute, every)
			} else {
				wait = min(time.Hour, every)
			}
			continue
		}
		failed = 0
		if v := s.updateNews()["Version"]; v != "" && v != asked {
			asked = v
			go s.askUpdate(v, time.Minute)
		}
	}
}

// askUpdate asks once in each run whether the new version should be installed, never during a flight.
func (s *server) askUpdate(v string, every time.Duration) {
	for simRunning() {
		time.Sleep(every)
	}
	news := s.updateNews()
	if news["Version"] != v { // switched off, or there is another one by now
		return
	}
	l := s.lang()
	text := say(l, "HomePit {0} ist da. Möchtest du jetzt aktualisieren?", v)
	if news["Notes"] != "" {
		text += "\n\n" + news["Notes"]
	}
	if !ask(text + "\n\n" + say(l, "HomePit lädt die neue Version und startet dann neu. Deine Einstellungen bleiben.")) {
		return
	}
	if err := s.installUpdate(); err != nil {
		tell(say(s.lang(), err.Error()), true)
	}
}

func (s *server) checkUpdate() error {
	r, err := lookForUpdate()
	if err != nil {
		log.Printf("Neue Version: %v", err)
		return err
	}
	s.mu.Lock()
	s.update = r
	s.mu.Unlock()
	return nil
}

// updateNews is what the pages say about a newer version.
func (s *server) updateNews() map[string]string {
	s.mu.Lock()
	r := s.update
	s.mu.Unlock()
	if r == nil || s.desk.get().NoUpdates {
		return nil
	}
	return map[string]string{"Version": r.Version, "Notes": notesIn(s.lang(), r.Notes)}
}

// loadInstaller puts the installer into dir and checks it before anybody may start it.
func loadInstaller(r *release, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	res, err := updateClient.Get(r.File)
	if err != nil {
		return "", errUpdateFailed
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errUpdateFailed
	}
	file := filepath.Join(dir, "homepit-setup-"+r.Version+".exe")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(res.Body, r.Size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(file)
		return "", errUpdateFailed
	}
	if n != r.Size || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), r.SHA256) {
		os.Remove(file)
		return "", errNotOurs
	}
	return file, nil
}

// installUpdate loads the newer version and starts its installer, which ends this program and starts the new one.
func (s *server) installUpdate() error {
	s.mu.Lock()
	r := s.update
	s.mu.Unlock()
	if r == nil {
		return errors.New("Es gibt gerade keine neuere Version.")
	}
	if simRunning() {
		return errors.New("Beende zuerst den Simulator. Dann aktualisiert HomePit sich in Ruhe.")
	}
	if !s.updating.TryLock() {
		return errors.New("Die neue Version wird schon geladen.")
	}
	defer s.updating.Unlock()
	file, err := loadInstaller(r, filepath.Join(s.dir, "neue-version"))
	if err != nil {
		return err
	}
	if simRunning() { // loading takes a while
		return errors.New("Beende zuerst den Simulator. Dann aktualisiert HomePit sich in Ruhe.")
	}
	log.Printf("Version %s wird installiert", r.Version)
	return runInstaller(file)
}
