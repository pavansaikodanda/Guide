package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pavansaikodanda/Guide/internal/policy"
)

// olaHome is Ola's first screen as it was on Pavan's phone when Guide
// said it did not know it: the search bar, three recent places, the tiles.
func olaHome(p *fakePhone) {
	p.apps[ola] = "ola home"
	p.add("ola home", ola,
		el("text", "Where are you going?", 540, 420),
		el("text", "Kacheguda Railway Station, Kachiguda Station Road, Kachiguda", 540, 560),
		el("text", "Home", 540, 680),
		el("text", "Building 3A And 3B Raheja Mindspace Huda Techno Enclave, HITEC City", 540, 800),
		el("button", "Outstation", 150, 1100), el("button", "Rentals", 400, 1100), el("button", "Bike", 650, 1100), el("button", "Parcel", 900, 1100))
	p.add("ola fares", ola,
		el("text", "Bike", 250, 1500), el("text", "₹92", 900, 1500),
		el("text", "Auto", 250, 1650), el("text", "₹148", 900, 1650),
		el("text", "Mini", 250, 1800), el("text", "3 mins", 500, 1800), el("text", "₹246", 900, 1800),
		el("button", "Book Mini", 540, 2250))
}

// TestOlaMindspaceFromTheRecentPlace is Pavan's report: "నాకు మైండ్ స్పేస్
// క్యాబ్ బుక్ చేస్తావా" on Ola's home screen. The drop came out as "Maind
// Spes Chestaavaa", which no place on the screen is.
func TestOlaMindspaceFromTheRecentPlace(t *testing.T) {
	in := ParseIntent("నాకు మైండ్ స్పేస్ క్యాబ్ బుక్ చేస్తావా", nil)
	if in.Kind != "ride" || in.Vehicle != "cab" || in.To != "Mind Space" || in.From != "" || in.Lang != Telugu {
		t.Fatalf("got %+v, want a cab to Mind Space", in)
	}
	p := newFakePhone(t)
	olaHome(p)
	p.next["ola home|tap|Building 3A And 3B Raheja Mindspace Huda Techno Enclave, HITEC City"] = "ola fares"
	e := testEngine(t, p)
	fs, err := e.fares(context.Background(), e.Lib.App("Ola"), map[string]string{"drop": in.To})
	if err != nil {
		t.Fatalf("%v\ncalls: %v", err, p.calls)
	}
	if len(fs) != 3 || len(p.handoffs) != 0 {
		t.Errorf("fares %v, handoffs %v", fs, p.handoffs)
	}
	for _, c := range p.calls {
		if strings.HasPrefix(c, "type ") {
			t.Errorf("typed although the recent place was on the screen: %v", p.calls)
		}
	}
}

// TestOlaRowThatDoesNothingIsSearched is Pavan's second report, with his
// exact words "నాకు mindspace కి cab book chey" on Ola's home screen: the
// Mindspace row was tapped, Ola stayed where it was, and Guide tapped it
// again until it gave the phone back to him. Now a tap that changes
// nothing makes Guide take the search bar instead.
func TestOlaRowThatDoesNothingIsSearched(t *testing.T) {
	in := ParseIntent("నాకు mindspace కి cab book chey", nil)
	if in.Kind != "ride" || in.Vehicle != "cab" || in.To != "Mindspace" || in.From != "" {
		t.Fatalf("got %+v, want a cab to Mindspace from here", in)
	}
	p := newFakePhone(t)
	olaHome(p)
	// The row takes no tap; the search bar does.
	p.next["ola home|tap|Where are you going?"] = "ola search"
	p.addKB("ola search", ola, el("input", "Current location", 540, 200, "editable"), el("input", "Enter drop location", 540, 300, "editable", "focused"))
	p.next["ola search|type|Mindspace"] = "ola suggestions"
	p.addKB("ola suggestions", ola, el("input", "Current location", 540, 200, "editable"), el("input", "Mindspace", 540, 300, "editable", "focused"),
		el("text", "Raheja Mindspace, HITEC City, Hyderabad", 540, 500), el("text", "Madhapur Metro Station, Hyderabad", 540, 620))
	p.next["ola suggestions|tap|Raheja Mindspace, HITEC City, Hyderabad"] = "ola fares"
	e := testEngine(t, p)
	fs, err := e.fares(context.Background(), e.Lib.App("Ola"), map[string]string{"drop": in.To})
	if err != nil {
		t.Fatalf("%v\ncalls: %v", err, p.calls)
	}
	if len(fs) != 3 || len(p.handoffs) != 0 {
		t.Errorf("fares %v, handoffs %v", fs, p.handoffs)
	}
	row := `tap ola home "Building 3A And 3B Raheja Mindspace Huda Techno Enclave, HITEC City"`
	n := 0
	for _, c := range p.calls {
		if c == row {
			n++
		}
	}
	if n != 1 || !p.did(`type ola search "Mindspace"`) {
		t.Errorf("tapped the row %d times; calls: %v", n, p.calls)
	}
}

