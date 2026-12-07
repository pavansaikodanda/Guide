package flow

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Outcome is how a flow ended, as the task's finish says it.
type Outcome struct {
	Done    bool
	Summary string // in the person's language
}

// How long the steps may take: to reach an app's fare list, to book, and
// to wait for a driver (a cab's drivers take longer to accept). Tests
// shorten them.
var (
	reachFares   = 90 * time.Second
	reachBooking = 60 * time.Second
	driverWait   = 3 * time.Minute
	cabWait      = 5 * time.Minute
	pollWait     = 25 * time.Second
)

const (
	maxRebooks  = 2
	maxRestarts = 2
)

// Run does what the person asked: a ride or shopping, by rules and the
// app flows. saved are their own places, from their notes.
func (e *Engine) Run(ctx context.Context, task string, saved []Saved) Outcome {
	e.startTrace(task)
	out := e.run(ctx, task, saved)
	e.endTrace(out)
	return out
}

func (e *Engine) run(ctx context.Context, task string, saved []Saved) Outcome {
	e.saved = saved
	in := ReadIntent(ctx, task, saved)
	e.Lang = in.Lang
	for restart := 0; ; restart++ {
		var out Outcome
		var err error
		switch in.Kind {
		case "ride":
			out, err = e.Ride(ctx, in)
		case "shop":
			out, err = e.Shop(ctx, in)
		default:
			return Outcome{Summary: e.Lang.say(sayNotUnderstood)}
		}
		var n *newIntent
		if errors.As(err, &n) && restart < maxRestarts {
			in = merge(in, n.in)
			continue
		}
		if err != nil {
			return e.failed(err)
		}
		return out
	}
}

// failed is the outcome of a flow that ended with err.
func (e *Engine) failed(err error) Outcome {
	switch {
	case errors.Is(err, ErrStopped):
		return Outcome{Summary: e.Lang.say(sayStopped)}
	case errors.Is(err, ErrDeclined), errors.Is(err, errFareRefused):
		return Outcome{Summary: e.Lang.say(sayDeclined)}
	case errors.Is(err, ErrOffline):
		return Outcome{Summary: e.Lang.say(sayOffline)}
	case errors.Is(err, ErrGaveUp):
		return Outcome{Summary: e.Lang.say(sayGaveUp)}
	}
	e.log().Warn("flow failed", "err", err)
	return Outcome{Summary: e.Lang.say(sayGaveUp) + " (" + err.Error() + ")"}
}

// newIntent: the person said something new during the task, such as
// another place: the flow starts again with it.
type newIntent struct{ in Intent }

func (n *newIntent) Error() string { return "the person asked for something new" }

// heard checks the person's messages: a new place or vehicle starts the
// flow again (newIntent).
func (e *Engine) heard(cur Intent) error {
	for {
		select {
		case msg := <-e.Said:
			in := ReadIntent(context.Background(), msg, e.saved)
			if in.Kind == "ride" && (in.To != "" && in.To != cur.To || in.Vehicle != "" && in.Vehicle != cur.Vehicle) ||
				in.Kind == "shop" && in.Item != "" && in.Item != cur.Item {
				return &newIntent{in}
			}
		default:
			return nil
		}
	}
}

func merge(old, n Intent) Intent {
	if n.Kind != "" {
		old.Kind = n.Kind
	}
	if n.To != "" {
		old.To = n.To
	}
	if n.From != "" {
		old.From = n.From
	}
	if n.Vehicle != "" {
		old.Vehicle = n.Vehicle
	}
	if len(n.Apps) > 0 {
		old.Apps = n.Apps
	}
	if n.Item != "" {
		old.Item = n.Item
	}
	return old
}

