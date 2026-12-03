package gateway

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pavansaikodanda/Guide/internal/policy"
	"github.com/pavansaikodanda/Guide/internal/screen"
)

// A ride plan is the one question an elder answers before the agent books
// on more than one ride app, or books again after a driver cancels: "Book
// up to 3 rides in Rapido, Uber and Ola, ₹200 or less each, and cancel the
// extras while cancelling is free?". The agent asks it with
// phone_request_approval and ride_plan; the card's title is the gateway's,
// so the yes covers what the card says and nothing else.
//
// For the rest of the task, a yes lets these through without another card,
// in the plan's apps only:
//
//   - a booking tap (the Ride bookings rule, with the Payments or Commits
//     rule that asks with it) whose fare on the screen is at most the cap,
//     up to MaxBookings of them; a tap within two minutes of a counted
//     booking in the same app whose screen shows no fare (confirming the
//     pickup point) rides on that booking;
//   - a cancel tap (the Ride cancellations rule) on a screen that shows no
//     fare and no fee: one that does still asks.
//
// Anything else still asks or is refused as before: a fare above the cap
// or not on the screen, any other rule, paying (Ride payments denies it),
// and every app outside the plan.

// RuleRidePlan names the ride plan's question on the card.
const RuleRidePlan = "Ride plan"

// Bounds of a ride plan.
const (
	maxPlanApps     = 6
	maxPlanBookings = 6
	maxPlanFare     = 10000
	// planRideOn is how long after a counted booking a fare-less commit in
	// the same app (confirming the pickup) rides on it.
	planRideOn = 2 * time.Minute
)

// RidePlan is phone_request_approval's ride_plan, and what the person
// allowed.
type RidePlan struct {
	Apps        []string // "Rapido", "Uber", "Ola"
	MaxFare     int      // in rupees, per booking
	MaxBookings int      // bookings in all, rebookings included

	booked    int
	cancelled int
	lastBook  map[string]time.Time // by app id
}

// clean checks a plan from the agent and tidies it.
func (r RidePlan) clean() (RidePlan, string) {
	out := RidePlan{MaxFare: r.MaxFare, MaxBookings: r.MaxBookings}
	seen := map[string]bool{}
	for _, a := range r.Apps {
		a = strings.TrimSpace(a)
		if a == "" || seen[strings.ToLower(a)] {
			continue
		}
		seen[strings.ToLower(a)] = true
		out.Apps = append(out.Apps, clip(a, 40))
	}
	switch {
	case len(out.Apps) == 0:
		return out, "ride_plan.apps is required: the ride apps the plan books in."
	case len(out.Apps) > maxPlanApps:
		return out, fmt.Sprintf("ride_plan.apps takes at most %d apps.", maxPlanApps)
	case out.MaxFare < 1 || out.MaxFare > maxPlanFare:
		return out, fmt.Sprintf("ride_plan.max_fare is the most one booking may cost, in rupees, 1 to %d.", maxPlanFare)
	case out.MaxBookings < 1 || out.MaxBookings > maxPlanBookings:
		return out, fmt.Sprintf("ride_plan.max_bookings is 1 to %d: every booking counts, a rebooking too.", maxPlanBookings)
	}
	return out, ""
}

// key is what binds the approval to the plan; "" without one.
func (r *RidePlan) key() string {
	if r == nil {
		return ""
	}
	return fmt.Sprintf("%s|%d|%d", strings.Join(r.Apps, ","), r.MaxFare, r.MaxBookings)
}

// title is the card's question.
func (r *RidePlan) title() string {
	apps := joinApps(r.Apps, "or")
	if r.MaxBookings == 1 {
		return fmt.Sprintf("Book one ride in %s for ₹%d or less?", apps, r.MaxFare)
	}
	return fmt.Sprintf("Book up to %d rides in %s, ₹%d or less each, and cancel the extras while cancelling is free?",
		r.MaxBookings, joinApps(r.Apps, "and"), r.MaxFare)
}

// allowedMessage tells the agent what the yes allows.
func (r *RidePlan) allowedMessage() string {
	return fmt.Sprintf("The person allowed the ride plan: up to %d booking(s) in %s, each ₹%d or less as the screen shows it, "+
		"and cancelling while the screen shows no fare or fee. A fare above the cap or not on the screen, a fee to cancel, "+
		"or another app still asks; paying is still refused.", r.MaxBookings, joinApps(r.Apps, "and"), r.MaxFare)
}

