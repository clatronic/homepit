package main

import "golang.org/x/sys/windows"

// calm leaves the simulator the first pick of the processor.
func calm() { windows.SetPriorityClass(windows.CurrentProcess(), windows.IDLE_PRIORITY_CLASS) }

func show(file string) {
	f, _ := windows.UTF16PtrFromString(file)
	windows.ShellExecute(0, nil, f, nil, nil, windows.SW_SHOWNORMAL)
}
