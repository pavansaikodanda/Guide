//go:build play

package standalone

import (
	"strings"
	"testing"
	"time"

	"github.com/pavansaikodanda/Guide/internal/driver"
	"github.com/pavansaikodanda/Guide/internal/driver/fake"
	"github.com/pavansaikodanda/Guide/internal/screen"
)

// Pavan's report of 2026-12-04, through the phone's own core (gateway, MCP
// server, task loop and flows), as the app runs it: "నాకు mindspace కి cab
// book chey" on Ola's home screen, whose Mindspace row did not take the
// tap. Guide tapped the row until it handed the phone over ("ఈ స్క్రీన్
// నాకు తెలియదు"). Now it takes the search bar, types the drop, picks it and
// reads the fares, and the person's only step is to pick a ride.

func olaElement(role, label string, x, y, w, h int, states ...string) screen.Element {
	return screen.Element{Role: role, Label: label, Bounds: screen.Rect{X: x, Y: y, W: w, H: h}, States: states}
}

func olaScreen(keyboard bool, els ...screen.Element) *screen.Screen {
	return &screen.Screen{Width: 1080, Height: 2400, Orientation: "portrait", Keyboard: keyboard,
		App: screen.App{ID: "com.olacabs.customer", Name: "Ola"}, Elements: els}
}

var (
	olaRow  = olaElement("button", "Building 3A And 3B Raheja Mindspace Huda Techno Enclave · HITEC City, Hyderabad", 48, 1620, 984, 150)
	olaBar  = olaElement("button", "Where are you going?", 48, 1290, 984, 140)
	olaHome = olaScreen(false,
		olaElement("image", "Map", 0, 0, 1080, 1250),
		olaBar,
		olaElement("button", "Kacheguda Railway Station · Kachiguda Station Rd, Kachiguda, Hyderabad", 48, 1460, 984, 150),
		olaRow,
		olaElement("button", "Home · Kukatpally, Hyderabad", 48, 1780, 984, 150),
		olaElement("button", "Outstation", 48, 1990, 220, 200),
		olaElement("button", "Rentals", 300, 1990, 220, 200),
		olaElement("button", "Bike", 552, 1990, 220, 200),
		olaElement("button", "Parcel", 804, 1990, 220, 200))
	olaSearch = olaScreen(true,
		olaElement("input", "Current location", 48, 160, 984, 110, "editable"),
		olaElement("input", "Enter drop location", 48, 290, 984, 110, "editable", "focused"))
	olaSuggestion  = olaElement("button", "Raheja Mindspace · HITEC City, Hyderabad", 0, 480, 1080, 140)
	olaSuggestions = olaScreen(true,
		olaElement("input", "Current location", 48, 160, 984, 110, "editable"),
		olaElement("input", "Mindspace", 48, 290, 984, 110, "editable", "focused"),
		olaSuggestion,
		olaElement("button", "Madhapur Metro Station · Hyderabad", 0, 640, 1080, 140))
	olaFares = olaScreen(false,
		olaElement("image", "Map", 0, 0, 1080, 1250),
		olaElement("text", "Bike", 100, 1470, 300, 60), olaElement("text", "₹92", 820, 1470, 160, 60),
		olaElement("text", "Auto", 100, 1620, 300, 60), olaElement("text", "₹148", 820, 1620, 160, 60),
		olaElement("text", "Mini", 100, 1770, 300, 60), olaElement("text", "₹246", 820, 1770, 160, 60),
		olaBook)
	olaBook    = olaElement("button", "Book Mini", 48, 2200, 984, 120)
	olaLooking = olaScreen(false,
		olaElement("text", "Looking for a driver near you", 48, 1400, 984, 80),
		olaElement("button", "Cancel ride", 48, 2200, 984, 120))
)

func tapped(dev *fake.Device, e screen.Element) bool {
	for _, a := range dev.Actions() {
		if a.Kind == "tap" && on(e, a.P) {
			return true
		}
	}
	return false
}

func on(e screen.Element, p screen.Point) bool { return e.Bounds.Contains(p) }

// olaPhone is a phone with Ola on its home screen. rowWorks says whether
// the Mindspace row takes a tap; barWorks whether the search bar does.
func olaPhone(rowWorks, barWorks bool) *fake.Device {
	return olaPhoneFrom(olaHome, rowWorks, barWorks, nil)
}

// olaPhoneFrom starts on the screen start; launch, when set, answers each
// launch of an app with the screen it brings (nil: the screen stays).
func olaPhoneFrom(start *screen.Screen, rowWorks, barWorks bool, launch func() *screen.Screen) *fake.Device {
	dev := fake.NewDevice("pixel", "Pixel 9")
	dev.AddApp(driver.App{ID: "com.olacabs.customer", Name: "Ola"})
	dev.SetScreen(start)
	cur := start
	dev.OnInput(func(a fake.Action) {
		next := cur
		switch {
		case a.Kind == "launch" && launch != nil:
			if s := launch(); s != nil {
				next = s
			}
		case a.Kind == "tap" && cur == olaHome && rowWorks && on(olaRow, a.P):
			next = olaFares
		case a.Kind == "tap" && cur == olaHome && barWorks && on(olaBar, a.P):
			next = olaSearch
		case a.Kind == "type" && cur == olaSearch && strings.EqualFold(a.Text, "Mindspace"):
			next = olaSuggestions
		case a.Kind == "tap" && cur == olaSuggestions && on(olaSuggestion, a.P):
			next = olaFares
		case a.Kind == "tap" && cur == olaFares && on(olaBook, a.P):
			next = olaLooking
		}
		cur = next
		dev.SetScreen(next)
	})
	return dev
}