// TestAppThatTakesNoTapIsLeftOut: an app where nothing Guide taps does
// anything is left out with a word on why; the phone is not handed over.
func TestAppThatTakesNoTapIsLeftOut(t *testing.T) {
	p := newFakePhone(t)
	olaHome(p)
	e := testEngine(t, p)
	_, err := e.fares(context.Background(), e.Lib.App("Ola"), map[string]string{"drop": "Mindspace"})
	var cd *CantDrive
	if !errors.As(err, &cd) || !cd.Stuck || len(p.handoffs) != 0 {
		t.Fatalf("err %v, handoffs %v; calls %v", err, p.handoffs, p.calls)
	}
	out := e.Run(context.Background(), "నాకు mindspace కి cab book chey", nil)
	if out.Done || !strings.Contains(out.Summary, "Ola లో నేను నొక్కినా స్క్రీన్ మారలేదు") || len(p.handoffs) != 0 {
		t.Fatalf("summary %q, handoffs %v", out.Summary, p.handoffs)
	}
}

// TestStaleTapIsTappedAgainWhereItWas: Ola's home moves by itself (the
// map, the cars, the offers), so the gateway may find it changed since it
// was read and not tap. The place is where it was: Guide taps it there.
func TestStaleTapIsTappedAgainWhereItWas(t *testing.T) {
	p := newFakePhone(t)
	olaHome(p)
	p.next["ola home|tap|Building 3A And 3B Raheja Mindspace Huda Techno Enclave, HITEC City"] = "ola fares"
	p.staleTaps = 1
	e := testEngine(t, p)
	if _, err := e.fares(context.Background(), e.Lib.App("Ola"), map[string]string{"drop": "Mindspace"}); err != nil {
		t.Fatalf("%v\ncalls: %v", err, p.calls)
	}
	if !p.did("stale tap ola home") || len(p.handoffs) != 0 {
		t.Errorf("calls: %v", p.calls)
	}
}

// TestOlaSearchesWhenNoRecentPlaceFits: a drop that is none of the recent
// places goes through the search bar, its field and its suggestions.
func TestOlaSearchesWhenNoRecentPlaceFits(t *testing.T) {
	p := newFakePhone(t)
	olaHome(p)
	p.next["ola home|tap|Where are you going?"] = "ola search"
	p.addKB("ola search", ola, el("input", "Current location", 540, 200, "editable"), el("input", "Enter drop location", 540, 300, "editable", "focused"))
	p.next["ola search|type|Ameerpet"] = "ola suggestions"
	p.addKB("ola suggestions", ola, el("input", "Current location", 540, 200, "editable"), el("input", "Ameerpet", 540, 300, "editable", "focused"),
		el("text", "Ameerpet Metro Station, Ameerpet, Hyderabad", 540, 500), el("text", "Begumpet, Hyderabad", 540, 620))
	p.next["ola suggestions|tap|Ameerpet Metro Station, Ameerpet, Hyderabad"] = "ola fares"
	e := testEngine(t, p)
	if _, err := e.fares(context.Background(), e.Lib.App("Ola"), map[string]string{"drop": "Ameerpet"}); err != nil {
		t.Fatalf("%v\ncalls: %v", err, p.calls)
	}
	if !p.did(`type ola search "Ameerpet"`) {
		t.Errorf("calls: %v", p.calls)
	}
}

