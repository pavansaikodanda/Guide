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
	// Ride, when set, is the one ride the person picked ("Mini"): a
	// booking tap whose screen shows several fares is checked against that
	// ride's fare.
	Ride string
	// Each, when set, is the rides of an "all of them" pick: one booking
	// in each app, of that app's ride at its fare or less. It replaces
	// Apps, MaxFare and Ride for the booking checks.
	Each []RideOption

	booked    int
	cancelled int
	lastBook  map[string]time.Time // by app id
}

// clean checks a plan from the agent and tidies it.
func (r RidePlan) clean() (RidePlan, string) {
	out := RidePlan{MaxFare: r.MaxFare, MaxBookings: r.MaxBookings, Ride: clip(strings.Join(strings.Fields(r.Ride), " "), 40)}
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
	k := fmt.Sprintf("%s|%d|%d|%s", strings.Join(r.Apps, ","), r.MaxFare, r.MaxBookings, r.Ride)
	for _, o := range r.Each {
		k += "|" + o.label()
	}
	return k
}

// title is the card's question.
func (r *RidePlan) title() string {
	apps := joinApps(r.Apps, "or")
	if r.MaxBookings == 1 && r.Ride != "" && len(r.Apps) == 1 {
		return fmt.Sprintf("Book %s %s for ₹%d?", r.Apps[0], r.Ride, r.MaxFare)
	}
	if r.MaxBookings == 1 {
		return fmt.Sprintf("Book one ride in %s for ₹%d or less?", apps, r.MaxFare)
	}
	return fmt.Sprintf("Book up to %d rides in %s, ₹%d or less each, and cancel the extras while cancelling is free?",
		r.MaxBookings, joinApps(r.Apps, "and"), r.MaxFare)
}

// allowedMessage tells the agent what the yes allows.
func (r *RidePlan) allowedMessage() string {
	if len(r.Each) > 0 {
		var rides []string
		for _, o := range r.Each {
			rides = append(rides, o.App+" "+o.Ride+" ₹"+strconv.Itoa(o.Fare))
		}
		return fmt.Sprintf("The person allowed booking all of these at once, one booking in each app at its fare or less as the screen shows it: %s, "+
			"and cancelling the extras while the screen shows no fare or fee. A fare above that, a second booking in an app, a fee to cancel, "+
			"or another app still asks; paying is still refused.", strings.Join(rides, ", "))
	}
	return fmt.Sprintf("The person allowed the ride plan: up to %d booking(s) in %s, each ₹%d or less as the screen shows it, "+
		"and cancelling while the screen shows no fare or fee. A fare above the cap or not on the screen, a fee to cancel, "+
		"or another app still asks; paying is still refused.", r.MaxBookings, joinApps(r.Apps, "and"), r.MaxFare)
}

// each is the app's ride in an "all of them" pick; nil when none.
func (r *RidePlan) each(a screen.App) *RideOption {
	for i := range r.Each {
		if appIs(a, r.Each[i].App) {
			return &r.Each[i]
		}
	}
	return nil
}

func appIs(a screen.App, x string) bool {
	name, id := strings.ToLower(a.Name), strings.ToLower(a.ID)
	x = strings.ToLower(x)
	return x == id || x == name || (name != "" && (strings.HasPrefix(name, x) || strings.HasPrefix(x, name)))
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
	ride, maxFare := plan.Ride, plan.MaxFare
	if len(plan.Each) > 0 {
		o := plan.each(cur.App)
		if o == nil {
			return false
		}
		ride, maxFare = o.Ride, o.Fare
	}
	_, fare := rideChoice(cur, label)
	if fare == "" && ride != "" {
		fare = rowFare(cur, ride)
	}
	if fare == "" {
		at, ok := plan.lastBook[cur.App.ID]
		return ok && time.Since(at) < planRideOn
	}
	n, ok := rupees(fare)
	if !ok || n > maxFare || plan.booked >= plan.MaxBookings {
		return false
	}
	if _, again := plan.lastBook[cur.App.ID]; again && len(plan.Each) > 0 {
		return false // one booking in each app
	}
	plan.booked++
	if plan.lastBook == nil {
		plan.lastBook = map[string]time.Time{}
	}
	plan.lastBook[cur.App.ID] = time.Now()
	return true
}

// RideOption is one ride the person may pick to book, from
// phone_request_approval's rides: Guide writes its button from it, and the
// pick allows that one booking (a ride plan of one booking in that app, at
// that fare or less, for that ride).
type RideOption struct {
	App  string
	Ride string
	Fare int // rupees, as the app shows it
	Min  int // minutes away; 0 when not shown
	// Tag marks the ride the flow thinks best: "best" (best price) or
	// "quickest"; Guide words it on the button.
	Tag string
	// All puts the ride in the "all of them" answer: Guide adds it when
	// two apps or more have a ride marked, one each.
	All bool
}

