package kopf

// The camera by way of Media Foundation, which every Windows has.

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	mfplat       = windows.NewLazySystemDLL("mfplat.dll")
	mfCore       = windows.NewLazySystemDLL("mf.dll")
	mfRead       = windows.NewLazySystemDLL("mfreadwrite.dll")
	mfStartup    = mfplat.NewProc("MFStartup")
	mfAttributes = mfplat.NewProc("MFCreateAttributes")
	mfMediaType  = mfplat.NewProc("MFCreateMediaType")
	mfDevices    = mfCore.NewProc("MFEnumDeviceSources")
	mfReader     = mfRead.NewProc("MFCreateSourceReaderFromMediaSource")
	mfReaderURL  = mfRead.NewProc("MFCreateSourceReaderFromURL")
)

func id(s string) *windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return &g
}

var (
	sourceType  = id("c60ac5fe-252a-478f-a0ef-bc8fa5f7cad3")
	videoDevice = id("8ac3587a-4ae7-42d8-99e0-0a6013eef90f")
	deviceName  = id("60d0e559-52f8-4fa2-bbce-acdb34a8ec01")
	mediaSource = id("279a808d-aec7-40c8-9c6b-a6b492c78a66")
	majorType   = id("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	subType     = id("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	frameSize   = id("1652c33d-d6b2-4012-b834-72030849a37d")
	frameRate   = id("c459a2e8-3d2c-4e44-b132-fee5156c7bb0")
	rowStride   = id("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
	video       = id("73646976-0000-0010-8000-00aa00389b71")
	nv12        = id("3231564e-0000-0010-8000-00aa00389b71")
	yuy2        = id("32595559-0000-0010-8000-00aa00389b71")
	rgb32       = id("00000016-0000-0010-8000-00aa00389b71")
	convert     = id("fb394f3d-ccf1-42ee-bbb3-f9b845d5681d")
)

// A com is an object of Windows. The first thing in it is the table of its functions.
type com struct{ table *[64]uintptr }

// The numbers of the functions in those tables.
const (
	release        = 2
	getUINT32      = 7
	getUINT64      = 8
	getGUID        = 10
	allocString    = 13
	setUINT32      = 21
	setUINT64      = 22
	setGUID        = 24
	activate       = 33
	sourceShutdown = 12
	nativeType     = 5
	currentType    = 6
	setCurrentType = 7
	readSample     = 9
	contiguous     = 41
	lock           = 3
	unlock         = 4
)

func (c *com) call(n int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(c.table[n], append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)...)
	return failed(r)
}

func (c *com) free() {
	if c != nil {
		c.call(release)
	}
}

func failed(r uintptr) error {
	switch v := uint32(r); {
	case v>>31 == 0:
		return nil
	case v == 0x80070005:
		return errors.New("Windows gibt die Kamera nicht frei. Schalte sie ein unter Einstellungen, Datenschutz, Kamera.")
	case v == 0xC00D3704, v == 0x80070020, v == 0xC00D3EA3:
		return errors.New("Die Kamera wird schon von einem anderen Programm benutzt.")
	case v == 0xC00D3EA2:
		return errors.New("Die Kamera wurde abgezogen.")
	default:
		return fmt.Errorf("Die Kamera antwortet nicht (%08X).", v)
	}
}

// ptr keeps what p points to off the stack, which Go may move while Windows still writes there.
func ptr[T any](p *T) uintptr {
	if never {
		sink = p
	}
	return uintptr(unsafe.Pointer(p))
}

var (
	never bool
	sink  any
)

func attributes(n int) (*com, error) {
	var a *com
	r, _, _ := mfAttributes.Call(ptr(&a), uintptr(n))
	return a, failed(r)
}

// devices calls f for each camera until it returns false.
func devices(f func(name string, d *com) bool) error {
	a, err := attributes(1)
	if err != nil {
		return err
	}
	defer a.free()
	if err := a.call(setGUID, ptr(sourceType), ptr(videoDevice)); err != nil {
		return err
	}
	var list **com
	var n uint32
	if r, _, _ := mfDevices.Call(ptr(a), ptr(&list), ptr(&n)); failed(r) != nil {
		return failed(r)
	}
	if list == nil {
		return nil
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(list))
	more := true
	for _, d := range unsafe.Slice(list, n) {
		var name *uint16
		var size uint32
		if d.call(allocString, ptr(deviceName), ptr(&name), ptr(&size)) == nil && more {
			text := windows.UTF16PtrToString(name)
			windows.CoTaskMemFree(unsafe.Pointer(name))
			more = f(text, d)
		}
		d.free()
	}
	return nil
}

func begin() (end func(), err error) {
	runtime.LockOSThread()
	windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	const version, full = 0x20070, 0
	if err := mfStartup.Find(); err != nil { // Windows N without the media pack
		runtime.UnlockOSThread()
		return nil, errors.New("Windows fehlt das Media Feature Pack.")
	}
	r, _, _ := mfStartup.Call(version, full)
	return func() { windows.CoUninitialize(); runtime.UnlockOSThread() }, failed(r)
}

// Cameras lists the names of the cameras on this PC.
func Cameras() (names []string) {
	end, err := begin()
	if err != nil {
		return nil
	}
	defer end()
	devices(func(name string, _ *com) bool { names = append(names, name); return true })
	return names
}

const firstVideo = 0xFFFFFFFC

type camera struct {
	reader, source *com
	name           string
	w, h, stride   int
	kind           windows.GUID // how the pixels are stored
	upside         bool         // the lowest row comes first
	px             []byte
}

func (c *camera) close() {
	c.reader.free()
	if c.source != nil {
		c.source.call(sourceShutdown)
		c.source.free()
	}
}

// open starts the camera with this name, or the first one. For tests the name can be a file with a video.
func open(name, file string) (c *camera, err error) {
	c = &camera{name: name}
	defer func() {
		if err != nil {
			c.close()
		}
	}()
	a, err := attributes(1)
	if err != nil {
		return c, err
	}
	defer a.free()
	a.call(setUINT32, ptr(convert), 1)
	if file != "" {
		c.name = file
		p, _ := windows.UTF16PtrFromString(file)
		r, _, _ := mfReaderURL.Call(ptr(p), ptr(a), ptr(&c.reader))
		runtime.KeepAlive(p)
		err = failed(r)
	} else {
		var started error
		err = devices(func(n string, d *com) bool {
			if name != "" && n != name {
				return true
			}
			c.name = n
			started = d.call(activate, ptr(mediaSource), ptr(&c.source))
			return false
		})
		if err == nil {
			err = started
		}
		if err == nil && c.source == nil {
			err = errors.New("Keine Webcam gefunden.")
		}
		if err == nil {
			r, _, _ := mfReader.Call(ptr(c.source), ptr(a), ptr(&c.reader))
			err = failed(r)
		}
	}
	if err != nil {
		return c, err
	}
	// The smallest format that is good enough saves work. Wide ones see more.
	best, most := -1, 0.
	for i := range 400 {
		var t *com
		if c.reader.call(nativeType, firstVideo, uintptr(i), ptr(&t)) != nil {
			break
		}
		var size, rate uint64
		t.call(getUINT64, ptr(frameSize), ptr(&size))
		t.call(getUINT64, ptr(frameRate), ptr(&rate))
		t.free()
		if v := worth(int(size>>32), int(uint32(size)), float64(rate>>32)/float64(max(uint32(rate), 1))); v > most {
			best, most = i, v
		}
	}
	if best >= 0 && file == "" {
		var t *com
		if c.reader.call(nativeType, firstVideo, uintptr(best), ptr(&t)) == nil {
			c.reader.call(setCurrentType, firstVideo, 0, ptr(t))
			t.free()
		}
	}
	// Nearly every camera gives one of these, or Windows unpacks it.
	for _, kind := range []*windows.GUID{nv12, yuy2, rgb32} {
		var t *com
		if r, _, _ := mfMediaType.Call(ptr(&t)); failed(r) != nil {
			return c, failed(r)
		}
		t.call(setGUID, ptr(majorType), ptr(video))
		t.call(setGUID, ptr(subType), ptr(kind))
		err = c.reader.call(setCurrentType, firstVideo, 0, ptr(t))
		t.free()
		if err == nil {
			return c, c.format()
		}
	}
	return c, err
}

func worth(w, h int, rate float64) float64 {
	if w < 320 || h < 180 {
		return 0
	}
	v := min(rate, 30) / 30
	if rate < 14 {
		v /= 4
	}
	if w < 640 {
		v *= .6
	}
	if float64(w)/float64(h) > 1.6 {
		v *= 1.15
	}
	return v / (1 + max(float64(w*h)/(640*480)-1, 0)*.08)
}

func (c *camera) format() error {
	var t *com
	if err := c.reader.call(currentType, firstVideo, ptr(&t)); err != nil {
		return err
	}
	defer t.free()
	var size uint64
	if err := t.call(getUINT64, ptr(frameSize), ptr(&size)); err != nil {
		return err
	}
	c.w, c.h = int(size>>32), int(uint32(size))
	if err := t.call(getGUID, ptr(subType), ptr(&c.kind)); err != nil {
		return err
	}
	least := c.w
	switch c.kind {
	case *nv12:
	case *yuy2:
		least = c.w * 2
	case *rgb32:
		least = c.w * 4
	default:
		return errors.New("Die Kamera liefert ein Bild, das nicht passt.")
	}
	c.stride, c.upside = least, false
	var row uint32
	if t.call(getUINT32, ptr(rowStride), ptr(&row)) == nil && row != 0 {
		c.stride, c.upside = int(int32(row)), int32(row) < 0
		if c.upside {
			c.stride = -c.stride
		}
	}
	if c.w < 16 || c.h < 16 || c.w > 8192 || c.h > 8192 || c.w%2+c.h%2 != 0 || c.stride < least || c.stride > least*4 {
		return errors.New("Die Kamera liefert ein Bild, das nicht passt.")
	}
	return nil
}

// unpack turns the camera's picture into blue, green, red.
func (c *camera) unpack(d []byte) bool {
	if len(c.px) != c.w*c.h*4 {
		c.px = make([]byte, c.w*c.h*4)
	}
	rows := c.h // of the brightness, the colours come below
	switch c.kind {
	case *nv12:
		rows = max(len(d)*2/3/c.stride, c.h) // some decoders fill it up to a multiple of 16
		if len(d) < c.stride*rows+c.stride*(c.h/2-1)+c.w {
			return false
		}
	case *yuy2:
		if len(d) < c.stride*(c.h-1)+c.w*2 {
			return false
		}
	default:
		if len(d) < c.stride*(c.h-1)+c.w*4 {
			return false
		}
	}
	for y := range c.h {
		to, row := c.px[y*c.w*4:][:c.w*4], y
		if c.upside {
			row = c.h - 1 - y
		}
		switch c.kind {
		case *nv12:
			l, uv := d[row*c.stride:][:c.w], d[(rows+row/2)*c.stride:][:c.w]
			for x := 0; x < c.w; x += 2 {
				colour(to[x*4:], l[x], l[x+1], uv[x], uv[x+1])
			}
		case *yuy2:
			q := d[row*c.stride:][:c.w*2]
			for x := 0; x < c.w; x += 2 {
				colour(to[x*4:], q[x*2], q[x*2+2], q[x*2+1], q[x*2+3])
			}
		default:
			copy(to, d[row*c.stride:])
		}
	}
	return true
}

func colour(to []byte, l0, l1, u, v byte) {
	cb, cr := int(u)-128, int(v)-128
	b, g, r := 516*cb+128, -100*cb-208*cr+128, 409*cr+128
	for i, l := range [2]byte{l0, l1} {
		k := 298 * (int(l) - 16)
		p := to[i*4:][:4]
		p[0], p[1], p[2], p[3] = byte(min(max((k+b)>>8, 0), 255)), byte(min(max((k+g)>>8, 0), 255)), byte(min(max((k+r)>>8, 0), 255)), 255
	}
}

var errEnd = errors.New("Die Kamera liefert kein Bild mehr.")

// read waits for the next picture. It is valid until the next call.
func (c *camera) read() (p Picture, err error) {
	for range 200 {
		var stream, flags uint32
		var stamp int64
		var sample *com
		if err := c.reader.call(readSample, firstVideo, 0, ptr(&stream), ptr(&flags), ptr(&stamp), ptr(&sample)); err != nil {
			return p, err
		}
		const broken, end, changed = 1, 2, 0x20
		if flags&(broken|end) != 0 {
			sample.free()
			return p, errEnd
		}
		if flags&changed != 0 {
			if err := c.format(); err != nil {
				sample.free()
				return p, err
			}
		}
		if sample == nil {
			continue
		}
		var buffer *com
		err := sample.call(contiguous, ptr(&buffer))
		sample.free()
		if err != nil {
			return p, err
		}
		var data *byte
		var room, n uint32
		if err := buffer.call(lock, ptr(&data), ptr(&room), ptr(&n)); err != nil {
			buffer.free()
			return p, err
		}
		whole := data != nil && c.unpack(unsafe.Slice(data, n))
		buffer.call(unlock)
		buffer.free()
		if !whole {
			return p, errors.New("Die Kamera liefert ein halbes Bild.")
		}
		return Picture{c.w, c.h, c.w * 4, c.px}, nil
	}
	return p, errEnd
}

// Watch runs the camera until stop closes, and starts it again when it fails. got receives each picture and must not keep it.
func (t *Tracker) Watch(name, file string, stop <-chan struct{}, got func(Picture, Pose)) {
	end, err := begin()
	if err != nil {
		t.report("", err.Error())
		return
	}
	defer end()
	defer t.report("", "")
	wait := func(d time.Duration) bool {
		select {
		case <-stop:
			return false
		case <-time.After(d):
			return true
		}
	}
	for {
		c, err := open(name, file)
		if err == nil {
			t.report(c.name, "")
			blind, since := 0, time.Now()
			for err == nil {
				select {
				case <-stop:
					c.close()
					return
				default:
				}
				var p Picture
				if p, err = c.read(); err != nil {
					break
				}
				if file != "" { // a camera takes its time
					time.Sleep(25 * time.Millisecond)
				}
				now := time.Now()
				pose := t.see(p)
				// Some drivers do not say that their picture stands on its head.
				if pose.OK {
					blind, since = -1, now
				} else if blind >= 0 && now.Sub(since) > 3*time.Second {
					c.upside, since = !c.upside, now
				}
				got(p, pose)
			}
			c.close()
		}
		t.report("", err.Error())
		if !wait(3 * time.Second) {
			return
		}
	}
}
