package gateway

import (
	"testing"

	"github.com/pavansaikodanda/Guide/internal/policy"
	"github.com/pavansaikodanda/Guide/internal/screen"
)

func TestRideTitle(t *testing.T) {
	pay := policy.Verdict{Kinds: []policy.Kind{policy.Commit, policy.Payment}}
	opts := []screen.Element{
		{Label: "Bike ₹45 3 mins"},
		{Label: "Auto ₹78 5 mins"},
		{Label: "Cab Economy ₹160"},
	}
	selected := append([]screen.Element(nil), opts...)
	selected[1].States = []string{screen.StateSelected}
	for _, c := range []struct {
		name   string
		label  string
		els    []screen.Element
		v      policy.Verdict
		expect string
	}{
		{"fare on the button", "Book Bike ₹45", opts, pay, "Book “Book Bike” for ₹45?"},
		{"selected option", "Book Auto", selected, pay, "Book “Auto 5 mins” for ₹78?"},
		{"one fare on the screen", "Confirm pickup", []screen.Element{{Label: "Uber Go Rs. 152"}}, pay, "Book “Confirm pickup” for ₹152?"},
		{"several fares, none selected", "Book", opts, pay, "Book with “Book”? The fare is not on this screen: check the picture."},
		{"cancel", "Yes, cancel", nil, policy.Verdict{Rule: policy.RuleRideCancels}, "Cancel the ride? The app may charge a cancellation fee."},
		{"not a booking", "Bike", opts, policy.Verdict{}, ""},
	} {
		target := &screen.Element{Label: c.label}
		got := rideTitle(&screen.Screen{Elements: c.els}, &prep{target: target}, c.v)
		if got != c.expect {
			t.Errorf("%s: %q, want %q", c.name, got, c.expect)
		}
	}
}