// A railway station said alone could be any of them: Guide searches
// rather than take Kacheguda from the recent places.
func TestVaguePlaceIsSearched(t *testing.T) {
	p := newFakePhone(t)
	olaHome(p)
	p.next["ola home|tap|Where are you going?"] = "ola search"
	p.addKB("ola search", ola, el("input", "Enter drop location", 540, 300, "editable", "focused"))
	p.next["ola search|type|Railway Station"] = "ola fares"
	e := testEngine(t, p)
	e.fares(context.Background(), e.Lib.App("Ola"), map[string]string{"drop": "Railway Station"})
	if p.did(`tap ola home "Kacheguda Railway Station, Kachiguda Station Road, Kachiguda"`) || !p.did(`type ola search "Railway Station"`) {
		t.Errorf("calls: %v", p.calls)
	}
}

// TestUberShapedApp: a search bar that says "Where to?", a search whose
// focused field says nothing, "Choose" buttons, a pickup to confirm, and a
// PIN. Only Uber's fare list is its own; the rest is the common screens.
func TestUberShapedApp(t *testing.T) {
	const uber = "com.ubercab"
	p := newFakePhone(t)
	p.apps[uber] = "uber home"
	p.add("uber home", uber, el("button", "Where to?", 540, 500), el("text", "Moto", 300, 900), el("text", "Auto", 700, 900))
	p.next["uber home|tap|Where to?"] = "uber search"
	p.addKB("uber search", uber, el("input", "Current location", 540, 200, "editable"), el("input", "", 540, 300, "editable", "focused"))
	p.next["uber search|type|Hitech City"] = "uber suggestions"
	p.addKB("uber suggestions", uber, el("input", "Current location", 540, 200, "editable"), el("input", "Hitech City", 540, 300, "editable", "focused"),
		el("text", "HITEC City, Hyderabad, Telangana", 540, 500), el("text", "Hitech City Metro Station", 540, 620))
	p.next["uber suggestions|tap|HITEC City, Hyderabad, Telangana"] = "uber fares"
	rows := func(button string) {
		p.add("uber fares "+button, uber,
			el("text", "Choose a ride", 540, 1300),
			el("text", "Uber Go", 250, 1500), el("text", "4 min away", 500, 1500), el("text", "₹212", 900, 1500),
			el("text", "Moto", 250, 1650), el("text", "₹84", 900, 1650),
			el("button", "Cash", 200, 2100), el("button", button, 540, 2250))
	}
	rows("Choose Uber Go")
	rows("Choose Moto")
	p.next["uber suggestions|tap|HITEC City, Hyderabad, Telangana"] = "uber fares Choose Uber Go"
	p.next["uber fares Choose Uber Go|tap|Moto"] = "uber fares Choose Moto"
	p.next["uber fares Choose Moto|tap|Choose Moto"] = "uber pickup"
	p.add("uber pickup", uber, el("text", "Moosapet Main Road", 540, 900), el("button", "Confirm pickup", 540, 2250))
	p.next["uber pickup|tap|Confirm pickup"] = "uber finding"
	p.add("uber finding", uber, el("text", "Finding your ride", 540, 900), el("button", "Cancel", 540, 2200))
	p.afterObserve["uber finding"] = "uber driver"
	p.add("uber driver", uber, el("text", "Meet at the pickup point", 540, 300), el("text", "PIN", 300, 600), el("text", "7351", 500, 600),
		el("text", "Srinivas", 400, 900), el("text", "TS 08 UB 4410", 400, 980), el("button", "Cancel ride", 540, 2200))
	e := testEngine(t, p)
	a := e.Lib.App("Uber")
	vars := map[string]string{"drop": "Hitech City"}
	fs, err := e.fares(context.Background(), a, vars)
	if err != nil || len(fs) != 2 {
		t.Fatalf("fares %v %v\ncalls: %v", fs, err, p.calls)
	}
	var moto Fare
	for _, f := range fs {
		if f.Kind == "bike" {
			moto = f
		}
	}
	if err := e.book(context.Background(), moto, vars, 200); err != nil {
		t.Fatalf("book: %v\ncalls: %v", err, p.calls)
	}
	d, err := e.awaitDriver(context.Background(), moto, vars, cabWait)
	if err != nil || d.OTP != "7351" {
		t.Fatalf("driver %+v %v\ncalls: %v", d, err, p.calls)
	}
	if len(p.handoffs) != 0 || p.did(`tap uber fares Choose Moto "Cash"`) {
		t.Errorf("handoffs %v; calls %v", p.handoffs, p.calls)
	}
}

