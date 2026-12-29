//go:build !windows

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Only for development and tests: the program is meant for the simulator's PC.

// playSound only takes its time, so a test can follow the calls in the log.
func playSound(wav []byte) error {
	time.Sleep(time.Duration(len(wav)) * time.Second / 48000)
	return nil
}

func autostartFile() string {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "FlyPadRemote", "autostart")
}

func desktopFile() string { return filepath.Join(filepath.Dir(autostartFile()), "desktop") }

func canDesktop() bool { return true }

func onDesktop() bool { _, err := os.Stat(desktopFile()); return err == nil }

func setDesktop(on bool) error {
	if on {
		return os.WriteFile(desktopFile(), nil, 0o600)
	}
	os.Remove(desktopFile())
	return nil
}

func autostart() bool { _, err := os.Stat(autostartFile()); return err == nil }

func setAutostart(on bool) error {
	if on {
		return os.WriteFile(autostartFile(), nil, 0o600)
	}
	os.Remove(autostartFile())
	return nil
}

func findBrowser() string { return "" }

func profileInUse(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, "SingletonLock"))
	return err == nil
}

func openPage(url string)        { fmt.Println("Öffne", url) }
func tell(text string, bad bool) { fmt.Println(text) }
func ask(text string) bool {
	fmt.Println("Frage:", text)
	return os.Getenv("FLYPAD_ANSWER") == "ja"
}
func startLog(dir string)                                                   {}
func wait(_, _, _ func(), quit chan struct{}, _, _ func() string, _ func()) { <-quit }

func systemVersion() string { return "" }

func runInstaller(file string) error { fmt.Println("Installiere", filepath.Base(file)); return nil }

func windowsLanguage() string { return cmp.Or(os.Getenv("FLYPAD_LANG"), "de") }

// dialSim reaches a pretend simulator in tests.
func dialSim() (simStream, error) {
	if a := os.Getenv("FLYPAD_SIMCONNECT"); a != "" {
		return net.Dial("tcp", a)
	}
	return nil, errors.New("no simulator")
}

// The tests describe the monitors and say whether the simulator runs.
func displays() []display {
	list := []display{}
	json.Unmarshal([]byte(os.Getenv("FLYPAD_DISPLAYS")), &list)
	return list
}

func simRunning() bool {
	_, err := os.Stat(os.Getenv("FLYPAD_SIM_RUNNING"))
	return err == nil
}
