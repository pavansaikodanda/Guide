package flow

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pavansaikodanda/Guide/internal/screen"
)

const rapido, ola, blinkit = "com.rapido.passenger", "com.olacabs.customer", "com.grofers.customerapp"

func init() {
	// The flows' waits, shortened for the tests.
	reachFares, reachBooking = 5*time.Second, 5*time.Second
	driverWait, cabWait, pollWait = 2*time.Second, 2*time.Second, time.Second
}

// rapidoTrip is Rapido from a rating popup to a driver: home, the drop
// search, its suggestions, the fare list, looking for a captain, and the
// captain on the way.
func rapidoTrip(p *fakePhone) {
	p.apps[rapido] = "rapido rate"
	p.add("rapido rate", rapido, el("text", "How was your ride with Ravi?", 540, 900), el("button", "Skip", 540, 1800))
	p.next["rapido rate|tap|Skip"] = "rapido home"
	p.add("rapido home", rapido, el("text", "Where are you going?", 540, 400, "id=where_to"), el("text", "Bike", 300, 900), el("text", "Auto", 700, 900))
	p.next["rapido home|tap|Where are you going?"] = "rapido drop"
	p.addKB("rapido drop", rapido, el("input", "Current location", 540, 200, "editable"), el("input", "Enter drop location", 540, 300, "editable", "focused", "id=et_drop"))
	p.next["rapido drop|type|Ameerpet"] = "rapido suggestions"
	p.addKB("rapido suggestions", rapido, el("input", "Current location", 540, 200, "editable"), el("input", "Ameerpet", 540, 300, "editable", "focused", "id=et_drop"),
		el("text", "Ameerpet Metro Station, Ameerpet, Hyderabad", 540, 500), el("text", "Ameerpet, Hyderabad, Telangana", 540, 620), el("text", "Begumpet, Hyderabad", 540, 740))
	p.next["rapido suggestions|tap|Ameerpet Metro Station, Ameerpet, Hyderabad"] = "rapido fares"
	fares := []screen.Element{
		el("text", "Bike", 250, 1500), el("text", "4 mins", 500, 1500), el("text", "₹62", 900, 1500),
		el("text", "Auto", 250, 1650), el("text", "3 mins", 500, 1650), el("text", "₹95", 900, 1650),
		el("text", "Cab Economy", 250, 1800), el("text", "₹180", 900, 1800),
	}
	p.add("rapido fares", rapido, append(fares, el("button", "Book Bike", 540, 2250))...)
	p.next["rapido fares|tap|Auto"] = "rapido fares auto"
	p.add("rapido fares auto", rapido, append(fares, el("button", "Book Auto", 540, 2250))...)
	p.next["rapido fares auto|tap|Book Auto"] = "rapido search"
	p.add("rapido search", rapido, el("text", "Looking for captains near you", 540, 900), el("button", "Cancel Ride", 540, 2200))
	p.afterObserve["rapido search"] = "rapido assigned"
	p.add("rapido assigned", rapido, el("text", "Captain is on the way", 540, 300), el("text", "3 min away", 540, 400),
		el("text", "OTP", 300, 600), el("text", "4821", 500, 600),
		el("text", "Ramesh Kumar", 400, 900), el("text", "TS 09 EA 1234", 400, 980), el("text", "₹95", 900, 900),
		el("button", "Cancel Ride", 540, 2200))
}