// hasApp reports whether the plan names the app.
func (r *RidePlan) hasApp(a screen.App) bool {
	name, id := strings.ToLower(a.Name), strings.ToLower(a.ID)
	for _, x := range r.Apps {
		x = strings.ToLower(x)
		if x == id || x == name || (name != "" && (strings.HasPrefix(name, x) || strings.HasPrefix(x, name))) {
			return true
		}
	}
	return false
}

// planCovers reports whether the task's ride plan lets an Ask action
// through without a card, and counts it when it does.
func (g *Gateway) planCovers(l *lease, v policy.Verdict, p *prep, cur *screen.Screen) bool {
	if cur == nil || p.unblock || !g.policy.IsRideApp(cur.App) {
		return false
	}
	book, cancel := false, false
	for _, r := range v.Asks {
		switch r {
		case policy.RuleRideBookings:
			book = true
		case policy.RuleRideCancels:
			cancel = true
		case "Payments", "Commits":
		default:
			return false
		}
	}
	if book == cancel {
		return false
	}
	label := ""
	switch {
	case p.decider != nil:
		label = shownLabel(p.decider)
	case p.target != nil:
		label = shownLabel(p.target)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	plan := l.ride
	if plan == nil || !plan.hasApp(cur.App) {
		return false
	}
	if cancel {
		if showsCharge(cur) || plan.cancelled >= 3*plan.MaxBookings {
			return false
		}
		plan.cancelled++
		return true
	}
	_, fare := rideChoice(cur, label)
	if fare == "" {
		at, ok := plan.lastBook[cur.App.ID]
		return ok && time.Since(at) < planRideOn
	}
	n, ok := rupees(fare)
	if !ok || n > plan.MaxFare || plan.booked >= plan.MaxBookings {
		return false
	}
	plan.booked++
	if plan.lastBook == nil {
		plan.lastBook = map[string]time.Time{}
	}
	plan.lastBook[cur.App.ID] = time.Now()
	return true
}

// chargeWords say a cancellation costs something.
var chargeWords = []string{"fee", "charge", "penalty", "शुल्क", "जुर्माना", "రుసుము", "ఛార్జ్", "జరిమానా"}

// showsCharge reports whether the screen shows a fare or a fee.
func showsCharge(cur *screen.Screen) bool {
	for i := range cur.Elements {
		l := strings.ToLower(cur.Elements[i].Label)
		if fareRe.MatchString(l) {
			return true
		}
		for _, w := range chargeWords {
			if strings.Contains(l, w) {
				return true
			}
		}
	}
	return false
}

// rupees reads "₹1,250.50" as 1251 (rounded up).
func rupees(fare string) (int, bool) {
	s := strings.TrimPrefix(fare, "₹")
	s = strings.ReplaceAll(s, ",", "")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	n := int(f)
	if float64(n) < f {
		n++
	}
	return n, true
}

// elderAnswer is how long a choice, a ride plan or a ride app's card
// waits for the person: an elder reads and hears it first.
const elderAnswer = 3 * time.Minute

// elderTimeout is the answer time of an agent's question: longer for a
// choice or a ride plan, the center's default (0) otherwise.
func elderTimeout(options []string, plan *RidePlan) time.Duration {
	if len(options) > 0 || plan != nil {
		return elderAnswer
	}
	return 0
}

// cleanOptions checks a choice's options: 2 to 6, distinct, each short.
func cleanOptions(in []string) ([]string, string) {
	if len(in) == 0 {
		return nil, ""
	}
	var out []string
	seen := map[string]bool{}
	for _, o := range in {
		o = strings.Join(strings.Fields(o), " ")
		if o == "" || seen[strings.ToLower(o)] {
			continue
		}
		if len([]rune(o)) > 120 {
			return nil, "Each option is at most 120 characters."
		}
		seen[strings.ToLower(o)] = true
		out = append(out, o)
	}
	if len(out) < 2 || len(out) > 6 {
		return nil, "options takes 2 to 6 distinct answers, or none for a yes-or-no question."
	}
	return out, ""
}

// pickOption returns the option the person's note names, "" for none.
func pickOption(options []string, note string) string {
	note = strings.Join(strings.Fields(note), " ")
	for _, o := range options {
		if strings.EqualFold(o, note) {
			return o
		}
	}
	return ""
}

// joinApps writes "Rapido, Uber and Ola".
func joinApps(apps []string, and string) string {
	switch len(apps) {
	case 0:
		return ""
	case 1:
		return apps[0]
	}
	return strings.Join(apps[:len(apps)-1], ", ") + " " + and + " " + apps[len(apps)-1]
}
