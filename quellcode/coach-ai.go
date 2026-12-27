package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The AI behind the flight instructor. Claude has its own client in coach.go. Ollama speaks its own language, because only there
// the size of the memory can be set per question. Everything else speaks the chat format of OpenAI, which most programs understand.

type aiKind struct {
	Name string
	Base string // empty: the pilot enters an address
	Port string // for an address without a port
	Key  string // "needed", "optional" or "" for none
}

var aiKinds = map[string]aiKind{
	"claude":     {Name: "Claude", Key: "needed"},
	"openai":     {Name: "OpenAI", Base: "https://api.openai.com/v1", Key: "needed"},
	"gemini":     {Name: "Google Gemini", Base: "https://generativelanguage.googleapis.com/v1beta/openai", Key: "needed"},
	"mistral":    {Name: "Mistral", Base: "https://api.mistral.ai/v1", Key: "needed"},
	"openrouter": {Name: "OpenRouter", Base: "https://openrouter.ai/api/v1", Key: "needed"},
	"ollama":     {Name: "Ollama", Port: "11434"},
	"own":        {Name: "Eigene KI", Key: "optional"},
}

type aiChoice struct {
	URL   string `json:"url,omitempty"`
	Key   string `json:"key,omitempty"`
	Model string `json:"model,omitempty"`
}

// aiConfig keeps every provider that was set up, so that switching back needs no new key.
type aiConfig struct {
	Active string              `json:"active"`
	Kinds  map[string]aiChoice `json:"kinds"`
}

func loadAI(file string) aiConfig {
	var a aiConfig
	if data, err := os.ReadFile(file); err == nil {
		json.Unmarshal(data, &a)
	} else if key, err := os.ReadFile(oldKey(file)); err == nil { // version 0.10 only knew Claude
		a = aiConfig{Active: "claude", Kinds: map[string]aiChoice{"claude": {Key: strings.TrimSpace(string(key))}}}
	}
	if _, ok := aiKinds[a.Active]; !ok {
		a.Active = ""
	}
	if a.Kinds == nil {
		a.Kinds = map[string]aiChoice{}
	}
	return a
}

func oldKey(file string) string { return filepath.Join(filepath.Dir(file), "claude-key.txt") }

func (a aiConfig) save(file string) error {
	data, _ := json.MarshalIndent(a, "", "  ")
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil || os.WriteFile(file, data, 0o600) != nil {
		return errors.New("Die Einstellung konnte nicht gespeichert werden.")
	}
	if err := os.Remove(oldKey(file)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("Der alte Schlüssel in claude-key.txt konnte nicht gelöscht werden.")
	}
	return nil
}

// local says that the AI belongs to the pilot: no bill to protect from, but maybe a slow start.
func (a aiConfig) local() bool { return a.Active == "ollama" || a.Active == "own" }

func (a aiConfig) label() string {
	if a.Active == "" {
		return ""
	}
	name := aiKinds[a.Active].Name
	if m := a.Kinds[a.Active].Model; m != "" {
		name += ", " + m
	}
	return name
}

// public is what the settings page may know. Keys stay here.
func (a aiConfig) public() msg {
	kinds := map[string]msg{}
	for id, c := range a.Kinds {
		kinds[id] = msg{"url": c.URL, "model": c.Model, "key": c.Key != ""}
	}
	return msg{"active": a.Active, "kinds": kinds}
}

