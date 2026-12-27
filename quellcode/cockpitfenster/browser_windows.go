package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func findBrowser() string {
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			file, _, err := k.GetStringValue("")
			k.Close()
			if err == nil {
				if _, err := os.Stat(file); err == nil {
					return file
				}
			}
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			file := filepath.Join(os.Getenv(env), rel)
			if _, err := os.Stat(file); err == nil {
				return file
			}
		}
	}
	return ""
}

// openPage shows the sliders in a small window of their own in the middle of a monitor.
func openPage(address, dir string, on display, w, h int) {
	browser := findBrowser()
	if browser == "" {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", address).Start(); err != nil {
			log.Printf("Seite öffnen: %v", err)
		}
		return
	}
	k := max(on.Scale, 1)
	x, y := float64(on.X)/k+(float64(on.W)/k-float64(w))/2, float64(on.Y)/k+max((float64(on.H)/k-float64(h))/2, 0)
	cmd := exec.Command(browser, "--app="+address, "--user-data-dir="+filepath.Join(dir, "Regler"), "--no-first-run", "--no-default-browser-check",
		"--disable-background-mode", "--hide-crash-restore-bubble", fmt.Sprintf("--window-position=%d,%d", int(x), int(y)), fmt.Sprintf("--window-size=%d,%d", w, h))
	if err := cmd.Start(); err != nil {
		log.Printf("Seite öffnen: %v", err)
		return
	}
	go cmd.Wait()
}
