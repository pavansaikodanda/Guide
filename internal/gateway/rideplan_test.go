package gateway

import (
	"testing"

	"github.com/pavansaikodanda/Guide/internal/policy"
	"github.com/pavansaikodanda/Guide/internal/screen"
)

// rideStep runs a tap on label in app through the default policy and the
// plan, as the pipeline does: the verdict, then whether the plan lets it
// through.
func rideStep(t *testing.T, g *Gateway, l *lease, app screen.App, label string, others ...string) (policy.Verdict, bool) {
	t.Helper()
	target := screen.Element{Role: screen.RoleButton, Label: label, Bounds: screen.Rect{W: 200, H: 80}}
	cur := &screen.Screen{App: app, Elements: []screen.Element{target}}
	for _, o := range others {
		cur.Elements = append(cur.Elements, screen.Element{Label: o})
	}
	p := &prep{target: &target, input: policy.Input{Op: policy.OpTap, App: app, Target: &target, Screen: cur}}
	v := g.policy.Evaluate(p.input)
	if v.Decision != policy.Ask {
		return v, false
	}
	return v, g.planCovers(l, v, p, cur)
}

func TestRidePlan(t *testing.T) {
	rapido := screen.App{Name: "Rapido", ID: "com.rapido.passenger"}
	uber := screen.App{Name: "Uber", ID: "com.ubercab"}
	ola := screen.App{Name: "Ola", ID: "com.olacabs.customer"}
	g := &Gateway{policy: policy.Default()}
	l := &lease{}

	if _, ok := rideStep(t, g, l, rapido, "Book Bike ₹45"); ok {
		t.Fatal("no plan: a booking went through")
	}
	plan, msg := RidePlan{Apps: []string{"Rapido", " Uber ", "rapido"}, MaxFare: 100, MaxBookings: 2}.clean()
	if msg != "" || len(plan.Apps) != 2 {
		t.Fatalf("clean: %v %q", plan.Apps, msg)
	}
	if got, want := plan.title(), "Book up to 2 rides in Rapido and Uber, ₹100 or less each, and cancel the extras while cancelling is free?"; got != want {
		t.Errorf("title %q, want %q", got, want)
	}
	l.ride = &plan

	for _, c := range []struct {
		name   string
		app    screen.App
		label  string
		others []string
		want   bool
	}{
		{"over the cap", rapido, "Book Auto ₹120", nil, false},
		{"no fare on the screen", uber, "Request Uber Go", nil, false},
		{"not in the plan", ola, "Book Mini ₹90", nil, false},
		{"paying", rapido, "Pay ₹45", nil, false},
		{"first booking", rapido, "Book Bike ₹45", nil, true},
		{"confirming the pickup rides on it", rapido, "Confirm pickup", nil, true},
		{"second booking", uber, "Confirm Moto ₹52", nil, true},
		{"a third is over max_bookings", uber, "Confirm Go ₹90", nil, false},
		{"free cancel", rapido, "Cancel ride", []string{"Captain is on the way"}, true},
		{"cancel with a fee", uber, "Yes, cancel", []string{"A cancellation fee of ₹25 applies"}, false},
		{"cancel with a fee in Telugu", uber, "రద్దు చేయండి", []string{"రద్దు రుసుము వర్తిస్తుంది"}, false},
	} {
		v, ok := rideStep(t, g, l, c.app, c.label, c.others...)
		if ok != c.want {
			t.Errorf("%s: plan let it through %v, want %v (%+v)", c.name, ok, c.want, v)
		}
	}
}

func TestRidePlanClean(t *testing.T) {
	for _, r := range []RidePlan{
		{MaxFare: 100, MaxBookings: 1},
		{Apps: []string{"Uber"}, MaxFare: 0, MaxBookings: 1},
		{Apps: []string{"Uber"}, MaxFare: 100, MaxBookings: 7},
	} {
		if _, msg := r.clean(); msg == "" {
			t.Errorf("%+v passed", r)
		}
	}
	one, _ := RidePlan{Apps: []string{"Rapido", "Uber", "Ola"}, MaxFare: 80, MaxBookings: 1}.clean()
	if got, want := one.title(), "Book one ride in Rapido, Uber or Ola for ₹80 or less?"; got != want {
		t.Errorf("title %q, want %q", got, want)
	}
}