func TestRideCompareBookAndReadBack(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p) // Uber and Ola are not on this phone
	p.answers = []string{"Rapido Auto ₹95 · 3 min"}
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if !out.Done {
		t.Fatalf("not done: %s\ncalls: %v", out.Summary, p.calls)
	}
	for _, want := range []string{"Rapido", "Auto", "OTP 4 8 2 1", "TS 09 EA 1234", "Ramesh Kumar", "₹95"} {
		if !strings.Contains(out.Summary, want) {
			t.Errorf("summary %q lacks %q", out.Summary, want)
		}
	}
	// Only autos were asked for: one ride, a yes or no on it, through
	// rides so that the yes books it.
	if rides, _ := p.asked[0]["rides"].([]map[string]any); len(rides) != 1 || rides[0]["ride"] != "Auto" || rides[0]["fare"] != 95 {
		t.Errorf("ride card: %v", p.asked[0])
	}
	for _, c := range []string{`tap rapido rate "Skip"`, `type rapido drop "Ameerpet"`, `tap rapido fares "Auto"`, `tap rapido fares auto "Book Auto"`} {
		if !p.did(c) {
			t.Errorf("missing step %s; calls: %v", c, p.calls)
		}
	}
	if len(p.handoffs) != 0 {
		t.Errorf("handed over: %v", p.handoffs)
	}
}

// TestRideUnknownScreenLeavesTheAppOut: while Guide reads the fares, a
// screen no flow knows leaves that app out, with a word on why, and the
// phone is never handed over: the person only says where to and picks.
func TestRideUnknownScreenLeavesTheAppOut(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	p.next["rapido suggestions|tap|Ameerpet Metro Station, Ameerpet, Hyderabad"] = "rapido new"
	p.add("rapido new", rapido, el("text", "Introducing Rapido Parcel", 540, 800), el("text", "Send anything across town", 540, 900))
	e := testEngine(t, p)
	out := e.Run(context.Background(), "అమీర్‌పేట్‌కి ఆటో బుక్ చెయ్యి", nil)
	if len(p.handoffs) != 0 {
		t.Fatalf("handed over: %q", p.handoffs)
	}
	if out.Done || !strings.Contains(out.Summary, "Rapido") || !strings.Contains(out.Summary, "వదిలేశాను") {
		t.Fatalf("summary: %q", out.Summary)
	}
	for _, c := range p.calls {
		if strings.HasPrefix(c, "tap rapido new") {
			t.Errorf("guessed on an unknown screen: %s", c)
		}
	}
}

func TestRideSignInSkipsTheApp(t *testing.T) {
	p := newFakePhone(t)
	p.apps[rapido] = "rapido login"
	p.add("rapido login", rapido, el("text", "Enter your mobile number", 540, 600), el("input", "+91", 540, 700, "editable"), el("button", "Get OTP", 540, 1200))
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book a bike to Ameerpet", nil)
	if out.Done || !strings.Contains(out.Summary, "Rapido") {
		t.Fatalf("summary: %q", out.Summary)
	}
	for _, c := range p.calls {
		if strings.HasPrefix(c, "tap") || strings.HasPrefix(c, "type") {
			t.Fatalf("acted on a sign-in screen: %s", c)
		}
	}
}

func TestRideNoDriverBooksAnotherAppWithOneYes(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	// No captain in Rapido, however often it retries.
	p.afterObserve["rapido search"] = "rapido none"
	p.keep["rapido search"] = true
	p.add("rapido none", rapido, el("text", "No captains found nearby", 540, 900), el("button", "Try again", 540, 1500))
	p.next["rapido none|tap|Try again"] = "rapido search"
	// Ola opens on its fare list, as an app that remembered the drop.
	p.apps[ola] = "ola fares"
	olaFares := []screen.Element{el("text", "Auto", 250, 1500), el("text", "₹99", 900, 1500), el("text", "Mini", 250, 1650), el("text", "₹210", 900, 1650)}
	p.add("ola fares", ola, append(olaFares, el("button", "Book Mini", 540, 2250))...)
	p.next["ola fares|tap|Auto"] = "ola fares auto"
	p.add("ola fares auto", ola, append(olaFares, el("button", "Book Auto", 540, 2250))...)
	p.next["ola fares auto|tap|Book Auto"] = "ola search"
	p.add("ola search", ola, el("text", "Looking for an auto near you", 540, 900))
	p.afterObserve["ola search"] = "ola assigned"
	p.add("ola assigned", ola, el("text", "Your ride is confirmed", 540, 300), el("text", "OTP", 300, 600), el("text", "7310", 500, 600),
		el("text", "Suresh Reddy", 400, 900), el("text", "TS 10 UB 4455", 400, 980))
	p.answers = []string{"Best price · Rapido Auto ₹95 · 3 min", "yes"}
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if !out.Done || !strings.Contains(out.Summary, "Ola") || !strings.Contains(out.Summary, "7 3 1 0") {
		t.Fatalf("summary: %q\ncalls: %v", out.Summary, p.calls)
	}
	plan, _ := p.asked[1]["ride_plan"].(map[string]any)
	if plan == nil || plan["max_fare"] != 142 {
		t.Fatalf("ride plan: %v", p.asked[1])
	}
	if apps, _ := plan["apps"].([]string); strings.Join(apps, ",") != "Rapido,Ola" {
		t.Errorf("ride plan apps: %v", plan["apps"])
	}
}

