package main

import (
	"math"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	gdi32            = windows.NewLazySystemDLL("gdi32.dll")
	enumMonitors     = user32.NewProc("EnumDisplayMonitors")
	monitorInfo      = user32.NewProc("GetMonitorInfoW")
	dpiForMonitor    = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	enumDevices      = user32.NewProc("EnumDisplayDevicesW")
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

type displayDevice struct {
	size  uint32
	name  [32]uint16
	text  [128]uint16
	flags uint32
	id    [128]uint16
	key   [128]uint16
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
	dev := displayDevice{}
	dev.size = uint32(unsafe.Sizeof(dev))
	if ok, _, _ := enumDevices.Call(uintptr(unsafe.Pointer(&info.device[0])), 0, uintptr(unsafe.Pointer(&dev)), 0); ok != 0 {
		if part := strings.Split(windows.UTF16ToString(dev.id[:]), `\`); len(part) > 1 { // MONITOR\GSM5BD3\{…}
			d.Model = part[1]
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

func simRunning() bool {
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(list)
	p := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(list, &p); err == nil; err = windows.Process32Next(list, &p) {
		switch strings.ToLower(windows.UTF16ToString(p.ExeFile[:])) {
		case "flightsimulator.exe", "flightsimulator2024.exe":
			return true
		}
	}
	return false
}
