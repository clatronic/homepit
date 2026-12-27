package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"cockpitfenster/kopfkamera"
)

// A copy of this program under this name is the one for the PC with the webcam. So it speaks every language and needs no file
// of its own.
const headCameraFile = "HomePit-Kopfkamera.exe"

// headCamera tells whether this is that copy, a browser may have added a number to its name.
func headCamera(exe string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(exe)), "kopfkamera")
}

func runHeadCamera(film string, quiet bool) {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "FlyPadRemote")
	os.MkdirAll(dir, 0o755)
	if f, err := os.Create(filepath.Join(dir, "kopfkamera.txt")); err == nil {
		log.SetOutput(io.Writer(f))
	}
	l := language(dir, windowsLanguage())
	kopfkamera.Run(dir, film, quiet, func(text string, values ...string) string { return say(l, text, values...) }, func(page []byte) []byte { return inWords(page, l) })
}

// serveHeadCamera hands out the copy.
func serveHeadCamera(w http.ResponseWriter, r *http.Request) {
	exe, err := os.Executable()
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+headCameraFile+`"`)
	http.ServeFile(w, r, exe)
}
