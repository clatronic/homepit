package main

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

//go:embed coach-prompt.txt
var coachPrompt string

const (
	coachModel   = "claude-opus-5-6"
	coachPerHour = 60 // questions to the AI, so that a stuck button cannot run up a bill
	coachMemory  = 6  // earlier questions the AI still knows
)

// US dollars for one token: input, output, cache read, cache write.
var coachPrice = [4]float64{4e-6, 20e-6, 0.2e-6, 5e-6}

type exchange struct {
	ID     int     `json:"id"`
	By     string  `json:"by"`
	Q      string  `json:"q"`
	A      string  `json:"a"`
	Source string  `json:"source"` // "ai", "rules" or "" while the answer is still coming
	Note   string  `json:"note,omitempty"`
	Cost   float64 `json:"cost,omitempty"`
	AI     string  `json:"ai,omitempty"` // who answered
}

// coach is the flight instructor. All devices share one conversation. The key for the AI never leaves this PC.
// promptIn asks for answers in the language of the pilot.
func promptIn(l string) string {
	name := map[string]string{"en": "Englisch", "fr": "Französisch", "es": "Spanisch", "pt": "brasilianischem Portugiesisch", "it": "Italienisch", "ru": "Russisch", "zh": "Chinesisch (vereinfacht)", "ja": "Japanisch"}[l]
	if name == "" {
		return coachPrompt
	}
	// The same way the pages talk to the pilot.
	manner := cmp.Or(map[string]string{"fr": "mit vous", "ru": "mit вы", "zh": "mit 您", "ja": "in höflicher Form mit です und ます"}[l], "in der vertrauten Anrede")
	return strings.Replace(coachPrompt, "Auf Deutsch, per du,", "Immer auf "+name+", "+manner+",", 1)
}

type coach struct {
	file    string
	options []option.RequestOption

	mu     sync.Mutex
	ai     aiConfig
	log    []exchange
	nextID int
	cancel context.CancelFunc
	asked  []time.Time
	pages  map[chan []byte]bool // true: this page listens with the microphone of the PC
}

func newCoach(dir string) *coach {
	c := &coach{file: filepath.Join(dir, "coach-ai.json"), pages: map[chan []byte]bool{}}
	c.ai = loadAI(c.file)
	if u := os.Getenv("FLYPAD_COACH_URL"); u != "" { // only for the test, which brings its own pretend AI
		c.options = append(c.options, option.WithBaseURL(u), option.WithMaxRetries(0))
	}
	return c
}

// drop ends the streams of all pages. Those that may still come in open them again by themselves.
func (c *coach) drop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for page := range c.pages {
		delete(c.pages, page)
		close(page)
	}
}

// tell sends one event to every page. The caller holds the lock.
func (c *coach) tell(m msg) {
	data, _ := json.Marshal(m)
	for page := range c.pages {
		select {
		case page <- data:
		default: // a sleeping page gets the whole conversation again when it reconnects
			delete(c.pages, page)
			close(page)
		}
	}
}

func (c *coach) ears() bool {
	for _, ear := range c.pages {
		if ear {
			return true
		}
	}
	return false
}

func (c *coach) tellStatus() { c.tell(msg{"t": "status", "ai": c.ai.label(), "ear": c.ears()}) }

func (c *coach) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	page := make(chan []byte, 256)
	c.mu.Lock()
	c.pages[page] = r.URL.Query().Get("ear") == "1" && isLoopback(r)
	hello, _ := json.Marshal(msg{"t": "hello", "log": append([]exchange{}, c.log...), "local": isLoopback(r)})
	page <- hello
	c.tellStatus()
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if _, open := c.pages[page]; open {
			delete(c.pages, page)
			c.tellStatus()
		}
	}()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case data, open := <-page:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case <-r.Context().Done():
			return
		}
		flusher.Flush()
	}
}

func short(s string, n int) string {
	runes := []rune(strings.TrimSpace(s))
	return string(runes[:min(len(runes), n)])
}

