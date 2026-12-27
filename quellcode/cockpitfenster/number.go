package main

import "image"

// drawNumber puts a large number on a dark sign in the middle of a transparent picture, in strokes like on a clock radio.
func drawNumber(px []byte, w, h, n int) {
	fill := func(r image.Rectangle, b, g, rr byte) {
		r = r.Intersect(image.Rect(0, 0, w, h))
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				i := (y*w + x) * 4
				px[i], px[i+1], px[i+2], px[i+3] = b, g, rr, 255
			}
		}
	}
	var digits []int
	for ; n > 0 || digits == nil; n /= 10 {
		digits = append([]int{n % 10}, digits...)
	}
	tall := h * 2 / 5
	wide, bold := tall/2, tall/7
	step := wide + bold
	left, top := (w-step*len(digits)+bold)/2, (h-tall)/2
	fill(image.Rect(left-2*bold, top-2*bold, left+step*len(digits)-bold+2*bold, top+tall+2*bold), 0x2b, 0x1e, 0x17)
	half := (tall - bold) / 2
	strokes := [7]image.Rectangle{ // top, both upper, middle, both lower, bottom
		image.Rect(0, 0, wide, bold), image.Rect(0, 0, bold, half+bold), image.Rect(wide-bold, 0, wide, half+bold), image.Rect(0, half, wide, half+bold),
		image.Rect(0, half, bold, tall), image.Rect(wide-bold, half, wide, tall), image.Rect(0, tall-bold, wide, tall),
	}
	shapes := [10]string{"1110111", "0010010", "1011101", "1011011", "0111010", "1101011", "1101111", "1010010", "1111111", "1111011"}
	for i, d := range digits {
		for j, s := range strokes {
			if shapes[d][j] == '1' {
				fill(s.Add(image.Pt(left+i*step, top)), 0xff, 0xd5, 0x7f)
			}
		}
	}
}
