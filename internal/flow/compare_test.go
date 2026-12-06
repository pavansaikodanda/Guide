package flow

import (
	"context"
	"strings"
	"testing"

	"github.com/pavansaikodanda/Guide/internal/screen"
)

func TestCompareRidesOrder(t *testing.T) {
	fares := []Fare{
		{App: "Ola", Kind: "cab", Label: "Mini", Rupee: 240, Min: 6},
		{App: "Uber", Kind: "cab", Label: "Uber Go", Rupee: 232, Min: 2},
		{App: "Rapido", Kind: "cab", Label: "Cab Economy", Rupee: 210, Min: 4},
		{App: "Ola", Kind: "auto", Label: "Auto", Rupee: 120, Min: 1},
		{App: "Uber", Kind: "cab", Label: "Premier", Rupee: 320, Min: 3},
	}
	got := compareRides(fares, 6)
	var labels []string
	for _, c := range got {
		l := c.label()
		if c.All {
			l += " [all]"
		}
		labels = append(labels, l)
	}
	want := []string{
		"Best price · Ola Auto ₹120 · 1 min", // only Ola has an auto: no "all of them"
		"Rapido Cab Economy ₹210 · 4 min",
		"Uber Uber Go ₹232 · 2 min",
		"Ola Mini ₹240 · 6 min",
		"Uber Premier ₹320 · 3 min",
	}
	if strings.Join(labels, "\n") != strings.Join(want, "\n") {
		t.Fatalf("card:\n%s\nwant:\n%s", strings.Join(labels, "\n"), strings.Join(want, "\n"))
	}
	if len(allOf(got)) != 0 {
		t.Fatalf("all of them offered with one app's auto")
	}
}

func TestCompareRidesQuickestAndAll(t *testing.T) {
	fares := []Fare{
		{App: "Ola", Kind: "cab", Label: "Mini", Rupee: 240, Min: 6},
		{App: "Uber", Kind: "cab", Label: "Uber Go", Rupee: 232, Min: 2},
		{App: "Rapido", Kind: "cab", Label: "Cab Economy", Rupee: 210, Min: 4},
		{App: "Uber", Kind: "cab", Label: "Premier", Rupee: 320, Min: 3},
	}
	got := compareRides(fares, 6)
	var labels []string
	for _, c := range got {
		l := c.label()
		if c.All {
			l += " [all]"
		}
		labels = append(labels, l)
	}
	want := []string{
		"Best price · Rapido Cab Economy ₹210 · 4 min [all]",
		"Quickest · Uber Uber Go ₹232 · 2 min [all]",
		"Ola Mini ₹240 · 6 min [all]",
		"Uber Premier ₹320 · 3 min",
	}
	if strings.Join(labels, "\n") != strings.Join(want, "\n") {
		t.Fatalf("card:\n%s\nwant:\n%s", strings.Join(labels, "\n"), strings.Join(want, "\n"))
	}
	if n := len(allOf(got)); n != 3 {
		t.Fatalf("all of them books %d rides, want 3", n)
	}
	if got := compareRides(fares, 2); len(got) != 2 {
		t.Fatalf("max 2 gave %d", len(got))
	}
}

// "All of them" books the auto in Rapido and in Ola, keeps the driver who
// accepts first (both did: the cheaper one) and cancels the other.
func TestRideAllOfThemKeepsOneDriver(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	p.apps[ola] = "ola fares"
	olaFares := []screen.Element{el("text", "Auto", 250, 1500), el("text", "₹99", 900, 1500), el("text", "Mini", 250, 1650), el("text", "₹210", 900, 1650)}
	p.add("ola fares", ola, append(olaFares, el("button", "Book Mini", 540, 2250))...)
	p.next["ola fares|tap|Auto"] = "ola fares auto"
	p.add("ola fares auto", ola, append(olaFares, el("button", "Book Auto", 540, 2250))...)
	p.next["ola fares auto|tap|Book Auto"] = "ola search"
	p.add("ola search", ola, el("text", "Looking for an auto near you", 540, 900), el("button", "Cancel", 540, 2200))
	p.afterObserve["ola search"] = "ola assigned"
	p.add("ola assigned", ola, el("text", "Your ride is confirmed", 540, 300), el("text", "OTP", 300, 600), el("text", "7310", 500, 600),
		el("text", "Suresh Reddy", 400, 900), el("text", "TS 10 UB 4455", 400, 980), el("button", "Cancel Ride", 540, 2200))
	p.next["ola assigned|tap|Cancel Ride"] = "ola cancelled"
	p.add("ola cancelled", ola, el("text", "Your ride has been cancelled", 540, 900))
	p.answers = []string{"All 2: Rapido, Ola · first driver wins"}
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if !out.Done || !strings.Contains(out.Summary, "Rapido") || !strings.Contains(out.Summary, "4 8 2 1") {
		t.Fatalf("summary: %q\ncalls: %v", out.Summary, p.calls)
	}
	rides, _ := p.asked[0]["rides"].([]map[string]any)
	if len(rides) != 2 || rides[0]["tag"] != "best" || rides[0]["all"] != true || rides[1]["all"] != true {
		t.Fatalf("card: %v", p.asked[0])
	}
	if !strings.Contains(strings.Join(p.calls, " "), `tap ola assigned "Cancel Ride"`) {
		t.Errorf("Ola's booking was not cancelled; calls: %v", p.calls)
	}
}