// TestNammaYatriHasNoScreensOfItsOwn: Namma Yatri's flow names its rides
// and nothing else, and the common screens book an auto there.
func TestNammaYatriHasNoScreensOfItsOwn(t *testing.T) {
	const ny = "in.juspay.nammayatri"
	p := newFakePhone(t)
	p.apps[ny] = "ny home"
	p.add("ny home", ny, el("text", "Where are you going?", 540, 600), el("text", "Saved locations", 540, 800))
	p.next["ny home|tap|Where are you going?"] = "ny search"
	p.addKB("ny search", ny, el("input", "Pick up location", 540, 200, "editable"), el("input", "Where to?", 540, 300, "editable", "focused"))
	p.next["ny search|type|Kukatpally"] = "ny suggestions"
	p.addKB("ny suggestions", ny, el("input", "Pick up location", 540, 200, "editable"), el("input", "Kukatpally", 540, 300, "editable", "focused"),
		el("text", "Kukatpally Housing Board Colony, Kukatpally", 540, 500), el("text", "Kukatpally Metro Station", 540, 620))
	p.next["ny suggestions|tap|Kukatpally Housing Board Colony, Kukatpally"] = "ny fares"
	p.add("ny fares", ny,
		el("text", "Auto", 250, 1500), el("text", "₹118", 900, 1500),
		el("text", "Hatchback", 250, 1650), el("text", "₹231", 900, 1650),
		el("button", "Book Now", 540, 2250))
	p.next["ny fares|tap|Auto"] = "ny fares"
	p.next["ny fares|tap|Book Now"] = "ny finding"
	p.add("ny finding", ny, el("text", "Looking for drivers near you", 540, 900), el("button", "Cancel Search", 540, 2200))
	p.afterObserve["ny finding"] = "ny driver"
	p.add("ny driver", ny, el("text", "Driver is on the way", 540, 300), el("text", "OTP 2468", 300, 600), el("text", "AP 29 TA 5521", 400, 980))
	e := testEngine(t, p)
	a := e.Lib.App("Namma Yatri")
	if a == nil || len(a.Screens) != 0 {
		t.Fatalf("Namma Yatri's flow: %+v", a)
	}
	vars := map[string]string{"drop": "Kukatpally"}
	fs, err := e.fares(context.Background(), a, vars)
	if err != nil || len(fs) != 2 {
		t.Fatalf("fares %v %v\ncalls: %v", fs, err, p.calls)
	}
	if err := e.book(context.Background(), fs[0], vars, 200); err != nil {
		t.Fatalf("book: %v\ncalls: %v", err, p.calls)
	}
	if d, err := e.awaitDriver(context.Background(), fs[0], vars, cabWait); err != nil || d.OTP != "2468" {
		t.Fatalf("driver %+v %v\ncalls: %v", d, err, p.calls)
	}
}