// complete checks what the pilot entered and fills in what is already known.
func (a aiConfig) complete(id string, in aiChoice) (aiChoice, error) {
	kind, ok := aiKinds[id]
	if !ok {
		return in, errors.New("Diesen Anbieter kenne ich nicht.")
	}
	in.Key, in.Model = strings.TrimSpace(in.Key), strings.TrimSpace(in.Model)
	if kind.Base != "" || id == "claude" {
		in.URL = ""
	} else {
		u, err := aiAddress(in.URL, kind)
		if err != nil {
			return in, err
		}
		if in.URL = u; id == "own" && strings.Count(u, "/") == 2 {
			in.URL += "/v1"
		}
	}
	// A stored key only goes to the address it was entered for.
	if old := a.Kinds[id]; in.Key == "" && old.URL == in.URL {
		in.Key = old.Key
	}
	switch {
	case kind.Key == "":
		in.Key = ""
	case kind.Key == "needed" && in.Key == "":
		return in, errors.New("Trage zuerst deinen Schlüssel ein.")
	case id == "claude" && !regexp.MustCompile(`^sk-ant-[A-Za-z0-9_-]{20,}$`).MatchString(in.Key):
		return in, errors.New("Das sieht nicht nach einem Schlüssel aus. Er beginnt mit sk-ant-.")
	case !regexp.MustCompile(`^[!-~]*$`).MatchString(in.Key):
		return in, errors.New("Im Schlüssel sind Zeichen, die dort nicht hingehören.")
	}
	return in, nil
}

// aiAddress accepts what people type: "192.168.1.20", "gaming-pc:1234" or a whole address.
func aiAddress(s string, kind aiKind) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" && kind.Port != "" {
		s = "localhost"
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" || u.User != nil {
		return "", errors.New("Diese Adresse verstehe ich nicht. Beispiel: 192.168.1.20:1234")
	}
	if u.Port() == "" && u.Scheme == "http" && kind.Port != "" {
		u.Host += ":" + kind.Port
	}
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/chat/completions")
	if kind.Port != "" {
		path = strings.TrimSuffix(strings.TrimSuffix(path, "/v1"), "/api")
	}
	return u.Scheme + "://" + u.Host + path, nil
}

func aiBase(id string, c aiChoice) string {
	if base := aiKinds[id].Base; base != "" {
		if test := os.Getenv("FLYPAD_COACH_URL"); test != "" {
			return test + "/" + id
		}
		return base
	}
	return c.URL
}

type aiStatus struct {
	code int
	body string
}

func (e aiStatus) Error() string { return fmt.Sprintf("%d %s", e.code, e.body) }

func aiRequest(ctx context.Context, method, address, key string, body any) (*http.Response, error) {
	var data io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		data = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, data)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, aiStatus{res.StatusCode, string(b)}
	}
	return res, nil
}

var notForChat = regexp.MustCompile(`(?i)embed|whisper|tts|dall-e|image|moderation|audio|realtime|transcri|sora|veo|imagen|lyria|aqa|ocr|live`)

// aiModels asks which models there are.
func aiModels(ctx context.Context, id string, c aiChoice) ([]string, error) {
	path := "/models"
	if id == "ollama" {
		path = "/api/tags"
	}
	res, err := aiRequest(ctx, http.MethodGet, aiBase(id, c)+path, c.Key, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var list struct {
		Models []struct{ Name string }
		Data   []struct{ ID string }
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&list); err != nil {
		return nil, aiStatus{http.StatusNotFound, "no model list"}
	}
	names := []string{}
	for _, m := range list.Models {
		names = append(names, m.Name)
	}
	for _, m := range list.Data {
		names = append(names, strings.TrimPrefix(m.ID, "models/"))
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == "" || notForChat.MatchString(n) })
	slices.Sort(names)
	return slices.Compact(names), nil
}

type aiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// aiSpoken removes what nobody wants to hear: thoughts that some models write into their answer, and Markdown.
func aiSpoken(raw string) string {
	raw = strings.TrimLeft(raw, " \r\n\t")
	if strings.HasPrefix("<think>", raw) {
		return ""
	}
	if strings.HasPrefix(raw, "<think>") {
		_, after, done := strings.Cut(raw, "</think>")
		if !done {
			return ""
		}
		raw = strings.TrimLeft(after, " \r\n\t")
	}
	return strings.NewReplacer("*", "", "#", "", "`", "").Replace(raw)
}

