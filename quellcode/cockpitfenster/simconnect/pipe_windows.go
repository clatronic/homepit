package simconnect

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// Dial opens the simulator's pipe. It has to be overlapped: otherwise Windows holds back what is written while the program
// waits for the next message.
func Dial() (io.ReadWriteCloser, error) {
	name, err := windows.UTF16PtrFromString(Pipe)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), Pipe), nil
}
