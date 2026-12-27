// Package flugzeug makes the window frames of any installed aircraft from its own model, on the pilot's PC.
package flugzeug

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cockpitfenster/cockpit"
)

type vec = cockpit.Vec

// A face has its corners in the order that the drawing code expects.
type face struct {
	p     [3]vec
	paint [3]float32 // blue, green, red
	hue   bool       // paint comes from the aircraft
	out   bool       // part of the outside
}

type gltf struct {
	Asset struct {
		Extensions map[string]json.RawMessage
	}
	Scene  int
	Scenes []struct{ Nodes []int }
	Nodes  []struct {
		Name                         string
		Children                     []int
		Mesh, Skin                   *int
		Matrix                       []float64
		Translation, Rotation, Scale []float64
	}
	Meshes []struct {
		Primitives []struct {
			Attributes map[string]int
			Indices    *int
			Material   *int
			Mode       *int
			Extras     struct {
				P *struct {
					BaseVertexIndex, StartIndex, PrimitiveCount int
				} `json:"ASOBO_primitive"`
			}
		}
	}
	Materials []struct {
		Name        string
		AlphaMode   string
		DoubleSided bool
		PBR         struct {
			BaseColorFactor  []float32
			BaseColorTexture *struct{ Index int }
		} `json:"pbrMetallicRoughness"`
		Extensions map[string]json.RawMessage
	}
	Textures []struct {
		Source     *int
		Extensions struct {
			DDS *struct{ Source int } `json:"MSFT_texture_dds"`
		}
	}
	Images []struct{ URI string }
	Skins  []struct {
		Joints              []int
		InverseBindMatrices *int
	}
	Animations []struct {
		Name     string
		Channels []struct {
			Sampler int
			Target  struct {
				Node *int
				Path string
			}
		}
		Samplers []struct{ Input, Output int }
	}
	Accessors []struct {
		BufferView        *int
		ByteOffset, Count int
		ComponentType     int
		Type              string
		Normalized        bool
	}
	BufferViews []struct{ Buffer, ByteOffset, ByteLength, ByteStride int }
	Buffers     []struct{ URI string }
}

type matrix [12]float64 // three rows

func (m matrix) mul(n matrix) (o matrix) {
	for r := range 3 {
		for c := range 4 {
			for k := range 3 {
				o[r*4+c] += m[r*4+k] * n[k*4+c]
			}
		}
		o[r*4+3] += m[r*4+3]
	}
	return o
}

func (m matrix) apply(p vec) (o [3]float64) {
	for r := range 3 {
		o[r] = m[r*4]*float64(p[0]) + m[r*4+1]*float64(p[1]) + m[r*4+2]*float64(p[2]) + m[r*4+3]
	}
	return o
}

func (m matrix) mirrors() bool {
	return m[0]*(m[5]*m[10]-m[6]*m[9])-m[1]*(m[4]*m[10]-m[6]*m[8])+m[2]*(m[4]*m[9]-m[5]*m[8]) < 0
}

var unit = matrix{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}

func columns(f func(i int) float64) (m matrix) {
	for c := range 4 {
		for r := range 3 {
			m[r*4+c] = f(c*4 + r)
		}
	}
	return m
}

var (
	// What the pilot can move out of the way, turns too fast to be seen, or is no part of the aircraft.
	loose    = regexp.MustCompile(`(?i)sun_?(shade|visor|blind|screen)|curtain|propell?er|(^|_)(prop|blade|rotor|pilot|copilot|crew|human|avatar|character)s?\d*(_|$)|headset|mouse_?rect|collision|collider`)
	notThere = []string{"ASOBO_material_invisible", "ASOBO_material_environment_occluder", "ASOBO_material_blend_gbuffer", "ASOBO_material_kitty_glass",
		"ASOBO_material_glass_v2", "ASOBO_material_windshield", "ASOBO_material_windshield_v2", "ASOBO_material_windshield_v3", "ASOBO_material_fake_terrain", "ASOBO_material_ghost_effect"}
	glassy = regexp.MustCompile(`(?i)glass|windshield|windscreen|frost|occluder|canopy_?transp`)
)

