package main

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// replaceOther ends a Cockpitfenster that runs from another place, which is another version. It has nothing to lose, its
// settings are saved at once.
func replaceOther() bool {
	own, err := os.Executable()
	if err != nil {
		return false
	}
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(list)
	done := false
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(list, &p); err == nil; err = windows.Process32Next(list, &p) {
		if strings.EqualFold(windows.UTF16ToString(p.ExeFile[:]), "Cockpitfenster.exe") && int(p.ProcessID) != os.Getpid() {
			done = end(p.ProcessID, own) || done
		}
	}
	return done
}

func end(id uint32, own string) bool {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, id)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	path := make([]uint16, 1024)
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(h, 0, &path[0], &n) != nil || strings.EqualFold(filepath.Clean(windows.UTF16ToString(path[:n])), filepath.Clean(own)) {
		return false
	}
	if windows.TerminateProcess(h, 0) != nil {
		return false
	}
	windows.WaitForSingleObject(h, 3000)
	return true
}