// Ride tags, as the buttons say them.
var rideTags = map[string]string{"best": "Best price · ", "quickest": "Quickest · "}

// label is the option's button: "Ola Mini ₹246 · 4 min", after its tag.
func (o RideOption) label() string {
	s := rideTags[o.Tag] + o.App + " " + o.Ride + " ₹" + strconv.Itoa(o.Fare)
	if o.Min > 0 {
		s += " · " + strconv.Itoa(o.Min) + " min"
	}
	return s
}

// plan is what picking the option allows.
func (o RideOption) plan() RidePlan {
	return RidePlan{Apps: []string{o.App}, MaxFare: o.Fare, MaxBookings: 1, Ride: o.Ride}
}

// cleanRides checks the rides of a pick: 1 to 6, each with its app, ride
// and fare, no two alike.
func cleanRides(in []RideOption) ([]RideOption, string) {
	if len(in) > maxPlanBookings {
		return nil, fmt.Sprintf("rides takes at most %d rides.", maxPlanBookings)
	}
	var out []RideOption
	seen := map[string]bool{}
	for _, o := range in {
		o.App = clip(strings.Join(strings.Fields(o.App), " "), 40)
		o.Ride = clip(strings.Join(strings.Fields(o.Ride), " "), 40)
		switch {
		case o.App == "" || o.Ride == "":
			return nil, "Each ride needs its app and its ride, e.g. Ola and Mini."
		case o.Fare < 1 || o.Fare > maxPlanFare:
			return nil, fmt.Sprintf("Each ride's fare is 1 to %d rupees, as the app shows it.", maxPlanFare)
		case o.Min < 0 || o.Min > 600:
			return nil, "A ride's min is minutes away, 0 to 600."
		case o.Tag != "" && rideTags[o.Tag] == "":
			return nil, `A ride's tag is "best", "quickest" or none.`
		}
		if seen[strings.ToLower(o.label())] {
			continue
		}
		seen[strings.ToLower(o.label())] = true
		out = append(out, o)
	}
	return out, ""
}

// allRides is the "all of them" answer: the rides marked all, one in each
// app, with its button and what picking it allows. ok is false when fewer
// than two apps have one.
func allRides(rides []RideOption) (string, RidePlan, bool) {
	var each []RideOption
	var apps []string
	seen := map[string]bool{}
	for _, o := range rides {
		if !o.All || seen[strings.ToLower(o.App)] {
			continue
		}
		seen[strings.ToLower(o.App)] = true
		o.Tag = ""
		each = append(each, o)
		apps = append(apps, o.App)
	}
	if len(each) < 2 {
		return "", RidePlan{}, false
	}
	most := 0
	for _, o := range each {
		most = max(most, o.Fare)
	}
	label := fmt.Sprintf("%s%d: %s · first driver wins", AllRidesLabel, len(each), strings.Join(apps, ", "))
	return label, RidePlan{Apps: apps, MaxFare: most, MaxBookings: len(each), Each: each}, true
}

// AllRidesLabel starts the "all of them" button ("All 3: Ola, Uber, Rapido
// · first driver wins").
const AllRidesLabel = "All "

// rowFare is the fare the screen shows beside a ride ("Mini" … "₹246"):
// on the ride's own element, or on one level with it. "" when no fare is
// there, or when the ride's rows show more than one.
func rowFare(cur *screen.Screen, ride string) string {
	fares := map[string]bool{}
	for i := range cur.Elements {
		e := &cur.Elements[i]
		if !namesRide(e.Label, ride) {
			continue
		}
		if f := fareRe.FindString(e.Label); f != "" {
			fares[tidyFare(f)] = true
			continue
		}
		top, bottom := e.Bounds.Y, e.Bounds.Y+e.Bounds.H
		for j := range cur.Elements {
			o := &cur.Elements[j]
			c := o.Bounds.Y + o.Bounds.H/2
			if j == i || c < top || c > bottom {
				continue
			}
			for _, f := range fareRe.FindAllString(o.Label, -1) {
				fares[tidyFare(f)] = true
			}
		}
	}
	if len(fares) != 1 {
		return ""
	}
	for f := range fares {
		return f
	}
	return ""
}

// namesRide reports whether a label names the ride as a whole word.
func namesRide(label, ride string) bool {
	l, r := strings.ToLower(label), strings.ToLower(ride)
	for from := 0; ; {
		i := strings.Index(l[from:], r)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(r)
		if (i == 0 || !isWordByte(l[i-1])) && (end == len(l) || !isWordByte(l[end])) {
			return true
		}
		from = i + 1
	}
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b >= 0x80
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
