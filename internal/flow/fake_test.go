package flow

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/pavansaikodanda/Guide/internal/screen"
)

// fakePhone is a phone for the flows' tests: screens by name, and what
// each tap, typing, key or launch leads to. Its results are rendered by
// the screen package, as the real tools render them.
type fakePhone struct {
	t       *testing.T
	mu      sync.Mutex
	screens map[string]fakeScreen
	state   string
	// next: "state|tool|what" → the next state; what is the tapped
	// element's label, the typed text, the key or the launched package.
	next map[string]string
	// installed packages, and the state each one opens on.
	apps map[string]string
	// answers to phone_request_approval, in order: an option's text,
	// "yes", or "no".
	answers []string
	// onHandoff is the state the person leaves the phone in.
	onHandoff string
	// handedOver runs at each handoff, before the person hands back.
	handedOver func()
	calls      []string
	asked      []map[string]any
	handoffs   []string
	// afterObserve: "state" → the state the next read finds, for screens
	// that change by themselves (a driver accepting).
	afterObserve map[string]string
	// keep: transitions in afterObserve that happen every time.
	keep map[string]bool
	// last is the state each app was left in, for launching it again.
	last map[string]string
	// staleTaps: how many taps by ref, from now, the phone answers stale
	// (the screen moved on since it was read) without tapping.
	staleTaps int
}

type fakeScreen struct {
	app      string // package
	keyboard bool
	els      []screen.Element
}

func newFakePhone(t *testing.T) *fakePhone {
	return &fakePhone{t: t, screens: map[string]fakeScreen{}, next: map[string]string{}, apps: map[string]string{},
		afterObserve: map[string]string{}, keep: map[string]bool{}, last: map[string]string{}, state: "launcher"}
}

// el is an element: role, label, centre, and optional states and an id.
func el(role, label string, x, y int, more ...string) screen.Element {
	e := screen.Element{Role: role, Label: label, Bounds: screen.Rect{X: x - 100, Y: y - 30, W: 200, H: 60}, Source: screen.SourceTree}
	for _, m := range more {
		if id, ok := strings.CutPrefix(m, "id="); ok {
			e.ID = id
		} else {
			e.States = append(e.States, m)
		}
	}
	return e
}

func (p *fakePhone) add(name, app string, els ...screen.Element) {
	p.screens[name] = fakeScreen{app: app, els: els}
}

// addKB adds a screen with the keyboard up.
func (p *fakePhone) addKB(name, app string, els ...screen.Element) {
	p.screens[name] = fakeScreen{app: app, keyboard: true, els: els}
}

func (p *fakePhone) render(status string) string {
	sc, ok := p.screens[p.state]
	if !ok {
		p.t.Fatalf("fake phone: no screen %q", p.state)
	}
	s := screen.Screen{Width: 1080, Height: 2400, App: screen.App{Name: p.state, ID: sc.app}, Orientation: "portrait", Keyboard: sc.keyboard}
	for i, e := range sc.els {
		e.Ref = i + 1
		s.Elements = append(s.Elements, e)
	}
	return status + " · Pixel 8\n" + s.WithIDs().Render()
}

func (p *fakePhone) label(ref int) string {
	sc := p.screens[p.state]
	if ref < 1 || ref > len(sc.els) {
		p.t.Fatalf("fake phone: tap of ref %d on %s", ref, p.state)
	}
	return sc.els[ref-1].Label
}

// labelAt is the label of the element whose centre a tap by point hits.
func (p *fakePhone) labelAt(x, y int) string {
	for _, e := range p.screens[p.state].els {
		if c := e.Bounds.Center(); c.X == x && c.Y == y {
			return e.Label
		}
	}
	p.t.Fatalf("fake phone: tap at %d,%d on %s hits nothing", x, y, p.state)
	return ""
}

func (p *fakePhone) move(tool, what string) {
	if n, ok := p.next[p.state+"|"+tool+"|"+what]; ok {
		p.state = n
	}
}

func (p *fakePhone) Call(ctx context.Context, name string, args map[string]any) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.calls) > 400 {
		p.t.Fatalf("fake phone: too many calls; last: %v", p.calls[len(p.calls)-5:])
	}
	switch name {
	case "phone_observe":
		p.calls = append(p.calls, "observe "+p.state)
		out := p.render("settled")
		if n, ok := p.afterObserve[p.state]; ok {
			if !p.keep[p.state] {
				delete(p.afterObserve, p.state)
			}
			p.state = n
		}
		return out, nil
	case "phone_tap":
		ref, _ := args["ref"].(int)
		if ref != 0 && p.staleTaps > 0 {
			p.staleTaps--
			p.calls = append(p.calls, fmt.Sprintf("stale tap %s", p.state))
			return "stale\nThe screen changed since you read it. Nothing was done.", nil
		}
		var l string
		if ref == 0 {
			l = p.labelAt(args["x"].(int), args["y"].(int))
		} else {
			l = p.label(ref)
		}
		p.calls = append(p.calls, fmt.Sprintf("tap %s %q", p.state, l))
		p.move("tap", l)
		return "settled", nil
	case "phone_type":
		text, _ := args["text"].(string)
		p.calls = append(p.calls, fmt.Sprintf("type %s %q", p.state, text))
		p.move("type", text)
		return "settled", nil
	case "phone_key":
		k, _ := args["key"].(string)
		p.calls = append(p.calls, "key "+k)
		p.move("key", k)
		return "settled", nil
	case "phone_launch":
		app, _ := args["app"].(string)
		p.calls = append(p.calls, "launch "+app)
		st, ok := p.apps[app]
		if !ok {
			return "error: not_found\nNo app " + app + " on the phone.", nil
		}
		if cur, ok := p.screens[p.state]; ok && cur.app != "" {
			p.last[cur.app] = p.state
		}
		if l, ok := p.last[app]; ok {
			st = l
		}
		p.state = st
		return "settled", nil
	case "phone_wait_for":
		return "settled · matched: false", nil
	case "phone_request_approval":
		p.asked = append(p.asked, args)
		p.calls = append(p.calls, "ask")
		if len(p.answers) == 0 {
			p.t.Fatalf("fake phone: unexpected question %v", args)
		}
		a := p.answers[0]
		p.answers = p.answers[1:]
		switch a {
		case "no":
			return "approval_denied · decision: deny\nThe person declined.", nil
		case "yes":
			return "settled · decision: allow", nil
		}
		return fmt.Sprintf("settled · decision: allow\nnote: %q", a), nil
	case "phone_handoff":
		reason, _ := args["reason"].(string)
		p.handoffs = append(p.handoffs, reason)
		p.calls = append(p.calls, "handoff")
		if p.handedOver != nil {
			p.handedOver()
		}
		if p.onHandoff != "" {
			p.state = p.onHandoff
		}
		return "settled\nnote: \"\"\nThe person handed control back.", nil
	}
	p.t.Fatalf("fake phone: unexpected tool %s", name)
	return "", nil
}

func (p *fakePhone) did(call string) bool {
	for _, c := range p.calls {
		if c == call {
			return true
		}
	}
	return false
}

func testEngine(t *testing.T, p *fakePhone) *Engine {
	lib, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{T: p, Device: "pixel", Lib: lib, Poll: 1, DumpDir: t.TempDir()}
}