func TestCancelGoesThroughTheReason(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	p.apps[rapido] = "rapido assigned"
	p.next["rapido assigned|tap|Cancel Ride"] = "rapido reason"
	p.add("rapido reason", rapido, el("text", "Why do you want to cancel?", 540, 400), el("text", "Booked by mistake", 540, 700),
		el("text", "Driver asked me to cancel", 540, 800), el("button", "Cancel Ride", 540, 2200))
	p.next["rapido reason|tap|Booked by mistake"] = "rapido reason picked"
	p.screens["rapido reason picked"] = p.screens["rapido reason"]
	p.next["rapido reason picked|tap|Cancel Ride"] = "rapido home"
	e := testEngine(t, p)
	f := Fare{App: "Rapido", Kind: "auto", Label: "Auto", Rupee: 95}
	if err := e.cancel(context.Background(), f, map[string]string{"drop": "Ameerpet"}); err != nil {
		t.Fatalf("cancel: %v\ncalls: %v", err, p.calls)
	}
	if p.state != "rapido home" {
		t.Fatalf("ended on %s; calls: %v", p.state, p.calls)
	}
}

func TestFareChangeAsksAgain(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	p.next["rapido fares auto|tap|Book Auto"] = "rapido surge"
	p.add("rapido surge", rapido, el("text", "Fare has changed", 540, 800), el("text", "New fare ₹130", 540, 900),
		el("button", "Accept", 700, 1500), el("button", "Go back", 300, 1500))
	p.answers = []string{"Rapido Auto ₹95 · 3 min", "no"}
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if out.Done || len(p.asked) != 2 || !strings.Contains(p.asked[1]["summary"].(string), "130") {
		t.Fatalf("summary %q, asked %v", out.Summary, p.asked)
	}
	if p.did(`tap rapido surge "Accept"`) {
		t.Fatal("accepted a new fare the person said no to")
	}
}

func TestOfflineStops(t *testing.T) {
	p := newFakePhone(t)
	p.apps[rapido] = "rapido offline"
	p.add("rapido offline", rapido, el("text", "No internet connection", 540, 800), el("button", "Retry", 540, 1200))
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book a bike to Ameerpet", nil)
	if out.Done || out.Summary != e.Lang.say(sayOffline) {
		t.Fatalf("summary: %q", out.Summary)
	}
}