func TestOptions(t *testing.T) {
	if _, msg := cleanOptions([]string{"Rapido Bike ₹45"}); msg == "" {
		t.Error("one option passed")
	}
	opts, msg := cleanOptions([]string{"Rapido Bike ₹45, 3 min", "Uber Moto  ₹52, 4 min", "rapido bike ₹45, 3 min"})
	if msg != "" || len(opts) != 2 {
		t.Fatalf("%v %q", opts, msg)
	}
	if got := pickOption(opts, "uber moto ₹52, 4 min"); got != opts[1] {
		t.Errorf("pick %q", got)
	}
	if got := pickOption(opts, "yes"); got != "" {
		t.Errorf("pick %q", got)
	}
}

// TestRidePlanRebookCap walks the plan an elder allows when no driver
// comes: book on two apps, cancel the one still searching for free, then
// rebook twice after drivers cancel; the next rebooking, and a cancel that
// shows a fee, go back to the person.
func TestRidePlanRebookCap(t *testing.T) {
	rapido := screen.App{Name: "Rapido", ID: "com.rapido.passenger"}
	uber := screen.App{Name: "Uber", ID: "com.ubercab"}
	g := &Gateway{policy: policy.Default()}
	plan, _ := RidePlan{Apps: []string{"Rapido", "Uber"}, MaxFare: 80, MaxBookings: 4}.clean()
	l := &lease{ride: &plan}
	for _, c := range []struct {
		name   string
		app    screen.App
		label  string
		others []string
		want   bool
	}{
		{"book Rapido", rapido, "Book Bike ₹45", nil, true},
		{"book Uber too", uber, "Confirm Moto ₹52", nil, true},
		{"Rapido's driver accepted: cancel Uber, still searching", uber, "Cancel ride", []string{"Looking for nearby drivers"}, true},
		{"rebook 1 after the driver cancelled", rapido, "Book Bike ₹48", nil, true},
		{"rebook 2", rapido, "Book Bike ₹50", nil, true},
		{"rebook 3 is over the cap", rapido, "Book Bike ₹50", nil, false},
		{"cancelling an accepted ride with a fee", rapido, "Yes, cancel", []string{"Cancellation fee ₹20"}, false},
	} {
		if _, ok := rideStep(t, g, l, c.app, c.label, c.others...); ok != c.want {
			t.Errorf("%s: plan let it through %v, want %v", c.name, ok, c.want)
		}
	}
	if plan.booked != 4 {
		t.Errorf("counted %d bookings, want 4", plan.booked)
	}
}

// A picked ride (rides) lets that one booking through, checked against
// that ride's own fare on a screen that shows several.
func TestPickedRide(t *testing.T) {
	ola := screen.App{Name: "Ola", ID: "com.olacabs.customer"}
	g := &Gateway{policy: policy.Default()}
	rides, msg := cleanRides([]RideOption{{App: "Ola", Ride: "Mini", Fare: 246}, {App: "Ola", Ride: "Auto", Fare: 148, Min: 3}})
	if msg != "" || rides[0].label() != "Ola Mini ₹246" || rides[1].label() != "Ola Auto ₹148 · 3 min" {
		t.Fatalf("rides %+v %q", rides, msg)
	}
	one := rides[0].plan()
	if got := one.title(); got != "Book Ola Mini for ₹246?" {
		t.Errorf("title %q", got)
	}
	fares := screen.Screen{App: ola, Elements: []screen.Element{
		{Label: "Bike", Bounds: screen.Rect{X: 100, Y: 1470, W: 300, H: 60}}, {Label: "₹92", Bounds: screen.Rect{X: 820, Y: 1470, W: 160, H: 60}},
		{Label: "Auto", Bounds: screen.Rect{X: 100, Y: 1620, W: 300, H: 60}}, {Label: "₹148", Bounds: screen.Rect{X: 820, Y: 1620, W: 160, H: 60}},
		{Label: "Mini", Bounds: screen.Rect{X: 100, Y: 1770, W: 300, H: 60}}, {Label: "₹246", Bounds: screen.Rect{X: 820, Y: 1770, W: 160, H: 60}},
	}}
	if f := rowFare(&fares, "Mini"); f != "₹246" {
		t.Errorf("Mini's fare %q", f)
	}
	if f := rowFare(&fares, "Mini Cab"); f != "" {
		t.Errorf("a ride not shown has fare %q", f)
	}
	book := func(l *lease, cur screen.Screen, label string) bool {
		target := screen.Element{Role: screen.RoleButton, Label: label, Bounds: screen.Rect{X: 48, Y: 2200, W: 984, H: 120}}
		cur.Elements = append(append([]screen.Element(nil), cur.Elements...), target)
		p := &prep{target: &target, input: policy.Input{Op: policy.OpTap, App: ola, Target: &target, Screen: &cur}}
		v := g.policy.Evaluate(p.input)
		return v.Decision == policy.Ask && g.planCovers(l, v, p, &cur)
	}
	l := &lease{ride: &one}
	if !book(l, fares, "Book Mini") {
		t.Fatal("the picked ride at its fare still asks")
	}
	if book(l, fares, "Book Mini") {
		t.Error("a second booking went through")
	}
	dearer := fares
	dearer.Elements = append([]screen.Element(nil), fares.Elements...)
	dearer.Elements[5].Label = "₹290"
	l = &lease{ride: &one}
	if book(l, dearer, "Book Mini") {
		t.Error("a dearer fare went through")
	}
	l = &lease{ride: &one}
	other := screen.Screen{App: screen.App{Name: "Uber", ID: "com.ubercab"}, Elements: fares.Elements}
	if book(l, other, "Book Mini") {
		t.Error("another app went through")
	}
}

