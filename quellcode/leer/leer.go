// Package leer lets the whole aircraft vanish from the picture while a variable is set, so that a camera can stand where
// the pilot sits and see nothing but the world. Nothing is removed from the aircraft.
package leer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Node is what everything in the model hangs on afterwards, Var the variable that hides it.
const Node, Var = "FLYPAD_WHOLE_MODEL", "L:FLYPAD_BARE"

// members finds the values of an object and where they begin.
func members(data []byte) (values map[string]json.RawMessage, begin map[string]int, err error) {
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, errors.New("not an object")
	}
	values, begin = map[string]json.RawMessage{}, map[string]int{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, nil, err
		}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, nil, err
		}
		name, _ := key.(string)
		values[name], begin[name] = v, int(d.InputOffset())-len(v)
	}
	return values, begin, nil
}

// places are where the list of nodes ends, and where the list of the scene's roots begins and ends.
func places(data []byte) (nodes []json.RawMessage, end, from, to int, err error) {
	top, begin, err := members(data)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	if err = json.Unmarshal(top["nodes"], &nodes); err != nil {
		return nil, 0, 0, 0, err
	}
	var scenes []json.RawMessage
	if err = json.Unmarshal(top["scenes"], &scenes); err != nil || len(scenes) != 1 || len(nodes) == 0 {
		return nil, 0, 0, 0, errors.New("not one scene with parts")
	}
	scene, inner, err := members(scenes[0])
	if err != nil || len(scene["nodes"]) < 3 {
		return nil, 0, 0, 0, errors.New("no parts in the scene")
	}
	end = begin["nodes"] + bytes.LastIndexByte(top["nodes"], ']')
	from = begin["scenes"] + bytes.IndexByte(top["scenes"], '{') + inner["nodes"]
	return nodes, end, from, from + len(scene["nodes"]), nil
}

const head, tail = `,{"name":"` + Node + `","translation":[0,0,0],"rotation":[0,0,0,1],"scale":[1,1,1],"children":`, `}`

// Model hangs all parts of a glTF file on one node. The numbers of the other nodes stay, so animations, skins and the
// behaviours find theirs as before. A model that was changed before comes back as it is.
func Model(data []byte) ([]byte, error) {
	if bytes.Contains(data, []byte(head)) {
		return data, nil
	}
	nodes, end, from, to, err := places(data)
	if err != nil {
		return nil, err
	}
	roots := string(data[from:to])
	return splice(data, edit{end, end, head + roots + tail}, edit{from, to, fmt.Sprintf("[%d]", len(nodes))}), nil
}

// Original is the model as it was before, byte for byte.
func Original(data []byte) ([]byte, error) {
	at := bytes.Index(data, []byte(head))
	if at < 0 {
		return data, nil
	}
	_, end, from, to, err := places(data)
	if err != nil {
		return nil, err
	}
	return splice(data, edit{at, end, ""}, edit{from, to, string(data[at+len(head) : end-len(tail)])}), nil
}

type edit struct {
	from, to int
	text     string
}

func splice(data []byte, a, b edit) []byte {
	if a.from > b.from {
		a, b = b, a
	}
	return slices.Concat(data[:a.from], []byte(a.text), data[a.to:b.from], []byte(b.text), data[b.to:])
}

const begin, finish = "<!-- flyPad Remote -->", "<!-- /flyPad Remote -->"

// Behaviour adds the rule for that node to the XML file of a model. It vanishes while the simulator looks through the
// instrument cameras with these numbers, or while Var is set. Asking the simulator itself leaves nothing behind that could
// hide the cockpit by mistake.
func Behaviour(xml string, cameras ...int) (string, error) {
	xml = OriginalBehaviour(xml)
	at := strings.LastIndex(xml, "</Behaviors>")
	if at < 0 {
		return "", errors.New("no behaviours")
	}
	which := ""
	for i, c := range cameras {
		which += fmt.Sprintf("(A:CAMERA VIEW TYPE AND INDEX:1, Number) %d == ", c)
		if i > 0 {
			which += "or "
		}
	}
	if which == "" {
		return "", errors.New("no camera")
	}
	rule := fmt.Sprintf(`<Component ID="%s" Node="%[1]s"><UseTemplate Name="ASOBO_GT_Visibility_Code"><VISIBILITY_CODE>`+
		`(A:CAMERA STATE, Enum) 2 == (A:CAMERA VIEW TYPE AND INDEX:0, Enum) 2 == and %sand (%s, Bool) or !`+
		`</VISIBILITY_CODE></UseTemplate></Component>`, Node, which, Var)
	return xml[:at] + begin + rule + finish + xml[at:], nil
}

// OriginalBehaviour takes the rule out again.
func OriginalBehaviour(xml string) string {
	i, j := strings.Index(xml, begin), strings.Index(xml, finish)
	if i < 0 || j < i {
		return xml
	}
	return xml[:i] + xml[j+len(finish):]
}

// Changed says whether a model or its XML file carries our part.
func Changed(data []byte) bool {
	return bytes.Contains(data, []byte(head)) || bytes.Contains(data, []byte(begin))
}