func (c *coach) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/coach/events" && r.Method == http.MethodGet {
		c.events(w, r)
		return
	}
	if r.Method != http.MethodPost || !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var in struct {
		By, Q, Data, Rules, State, Text, Provider string
		aiChoice
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	switch r.URL.Path {
	case "/coach/ask":
		if in.Q = short(in.Q, 500); in.Q == "" {
			http.Error(w, "empty question", http.StatusBadRequest)
			return
		}
		c.ask(short(in.By, 40), in.Q, short(in.Data, 12000), short(in.Rules, 1500))
	case "/coach/listen", "/coach/heard":
		// listen: a device asks the PC to open its microphone. heard: the PC reports what it understands.
		c.mu.Lock()
		c.tell(msg{"t": strings.TrimPrefix(r.URL.Path, "/coach/"), "by": short(in.By, 40), "state": short(in.State, 20), "text": short(in.Text, 500)})
		c.mu.Unlock()
	case "/coach/stop":
		c.mu.Lock()
		if c.cancel != nil {
			c.cancel()
		}
		c.mu.Unlock()
	case "/coach/clear":
		c.mu.Lock()
		if c.cancel != nil {
			c.cancel()
			c.cancel = nil
		}
		c.log = nil
		c.tell(msg{"t": "clear"})
		c.mu.Unlock()
	case "/coach/ai", "/coach/models":
		// Choosing the AI and its key is only possible at the PC itself.
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if !isLoopback(r) || host != "localhost" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		answer, err := c.setup(r.Context(), r.URL.Path == "/coach/models", in.Provider, in.aiChoice)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(answer)
		return
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setup lists the models of a provider, or changes the AI: "" only reads, "none" switches it off, "forget" deletes all keys.
func (c *coach) setup(ctx context.Context, list bool, id string, in aiChoice) (any, error) {
	c.mu.Lock()
	ai := aiConfig{Active: c.ai.Active, Kinds: maps.Clone(c.ai.Kinds)}
	c.mu.Unlock()
	switch id {
	case "":
		return ai.public(), nil
	case "none":
		ai.Active = ""
	case "forget":
		ai = aiConfig{Kinds: map[string]aiChoice{}}
	default:
		choice, err := ai.complete(id, in)
		if err != nil {
			return nil, err
		}
		if list {
			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			choice.Model = ""
			models, err := aiModels(ctx, id, choice)
			var status aiStatus
			if errors.As(err, &status) && status.code == http.StatusNotFound {
				return msg{"models": nil}, nil // no list, the pilot types the name
			}
			if err != nil {
				return nil, errors.New(aiProblem(id, choice, err))
			}
			return msg{"models": models}, nil
		}
		if id != "claude" && choice.Model == "" {
			return nil, errors.New("Wähle noch ein Modell.")
		}
		ai.Active, ai.Kinds[id] = id, choice
	}
	if err := ai.save(c.file); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ai = ai
	c.tellStatus()
	return ai.public(), nil
}

// ask answers with the AI if there is a key. Otherwise, or if the AI fails, the answer the page worked out itself stands.
func (c *coach) ask(by, q, data, rules string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel() // a new question interrupts the old answer
		c.cancel = nil
	}
	c.nextID++
	x := exchange{ID: c.nextID, By: by, Q: q}
	earlier := append([]exchange{}, c.log...)
	c.log = append(c.log, x)
	c.log = c.log[max(0, len(c.log)-30):]
	c.tell(msg{"t": "question", "x": x})

	for len(c.asked) > 0 && time.Since(c.asked[0]) > time.Hour {
		c.asked = c.asked[1:]
	}
	switch {
	case c.ai.Active == "":
		x.A, x.Source = rules, "rules"
		if rules == "" {
			x.A = "Darauf habe ich ohne die KI keine Antwort. Frag mich zum Beispiel, warum er nicht sinkt, warum er so schnell ist oder was du als Nächstes tun sollst."
		}
		c.finish(x)
	case !c.ai.local() && len(c.asked) >= coachPerHour:
		x.Note = fmt.Sprintf("Mehr als %d Fragen in einer Stunde. Die KI macht zum Schutz vor Kosten kurz Pause.", coachPerHour)
		c.withoutAI(x, rules)
	default:
		wait := time.Minute
		if c.ai.local() {
			wait = 3 * time.Minute // the first question loads the model
		} else {
			c.asked = append(c.asked, time.Now())
		}
		x.AI = c.ai.label()
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		c.cancel = cancel
		go c.askAI(ctx, cancel, c.ai.Active, c.ai.Kinds[c.ai.Active], x, earlier, data, rules)
	}
}

// withoutAI falls back to the answer from the flight data. The caller holds the lock.
func (c *coach) withoutAI(x exchange, rules string) {
	x.Source, x.A, x.Cost, x.AI = "rules", rules, 0, ""
	if rules == "" {
		x.A = x.Note
	}
	c.finish(x)
}

// finish stores the complete answer and shows it everywhere. The caller holds the lock.
func (c *coach) finish(x exchange) {
	for i := range c.log {
		if c.log[i].ID == x.ID {
			c.log[i] = x
			c.tell(msg{"t": "answer", "x": x})
		}
	}
}

func (c *coach) askAI(ctx context.Context, cancel context.CancelFunc, id string, ai aiChoice, x exchange, earlier []exchange, data, rules string) {
	defer cancel()
	var messages []aiMessage
	for _, e := range earlier[max(0, len(earlier)-coachMemory):] {
		if e.A != "" && e.Source != "" {
			messages = append(messages, aiMessage{"user", e.Q}, aiMessage{"assistant", e.A})
		}
	}
	text := "<flugdaten>\n" + data + "\n</flugdaten>\n"
	if rules != "" {
		text += "<befund_des_programms>\n" + rules + "\n</befund_des_programms>\n"
	}
	messages = append(messages, aiMessage{"user", text + "\nFrage des Piloten: " + x.Q})
	var spoken strings.Builder
	say := func(s string) {
		spoken.WriteString(s)
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() == nil {
			c.tell(msg{"t": "delta", "id": x.ID, "by": x.By, "d": s})
		}
	}

	var err error
	var cut bool
	problem := ""
	if id == "claude" {
		x.Cost, cut, err = c.askClaude(ctx, ai.Key, messages, say)
		if err != nil {
			problem = coachProblem(err)
		}
	} else if cut, err = aiStream(ctx, id, ai, append([]aiMessage{{"system", promptIn(language(filepath.Dir(c.file), windowsLanguage()))}}, messages...), say); err != nil {
		problem = aiProblem(id, ai, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	x.A, x.Source = strings.TrimSpace(spoken.String()), "ai"
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		x.Note = "Unterbrochen."
		c.finish(x)
	case errors.Is(err, errRefused) || err == nil && x.A == "":
		x.Note = "Die KI hat diese Frage nicht beantwortet."
		c.withoutAI(x, rules)
	case err != nil:
		x.Note = problem
		if x.A != "" {
			c.finish(x) // half an answer was already spoken
			return
		}
		c.withoutAI(x, rules)
	default:
		if cut {
			x.Note = "Die Antwort wurde abgeschnitten."
		}
		c.finish(x)
	}
}

var errRefused = errors.New("refused")

func (c *coach) askClaude(ctx context.Context, key string, list []aiMessage, say func(string)) (cost float64, cut bool, err error) {
	client := anthropic.NewClient(append([]option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithAPIKey(key)}, c.options...)...)
	var messages []anthropic.BetaMessageParam
	for _, m := range list {
		block := anthropic.NewBetaTextBlock(m.Content)
		if m.Role == "user" {
			messages = append(messages, anthropic.NewBetaUserMessage(block))
		} else {
			messages = append(messages, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: []anthropic.BetaContentBlockParamUnion{block}}})
		}
	}
	stream := client.Beta.Messages.NewStreaming(ctx, anthropic.BetaMessageNewParams{
		Model:        coachModel,
		MaxTokens:    8000,
		System:       []anthropic.BetaTextBlockParam{{Text: promptIn(language(filepath.Dir(c.file), windowsLanguage())), CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}},
		Messages:     messages,
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow}, // the pilot is waiting
		Betas:        []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks:    anthropic.BetaFallbacksParamOfDefault(),
	})
	defer stream.Close()
	var message anthropic.BetaMessage
	for stream.Next() {
		event := stream.Current()
		if err = message.Accumulate(event); err != nil {
			break
		}
		if d, ok := event.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok {
				say(t.Text)
			}
		}
	}
	if err == nil {
		err = stream.Err()
	}
	if err == nil && message.StopReason == anthropic.BetaStopReasonRefusal {
		err = errRefused
	}
	u := message.Usage
	cost = float64(u.InputTokens)*coachPrice[0] + float64(u.OutputTokens)*coachPrice[1] + float64(u.CacheReadInputTokens)*coachPrice[2] + float64(u.CacheCreationInputTokens)*coachPrice[3]
	return cost, message.StopReason == anthropic.BetaStopReasonMaxTokens, err
}

func coachProblem(err error) string {
	var api *anthropic.Error
	if !errors.As(err, &api) {
		if errors.Is(err, context.DeadlineExceeded) {
			return "Die KI hat zu lange gebraucht."
		}
		return "Die KI ist nicht erreichbar. Ist der PC mit dem Internet verbunden?"
	}
	switch string(api.Type()) {
	case "authentication_error":
		return "Der Schlüssel für die KI wird nicht angenommen. Trage ihn am PC neu ein."
	case "billing_error":
		return "Für die KI ist kein Guthaben mehr da."
	case "permission_error":
		return "Dieser Schlüssel darf die KI nicht benutzen."
	case "rate_limit_error":
		return "Das Limit für die KI ist gerade erreicht."
	case "overloaded_error":
		return "Die KI ist gerade überlastet. Versuche es gleich noch einmal."
	}
	return fmt.Sprintf("Die KI meldet einen Fehler (%d %s).", api.StatusCode, api.Type())
}
