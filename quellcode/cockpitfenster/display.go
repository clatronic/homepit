package main

// A monitor that Windows knows.
type display struct {
	Name       string // for example \\.\DISPLAY2
	X, Y, W, H int
	Inch       float64 // 0 if the monitor does not tell
	Main       bool
	Model      string  // the maker's code, for example GSM5BD3, "" if unknown
	Scale      float64 // 1.5 for 150 %
}
