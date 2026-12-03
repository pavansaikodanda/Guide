package policy

import (
	"strings"
	"testing"

	"github.com/pavansaikodanda/Guide/internal/screen"
)

var (
	rapido = screen.App{Name: "Rapido", ID: "com.rapido.passenger"}
	uber   = screen.App{Name: "Uber", ID: "com.ubercab"}
	ola    = screen.App{Name: "Ola", ID: "com.olacabs.customer"}
)

// TestRideBookingsAsk: with the default preset, booking a ride asks, with
// or without a fare on the screen, and Always allow cannot lift it.
func TestRideBookingsAsk(t *testing.T) {
	e := Default()
	fares := screen.Element{Label: "Bike ₹45 3 mins"}
	for _, in := range []Input{
		tapOn(rapido, screen.Element{Role: screen.RoleButton, Label: "Book Bike"}, fares),
		tap(uber, "Confirm pickup"),
		tap(ola, "Book Auto"),
		tap(rapido, "బుక్ చేయండి"),
		tap(ola, "बुक करें"),
	} {
		v := e.Evaluate(in)
		if v.Decision != Ask {
			t.Errorf("%q in %s: %+v, want ask", in.Target.Label, in.App.Name, v)
		}
	}
	if exemptable(RuleRideBookings) || exemptable(RuleRideCancels) {
		t.Error("Always allow can lift a ride rule")
	}
	if v := e.Evaluate(tap(uber, "Yes, cancel")); v.Decision != Ask {
		t.Errorf("cancelling a ride: %+v", v)
	}
	// Looking around asks nothing.
	for _, l := range []string{"Where to?", "Bike", "Cancel", "Payment methods"} {
		if v := e.Evaluate(tap(rapido, l)); v.Decision != Allow {
			t.Errorf("%q: %+v", l, v)
		}
	}
}

// TestRidePaymentsDenied: an agent never pays or adds money in a ride app.
func TestRidePaymentsDenied(t *testing.T) {
	e := Default()
	for _, l := range []string{"Pay ₹120", "Add money", "Pay via UPI", "भुगतान करें", "చెల్లించండి", "Top up wallet"} {
		if v := e.Evaluate(tap(ola, l)); v.Decision != Deny || v.Rule != RuleRidePayments {
			t.Errorf("%q: %+v, want denied by %q", l, v, RuleRidePayments)
		}
	}
}

// TestIndianFinanceAppsBlocked: Indian banks and UPI apps are finance apps,
// by id and by name.
func TestIndianFinanceAppsBlocked(t *testing.T) {
	e := Default()
	for _, a := range []screen.App{
		{ID: "com.sbi.lotusintouch"}, {ID: "in.org.npci.upiapp"}, {ID: "com.dreamplug.androidapp"},
		{ID: "com.snapwork.hdfc"}, {ID: "com.csam.icici.bank.imobile"}, {ID: "com.phonepe.app"},
		{Name: "YONO SBI"}, {Name: "BHIM"}, {Name: "CRED"}, {Name: "PhonePe"}, {Name: "Paytm"}, {Name: "GPay"},
	} {
		if rule, ok := e.Blocked(a); !ok || rule != "Finance apps" {
			t.Errorf("%+v: blocked %v by %q", a, ok, rule)
		}
	}
	for _, a := range []screen.App{rapido, uber, ola} {
		if _, ok := e.Blocked(a); ok {
			t.Errorf("%s is blocked", a.Name)
		}
	}
}

// TestRideCodesShown: a ride app's trip OTP stays readable; elsewhere, and
// in a ride app's own fields, codes are masked.
func TestRideCodesShown(t *testing.T) {
	e := Default()
	trip := func(app screen.App) *screen.Screen {
		return &screen.Screen{App: app, Elements: []screen.Element{
			{Label: "Share OTP with captain"}, {Label: "OTP 4821"},
			{Role: screen.RoleInput, Label: "Enter OTP 552910", States: []string{screen.StateEditable}},
		}}
	}
	s := trip(rapido)
	e.MaskScreen(s)
	if s.Elements[1].Label != "OTP 4821" || s.Elements[1].Masked {
		t.Errorf("ride OTP masked: %+v", s.Elements[1])
	}
	if strings.Contains(s.Elements[2].Label, "552910") {
		t.Errorf("a ride app's field kept its code: %q", s.Elements[2].Label)
	}
	s = trip(screen.App{Name: "Messages", ID: "com.google.android.apps.messaging"})
	e.MaskScreen(s)
	if strings.Contains(s.Elements[1].Label, "4821") {
		t.Errorf("a code outside ride apps shown: %q", s.Elements[1].Label)
	}
}

// TestIndicWords: Hindi and Telugu words keep their vowel signs.
func TestIndicWords(t *testing.T) {
	for in, want := range map[string]string{"भुगतान करें": "भुगतान", "చెల్లించండి": "చెల్లించండి"} {
		if got := tokenize(in); len(got) == 0 || got[0] != want {
			t.Errorf("tokenize(%q) = %q", in, got)
		}
	}
}