func TestShopPutsThePickInTheCart(t *testing.T) {
	p := newFakePhone(t)
	p.apps[blinkit] = "blinkit home"
	p.add("blinkit home", blinkit, el("text", "Search \"milk\"", 540, 250, "id=search_bar"), el("text", "Delivery in 8 minutes", 540, 120))
	p.next["blinkit home|tap|Search \"milk\""] = "blinkit search"
	p.addKB("blinkit search", blinkit, el("input", "Search for atta, dal and more", 540, 250, "editable", "focused"))
	p.next["blinkit search|type|milk"] = "blinkit results"
	results := []screen.Element{
		el("input", "milk", 540, 250),
		el("text", "8 MINS", 300, 700), el("text", "Amul Taaza Toned Fresh Milk", 300, 800), el("text", "500 ml", 300, 870), el("text", "₹27", 250, 950), el("button", "ADD", 420, 950),
		el("text", "8 MINS", 800, 700), el("text", "Heritage Daily Health Toned Milk", 800, 800), el("text", "450 ml", 800, 870), el("text", "₹25", 750, 950), el("button", "ADD", 920, 950),
	}
	p.add("blinkit results", blinkit, results...)
	p.next["blinkit results|tap|ADD"] = "blinkit added"
	p.add("blinkit added", blinkit, append(results, el("button", "View cart", 540, 2250))...)
	p.next["blinkit added|tap|View cart"] = "blinkit cart"
	p.add("blinkit cart", blinkit, el("text", "Bill details", 540, 900), el("button", "Proceed to pay", 540, 2250))
	p.answers = []string{"Amul Taaza Toned Fresh Milk ₹27"}
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Blinkit lo paalu teppinchu", nil)
	if !out.Done || !strings.Contains(out.Summary, "Amul Taaza") {
		t.Fatalf("summary: %q\ncalls: %v", out.Summary, p.calls)
	}
	opts, _ := p.asked[0]["options"].([]string)
	if len(opts) != 2 || opts[1] != "Heritage Daily Health Toned Milk ₹25" {
		t.Errorf("products: %q", opts)
	}
	if p.did(`tap blinkit cart "Proceed to pay"`) {
		t.Fatal("went on to pay")
	}
	if p.state != "blinkit cart" {
		t.Errorf("ended on %s", p.state)
	}
}

func TestParseIntent(t *testing.T) {
	saved := SavedFromNotes([]string{"Home: KPHB Colony", "Hospital is Apollo Hospital, Jubilee Hills", "son's house = Madhapur"})
	for _, c := range []struct {
		say  string
		want Intent
	}{
		{"KPHB nunchi Ameerpet ki auto book cheyyi", Intent{Kind: "ride", Vehicle: "auto", From: "KPHB Colony", To: "Ameerpet", Lang: Telugu}},
		{"కేపీహెచ్‌బీ నుంచి అమీర్‌పేట్‌కి ఆటో బుక్ చెయ్యి", Intent{Kind: "ride", Vehicle: "auto", From: "KPHB Colony", To: "Ameerpet", Lang: Telugu}},
		{"Book a cab to HITEC City", Intent{Kind: "ride", Vehicle: "cab", To: "HITEC City", Lang: English}},
		{"hospital ki bike", Intent{Kind: "ride", Vehicle: "bike", To: "Apollo Hospital, Jubilee Hills", Lang: Telugu}},
		{"అబ్బాయి ఇంటికి ఆటో", Intent{Kind: "ride", Vehicle: "auto", To: "Madhapur", Lang: Telugu}},
		{"from Secunderabad station to home by Uber", Intent{Kind: "ride", From: "Secunderabad Railway Station", To: "KPHB Colony", Apps: []string{"Uber"}, Lang: English}},
		{"airport ki cab kavali Ola lo", Intent{Kind: "ride", Vehicle: "cab", To: "Rajiv Gandhi International Airport", Apps: []string{"Ola"}, Lang: Telugu}},
		{"Blinkit lo paalu teppinchu", Intent{Kind: "shop", Item: "milk", Apps: []string{"Blinkit"}, Lang: Telugu}},
		{"hello", Intent{Lang: English}},
	} {
		got := ParseIntent(c.say, saved)
		if got.Kind != c.want.Kind || got.Vehicle != c.want.Vehicle || got.From != c.want.From || got.To != c.want.To ||
			got.Item != c.want.Item || got.Lang != c.want.Lang || strings.Join(got.Apps, ",") != strings.Join(c.want.Apps, ",") {
			t.Errorf("%q:\n got %+v\nwant %+v", c.say, got, c.want)
		}
	}
}