// Ride compares fares in the ride apps on the phone, lets the person pick,
// books it, waits for a driver, and, when none accepts in time, books in
// the other apps too with the person's one yes (the gateway's ride plan),
// keeps the cheapest driver who accepts and cancels the rest. It never
// pays: the person pays the driver.
func (e *Engine) Ride(ctx context.Context, in Intent) (Outcome, error) {
	if in.To == "" {
		return Outcome{Summary: e.Lang.say(sayNoDrop)}, nil
	}
	apps := e.Lib.Kind("ride")
	if len(in.Apps) > 0 {
		apps = filterApps(apps, in.Apps)
	}
	vars := map[string]string{"drop": in.To, "pickup": in.From}

	var fares []Fare
	var left []string // apps left out, and why, for the summary
	for _, a := range apps {
		fs, err := e.fares(ctx, a, vars)
		switch {
		case err == nil:
			for _, f := range fs {
				if in.Vehicle == "" || f.Kind == in.Vehicle {
					fares = append(fares, f)
				}
			}
		case errors.Is(err, ErrMissing):
		case errors.Is(err, ErrSignIn):
			left = append(left, e.Lang.sayf(sayNeedSignIn, a.Name))
		case errors.As(err, new(*CantDrive)):
			var cd *CantDrive
			errors.As(err, &cd)
			e.log().Warn("flow: app left out", "app", a.Name, "why", cd.Why)
			if cd.Stuck {
				left = append(left, e.Lang.sayf(sayAppStuck, a.Name))
			} else {
				left = append(left, e.Lang.sayf(sayAppUnknown, a.Name))
			}
		case errors.Is(err, ErrStopped), errors.Is(err, ErrOffline):
			return Outcome{}, err
		default:
			e.log().Warn("flow: no fares", "app", a.Name, "err", err)
		}
		if err := e.heard(in); err != nil {
			return Outcome{}, err
		}
	}
	if len(fares) == 0 {
		return Outcome{Summary: e.Lang.sayf(sayNoRides, strings.Join(left, " "))}, nil
	}
	// The one question: every app's fare side by side, the best price
	// and the quickest first, and "all of them" when two apps or more
	// have the same kind of ride. The pick is the booking's yes too: Guide
	// books it without asking again while the app shows that ride at that
	// fare.
	opts := compareRides(fares, 6)
	if len(allOf(opts)) >= 2 && len(opts) > 5 {
		opts = compareRides(fares, 5) // the card adds "all of them"
	}
	summary := e.Lang.say(sayPickRide)
	details := e.Lang.sayf(sayPickRideDetails, in.To)
	if len(opts) == 1 {
		summary = e.Lang.sayf(sayBookOne, opts[0].Option())
	} else if n := len(allOf(opts)); n >= 2 {
		details += " " + e.Lang.sayf(sayPickAll, n)
	}
	i, all, err := e.AskRides(ctx, summary, details, opts)
	if err != nil {
		return Outcome{}, err
	}
	if err := e.heard(in); err != nil {
		return Outcome{}, err
	}
	if all {
		rides := allOf(opts)
		return e.race(ctx, rides, 0, vars, left, func(f Fare) int { return f.Rupee + 5 })
	}
	if i < 0 {
		return Outcome{Summary: e.Lang.say(sayDeclined)}, nil
	}
	pick := opts[i].Fare
	if err := e.book(ctx, pick, vars, pick.Rupee+5); err != nil {
		return Outcome{}, err
	}

	wait := driverWait
	if pick.Kind == "cab" {
		wait = cabWait
	}
	d, err := e.awaitDriver(ctx, pick, vars, wait)
	if err == nil {
		return e.booked(pick, d, left, nil), nil
	}
	if !errors.Is(err, errNoDriver) {
		return Outcome{}, err
	}

	// No driver in time: with the person's one yes, book the same kind of
	// ride in the other apps too, up to half as much again as their pick.
	maxFare := pick.Rupee * 3 / 2
	rides := []Fare{pick}
	taken := map[string]bool{pick.App: true}
	for _, f := range Cheapest(fares) {
		if !taken[f.App] && f.Kind == pick.Kind && f.Rupee <= maxFare {
			rides = append(rides, f)
			taken[f.App] = true
		}
	}
	if len(rides) == 1 {
		return Outcome{Done: true, Summary: e.Lang.sayf(sayBookedNoDriver, pick.App, pick.Label)}, nil
	}
	names := make([]string, len(rides))
	for i, r := range rides {
		names[i] = r.App
	}
	ok, err := e.AskPlan(ctx, e.Lang.sayf(sayRidePlan, pick.App, strings.Join(names[1:], ", "), maxFare),
		names, maxFare, min(len(names)+maxRebooks, 6))
	if err != nil {
		return Outcome{}, err
	}
	if !ok {
		return Outcome{Done: true, Summary: e.Lang.sayf(sayBookedNoDriver, pick.App, pick.Label)}, nil
	}
	return e.race(ctx, rides, 1, vars, left, func(Fare) int { return maxFare })
}

