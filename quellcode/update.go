package main

// Looks once a day whether there is a newer version, says so, and installs it when the pilot asks for it. Nothing is ever
// installed unasked. Both the news and the installer count only if they are signed with our own key.
//
// The address and the key are set when the program is built, see installer/build.sh. Without them it asks nobody.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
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

var (
	updateURL string // where homepit.json lies, and beside it its signature homepit.json.sig
	updateKey string // the public key, base64
)

type release struct {
	Version string
	Notes   map[string]string // what is new, by language
	File    string            // address of the installer
	SHA256  string
	Size    int64
}

const largestInstaller = 200 << 20

var (
	versionPattern  = regexp.MustCompile(`^\d+(\.\d+){1,2}$`)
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
	return io.ReadAll(io.LimitReader(res.Body, 1<<16))
}

// readRelease accepts only news that our key has signed.
func readRelease(data, signature []byte, key string) (*release, error) {
	public, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return nil, errNotOurs
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || !ed25519.Verify(public, data, sig) {
		return nil, errNotOurs
	}
	var r release
	if json.Unmarshal(data, &r) != nil || !versionPattern.MatchString(r.Version) || !safeAddress(r.File) || len(r.SHA256) != 64 || r.Size <= 0 || r.Size > largestInstaller {
		return nil, errNotOurs
	}
	return &r, nil
}

// look asks for a newer version. nil means there is none.
func lookForUpdate() (*release, error) {
	if updateURL == "" || updateKey == "" || !safeAddress(updateURL) {
		return nil, nil
	}
	data, err := fetchSmall(updateURL)
	if err != nil {
		return nil, err
	}
	sig, err := fetchSmall(updateURL + ".sig")
	if err != nil {
		return nil, err
	}
	r, err := readRelease(data, sig, updateKey)
	if err != nil || !newer(r.Version, version) {
		return nil, err
	}
	return r, nil
}

// watchUpdates looks soon after the start and then once a day, unless the pilot has switched it off.
func (s *server) watchUpdates(first, every time.Duration) {
	if updateURL == "" {
		return
	}
	os.RemoveAll(filepath.Join(s.dir, "neue-version")) // the installer of this version has done its work
	for wait := first; ; wait = every {
		time.Sleep(wait)
		if s.desk.get().NoUpdates {
			continue
		}
		s.checkUpdate()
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
	notes := r.Notes[s.lang()]
	if notes == "" {
		notes = r.Notes["en"]
	}
	return map[string]string{"Version": r.Version, "Notes": notes}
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
