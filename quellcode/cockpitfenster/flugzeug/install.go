package flugzeug

// Finding an aircraft among the simulator's packages. Files of the same path in Community hide those that came with the
// simulator, and an aircraft may borrow what it lacks from another one, so each file is looked up across all packages.

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

var installPath = regexp.MustCompile(`InstalledPackagesPath\s+"([^"]+)"`)

// Packages lists the folders with packages of the simulator that is set up on this PC, the most important first.
func Packages(local, roaming string) (roots []string) {
	for _, cfg := range []string{
		filepath.Join(local, "Packages", "Microsoft.FlightSimulator_8wekyb3d8bbwe", "LocalCache", "UserCfg.opt"),
		filepath.Join(roaming, "Microsoft Flight Simulator", "UserCfg.opt"),
	} {
		data, err := os.ReadFile(cfg)
		if err != nil {
			continue
		}
		if m := installPath.FindSubmatch(data); m != nil {
			base := string(m[1])
			return []string{filepath.Join(base, "Community"), filepath.Join(base, "Official", "OneStore"), filepath.Join(base, "Official", "Steam")}
		}
	}
	return nil
}

// A Hangar knows which package holds which aircraft folder.
type Hangar struct {
	in     map[string][]string // the folder's name in small letters, to its places
	names  map[string]string
	shared []string // folders with textures for all aircraft
}