// race books the rides not booked yet (the first booked of them), waits
// for the first driver to accept in any, keeps that ride and cancels the
// others while cancelling is free. askAbove is the fare above which a
// booking asks again.
func (e *Engine) race(ctx context.Context, rides []Fare, booked int, vars map[string]string, left []string, askAbove func(Fare) int) (Outcome, error) {
	bookedRides := append([]Fare(nil), rides[:booked]...)
	for _, o := range rides[booked:] {
		if err := e.book(ctx, o, vars, askAbove(o)); err != nil {
			if errors.Is(err, ErrStopped) {
				return Outcome{}, err
			}
			e.log().Warn("flow: booking", "app", o.App, "err", err)
			continue
		}
		bookedRides = append(bookedRides, o)
	}
	if len(bookedRides) == 0 {
		return Outcome{Summary: e.Lang.say(sayNothingBooked)}, nil
	}
	first := bookedRides[0]
	keep, d, err := e.firstDriver(ctx, bookedRides, vars)
	if err != nil {
		if errors.Is(err, errNoDriver) {
			return Outcome{Done: true, Summary: e.Lang.sayf(sayBookedNoDriver, first.App, first.Label)}, nil
		}
		return Outcome{}, err
	}
	var cancelled []string
	for _, b := range bookedRides {
		if b.App == keep.App {
			continue
		}
		if err := e.cancel(ctx, b, vars); err != nil {
			if errors.Is(err, errNothingBooked) {
				continue
			}
			if errors.Is(err, ErrStopped) {
				return Outcome{}, err
			}
			e.log().Warn("flow: cancel", "app", b.App, "err", err)
			continue
		}
		cancelled = append(cancelled, b.App)
	}
	return e.booked(keep, d, left, cancelled), nil
}

// fares opens an app and reads its fare list.
func (e *Engine) fares(ctx context.Context, a *App, vars map[string]string) ([]Fare, error) {
	if err := e.Launch(ctx, a); err != nil {
		return nil, err
	}
	e.collecting = true
	s, _, err := e.Reach(ctx, a, []string{"fares"}, vars, reachFares)
	e.collecting = false
	if err != nil {
		return nil, err
	}
	fs := ReadFares(a, s)
	if len(fs) == 0 {
		e.dump(s, a, "fare list without fares")
		return nil, fmt.Errorf("%s: %w: no fares", a.Name, errNotThere)
	}
	return fs, nil
}

// book books a fare: opens its app at the fare list, taps the ride, checks
// the fare again (asking the person when it is above askAbove), and books.
func (e *Engine) book(ctx context.Context, f Fare, vars map[string]string, askAbove int) error {
	a := e.Lib.App(f.App)
	if a == nil {
		return fmt.Errorf("no flow for %s", f.App)
	}
	if err := e.Launch(ctx, a); err != nil {
		return err
	}
	s, _, err := e.Reach(ctx, a, []string{"fares"}, vars, reachFares)
	if err != nil {
		return err
	}
	for _, now := range ReadFares(a, s) {
		if now.Label == f.Label && now.Rupee > askAbove {
			yes, err := e.Ask(ctx, e.Lang.sayf(sayFareChanged, a.Name, now.Rupee), "", nil)
			if err != nil {
				return err
			}
			if yes < 0 {
				return ErrDeclined
			}
		}
	}
	v := copyVars(vars)
	v["vehicle"] = f.Label
	_, _, err = e.Reach(ctx, a, []string{"book", "searching", "assigned", "no_driver"}, v, reachBooking)
	return err
}

// errNoDriver: no driver accepted in time.
var errNoDriver = errors.New("no driver accepted")

// awaitDriver waits in the app for a driver, booking again when the driver
// cancels (at most maxRebooks times).
func (e *Engine) awaitDriver(ctx context.Context, f Fare, vars map[string]string, wait time.Duration) (Driver, error) {
	a := e.Lib.App(f.App)
	end := time.Now().Add(wait)
	rebooks := 0
	for time.Now().Before(end) {
		s, def, err := e.Reach(ctx, a, []string{"await", "assigned", "no_driver", "driver_cancelled"}, vars, time.Until(end))
		switch {
		case errors.Is(err, ErrTimeout):
			return Driver{}, errNoDriver
		case err != nil:
			return Driver{}, err
		case def.IsA("assigned"):
			return ReadDriver(s), nil
		case def.IsA("no_driver"), def.IsA("driver_cancelled"):
			if rebooks >= maxRebooks {
				return Driver{}, errNoDriver
			}
			rebooks++
			e.log().Info("flow: booking again", "app", a.Name, "screen", def.Name)
			v := copyVars(vars)
			v["vehicle"] = f.Label
			if _, _, err := e.Reach(ctx, a, []string{"book", "searching", "assigned"}, v, reachBooking); err != nil {
				return Driver{}, err
			}
		}
	}
	return Driver{}, errNoDriver
}

