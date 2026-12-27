package main

import (
	"math"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	gdi32            = windows.NewLazySystemDLL("gdi32.dll")
	enumMonitors     = user32.NewProc("EnumDisplayMonitors")
	monitorInfo      = user32.NewProc("GetMonitorInfoW")
	dpiForMonitor    = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	createDC         = gdi32.NewProc("CreateDCW")
	deleteDC         = gdi32.NewProc("DeleteDC")
	getDeviceCaps    = gdi32.NewProc("GetDeviceCaps")
	displaysMu       sync.Mutex
	foundDisplays    []display
	displaysCallback = sync.OnceValue(func() uintptr { return windows.NewCallback(foundDisplay) })
)

type monitorInfoEx struct {
	size          uint32
	monitor, work struct{ left, top, right, bottom int32 }
	flags         uint32
	device        [32]uint16
}

func foundDisplay(handle, _, _, _ uintptr) uintptr {
	info := monitorInfoEx{size: uint32(unsafe.Sizeof(monitorInfoEx{}))}
	if ok, _, _ := monitorInfo.Call(handle, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 1
	}
	r := info.monitor
	d := display{Name: windows.UTF16ToString(info.device[:]), X: int(r.left), Y: int(r.top), W: int(r.right - r.left), H: int(r.bottom - r.top), Main: info.flags&1 != 0}
	if dc, _, _ := createDC.Call(uintptr(unsafe.Pointer(&info.device[0])), uintptr(unsafe.Pointer(&info.device[0])), 0, 0); dc != 0 {
		mmW, _, _ := getDeviceCaps.Call(dc, 4) // HORZSIZE
		mmH, _, _ := getDeviceCaps.Call(dc, 6) // VERTSIZE
		deleteDC.Call(dc)
		if inch := math.Round(math.Hypot(float64(int32(mmW)), float64(int32(mmH))) / 25.4); inch >= 10 && inch <= 100 {
			d.Inch = inch
		}
	}
	var dpiX, dpiY uint32
	if dpiForMonitor.Find() == nil {
		if r, _, _ := dpiForMonitor.Call(handle, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); r == 0 && dpiX > 0 {
			d.Scale = float64(dpiX) / 96
		}
	}
	foundDisplays = append(foundDisplays, d)
	return 1
}

// displays lists the monitors in Windows' own order. The program is aware of each monitor's scaling, so these are real pixels.
func displays() []display {
	displaysMu.Lock()
	defer displaysMu.Unlock()
	foundDisplays = []display{}
	enumMonitors.Call(0, 0, displaysCallback(), 0)
	return foundDisplays
}

// simRunning says whether the simulator is up. Its process sometimes hangs on after it has ended, see simWatch.
func simRunning() bool {
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(list)
	process, window := false, false
	p := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(list, &p); err == nil; err = windows.Process32Next(list, &p) {
		switch strings.ToLower(windows.UTF16ToString(p.ExeFile[:])) {
		case "flightsimulator.exe", "flightsimulator2024.exe":
			if p.Threads > 0 && !ended(p.ProcessID) {
				process, window = true, window || hasWindow(p.ProcessID)
			}
		}
	}
	return theSim.running(process, window, time.Now())
}

// ended is true for a process that is over and only listed because another program still has a handle to it.
func ended(id uint32) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, id)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	state, err := windows.WaitForSingleObject(h, 0)
	return err == nil && state == windows.WAIT_OBJECT_0
}

var (
	windowsMu   sync.Mutex // seeWindow has no other way to its answer
	windowOf    uint32
	windowFound bool
	seeWindow   = windows.NewCallback(func(w windows.HWND, _ uintptr) uintptr {
		var id uint32
		windows.GetWindowThreadProcessId(w, &id)
		if id == windowOf && windows.IsWindowVisible(w) {
			windowFound = true
			return 0
		}
		return 1
	})
)

func hasWindow(id uint32) bool {
	windowsMu.Lock()
	defer windowsMu.Unlock()
	windowOf, windowFound = id, false
	windows.EnumWindows(seeWindow, nil)
	return windowFound
}
