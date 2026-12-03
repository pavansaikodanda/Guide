package gateway

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pavansaikodanda/Guide/internal/policy"
	"github.com/pavansaikodanda/Guide/internal/screen"
)

// A ride app's approvals (policy.CatRides) say what is being booked and
// for how much, so the person confirms the ride and its fare rather than a
// button: "Book “Bike” for ₹45?". The fare and the ride come from the
// screen: the pressed button's label, else the option shown as selected,
// else the screen's one fare. When the screen shows several fares and none
// is selected, or none, the title says so, and the card's picture and the
// agent's intent show the rest.

// fareRe matches a fare in rupees: "₹45", "₹ 1,250", "Rs. 99", "INR 320.50".
var fareRe = regexp.MustCompile(`(?i)(?:₹|\brs\.?|\binr)\s?\d[\d,]*(?:\.\d{1,2})?`)

// rideTitle returns the approval title for an action in a ride app, or ""
// when the action is not a booking or a cancellation.
func rideTitle(cur *screen.Screen, p *prep, v policy.Verdict) string {
	if v.Rule == policy.RuleRideCancels {
		return "Cancel the ride? The app may charge a cancellation fee."
	}
	if !v.Has(policy.Commit) && !v.Has(policy.Payment) {
		return ""
	}
	label := ""
	switch {
	case p.decider != nil:
		label = shownLabel(p.decider)
	case p.target != nil:
		label = shownLabel(p.target)
	}
	ride, fare := rideChoice(cur, label)
	switch {
	case fare != "" && ride != "":
		return fmt.Sprintf("Book “%s” for %s?", clip(ride, 60), fare)
	case fare != "":
		return fmt.Sprintf("Book this ride for %s?", fare)
	case label != "":
		return fmt.Sprintf("Book with “%s”? The fare is not on this screen: check the picture.", clip(label, 60))
	}
	return "Book this ride? The fare is not on this screen: check the picture."
}

// rideChoice finds the ride and its fare on a ride app's screen.
func rideChoice(cur *screen.Screen, label string) (ride, fare string) {
	if f := fareRe.FindString(label); f != "" {
		return stripFare(label), tidyFare(f)
	}
	if cur == nil {
		return "", ""
	}
	for i := range cur.Elements {
		e := &cur.Elements[i]
		if !e.Has(screen.StateSelected) && !e.Has(screen.StateChecked) {
			continue
		}
		if f := fareRe.FindString(e.Label); f != "" {
			return stripFare(e.Label), tidyFare(f)
		}
	}
	fares := map[string]bool{}
	for i := range cur.Elements {
		for _, f := range fareRe.FindAllString(cur.Elements[i].Label, -1) {
			fares[tidyFare(f)] = true
		}
	}
	if len(fares) == 1 {
		for f := range fares {
			return stripFare(label), f
		}
	}
	return stripFare(label), ""
}

// tidyFare writes a fare as "₹45".
func tidyFare(f string) string {
	f = strings.TrimSpace(f)
	if i := strings.IndexFunc(f, func(r rune) bool { return r >= '0' && r <= '9' }); i > 0 {
		return "₹" + f[i:]
	}
	return f
}

// stripFare takes the fares out of a label and tidies what is left.
func stripFare(s string) string {
	s = fareRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(strings.Trim(strings.TrimSpace(s), "·-–|,")), " ")
}