// TestInDriveOffersAreThePersons: inDrive's fields sit on its home screen,
// and after the request drivers send offers. Accepting one is a choice of
// price and driver, so Guide hands the phone over there.
func TestInDriveOffersAreThePersons(t *testing.T) {
	const indrive = "sinet.startup.inDriver"
	p := newFakePhone(t)
	p.apps[indrive] = "indrive home"
	p.add("indrive home", indrive,
		el("text", "Moto ₹80", 250, 400), el("text", "Ride ₹180", 550, 400),
		el("input", "Moosapet, Hyderabad", 540, 700), el("input", "To", 540, 820))
	p.next["indrive home|type|Hitech City"] = "indrive suggestions"
	p.addKB("indrive suggestions", indrive, el("input", "Hitech City", 540, 300, "editable", "focused"),
		el("text", "HITEC City, Madhapur, Hyderabad", 540, 500))
	p.next["indrive suggestions|tap|HITEC City, Madhapur, Hyderabad"] = "indrive fares"
	p.add("indrive fares", indrive,
		el("text", "Moto ₹80", 250, 400), el("text", "Ride ₹180", 550, 400),
		el("input", "₹180 Recommended fare", 540, 1600), el("button", "Find a driver", 540, 2250))
	p.next["indrive fares|tap|Ride ₹180"] = "indrive fares"
	p.next["indrive fares|tap|Find a driver"] = "indrive waiting"
	p.add("indrive waiting", indrive, el("text", "Waiting for drivers' offers", 540, 900), el("button", "Cancel request", 540, 2200))
	p.afterObserve["indrive waiting"] = "indrive offers"
	p.add("indrive offers", indrive, el("text", "Ravi · Swift Dzire", 400, 600), el("text", "₹200", 900, 600), el("button", "Accept", 700, 700), el("button", "Decline", 300, 700))
	p.onHandoff = "indrive driver"
	p.add("indrive driver", indrive, el("text", "Driver is on the way", 540, 300), el("text", "TS 07 FX 9090", 400, 980))
	e := testEngine(t, p)
	a := e.Lib.App("inDrive")
	vars := map[string]string{"drop": "Hitech City"}
	fs, err := e.fares(context.Background(), a, vars)
	if err != nil || len(fs) != 2 {
		t.Fatalf("fares %v %v\ncalls: %v", fs, err, p.calls)
	}
	ride := fs[1]
	if ride.Kind != "cab" || ride.Rupee != 180 {
		t.Fatalf("ride %+v", ride)
	}
	if err := e.book(context.Background(), ride, vars, 200); err != nil {
		t.Fatalf("book: %v\ncalls: %v", err, p.calls)
	}
	e.awaitDriver(context.Background(), ride, vars, cabWait)
	if p.did(`tap indrive offers "Accept"`) || len(p.handoffs) == 0 || !p.did("observe indrive offers") {
		t.Errorf("handoffs %v; calls %v", p.handoffs, p.calls)
	}
}

// A sign-in screen asks for an OTP too: it is not a driver's.
func TestSignInOTPIsNotADriver(t *testing.T) {
	lib, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	a := lib.App("Namma Yatri")
	s := &Screen{AppID: a.Package, Width: 1080, Height: 2400, Elements: []Element{
		{Role: "text", Label: "Enter the OTP sent to your number", Y: 400},
		{Role: "input", Label: "OTP", Y: 600},
		{Role: "button", Label: "Verify OTP", Y: 2200},
	}}
	if d := a.Identify(s); d == nil || !d.IsA("signin") {
		t.Errorf("identified as %+v", d)
	}
}

