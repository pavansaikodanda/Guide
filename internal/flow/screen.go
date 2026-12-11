// Package flow is Guide without a model: fixed, human-written steps for
// each app, kept as data (flows/*.json), that book a ride or shop the way
// the AI version does, through the same phone_* tools and so under the
// same rules and cards. A step finds its button by resource id first,
// then by its words in English or Telugu, then by its role and place on
// the screen; it waits, retries, and clears the screens that get in the
// way (popups, rating screens, update prompts) by shared rules.
//
// When the phone has its own small language model (model.go, step.go), it
// reads the request beside the rules (intent.go), and, on the way to the
// fare list only, takes a step where the fixed steps run out: it picks
// from a short list of the screen's buttons and fields that leaves out
// booking, paying, cancelling and signing in. Otherwise, and when the
// model is stuck, a screen Guide does not know is never guessed at: Guide
// stops, says so in Telugu, and hands the phone to the person, who carries
// on and taps Resume. Nothing here talks to the network.
package flow

import (
	"strconv"
	"strings"
)

// Screen is a phone_* tool's result as text, read back: its status line
// and the screen, when the result has it whole.
type Screen struct {
	Status   string // settled, approval_pending, approval_denied, …; "error: <code>" for an error
	Error    string // the error's code, when the result is one
	Approval string // approval_id
	Decision string // allow or deny (phone_request_approval)
	Note     string // the person's note: their pick, or what they said handing back
	Matched  *bool  // phone_wait_for
	Message  string // what the gateway said, the lines between the status and the screen

	Full     bool   // the result has the whole screen
	App      string // the app's name
	AppID    string // its package
	Keyboard bool
	Locked   bool
	Width    int
	Height   int
	Elements []Element
	Events   []string // toasts, dialogs and notifications: their text
}

// Element is a line of the screen.
type Element struct {
	Ref    int // 0 for OCR text
	Role   string
	Label  string
	X, Y   int // its centre
	States []string
	ID     string // the resource id, with phone_observe ids
}

// Has reports whether the element has a state, such as "editable".
func (e Element) Has(state string) bool {
	for _, s := range e.States {
		if s == state {
			return true
		}
	}
	return false
}

// Text is all the screen's words, one line each, for patterns.
func (s *Screen) Text() string {
	var b strings.Builder
	for _, e := range s.Elements {
		if e.Label != "" {
			b.WriteString(e.Label)
			b.WriteByte('\n')
		}
	}
	for _, ev := range s.Events {
		b.WriteString(ev)
		b.WriteByte('\n')
	}
	return b.String()
}

// Parse reads a phone_* tool's result text.
func Parse(text string) *Screen {
	s := &Screen{}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 {
		return s
	}
	parseStatus(s, lines[0])
	var msg []string
	inScreen := false
	for _, l := range lines[1:] {
		switch {
		case strings.HasPrefix(l, "screen ") && strings.Contains(l, "x") && !inScreen:
			inScreen = true
			s.Full = true
			parseHeader(s, l)
		case inScreen:
			parseLine(s, l)
		case strings.HasPrefix(l, "note: "):
			if q, err := strconv.Unquote(strings.TrimPrefix(l, "note: ")); err == nil {
				s.Note = q
			} else {
				s.Note = strings.TrimPrefix(l, "note: ")
			}
		default:
			msg = append(msg, l)
		}
	}
	s.Message = strings.TrimSpace(strings.Join(msg, "\n"))
	return s
}

func parseStatus(s *Screen, line string) {
	parts := strings.Split(line, " · ")
	first := strings.TrimSpace(parts[0])
	if code, ok := strings.CutPrefix(first, "error: "); ok {
		s.Error = code
	}
	s.Status = first
	for _, p := range parts[1:] {
		k, v, ok := strings.Cut(p, ": ")
		if !ok {
			continue
		}
		switch k {
		case "approval_id":
			s.Approval = v
		case "decision":
			s.Decision = v
		case "matched":
			b := v == "true"
			s.Matched = &b
		}
	}
}

func parseHeader(s *Screen, line string) {
	for i, p := range strings.Split(line, " · ") {
		p = strings.TrimSpace(p)
		switch {
		case i == 0:
			size := strings.TrimPrefix(p, "screen ")
			w, h, _ := strings.Cut(size, "x")
			s.Width, _ = strconv.Atoi(w)
			s.Height, _ = strconv.Atoi(h)
		case p == "locked":
			s.Locked = true
		case p == "keyboard shown":
			s.Keyboard = true
		case strings.HasPrefix(p, "app: "):
			app := strings.TrimPrefix(p, "app: ")
			if i := strings.LastIndex(app, " ("); i >= 0 && strings.HasSuffix(app, ")") {
				s.App, s.AppID = app[:i], app[i+2:len(app)-1]
			} else {
				s.App = app
				if strings.Contains(app, ".") && !strings.Contains(app, " ") {
					s.AppID = app
				}
			}
		}
	}
}

func parseLine(s *Screen, l string) {
	l = strings.TrimSpace(l)
	switch {
	case l == "":
	case strings.HasPrefix(l, "ocr "):
		label, rest := quoted(strings.TrimPrefix(l, "ocr "))
		e := Element{Role: "ocr", Label: label}
		parsePlace(&e, rest)
		s.Elements = append(s.Elements, e)
	case strings.HasPrefix(l, "["):
		end := strings.IndexByte(l, ']')
		if end < 0 {
			return
		}
		ref, err := strconv.Atoi(l[1:end])
		if err != nil {
			return
		}
		rest := strings.TrimSpace(l[end+1:])
		role, rest, _ := strings.Cut(rest, " ")
		e := Element{Ref: ref, Role: role}
		if strings.HasPrefix(rest, `"`) {
			e.Label, rest = quoted(rest)
		}
		parsePlace(&e, rest)
		s.Elements = append(s.Elements, e)
	default:
		// toast: "…", dialog: "…", notification: app · "…"
		for _, kind := range []string{"toast: ", "dialog: ", "notification: "} {
			if strings.HasPrefix(l, kind) {
				rest := strings.TrimPrefix(l, kind)
				if i := strings.Index(rest, `"`); i >= 0 {
					t, _ := quoted(rest[i:])
					s.Events = append(s.Events, t)
				}
			}
		}
	}
}

// parsePlace reads "@x,y state state id=…" after a label.
func parsePlace(e *Element, rest string) {
	for _, f := range strings.Fields(rest) {
		switch {
		case strings.HasPrefix(f, "@"):
			x, y, _ := strings.Cut(f[1:], ",")
			e.X, _ = strconv.Atoi(x)
			e.Y, _ = strconv.Atoi(y)
		case strings.HasPrefix(f, "id="):
			e.ID = strings.TrimPrefix(f, "id=")
		default:
			e.States = append(e.States, f)
		}
	}
}

// quoted reads a Go-quoted string at the start of s and returns it and
// what follows it.
func quoted(s string) (string, string) {
	if !strings.HasPrefix(s, `"`) {
		return "", s
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			if q, err := strconv.Unquote(s[:i+1]); err == nil {
				return q, s[i+1:]
			}
			return s[1:i], s[i+1:]
		}
	}
	return s[1:], ""
}