func subfolder(dir, name string) string {
	list, _ := os.ReadDir(dir)
	for _, e := range list {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func Open(roots []string) *Hangar {
	h := &Hangar{in: map[string][]string{}, names: map[string]string{}}
	for _, root := range roots {
		packages, _ := os.ReadDir(root)
		packages = slices.DeleteFunc(packages, func(p os.DirEntry) bool { return p.Name() == OutsidePackage }) // our own
		sort.Slice(packages, func(a, b int) bool {                                                             // the last one in the alphabet wins
			return strings.ToLower(packages[a].Name()) > strings.ToLower(packages[b].Name())
		})
		for _, p := range packages {
			dir := filepath.Join(root, p.Name())
			if s := subfolder(dir, "SimObjects"); s != "" {
				if a := subfolder(s, "Airplanes"); a != "" {
					list, _ := os.ReadDir(a)
					for _, e := range list {
						k := strings.ToLower(e.Name())
						h.in[k] = append(h.in[k], filepath.Join(a, e.Name()))
						h.names[k] = e.Name()
					}
				}
			}
			if t := subfolder(dir, "texture"); t != "" {
				h.shared = append(h.shared, t)
			}
		}
	}
	return h
}

// Folders are the names of all aircraft folders.
func (h *Hangar) Folders() (out []string) {
	for _, n := range h.names {
		out = append(out, n)
	}
	sort.Slice(out, func(a, b int) bool { return strings.ToLower(out[a]) < strings.ToLower(out[b]) })
	return out
}

// find looks for a file like "A320/model/model.cfg", without regard to capitals.
func (h *Hangar) find(name string) string {
	parts := strings.Split(path.Clean(strings.ReplaceAll(name, `\`, "/")), "/")
	for _, at := range h.in[strings.ToLower(parts[0])] {
		for _, p := range parts[1:] {
			if at = subfolder(at, p); at == "" {
				break
			}
		}
		if at != "" {
			return at
		}
	}
	return ""
}

func (h *Hangar) read(name string) []byte {
	if f := h.find(name); f != "" {
		d, _ := os.ReadFile(f)
		return d
	}
	return nil
}

// ini are the sections of a .cfg file in their order. Names are in small letters.
type ini []section

type section struct {
	name string
	val  map[string]string
}

func readIni(d []byte) (out ini) {
	if len(d) > 1 && d[0] == 0xff && d[1] == 0xfe {
		u := make([]uint16, len(d)/2)
		for i := range u {
			u[i] = uint16(d[i*2]) | uint16(d[i*2+1])<<8
		}
		d = []byte(string(utf16.Decode(u)))
	}
	for line := range strings.Lines(strings.ReplaceAll(string(bytes.TrimPrefix(d, []byte("\ufeff"))), "\r", "\n")) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			if e := strings.Index(line, "]"); e > 0 {
				out = append(out, section{strings.ToLower(strings.TrimSpace(line[1:e])), map[string]string{}})
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || len(out) == 0 || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		if v = strings.TrimSpace(v); strings.HasPrefix(v, `"`) {
			v, _, _ = strings.Cut(v[1:], `"`)
		} else {
			v, _, _ = strings.Cut(v, ";")
		}
		out[len(out)-1].val[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return out
}

func (c ini) get(sec, key string) string {
	for _, s := range c {
		if s.name == sec && s.val[key] != "" {
			return s.val[key]
		}
	}
	return ""
}

func three(s string) (v [3]float64, ok bool) {
	p := strings.Split(s, ",")
	if len(p) < 3 {
		return v, false
	}
	for i := range v {
		f, err := strconv.ParseFloat(strings.TrimSpace(p[i]), 64)
		if err != nil {
			return v, false
		}
		v[i] = f
	}
	return v, true
}

// An Aircraft is what the files say about one aircraft. Nothing of its model is read yet.
type Aircraft struct {
	Folder, Name string
	Base         string // the folder with the aircraft itself, in small letters
	Livery       bool   // only another paint of an aircraft that has its own folder
	interior     string // files
	exterior     string // empty if it is not shown from inside
	eye          vec    // the eyepoint in the model
	pilot        [3]float64
	textures     func(string) []byte
	cameras      string // the file, and where it lies in a package
	camerasAt    string
}

var (
	ErrLocked = errors.New("verschlüsselt")
	ErrGone   = errors.New("nicht gefunden")
	ErrNoView = errors.New("ohne Cockpit")
)

const foot = .3048

// Find reads the files of an aircraft. title picks one of its liveries, which may have a model of its own.
func (h *Hangar) Find(folder, title string) (*Aircraft, error) {
	folder = strings.ToLower(folder)
	if len(h.in[folder]) == 0 {
		return nil, ErrGone
	}
	cfg := readIni(h.read(folder + "/aircraft.cfg"))
	if len(cfg) == 0 {
		return nil, ErrLocked
	}
	a := &Aircraft{Folder: h.names[folder]}
	var livery section
	for _, s := range cfg {
		if strings.HasPrefix(s.name, "fltsim.") && (livery.val == nil || title != "" && strings.EqualFold(s.val["title"], title)) {
			livery = s
		}
	}
	base := folder
	if b := cfg.get("variation", "base_container"); b != "" {
		a.Livery = true
		base = strings.ToLower(path.Base(path.Clean(strings.ReplaceAll(b, `\`, "/"))))
	}
	a.Base = base
	either := func(name string) string { // the livery's own file or that of the aircraft beneath it
		if h.find(folder+"/"+name) != "" {
			return folder + "/" + name
		}
		return base + "/" + name
	}
	a.Name = livery.val["title"]
	if a.Name == "" {
		a.Name = a.Folder
	}
	folderOf := func(kind string) string {
		if n := livery.val[kind]; n != "" {
			return kind + "." + n
		}
		return kind
	}
	modelCfg := either(folderOf("model") + "/model.cfg")
	if h.find(modelCfg) == "" {
		modelCfg = either("model/model.cfg")
	}
	m := readIni(h.read(modelCfg))
	if len(m) == 0 {
		return nil, ErrLocked
	}
	inside, outside := m.get("models", "interior"), m.get("models", "exterior")
	if outside == "" {
		outside = m.get("models", "normal")
	}
	if inside == "" {
		return nil, ErrNoView
	}
	at := path.Dir(modelCfg)
	if a.interior = h.model(at, inside); a.interior == "" {
		return nil, ErrLocked
	}
	if outside != "" && !strings.EqualFold(m.get("model.options", "withinterior_showexterior"), "false") && m.get("model.options", "withinterior_showexterior") != "" {
		a.exterior = h.model(at, outside)
	}
	a.camerasAt = either("cameras.cfg")
	a.cameras = h.find(a.camerasAt)
	cams := readIni(h.read(a.camerasAt))
	eye, ok := three(cams.get("views", "eyepoint"))
	if !ok {
		return nil, ErrLocked
	}
	datum, _ := three(readIni(h.read(either("flight_model.cfg"))).get("weight_and_balance", "reference_datum_position"))
	a.eye = vec{float32(-(eye[1] + datum[1]) * foot), float32((eye[2] + datum[2]) * foot), float32((eye[0] + datum[0]) * foot)}
	for _, s := range cams {
		if strings.HasPrefix(s.name, "cameradefinition.") && strings.EqualFold(s.val["category"], "cockpit") {
			if v, ok := three(s.val["initialxyz"]); ok {
				a.pilot = v
				break
			}
		}
	}
	// where the textures lie: with the livery, with the aircraft, where texture.cfg points to, and those for all
	var dirs []string
	for _, t := range []string{folder + "/" + folderOf("texture"), folder + "/texture", base + "/" + folderOf("texture"), base + "/texture"} {
		dirs = append(dirs, t)
		for _, s := range readIni(h.read(t + "/texture.cfg")) {
			for i := range 20 {
				if f := s.val["fallback."+strconv.Itoa(i)]; f != "" {
					if p := path.Join(t, strings.ReplaceAll(f, `\`, "/")); !strings.HasPrefix(p, "..") {
						dirs = append(dirs, p)
					}
				}
			}
		}
	}
	var index map[string]string
	a.textures = func(name string) []byte {
		if index == nil {
			index = map[string]string{}
			add := func(dir string) {
				list, _ := os.ReadDir(dir)
				for _, e := range list {
					if k := strings.ToLower(e.Name()); index[k] == "" && !e.IsDir() {
						index[k] = filepath.Join(dir, e.Name())
					}
				}
			}
			for _, d := range dirs {
				parts := strings.Split(d, "/")
				for _, p := range h.in[strings.ToLower(parts[0])] {
					for _, s := range parts[1:] {
						if p != "" {
							p = subfolder(p, s)
						}
					}
					if p != "" {
						add(p)
					}
				}
			}
			for _, d := range h.shared {
				add(d)
			}
		}
		k := strings.ToLower(name)
		for _, n := range []string{k, k + ".dds"} {
			if f := index[n]; f != "" {
				d, _ := os.ReadFile(f)
				return d
			}
		}
		return nil
	}
	return a, nil
}

// model follows model.cfg to the finest level of a model.
func (h *Hangar) model(dir, name string) string {
	x := path.Join(dir, strings.ReplaceAll(name, `\`, "/"))
	d := h.read(x)
	if strings.EqualFold(path.Ext(x), ".gltf") {
		return h.find(x)
	}
	best, size := "", -1.
	r := xml.NewDecoder(bytes.NewReader(d))
	r.Strict = false
	r.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	for {
		t, err := r.Token()
		if err != nil {
			break
		}
		if e, ok := t.(xml.StartElement); ok && strings.EqualFold(e.Name.Local, "LOD") {
			file, min := "", 0.
			for _, a := range e.Attr {
				if strings.EqualFold(a.Name.Local, "ModelFile") {
					file = a.Value
				} else if strings.EqualFold(a.Name.Local, "minSize") {
					min, _ = strconv.ParseFloat(a.Value, 64)
				}
			}
			if file != "" && min > size {
				if f := h.find(path.Join(path.Dir(x), strings.ReplaceAll(file, `\`, "/"))); f != "" {
					best, size = f, min
				}
			}
		}
		if e, ok := t.(xml.EndElement); ok && strings.EqualFold(e.Name.Local, "LODS") {
			break
		}
	}
	return best
}
