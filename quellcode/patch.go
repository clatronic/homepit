package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	packageName = "flybywire-aircraft-a320-neo"
	hostScript  = "html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js"
	padScript   = "html_ui/Pages/VCockpit/Instruments/A32NX/EFB/efb.js"
	beginMark   = "\n/* FLYPAD-REMOTE-BEGIN */\n"
	endMark     = "\n/* FLYPAD-REMOTE-END */\n"
)

// marks returns the comments around our part of a file.
func marks(name string) (begin, end string) {
	if strings.HasSuffix(name, ".cfg") {
		return "\n; FLYPAD-REMOTE-BEGIN\n", "\n; FLYPAD-REMOTE-END\n"
	}
	return beginMark, endMark
}

// strip removes the block added by apply and leaves FlyByWire's file exactly as it was.
func strip(name, s string) string {
	beginMark, endMark := marks(name)
	i := strings.Index(s, beginMark)
	if i < 0 {
		return s
	}
	j := strings.Index(s[i:], endMark)
	if j < 0 {
		return s[:i]
	}
	return s[:i] + s[i+j+len(endMark):]
}

// setLayoutSize updates the size of one file in layout.json. The simulator ignores files whose size does not match.
func setLayoutSize(layout []byte, path string, size int) ([]byte, error) {
	for _, m := range regexp.MustCompile(`\{[^{}]*\}`).FindAllIndex(layout, -1) {
		var e struct{ Path string }
		if json.Unmarshal(layout[m[0]:m[1]], &e) != nil || !strings.EqualFold(strings.ReplaceAll(e.Path, `\`, "/"), path) {
			continue
		}
		entry := regexp.MustCompile(`("size"\s*:\s*)\d+`).ReplaceAll(layout[m[0]:m[1]], []byte(fmt.Sprintf("${1}%d", size)))
		out := append([]byte{}, layout[:m[0]]...)
		out = append(out, entry...)
		return append(out, layout[m[1]:]...), nil
	}
	return nil, fmt.Errorf("%s fehlt in layout.json", path)
}

// readFile waits for a file that another program holds for a moment. A file that does not exist is no reason to wait.
func readFile(name string) (data []byte, err error) {
	for range 20 {
		if data, err = os.ReadFile(name); err == nil || errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	return data, err
}

// writeFile replaces a file in one step, so a crash cannot leave half a file in the aircraft.
func writeFile(path string, data []byte) error {
	tmp := path + ".flypadremote"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Sync(), f.Close()) // a power cut right after this must not leave an empty file
	if err != nil {
		os.Remove(tmp)
		return err
	}
	for range 10 { // a virus scanner may hold the old file for a moment
		if err = os.Rename(tmp, path); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// apply installs the simulator side into the aircraft, or removes it where the script is empty. It reports whether anything changed.
func apply(pkg string, scripts map[string]string) (bool, error) {
	return applyIf(true, pkg, blocks(scripts))
}

// files says for each file what it becomes.
type files map[string]func(data []byte) ([]byte, error)

// blocks puts a script at the end of each file, or removes it where the script is empty.
func blocks(scripts map[string]string) files {
	out := files{}
	for name, script := range scripts {
		out[name] = func(data []byte) ([]byte, error) {
			text := strip(name, string(data))
			if script != "" {
				begin, end := marks(name)
				text += begin + script + end
			}
			return []byte(text), nil
		}
	}
	return out
}

// applyIf says whether the package differs from what it should be and, if really is set, makes it so.
func applyIf(really bool, pkg string, want files) (bool, error) {
	layoutPath := filepath.Join(pkg, "layout.json")
	layout, err := os.ReadFile(layoutPath)
	if err != nil {
		return false, err
	}
	newLayout := layout
	old, next := map[string][]byte{}, map[string][]byte{}
	for name, change := range want {
		data, err := os.ReadFile(filepath.Join(pkg, filepath.FromSlash(name)))
		if err != nil {
			return false, err
		}
		text, err := change(data)
		if err != nil {
			return false, err
		}
		if newLayout, err = setLayoutSize(newLayout, name, len(text)); err != nil {
			return false, err
		}
		if string(text) != string(data) {
			old[name], next[name] = data, text
		}
	}
	if len(next) == 0 && string(newLayout) == string(layout) {
		return false, nil
	}
	if !really {
		return true, nil
	}
	var done []string
	for name, data := range next {
		if err = writeFile(filepath.Join(pkg, filepath.FromSlash(name)), data); err != nil {
			break
		}
		done = append(done, name)
	}
	if err == nil {
		err = writeFile(layoutPath, newLayout)
	}
	if err != nil {
		// layout.json still has the old sizes, so every file goes back. One that is stuck must not keep the others from it.
		for _, name := range done {
			if e := writeFile(filepath.Join(pkg, filepath.FromSlash(name)), old[name]); e != nil {
				err = errors.Join(err, fmt.Errorf("zurück zum Original: %w", e))
			}
		}
		return false, err
	}
	return true, nil
}

// userConfigs lists where the simulators keep their settings: MSFS 2020 and 2024, Store and Steam versions.
func userConfigs() []string {
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	return []string{
		filepath.Join(local, "Packages", "Microsoft.FlightSimulator_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"),
		filepath.Join(roaming, "Microsoft Flight Simulator", "UserCfg.opt"),
		filepath.Join(local, "Packages", "Microsoft.Limitless_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"),
		filepath.Join(roaming, "Microsoft Flight Simulator 2024", "UserCfg.opt"),
	}
}

// findPackages looks for the A32NX in the Community folder of each simulator.
func findPackages() []string {
	var found []string
	for _, cfg := range userConfigs() {
		data, err := os.ReadFile(cfg)
		if err != nil {
			continue
		}
		m := installPath.FindSubmatch(data)
		if m == nil {
			continue
		}
		pkg := filepath.Join(string(m[1]), "Community", packageName)
		if _, err := os.Stat(filepath.Join(pkg, "layout.json")); err == nil {
			found = append(found, pkg)
		}
	}
	return found
}