// aiStream asks any AI but Claude and hands over the answer piece by piece. cut: the answer reached the longest allowed length.
func aiStream(ctx context.Context, id string, c aiChoice, messages []aiMessage, say func(string)) (cut bool, err error) {
	path, body := "/chat/completions", msg{"model": c.Model, "messages": messages, "stream": true}
	if id == "ollama" {
		// Without num_ctx a small graphics card gets 4096 tokens, and the start of the instructions would fall out silently.
		path, body["think"], body["options"] = "/api/chat", false, msg{"num_ctx": 8192, "num_predict": 2000}
	}
	res, err := aiRequest(ctx, http.MethodPost, aiBase(id, c)+path, c.Key, body)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	raw, said := "", 0
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	done := false
	for !done && lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if id != "ollama" {
			data, ok := strings.CutPrefix(line, "data:")
			if line = strings.TrimSpace(data); !ok {
				continue
			}
		}
		if line == "" {
			continue
		}
		if line == "[DONE]" {
			done = true
			break
		}
		var part struct {
			Error      json.RawMessage
			Done       bool
			DoneReason string `json:"done_reason"`
			Message    struct{ Content string }
			Choices    []struct {
				Delta        struct{ Content string }
				FinishReason string `json:"finish_reason"`
			}
		}
		if json.Unmarshal([]byte(line), &part) != nil {
			continue
		}
		if len(part.Error) > 0 && string(part.Error) != "null" {
			return false, aiStatus{0, string(part.Error)}
		}
		raw += part.Message.Content
		cut = cut || part.DoneReason == "length"
		done = part.Done
		for _, choice := range part.Choices {
			raw += choice.Delta.Content
			cut = cut || choice.FinishReason == "length"
			// Not every server ends with [DONE].
			if choice.FinishReason != "" {
				done = true
			}
		}
		if clean := aiSpoken(raw); len(clean) > said {
			say(clean[said:])
			said = len(clean)
		}
	}
	if ctx.Err() != nil {
		return cut, ctx.Err()
	}
	if !done {
		return cut, io.ErrUnexpectedEOF
	}
	return cut, nil
}

func aiProblem(id string, c aiChoice, err error) string {
	name := aiKinds[id].Name
	var status aiStatus
	if !errors.As(err, &status) {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return "Die KI hat zu lange gebraucht."
		case errors.Is(err, io.ErrUnexpectedEOF):
			return "Die Verbindung zur KI ist abgebrochen."
		case id == "ollama":
			return "Unter " + c.URL + " antwortet kein Ollama. Läuft es dort? Auf einem anderen Rechner muss es im Netzwerk freigegeben sein."
		case id == "own":
			return "Unter " + c.URL + " antwortet keine KI. Läuft sie dort, und ist sie im Netzwerk freigegeben?"
		}
		return name + " ist nicht erreichbar. Ist der PC mit dem Internet verbunden?"
	}
	body := strings.ToLower(status.body)
	switch {
	case status.code == http.StatusPaymentRequired || strings.Contains(body, "insufficient_quota"):
		return "Bei " + name + " ist kein Guthaben mehr da."
	case status.code == http.StatusUnauthorized || strings.Contains(body, "api key not valid") || strings.Contains(body, "api_key_invalid"):
		return name + " nimmt den Schlüssel nicht an."
	case status.code == http.StatusForbidden:
		return name + " lehnt den Zugriff ab."
	case status.code == http.StatusNotFound && c.Model != "":
		return "Das Modell " + c.Model + " gibt es bei " + name + " nicht."
	case status.code == http.StatusTooManyRequests:
		return "Das Limit bei " + name + " ist gerade erreicht."
	case strings.Contains(body, "memory"):
		return "Für das Modell " + c.Model + " reicht der Speicher nicht. Nimm ein kleineres."
	case status.code >= 500:
		return name + " hat gerade ein Problem. Versuche es gleich noch einmal."
	}
	return fmt.Sprintf("%s meldet einen Fehler (%d). Vielleicht passt das Modell nicht zu Textfragen.", name, status.code)
}