func TestPlaceCovers(t *testing.T) {
	for _, c := range []struct {
		place, label string
		want         bool
	}{
		{"Mind Space", "Building 3A And 3B Raheja Mindspace Huda Techno Enclave", true},
		{"Mindspace", "Raheja Mind Space, Madhapur", true},
		{"Ameerpet", "Ameerpet Metro Station", true},
		{"Ameerpet", "Amberpet, Hyderabad", false},
		{"Mind Space", "Kacheguda Railway Station", false},
		{"Mind Space", "Home", false},
	} {
		if got := placeCovers(c.place, c.label); got != c.want {
			t.Errorf("placeCovers(%q, %q) = %v", c.place, c.label, got)
		}
	}
}

// A run with DumpDir set leaves its trace there: each screen and each
// action with the phone's answer.
func TestRunLeavesATrace(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	p.answers = []string{"Rapido Auto ₹95 · 3 min"}
	e := testEngine(t, p)
	e.DumpDir = t.TempDir()
	e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	files, _ := filepath.Glob(filepath.Join(e.DumpDir, "*-trace.txt"))
	if len(files) != 1 {
		t.Fatalf("traces: %v", files)
	}
	b, _ := os.ReadFile(files[0])
	for _, want := range []string{`task "Book an auto to Ameerpet"`, "Rapido: screen", `phone_type`, `"Ameerpet"`, "end: done=true"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("trace lacks %q:\n%s", want, b)
		}
	}
}

func TestElsewhere(t *testing.T) {
	if ownScreenRule != policy.RulePinkyApps {
		t.Fatalf("ownScreenRule %q, policy says %q", ownScreenRule, policy.RulePinkyApps)
	}
	ola := &App{Name: "Ola", Package: "com.olacabs.customer"}
	hidden := func(rule string) *Screen {
		return &Screen{App: "blocked app", Message: `The foreground app is blocked by the rule "` + rule + `"; Guide hides its screen.`}
	}
	for _, c := range []struct {
		s    *Screen
		want bool
	}{
		{hidden(policy.RulePinkyApps), true},
		{hidden("Finance apps"), false},
		{&Screen{App: "Launcher", AppID: "com.google.android.apps.nexuslauncher"}, true},
		{&Screen{App: "Ola", AppID: "com.olacabs.customer"}, false},
		{&Screen{App: "Google Play services", AppID: "com.google.android.gms"}, false},
		{&Screen{}, false},
	} {
		if got := elsewhere(ola, c.s); got != c.want {
			t.Errorf("elsewhere(%+v) = %v", c.s, got)
		}
	}
}

// The person may send the screens while the phone is handed over: the
// trace is on disk by then.
func TestHandoffSavesTheTrace(t *testing.T) {
	p := newFakePhone(t)
	e := testEngine(t, p)
	e.DumpDir = t.TempDir()
	e.startTrace("Book a cab to Mindspace")
	saved := ""
	p.handedOver = func() {
		files, _ := filepath.Glob(filepath.Join(e.DumpDir, "*-trace.txt"))
		if len(files) == 1 {
			b, _ := os.ReadFile(files[0])
			saved = string(b)
		}
	}
	if _, err := e.Handoff(context.Background(), "a screen the flow does not know"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saved, `task "Book a cab to Mindspace"`) || !strings.Contains(saved, "hand over: a screen the flow does not know") {
		t.Fatalf("trace at the handoff: %q", saved)
	}
}