// firstDriver goes round the apps booked until a driver accepts in one,
// and keeps the cheapest that has one.
func (e *Engine) firstDriver(ctx context.Context, rides []Fare, vars map[string]string) (Fare, Driver, error) {
	wait := driverWait
	for _, r := range rides {
		if r.Kind == "cab" {
			wait = cabWait
		}
	}
	end := time.Now().Add(wait)
	for time.Now().Before(end) {
		var got []Fare
		drivers := map[string]Driver{}
		for _, r := range rides {
			a := e.Lib.App(r.App)
			if err := e.Launch(ctx, a); err != nil {
				if errors.Is(err, ErrStopped) {
					return Fare{}, Driver{}, err
				}
				continue
			}
			s, def, err := e.Reach(ctx, a, []string{"await", "assigned", "no_driver", "driver_cancelled"}, vars, pollWait)
			if errors.Is(err, ErrStopped) {
				return Fare{}, Driver{}, err
			}
			if err == nil && def.IsA("assigned") {
				got = append(got, r)
				drivers[r.App] = ReadDriver(s)
			}
		}
		if len(got) > 0 {
			keep := Cheapest(got)[0]
			return keep, drivers[keep.App], nil
		}
	}
	return Fare{}, Driver{}, errNoDriver
}

// errNothingBooked: the app shows no booking to cancel.
var errNothingBooked = errors.New("no booking to cancel")

// cancel cancels a booking for free; when the app shows a fee, it asks the
// person first.
func (e *Engine) cancel(ctx context.Context, f Fare, vars map[string]string) error {
	a := e.Lib.App(f.App)
	if err := e.Launch(ctx, a); err != nil {
		return err
	}
	_, def, err := e.Reach(ctx, a, []string{"cancel", "cancelled", "idle", "cancel_fee", "no_driver", "driver_cancelled"}, vars, reachBooking)
	if err != nil {
		return err
	}
	if def.IsA("no_driver") || def.IsA("driver_cancelled") {
		return errNothingBooked
	}
	if !def.IsA("cancel_fee") {
		return nil
	}
	yes, err := e.Ask(ctx, e.Lang.sayf(sayCancelFee, a.Name), "", nil)
	if err != nil {
		return err
	}
	if yes < 0 {
		e.Key(ctx, "back")
		return ErrDeclined
	}
	_, _, err = e.Reach(ctx, a, []string{"cancel_anyway", "cancelled", "idle"}, vars, reachBooking)
	return err
}

// booked is the summary of a booking: the app and ride, the driver's
// details as the app shows them, and that paying is the person's.
func (e *Engine) booked(f Fare, d Driver, left, cancelled []string) Outcome {
	var parts []string
	te := e.Lang == Telugu
	if d.Name != "" {
		parts = append(parts, pick(te, "డ్రైవర్ "+d.Name, "Driver "+d.Name))
	}
	if d.Plate != "" {
		parts = append(parts, pick(te, "బండి నంబర్ "+d.Plate, "number plate "+d.Plate))
	}
	if d.OTP != "" {
		parts = append(parts, pick(te, "OTP "+spaced(d.OTP), "OTP "+spaced(d.OTP)))
	}
	if d.Min > 0 {
		parts = append(parts, pick(te, strconv.Itoa(d.Min)+" నిమిషాల్లో వస్తారు", "arriving in "+strconv.Itoa(d.Min)+" min"))
	}
	fare := f.Rupee
	if d.Rupee > 0 {
		fare = d.Rupee
	}
	parts = append(parts, pick(te, "ఛార్జి ₹"+strconv.Itoa(fare), "fare ₹"+strconv.Itoa(fare)))
	details := strings.Join(parts, ", ") + "."
	sum := e.Lang.sayf(sayBooked, f.App, f.Label, details)
	if len(cancelled) > 0 {
		sum += " " + e.Lang.sayf(sayCancelledExtra, strings.Join(cancelled, ", "))
	}
	if len(left) > 0 {
		sum += " " + strings.Join(left, " ")
	}
	return Outcome{Done: true, Summary: sum}
}

// spaced reads an OTP digit by digit: "4 8 2 1".
func spaced(s string) string { return strings.Join(strings.Split(s, ""), " ") }

func pick(telugu bool, te, en string) string {
	if telugu {
		return te
	}
	return en
}

func filterApps(apps []*App, names []string) []*App {
	var out []*App
	for _, a := range apps {
		for _, n := range names {
			if strings.EqualFold(a.Name, n) {
				out = append(out, a)
			}
		}
	}
	return out
}

func copyVars(v map[string]string) map[string]string {
	out := make(map[string]string, len(v)+1)
	for k, x := range v {
		out[k] = x
	}
	return out
}
