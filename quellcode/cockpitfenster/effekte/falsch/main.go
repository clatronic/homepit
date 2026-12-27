// falsch plays flyPad Remote for tests: POST /set with {"NAME": value} changes what the simulator says.
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"sync"

	"github.com/gorilla/websocket"
)

func main() {
	var mu sync.Mutex
	v := map[string]float64{"CAMERA STATE": 2, "CAMERA VIEW TYPE AND INDEX:0": 2, "CAMERA VIEW TYPE AND INDEX:1": 11, "TOTAL AIR TEMPERATURE": 12, "G FORCE": 1, "AMBIENT VISIBILITY": 30000}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var out func(names []string)
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		ids := map[string]string{}
		mu.Lock()
		out = func(names []string) {
			var l [][2]any
			for _, n := range names {
				if ids[n] != "" {
					l = append(l, [2]any{ids[n], v[n]})
				}
			}
			c.WriteJSON(map[string]any{"t": "v", "v": l})
		}
		mu.Unlock()
		for {
			var m struct {
				T string
				V []struct{ ID, N string }
			}
			_, d, err := c.ReadMessage()
			if err != nil {
				return
			}
			json.Unmarshal(d, &m)
			if m.T != "sub" {
				continue
			}
			mu.Lock()
			c.WriteJSON(map[string]any{"t": "sim", "on": true})
			c.WriteJSON(map[string]any{"t": "gd", "e": "FLYPAD_CAMERA", "d": map[string]any{"first": 11, "ids": []string{"free-multi"}}})
			var all []string
			for _, s := range m.V {
				ids[s.N] = s.ID
				all = append(all, s.N)
			}
			out(all)
			mu.Unlock()
		}
	})
	http.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		var m map[string]float64
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		defer mu.Unlock()
		var names []string
		for k, x := range m {
			v[k] = x
			names = append(names, k)
		}
		if out != nil {
			out(names)
		}
	})
	http.ListenAndServe(os.Args[1], nil)
}