// TestUberFieldThatSaysThePlaceIsNotTypedAgain: after the suggestion is
// tapped, Uber shows the drop in its field, still focused, before the fares
// come. Typing the place again would start the search over.
func TestUberFieldThatSaysThePlaceIsNotTypedAgain(t *testing.T) {
	const uber = "com.ubercab"
	p := newFakePhone(t)
	p.apps[uber] = "uber home"
	p.add("uber home", uber, el("button", "Where to?", 540, 500))
	p.next["uber home|tap|Where to?"] = "uber search"
	p.addKB("uber search", uber, el("input", "Current location", 540, 200, "editable"), el("input", "", 540, 300, "editable", "focused"))
	p.next["uber search|type|KPHB Colony"] = "uber suggestions"
	p.addKB("uber suggestions", uber, el("input", "Current location", 540, 200, "editable"), el("input", "KPHB Colony", 540, 300, "editable", "focused"),
		el("text", "KPHB Colony, Bhagya Nagar Colony, Kukatpally, Hyderabad, Telangana", 540, 500))
	p.next["uber suggestions|tap|KPHB Colony, Bhagya Nagar Colony, Kukatpally, Hyderabad, Telangana"] = "uber set"
	p.add("uber set", uber, el("input", "Current location", 540, 200, "editable"), el("input", "KPHB Colony", 540, 300, "editable", "focused"))
	p.afterObserve["uber set"] = "uber set again"
	p.add("uber set again", uber, el("input", "Current location", 540, 200, "editable"), el("input", "KPHB Colony", 540, 300, "editable", "focused"))
	p.afterObserve["uber set again"] = "uber fares"
	p.add("uber fares", uber,
		el("text", "Choose a ride", 540, 1300),
		el("text", "Uber Go", 250, 1500), el("text", "₹212", 900, 1500),
		el("text", "Moto", 250, 1650), el("text", "₹84", 900, 1650),
		el("button", "Choose Uber Go", 540, 2250))
	e := testEngine(t, p)
	fs, err := e.fares(context.Background(), e.Lib.App("Uber"), map[string]string{"drop": "KPHB Colony"})
	if err != nil || len(fs) != 2 {
		t.Fatalf("fares %v %v\ncalls: %v", fs, err, p.calls)
	}
	for _, c := range p.calls {
		if strings.HasPrefix(c, "type uber set") {
			t.Errorf("typed the place again: %v", p.calls)
		}
	}
}

// TestRapidoDropFieldIsTyped: Rapido's drop field is a view that names
// itself an input field; it is typed into, not tapped over and over.
func TestRapidoDropFieldIsTyped(t *testing.T) {
	const rapido = "com.rapido.passenger"
	p := newFakePhone(t)
	p.apps[rapido] = "rapido home"
	p.add("rapido home", rapido, el("button", "Where do you want to go?", 540, 500), el("text", "Bike", 300, 900))
	p.next["rapido home|tap|Where do you want to go?"] = "rapido drop"
	p.add("rapido drop", rapido, el("input", "Current location", 540, 200),
		el("input", "Enter Drop location Input Field. Enter at least 4 characters", 540, 300))
	p.next["rapido drop|type|KPHB Phase 2 Colony"] = "rapido suggestions"
	p.addKB("rapido suggestions", rapido, el("input", "Current location", 540, 200),
		el("input", "KPHB Phase 2 Colony", 540, 300, "focused"),
		el("text", "KPHB Colony Phase 2, Kukatpally, Hyderabad", 540, 500))
	p.next["rapido suggestions|tap|KPHB Colony Phase 2, Kukatpally, Hyderabad"] = "rapido fares"
	p.add("rapido fares", rapido,
		el("text", "Bike", 250, 1500), el("text", "₹64", 900, 1500),
		el("text", "Auto", 250, 1650), el("text", "₹121", 900, 1650),
		el("button", "Book Bike", 540, 2250))
	e := testEngine(t, p)
	fs, err := e.fares(context.Background(), e.Lib.App("Rapido"), map[string]string{"drop": "KPHB Phase 2 Colony"})
	if err != nil || len(fs) == 0 {
		t.Fatalf("fares %v %v\ncalls: %v", fs, err, p.calls)
	}
	if !p.did(`type rapido drop "KPHB Phase 2 Colony"`) {
		t.Errorf("calls: %v", p.calls)
	}
}