// "All of them" books one ride in each app, each at its own fare or less.
func TestAllRides(t *testing.T) {
	g := &Gateway{policy: policy.Default()}
	rides, msg := cleanRides([]RideOption{
		{App: "Rapido", Ride: "Cab Economy", Fare: 210, Min: 4, Tag: "best", All: true},
		{App: "Uber", Ride: "Go", Fare: 232, Min: 2, Tag: "quickest", All: true},
		{App: "Ola", Ride: "Mini", Fare: 246, All: true},
		{App: "Ola", Ride: "Auto", Fare: 148},
	})
	if msg != "" || rides[0].label() != "Best price · Rapido Cab Economy ₹210 · 4 min" || rides[1].label() != "Quickest · Uber Go ₹232 · 2 min" {
		t.Fatalf("rides %+v %q", rides, msg)
	}
	if _, msg := cleanRides([]RideOption{{App: "Ola", Ride: "Mini", Fare: 246, Tag: "free"}}); msg == "" {
		t.Error("an unknown tag was taken")
	}
	label, plan, ok := allRides(rides)
	if !ok || label != "All 3: Rapido, Uber, Ola · first driver wins" || plan.MaxBookings != 3 {
		t.Fatalf("all %q %+v %v", label, plan, ok)
	}
	if _, _, ok := allRides(rides[2:]); ok {
		t.Error("an all-of-them answer with one app")
	}
	row := func(app screen.App, ride, fare string) screen.Screen {
		return screen.Screen{App: app, Elements: []screen.Element{
			{Label: ride, Bounds: screen.Rect{X: 100, Y: 1770, W: 300, H: 60}}, {Label: fare, Bounds: screen.Rect{X: 820, Y: 1770, W: 160, H: 60}},
		}}
	}
	book := func(l *lease, cur screen.Screen, label string) bool {
		target := screen.Element{Role: screen.RoleButton, Label: label, Bounds: screen.Rect{X: 48, Y: 2200, W: 984, H: 120}}
		cur.Elements = append(append([]screen.Element(nil), cur.Elements...), target)
		p := &prep{target: &target, input: policy.Input{Op: policy.OpTap, App: cur.App, Target: &target, Screen: &cur}}
		v := g.policy.Evaluate(p.input)
		return v.Decision == policy.Ask && g.planCovers(l, v, p, &cur)
	}
	ola := screen.App{Name: "Ola", ID: "com.olacabs.customer"}
	uber := screen.App{Name: "Uber", ID: "com.ubercab"}
	l := &lease{ride: &plan}
	if !book(l, row(ola, "Mini", "₹246"), "Book Mini") {
		t.Fatal("Ola's ride at its fare still asks")
	}
	if book(l, row(ola, "Mini", "₹246"), "Book Mini") {
		t.Error("a second booking in Ola went through")
	}
	if book(l, row(uber, "Go", "₹246"), "Confirm Go") {
		t.Error("Uber above its own fare went through")
	}
	if !book(l, row(uber, "Go", "₹232"), "Confirm Go") {
		t.Error("Uber's ride at its fare still asks")
	}
}