func TestLatinAndKey(t *testing.T) {
	for in, want := range map[string]string{"కేపీహెచ్‌బీ": "KPHB", "అమీర్‌పేట్": "ameerpet"} {
		if got := Latin(in); !strings.EqualFold(got, want) {
			t.Errorf("Latin(%q) = %q, want %q", in, got, want)
		}
	}
	if Key("Ameerpet") != Key("amirpet") || Key("Kukatpally") != Key("kookatpalli") {
		t.Errorf("keys differ: %q %q / %q %q", Key("Ameerpet"), Key("amirpet"), Key("Kukatpally"), Key("kookatpalli"))
	}
}

func TestParseReadsTheToolsText(t *testing.T) {
	s := screen.Screen{Width: 1080, Height: 2400, App: screen.App{Name: "Rapido", ID: rapido}, Orientation: "portrait", Keyboard: true}
	for i, e := range []screen.Element{el("button", "Book Auto", 540, 2250, "id=btn_book"), el("input", "Enter drop location", 540, 300, "editable", "focused")} {
		e.Ref = i + 1
		s.Elements = append(s.Elements, e)
	}
	got := Parse("settled · Pixel 8 · decision: allow\nnote: \"Rapido Auto ₹95\"\n" + s.WithIDs().Render())
	if got.Status != "settled" || got.Decision != "allow" || got.Note != "Rapido Auto ₹95" || got.AppID != rapido || !got.Keyboard {
		t.Fatalf("header: %+v", got)
	}
	if len(got.Elements) != 2 || got.Elements[0].ID != "btn_book" || got.Elements[0].Role != "button" || got.Elements[0].Y != 2250 ||
		!got.Elements[1].Has("editable") {
		t.Fatalf("elements: %+v", got.Elements)
	}
	if el, ok := Find(got, Target{Text: []string{"Book"}, Role: "button", Area: "lower"}); !ok || el.Ref != 1 {
		t.Fatalf("find: %+v %v", el, ok)
	}
	if _, ok := Find(got, Target{Text: []string{"Book"}, Area: "top"}); ok {
		t.Fatal("found the Book button at the top")
	}
}

func TestReadDriverAndFares(t *testing.T) {
	d := ReadDriver(&Screen{Elements: []Element{{Label: "Your OTP is 5512", Y: 300}, {Label: "AP 28 DX 9087", Y: 600}, {Label: "Venkat Rao", Y: 660}, {Label: "Arriving in 6 mins", Y: 200}}})
	if d.OTP != "5512" || d.Plate != "AP 28 DX 9087" || d.Name != "Venkat Rao" || d.Min != 6 {
		t.Fatalf("driver: %+v", d)
	}
	lib, _ := Builtin()
	a := lib.App("Uber")
	fs := ReadFares(a, &Screen{Elements: []Element{{Label: "Uber Go", Y: 1500}, {Label: "₹243.50", Y: 1510}, {Label: "Auto", Y: 1650}, {Label: "₹118", Y: 1655}, {Label: "Moto", Y: 1800}, {Label: "₹71", Y: 1800}}})
	got := Cheapest(fs)
	if len(got) != 3 || got[0].Kind != "bike" || got[0].Rupee != 71 || got[2].Kind != "cab" {
		t.Fatalf("fares: %+v", got)
	}
}

// A known place with more words is a part of it, typed as the person said
// it: "KPHB phase 2 colony" is not KPHB Colony.
func TestResolveKeepsWhatThePersonAdded(t *testing.T) {
	for words, want := range map[string]string{
		"KPHB":                "KPHB Colony",
		"kphb colony":         "KPHB Colony",
		"కేపీహెచ్‌బీ":         "KPHB Colony",
		"KPHB phase 2 colony": "KPHB Phase 2 Colony",
		"Ameerpet":            "Ameerpet",
	} {
		if got := Resolve(words, nil); got != want {
			t.Errorf("%q: %q, want %q", words, got, want)
		}
	}
	in := ParseIntent("Book a Bike ride to KPHB phase 2 colony", nil)
	if in.To != "KPHB Phase 2 Colony" || in.Vehicle != "bike" {
		t.Errorf("intent %+v", in)
	}
}