func runOla(t *testing.T, dev *fake.Device) (*conn, *conn) {
	h := newHarness(t, func(o *Options) { o.Providers = []driver.Provider{fake.NewProvider(dev)} })
	ctl := h.dial(t)
	sub := h.dial(t)
	sub.send(map[string]any{"cmd": "subscribe"})
	sub.read()
	if r := ctl.do(map[string]any{"cmd": "start", "task": "నాకు mindspace కి cab book chey", "max_steps": 200, "max_minutes": 20}); !r.OK {
		t.Fatalf("start: %+v", r)
	}
	return ctl, sub
}

// Only Mini is a cab, so the question is a yes or no on it: the card takes
// two answers or more.
func wantMini(t *testing.T, st State) {
	t.Helper()
	if len(st.Needs) == 0 {
		t.Fatalf("no question; agent %+v", st.Agent)
	}
	n := st.Needs[0]
	if n.Kind == "handoff" || len(n.Options) != 0 || !strings.Contains(n.Title+n.Detail, "Mini") || !strings.Contains(n.Title+n.Detail, "246") {
		t.Fatalf("need %+v", n)
	}
}

func TestPlayCoreOlaMindspaceRowTakesTheTap(t *testing.T) {
	_, sub := runOla(t, olaPhone(true, true))
	st := sub.until("a question", func(s State) bool { return len(s.Needs) > 0 || (s.Agent != nil && !s.Agent.Running) })
	wantMini(t, st)
}

func TestPlayCoreOlaMindspaceRowIgnoresTheTap(t *testing.T) {
	dev := olaPhone(false, true)
	ctl, sub := runOla(t, dev)
	st := sub.until("a question", func(s State) bool { return len(s.Needs) > 0 || (s.Agent != nil && !s.Agent.Running) })
	wantMini(t, st)
	typed := false
	for _, a := range dev.Actions() {
		typed = typed || a.Kind == "type" && a.Text == "Mindspace"
	}
	if !typed {
		t.Fatalf("did not search: %+v", dev.Actions())
	}
	// Yes: Guide books it, with no tap from the person.
	if r := ctl.do(map[string]any{"cmd": "decide", "need": st.Needs[0].ID, "decision": "allow_once"}); !r.OK {
		t.Fatalf("decide: %+v", r)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && !tapped(dev, olaBook); {
		time.Sleep(50 * time.Millisecond)
	}
	if !tapped(dev, olaBook) {
		r := ctl.do(map[string]any{"cmd": "state"})
		if r.State != nil {
			t.Logf("needs %+v agent %+v", r.State.Needs, r.State.Agent)
		}
		t.Fatalf("did not book: %+v", dev.Actions())
	}
}

// Nothing in Ola takes a tap: Ola is left out, with why, and the phone is
// never handed over.
func TestPlayCoreOlaTakesNoTap(t *testing.T) {
	_, sub := runOla(t, olaPhone(false, false))
	st := sub.until("the end", func(s State) bool { return len(s.Needs) > 0 || (s.Agent != nil && !s.Agent.Running) })
	if len(st.Needs) > 0 || !strings.Contains(st.Agent.Summary, "Ola") || !strings.Contains(st.Agent.Summary, "వదిలేశాను") {
		t.Fatalf("needs %+v, agent %+v", st.Needs, st.Agent)
	}
}

// Pavan's file of 2026-12-04 13:12: after Guide opened Ola, the screen it
// read was its own (the gateway hides it as "blocked app"), three times,
// and it handed the phone over. Guide now opens the app again.
func TestPlayCoreOlaBehindGuidesOwnScreen(t *testing.T) {
	own := &screen.Screen{Width: 1080, Height: 2400, Orientation: "portrait",
		App:      screen.App{ID: "app.pinky.companion", Name: "Guide"},
		Elements: []screen.Element{olaElement("text", "నాకు mindspace కి cab book chey", 48, 600, 984, 80)}}
	launches := 0
	dev := olaPhoneFrom(own, false, true, func() *screen.Screen {
		launches++
		if launches == 2 {
			return olaHome
		}
		return nil
	})
	_, sub := runOla(t, dev)
	st := sub.until("a question", func(s State) bool { return len(s.Needs) > 0 || (s.Agent != nil && !s.Agent.Running) })
	wantMini(t, st)
	if launches < 2 {
		t.Fatalf("launches %d", launches)
	}
}
