package main

// The frames are made in a process of their own: at idle priority, so that the simulator keeps the processor, and whatever a
// strange model does there, the windows stay.

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"cockpitfenster/cockpit"
	"cockpitfenster/flugzeug"
)

// packages are the simulator's folders, and the one for the finished frames.
func packages(test string) (roots []string, cache string) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	cache = filepath.Join(base, "FlyPadRemote", "Flugzeuge")
	if test != "" {
		return []string{filepath.Join(test, "Community"), filepath.Join(test, "Official", "OneStore")}, cache
	}
	return flugzeug.Packages(os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")), cache
}

func bakeApart(test string) func(folder, title string, d cockpit.Desk) error {
	return func(folder, title string, d cockpit.Desk) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
		defer stop()
		c := exec.CommandContext(ctx, exe, "-rahmen="+folder, "-lackierung="+title, "-simulator="+test, fmt.Sprintf("-tisch=%v,%v,%v,%v,%v,%v", d.Left, d.Middle, d.Right, d.Gap, d.FarLeft, d.FarRight))
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.IDLE_PRIORITY_CLASS | windows.CREATE_NO_WINDOW}
		out, err := c.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %.600s", err, out)
		}
		return nil
	}
}

func bakeHere(roots []string, cache, folder, title, table string) {
	d := cockpit.Usual
	if n, err := fmt.Sscanf(table, "%g,%g,%g,%g,%g,%g", &d.Left, &d.Middle, &d.Right, &d.Gap, &d.FarLeft, &d.FarRight); n != 6 {
		log.Fatal(err)
	}
	a, err := flugzeug.Open(roots).Find(folder, title)
	if err == nil {
		_, _, err = a.Load(cache, d)
	}
	if err != nil {
		log.Fatal(err)
	}
}
