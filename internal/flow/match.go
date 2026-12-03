package flow

import (
	"sort"
	"strings"
	"unicode"
)

// Target finds one element on a screen. It is tried in order: by resource
// id, then by words (English or Telugu, as the app shows them), then by
// role and place alone. Everything given must fit.
type Target struct {
	// ID is resource ids: the whole id, or what follows ":id/"
	// ("com.rapido.passenger:id/where_to" or "where_to").
	ID []string `json:"id,omitempty"`
	// Text is words the element's label has: any one of them, as whole
	// words ("Book Bike" fits "Book Bike ₹62"). Exact asks for the whole
	// label.
	Text  []string `json:"text,omitempty"`
	Exact bool     `json:"exact,omitempty"`
	// Loose also lets a phrase fit where it starts a word in the label,
	// whatever ends it: "book" fits "Booking", "where to" fits "Where to
	// go?". Labels already carry an element's hint and description.
	Loose bool `json:"loose,omitempty"`
	// Role is button, input, text, image, list, switch, checkbox, tab or
	// link; State a state it has, such as editable or selected.
	Role  string `json:"role,omitempty"`
	State string `json:"state,omitempty"`
	// Area keeps to a part of the screen: top, bottom (the outer fifths),
	// upper, lower (the halves), left or right.
	Area string `json:"area,omitempty"`
	// Nth picks among the elements that fit, in reading order, from 1;
	// 0 is the best fit (an id, then the whole label, then its start).
	Nth int `json:"nth,omitempty"`
	// Lowest picks the one lowest on the screen, such as the button that
	// sits at the bottom of a sheet.
	Lowest bool `json:"lowest,omitempty"`
}

// Empty reports whether the target asks for nothing.
func (t Target) Empty() bool {
	return len(t.ID) == 0 && len(t.Text) == 0 && t.Role == "" && t.State == "" && t.Area == ""
}

// Find returns the element that fits t, if any.
func Find(s *Screen, t Target) (Element, bool) {
	all := FindAll(s, t)
	if len(all) == 0 {
		return Element{}, false
	}
	if t.Lowest {
		low := all[0]
		for _, e := range all[1:] {
			if e.Y > low.Y {
				low = e
			}
		}
		return low, true
	}
	if t.Nth > 0 {
		reading := append([]Element(nil), all...)
		sort.SliceStable(reading, func(i, j int) bool {
			if abs(reading[i].Y-reading[j].Y) > 20 {
				return reading[i].Y < reading[j].Y
			}
			return reading[i].X < reading[j].X
		})
		if t.Nth > len(reading) {
			return Element{}, false
		}
		return reading[t.Nth-1], true
	}
	return all[0], true
}

// FindAll returns every element that fits t, best fit first.
func FindAll(s *Screen, t Target) []Element {
	if s == nil || t.Empty() {
		return nil
	}
	type fit struct {
		e     Element
		score int
		i     int
	}
	var fits []fit
	for i, e := range s.Elements {
		if !t.place(s, e) {
			continue
		}
		score := 1
		if len(t.ID) > 0 {
			if !idFits(e.ID, t.ID) {
				// No id fits: the words may still find it, as on a build of
				// the app that renamed its ids.
				if len(t.Text) == 0 {
					continue
				}
				score = 0
			} else {
				score = 100
			}
		}
		if len(t.Text) > 0 {
			w := wordsFit(e.Label, t.Text, t.Exact)
			if w == 0 && t.Loose && !t.Exact {
				w = startsFit(e.Label, t.Text)
			}
			if w == 0 && score < 100 {
				continue
			}
			score += w
		}
		if e.Ref != 0 {
			score++ // a tree element over OCR text: it can be tapped by ref
		}
		fits = append(fits, fit{e, score, i})
	}
	sort.SliceStable(fits, func(i, j int) bool { return fits[i].score > fits[j].score })
	out := make([]Element, len(fits))
	for i, f := range fits {
		out[i] = f.e
	}
	return out
}

// place reports whether e has the target's role, state and area.
func (t Target) place(s *Screen, e Element) bool {
	if t.Role != "" && !strings.EqualFold(e.Role, t.Role) {
		return false
	}
	if t.State != "" && !e.Has(t.State) {
		return false
	}
	if t.Area == "" || s.Width == 0 || s.Height == 0 {
		return true
	}
	switch t.Area {
	case "top":
		return e.Y < s.Height/5
	case "bottom":
		return e.Y > s.Height*4/5
	case "upper":
		return e.Y < s.Height/2
	case "lower":
		return e.Y >= s.Height/2
	case "left":
		return e.X < s.Width/2
	case "right":
		return e.X >= s.Width/2
	}
	return true
}

func idFits(id string, want []string) bool {
	if id == "" {
		return false
	}
	short := id
	if i := strings.Index(id, ":id/"); i >= 0 {
		short = id[i+4:]
	}
	for _, w := range want {
		if w == id || w == short {
			return true
		}
	}
	return false
}

// wordsFit scores how well a label has one of the phrases: 30 the whole
// label, 20 its start, 10 anywhere as whole words, 0 not at all.
func wordsFit(label string, phrases []string, exact bool) int {
	l := Norm(label)
	if l == "" {
		return 0
	}
	best := 0
	for _, p := range phrases {
		p = Norm(p)
		if p == "" {
			continue
		}
		switch {
		case l == p:
			return 30
		case exact:
		case strings.HasPrefix(l+" ", p+" "):
			best = max(best, 20)
		case strings.Contains(" "+l+" ", " "+p+" "):
			best = max(best, 10)
		}
	}
	return best
}

// startsFit scores 5 when a phrase starts a word of the label, whatever
// ends it, 0 when none does. A phrase under three letters must be a whole
// word: "to" is not "Today".
func startsFit(label string, phrases []string) int {
	l := " " + Norm(label)
	for _, p := range phrases {
		if p = Norm(p); len([]rune(p)) >= 3 && strings.Contains(l, " "+p) {
			return 5
		}
	}
	return 0
}

// Norm is text as the matchers compare it: lower case, letters (with
// Telugu's vowel signs), digits and ₹, one space between words.
func Norm(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || r == '₹':
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
}

// When says what a screen shows: every All target, at least one Any
// target (when there are any), and no None target; App keeps it to an
// app's package.
type When struct {
	App  string   `json:"app,omitempty"`
	All  []Target `json:"all,omitempty"`
	Any  []Target `json:"any,omitempty"`
	None []Target `json:"none,omitempty"`
	// Keyboard: "shown" or "hidden".
	Keyboard string `json:"keyboard,omitempty"`
	// Fares: the screen shows at least this many fares Guide can read
	// (ReadFares), by the app's words for its rides or the common ones.
	Fares int `json:"fares,omitempty"`
}

// Fits reports whether the screen is the one w describes.
func (w When) Fits(s *Screen) bool {
	if s == nil || len(w.All) == 0 && len(w.Any) == 0 && w.App == "" {
		return false
	}
	if w.App != "" && s.AppID != w.App {
		return false
	}
	switch w.Keyboard {
	case "shown":
		if !s.Keyboard {
			return false
		}
	case "hidden":
		if s.Keyboard {
			return false
		}
	}
	for _, t := range w.All {
		if _, ok := Find(s, t); !ok {
			return false
		}
	}
	if len(w.Any) > 0 {
		hit := false
		for _, t := range w.Any {
			if _, ok := Find(s, t); ok {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	for _, t := range w.None {
		if _, ok := Find(s, t); ok {
			return false
		}
	}
	return true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
