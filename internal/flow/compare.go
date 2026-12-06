package flow

// The compare card: every app's fare on one card, the best price first and
// the quickest next, then each other app's ride, and, when two apps or more
// have the same kind of ride, "all of them": Guide books it in each and
// keeps the first driver who accepts.

// Ride tags, as the gateway's buttons say them (gateway.RideOption).
const (
	tagBest     = "best"
	tagQuickest = "quickest"
)

var tagWords = map[string]string{tagBest: "Best price · ", tagQuickest: "Quickest · "}

// allPrefix starts the "all of them" button (gateway.AllRidesLabel).
const allPrefix = "All "

// rideChoice is one ride on the compare card.
type rideChoice struct {
	Fare
	Tag string
	All bool // booked by "all of them"
}

// label is the ride's button, as the gateway words it.
func (c rideChoice) label() string { return tagWords[c.Tag] + c.Option() }

// compareRides puts the fares in the card's order, at most max of them:
// the best price, the quickest when it is another ride and comes sooner,
// then each other app's ride (of the best's kind when it has one), then
// the rest by price. It marks for "all of them" one ride in each app of
// the best's kind, when two apps or more have one.
func compareRides(fares []Fare, max int) []rideChoice {
	if len(fares) == 0 || max < 1 {
		return nil
	}
	sorted := Cheapest(fares)
	var out []rideChoice
	used := make([]bool, len(sorted))
	add := func(i int, tag string) {
		if !used[i] && len(out) < max {
			used[i] = true
			out = append(out, rideChoice{Fare: sorted[i], Tag: tag})
		}
	}
	add(0, tagBest)
	best := sorted[0]
	q := -1
	for i, f := range sorted {
		if i > 0 && f.Min > 0 && (q < 0 || f.Min < sorted[q].Min) {
			q = i
		}
	}
	if q > 0 && (best.Min == 0 || sorted[q].Min < best.Min) {
		add(q, tagQuickest)
	}
	shown := map[string]bool{}
	for _, c := range out {
		shown[c.App] = true
	}
	for i, f := range sorted {
		if shown[f.App] {
			continue
		}
		pick := i
		for j, g := range sorted {
			if g.App == f.App && g.Kind == best.Kind {
				pick = j
				break
			}
		}
		add(pick, "")
		shown[f.App] = true
	}
	for i := range sorted {
		add(i, "")
	}
	// "All of them": the first ride of the best's kind in each app.
	in := map[string]int{}
	for i, c := range out {
		if _, ok := in[c.App]; !ok && c.Kind == best.Kind {
			in[c.App] = i
		}
	}
	if len(in) >= 2 {
		for _, i := range in {
			out[i].All = true
		}
	}
	return out
}

// allOf is the rides "all of them" books, in the card's order.
func allOf(cs []rideChoice) []Fare {
	var out []Fare
	for _, c := range cs {
		if c.All {
			out = append(out, c.Fare)
		}
	}
	return out
}