// loadModel reads the faces that lie no further than reach from the eye.
func loadModel(file string, eye vec, reach float32, outside bool, textures func(name string) []byte) ([]face, error) {
	m, err := openModel(file)
	if err != nil {
		return nil, err
	}
	return m.faces(eye, reach, outside, outside && textures == nil, textures, posed{})
}

// A model is a file with the memory that belongs to it.
type model struct {
	gltf
	buffers [][]byte
	packed  bool
}

// posed is a model with some of its nodes moved, and with only a part of it, or without that part.
type posed struct {
	move       map[int]pose
	pick, drop map[int]bool
}

type pose struct{ t, r, s []float64 } // nil is as in the file

func openModel(file string) (*model, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var g gltf
	if err := json.Unmarshal(text, &g); err != nil {
		return nil, ErrLocked
	}
	var buffers [][]byte
	for _, b := range g.Buffers {
		name := filepath.Base(strings.ReplaceAll(b.URI, `\`, "/"))
		if b.URI == "" {
			name = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)) + ".bin"
		}
		d, err := os.ReadFile(filepath.Join(filepath.Dir(file), name))
		if err != nil {
			return nil, err
		}
		buffers = append(buffers, d)
	}
	_, packed := g.Asset.Extensions["ASOBO_asset_optimized"]
	return &model{g, buffers, packed}, nil
}

func (g *model) raw(a int) (d []byte, stride int) {
	acc := g.Accessors[a]
	v := g.BufferViews[*acc.BufferView]
	width := map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}[acc.ComponentType] *
		map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT4": 16}[acc.Type]
	if stride = v.ByteStride; stride == 0 {
		stride = width
	}
	return g.buffers[v.Buffer][v.ByteOffset+acc.ByteOffset:], stride
}

func (g *model) number(a int, d []byte, k int) float64 {
	le := binary.LittleEndian
	switch acc := g.Accessors[a]; acc.ComponentType {
	case 5126:
		return float64(math.Float32frombits(le.Uint32(d[k*4:])))
	case 5125:
		return float64(le.Uint32(d[k*4:]))
	case 5123:
		if v := float64(le.Uint16(d[k*2:])); acc.Normalized {
			return v / 65535
		} else {
			return v
		}
	case 5122:
		if v := float64(int16(le.Uint16(d[k*2:]))); acc.Normalized {
			return max(v/32767, -1)
		} else {
			return v
		}
	case 5121:
		if v := float64(d[k]); acc.Normalized {
			return v / 255
		} else {
			return v
		}
	}
	panic("number")
}

func (g *model) faces(eye vec, reach float32, outside, everything bool, textures func(string) []byte, as posed) (out []face, err error) {
	packed := g.packed
	defer func() { // a file that contradicts itself
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("damaged model: %v", r)
		}
	}()
	// where the nodes are
	world, skip := make([]matrix, len(g.Nodes)), make([]bool, len(g.Nodes))
	child := make([]bool, len(g.Nodes))
	for _, n := range g.Nodes {
		for _, c := range n.Children {
			child[c] = true
		}
	}
	var walk func(i int, m matrix, off bool, deep int)
	walk = func(i int, m matrix, off bool, deep int) {
		if deep > 200 {
			panic("loop")
		}
		n := g.Nodes[i]
		if p, ok := as.move[i]; ok {
			if p.t != nil {
				n.Translation = p.t
			}
			if p.r != nil {
				n.Rotation = p.r
			}
			if p.s != nil {
				n.Scale = p.s
			}
		}
		l := unit
		if len(n.Matrix) == 16 {
			l = columns(func(i int) float64 { return n.Matrix[i] })
		} else {
			q, s, t := []float64{0, 0, 0, 1}, []float64{1, 1, 1}, []float64{0, 0, 0}
			if len(n.Rotation) == 4 {
				q = n.Rotation
			}
			if len(n.Scale) == 3 {
				s = n.Scale
			}
			if len(n.Translation) == 3 {
				t = n.Translation
			}
			x, y, z, w := q[0], q[1], q[2], q[3]
			l = matrix{(1 - 2*(y*y+z*z)) * s[0], 2 * (x*y - z*w) * s[1], 2 * (x*z + y*w) * s[2], t[0],
				2 * (x*y + z*w) * s[0], (1 - 2*(x*x+z*z)) * s[1], 2 * (y*z - x*w) * s[2], t[1],
				2 * (x*z - y*w) * s[0], 2 * (y*z + x*w) * s[1], (1 - 2*(x*x+y*y)) * s[2], t[2]}
		}
		world[i] = m.mul(l)
		skip[i] = off || !everything && as.pick == nil && loose.MatchString(n.Name) || as.drop[i]
		for _, c := range n.Children {
			walk(c, world[i], skip[i], deep+1)
		}
	}
	for i := range g.Nodes {
		if !child[i] {
			walk(i, unit, false, 0)
		}
	}
	raw, number, le := g.raw, g.number, binary.LittleEndian
	// the materials
	type look struct {
		skip, both bool
		tint       [3]float32
		tex        *texture
	}
	looks, loaded := make([]look, len(g.Materials)+1), map[int]*texture{}
	for i, m := range g.Materials {
		l := &looks[i]
		l.both = m.DoubleSided
		l.tint = [3]float32{1, 1, 1}
		alpha := float32(1)
		if f := m.PBR.BaseColorFactor; len(f) == 4 {
			copy(l.tint[:], f)
			alpha = f[3]
		}
		for _, e := range notThere {
			if _, ok := m.Extensions[e]; ok {
				l.skip = true
			}
		}
		if m.AlphaMode == "BLEND" && (alpha < .6 || glassy.MatchString(m.Name)) || loose.MatchString(m.Name) || strings.Contains(strings.ToLower(m.Name), "occluder") {
			l.skip = true
		}
		if m.PBR.BaseColorTexture == nil && len(m.PBR.BaseColorFactor) == 0 || strings.HasPrefix(m.Name, "$") {
			l.tint = [3]float32{.012, .012, .013} // a screen
		}
		if m.PBR.BaseColorTexture != nil && textures != nil && !l.skip {
			t := g.Textures[m.PBR.BaseColorTexture.Index]
			src := -1
			if t.Extensions.DDS != nil {
				src = t.Extensions.DDS.Source
			} else if t.Source != nil {
				src = *t.Source
			}
			if src >= 0 {
				if _, ok := loaded[src]; !ok {
					loaded[src] = nil
					name := strings.ReplaceAll(g.Images[src].URI, `\`, "/")
					if d := textures(name[strings.LastIndex(name, "/")+1:]); d != nil {
						loaded[src], _ = readDDS(d)
					}
				}
				l.tex = loaded[src]
			}
			if l.tex == nil && l.tint == [3]float32{1, 1, 1} {
				l.tint = [3]float32{}
			}
		}
	}
	for ni, n := range g.Nodes {
		if n.Mesh == nil || skip[ni] || as.pick != nil && !as.pick[ni] {
			continue
		}
		var joints []matrix
		if n.Skin != nil {
			s := g.Skins[*n.Skin]
			for j, node := range s.Joints {
				m := world[node]
				if s.InverseBindMatrices != nil {
					d, st := raw(*s.InverseBindMatrices)
					m = m.mul(columns(func(i int) float64 { return float64(math.Float32frombits(le.Uint32(d[j*st+i*4:]))) }))
				}
				joints = append(joints, m)
			}
		}
		for _, p := range g.Meshes[*n.Mesh].Primitives {
			if p.Mode != nil && *p.Mode != 4 {
				continue
			}
			l := look{tint: [3]float32{1, 1, 1}}
			if p.Material != nil {
				l = looks[*p.Material]
			}
			if l.skip && as.pick == nil {
				continue
			}
			pos := p.Attributes["POSITION"]
			pd, ps := raw(pos)
			uvAt, hasUV := p.Attributes["TEXCOORD_0"]
			var ud []byte
			var us int
			if hasUV {
				ud, us = raw(uvAt)
			}
			jAt, skinned := p.Attributes["JOINTS_0"]
			skinned = skinned && joints != nil
			var jd, wd []byte
			var js, ws int
			if skinned {
				jd, js = raw(jAt)
				wd, ws = raw(p.Attributes["WEIGHTS_0"])
			}
			count := g.Accessors[pos].Count
			index := func(i int) int { return i }
			if p.Indices != nil {
				d, st := raw(*p.Indices)
				count = g.Accessors[*p.Indices].Count
				index = func(i int) int { return int(number(*p.Indices, d[i*st:], 0)) }
			}
			first, base := 0, 0
			if a := p.Extras.P; a != nil {
				first, base = a.StartIndex, a.BaseVertexIndex
				if a.PrimitiveCount > 0 {
					count = a.PrimitiveCount * 3
				}
			}
			mirrored := world[ni].mirrors()
			point := func(v int) vec {
				q := pd[v*ps:]
				q3 := vec{math.Float32frombits(le.Uint32(q)), math.Float32frombits(le.Uint32(q[4:])), math.Float32frombits(le.Uint32(q[8:]))}
				if !skinned {
					o := world[ni].apply(q3)
					return vec{float32(o[0]), float32(o[1]), float32(o[2])}
				}
				var o [3]float64
				sum := 0.
				for k := range 4 {
					w := 1.
					if g.Accessors[p.Attributes["WEIGHTS_0"]].Type == "SCALAR" { // all of it hangs on one joint
						if k > 0 {
							break
						}
					} else {
						w = number(p.Attributes["WEIGHTS_0"], wd[v*ws:], k)
					}
					if w == 0 {
						continue
					}
					j := int(number(jAt, jd[v*js:], k))
					if j >= len(joints) { // seen in the A330 of Headwind
						continue
					}
					t := joints[j].apply(q3)
					sum += w
					for c := range 3 {
						o[c] += w * t[c]
					}
				}
				if sum == 0 {
					return vec{1e6, 1e6, 1e6}
				}
				return vec{float32(o[0] / sum), float32(o[1] / sum), float32(o[2] / sum)}
			}
			for i := first; i+2 < first+count; i += 3 {
				var f face
				var at [3]int
				near, gone := false, false
				for c := range 3 {
					at[c] = index(i+c) + base
					f.p[c] = point(at[c])
					near = near || f.p[c].Sub(eye).Len() < reach
					gone = gone || f.p[c][0] > 1e5
				}
				if as.pick == nil && (!near || gone) {
					continue
				}
				if mirrored == packed { // the packed models have their corners the other way round
					f.p[1], f.p[2] = f.p[2], f.p[1]
				}
				f.out = outside
				c := l.tint
				if l.tex != nil && hasUV {
					var u, v float32
					for k := range 3 {
						d := ud[at[k]*us:]
						if g.Accessors[uvAt].ComponentType == 5126 {
							u += math.Float32frombits(le.Uint32(d)) / 3
							v += math.Float32frombits(le.Uint32(d[4:])) / 3
						} else {
							u += half(le.Uint16(d)) / 3
							v += half(le.Uint16(d[2:])) / 3
						}
					}
					t := l.tex.at(u, v)
					for k := range 3 {
						c[k] *= t[k]
					}
				}
				f.hue = c != [3]float32{}
				f.paint = [3]float32{c[2], c[1], c[0]}
				out = append(out, f)
				if l.both {
					f.p[1], f.p[2] = f.p[2], f.p[1]
					out = append(out, f)
				}
			}
		}
	}
	return out, nil
}

func half(v uint16) float32 {
	s, e, m := float32(1), int(v>>10&31), float32(v&1023)
	if v>>15 == 1 {
		s = -1
	}
	if e == 0 {
		return s * m / 1024 / 16384
	}
	return s * (1 + m/1024) * float32(math.Pow(2, float64(e-15)))
}
