package flow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Tools calls a phone_* tool and returns its result's text, as a model
// would read it. The pilot's task loop (internal/pilot) is one.
type Tools interface {
	Call(ctx context.Context, name string, args map[string]any) (string, error)
}

// Why a flow stopped.
var (
	ErrStopped  = errors.New("stopped")          // the person stopped the task
	ErrDeclined = errors.New("declined")         // the person said no
	ErrSignIn   = errors.New("needs sign-in")    // the app asks the person to sign in
	ErrOffline  = errors.New("no network")       // the phone has no internet
	ErrMissing  = errors.New("app not on phone") // the app is not installed
	ErrGaveUp   = errors.New("gave up")          // a screen Guide does not know, more than once
	ErrTimeout  = errors.New("timed out")
)

// Engine runs flows on a phone through the phone_* tools: it reads the
// screen, clears what gets in the way, finds which of the app's screens it
// is, and does that screen's steps toward the goal, until the goal's
// screen shows. Everything it does goes through the gateway, so the
// person's rules, cards and Stop work as they do for the AI.
type Engine struct {
	T      Tools
	Device string
	Lib    *Library
	Lang   Lang
	// Log gets a line per step; DumpDir, when set, gets the screen a step
	// failed on (the screen-dump debug mode, docs/FLOWS.md).
	Log     *slog.Logger
	DumpDir string
	// Said brings the person's messages during the task.
	Said <-chan string

	// Poll is how long to wait before reading a screen that is still
	// loading again; tests make it short.
	Poll time.Duration

	saved    []Saved
	handoffs int
	offline  int
	steps    []string // what was done, for the summary when it fails

	// collecting: the flow is reading the fares of each app before the
	// person picks, so an app it cannot get through is left out (CantDrive)
	// rather than handed to the person: the other apps go on.
	collecting bool
	// tries is how many times in a row the screen being acted on came back
	// as it was: the second try takes another way where a screen has one.
	tries int
	// lastTap says why the last tap was not done, for the dump.
	lastTap string
	// picked: the places (drop, pickup) whose suggestion was tapped in this
	// Reach. A field that shows one again is not typed into again: the
	// app is still on its way to the next screen.
	picked map[string]bool
	// trace is this run's record, saved to DumpDir at the end: every
	// screen the flow told apart and every action with its answer, so a
	// run that went wrong on a phone can be fixed from it (trace.go).
	trace *tracer
}

// CantDrive: while reading fares, a screen of an app that Guide could not
// get past. The app is left out and the others go on. Nothing is the
// person's to do.
type CantDrive struct {
	App   string
	Why   string
	Stuck bool // the screen was known, but nothing Guide did changed it
}

func (c *CantDrive) Error() string { return c.App + ": " + c.Why }

// errTapNotDone: the gateway did not do a tap (the element was gone, or
// the point was refused), so the screen stays as it was.
var errTapNotDone = errors.New("the tap was not done")

// maxTries is how many times in a row Guide acts on a screen that stays
// as it was before it gives the screen up.
const maxTries = 3

// maxHandoffs is how often the person may be handed a screen Guide does
// not know in one task before it ends.
const maxHandoffs = 3

func (e *Engine) log() *slog.Logger {
	if e.Log != nil {
		return e.Log
	}
	return slog.Default()
}

func (e *Engine) poll() time.Duration {
	if e.Poll > 0 {
		return e.Poll
	}
	return 1500 * time.Millisecond
}

// call calls a tool and reads its result. It repeats a call that waits for
// the person (approval_pending) until they answer, and when they took the
// phone over, it waits until they hand it back (Resumed).
func (e *Engine) call(ctx context.Context, name string, args map[string]any) (*Screen, error) {
	if args == nil {
		args = map[string]any{}
	}
	if e.Device != "" {
		args["device"] = e.Device
	}
	for {
		if ctx.Err() != nil {
			return nil, ErrStopped
		}
		text, err := e.T.Call(ctx, name, args)
		if err != nil {
			e.traceCall(name, args, nil, err)
			if ctx.Err() != nil {
				return nil, ErrStopped
			}
			return nil, err
		}
		s := Parse(text)
		e.traceCall(name, args, s, nil)
		switch s.Status {
		case "approval_pending":
			if s.Approval == "" {
				return s, fmt.Errorf("%s: approval_pending without an approval_id", name)
			}
			args["approval_id"] = s.Approval
			continue
		case "stopped":
			return s, ErrStopped
		case "user_took_over", "paused":
			if name == "phone_handoff" {
				return s, nil
			}
			note, err := e.Handoff(ctx, e.Lang.say(sayTookOver))
			if err != nil {
				return s, err
			}
			return s, &Resumed{Note: note}
		}
		return s, nil
	}
}

// Resumed: the person took the phone over and handed it back, with what
// they said. The flow reads the screen again and carries on from there.
type Resumed struct{ Note string }

func (r *Resumed) Error() string { return "the person handed the phone back: " + r.Note }

// Observe reads the whole screen, with resource ids.
func (e *Engine) Observe(ctx context.Context, waitMS int) (*Screen, error) {
	args := map[string]any{"ids": true}
	if waitMS > 0 {
		args["wait_ms"] = waitMS
	}
	s, err := e.call(ctx, "phone_observe", args)
	if err != nil {
		return s, err
	}
	if s.Error != "" {
		return s, fmt.Errorf("phone_observe: %s: %s", s.Error, s.Message)
	}
	return s, nil
}

// Tap taps an element by its ref, or at its centre when it has none.
func (e *Engine) Tap(ctx context.Context, el Element, why string) (*Screen, error) {
	args := map[string]any{"intent": why}
	if el.Ref != 0 {
		args["ref"] = el.Ref
	} else {
		args["x"], args["y"] = el.X, el.Y
	}
	e.note("tap %q", el.Label)
	s, err := e.call(ctx, "phone_tap", args)
	if err == nil && el.Ref != 0 && (el.X != 0 || el.Y != 0) && (s.Status == "stale" || s.Error == "not_found") {
		// The screen moved on since it was read (a live map, a carousel):
		// the element is where it was, so tap there.
		e.log().Info("flow: tap again by point", "label", el.Label, "status", s.Status, "message", firstLine(s.Message))
		pt := map[string]any{"intent": why, "x": el.X, "y": el.Y}
		s, err = e.call(ctx, "phone_tap", pt)
	}
	if err != nil {
		return s, err
	}
	switch {
	case s.Status == "approval_denied":
		return s, ErrDeclined
	case s.Status == "blocked_by_policy":
		return s, fmt.Errorf("%w: %s", ErrDeclined, s.Message)
	case s.Error != "" || s.Status == "stale":
		code := s.Error
		if code == "" {
			code = s.Status
		}
		e.lastTap = fmt.Sprintf("tap %q: %s: %s", el.Label, code, firstLine(s.Message))
		e.log().Warn("flow: tap not done", "label", el.Label, "code", code, "message", s.Message)
		return s, fmt.Errorf("%w: %s", errTapNotDone, e.lastTap)
	}
	return s, nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// Type types text into a field (ref 0: the focused one).
func (e *Engine) Type(ctx context.Context, ref int, text string, submit bool) (*Screen, error) {
	args := map[string]any{"text": text}
	if ref != 0 {
		args["ref"] = ref
	}
	if submit {
		args["submit"] = true
	}
	e.note("type %q", text)
	return e.call(ctx, "phone_type", args)
}

// Key presses a key.
func (e *Engine) Key(ctx context.Context, key string) error {
	e.note("key %s", key)
	_, err := e.call(ctx, "phone_key", map[string]any{"key": key})
	return err
}

// Launch opens an app; ErrMissing when it is not on the phone.
func (e *Engine) Launch(ctx context.Context, a *App) error {
	e.note("open %s", a.Name)
	s, err := e.call(ctx, "phone_launch", map[string]any{"app": a.Package})
	if err != nil {
		return err
	}
	switch {
	case s.Error == "not_found":
		return ErrMissing
	case s.Status == "approval_denied", s.Status == "blocked_by_policy", s.Error == "scope_denied":
		return ErrDeclined
	case s.Error != "":
		return fmt.Errorf("phone_launch %s: %s: %s", a.Name, s.Error, s.Message)
	}
	return nil
}

// WaitFor waits up to timeout for one of the texts.
func (e *Engine) WaitFor(ctx context.Context, texts []string, timeout time.Duration) (bool, error) {
	ms := int(timeout / time.Millisecond)
	ms = max(1000, min(ms, 45000))
	if len(texts) > 10 {
		texts = texts[:10]
	}
	s, err := e.call(ctx, "phone_wait_for", map[string]any{"any": texts, "timeout_ms": ms})
	if err != nil {
		return false, err
	}
	return s.Matched != nil && *s.Matched, nil
}

// Ask puts a choice card to the person: their pick's index, or -1 when
// they said no to all.
func (e *Engine) Ask(ctx context.Context, summary, details string, options []string) (int, error) {
	if len(options) == 1 {
		// A choice card takes two answers or more: one is a yes or no on
		// it, the question kept as its detail.
		details = strings.TrimSpace(summary + "\n" + details)
		summary = e.Lang.sayf(sayThisOne, options[0])
		options = nil
	}
	args := map[string]any{"summary": summary}
	if details != "" {
		args["details"] = details
	}
	if len(options) > 0 {
		args["options"] = options
	}
	s, err := e.call(ctx, "phone_request_approval", args)
	if err != nil {
		return -1, err
	}
	if s.Error != "" {
		return -1, fmt.Errorf("phone_request_approval: %s: %s", s.Error, s.Message)
	}
	if s.Status == "approval_denied" || s.Decision == "deny" {
		return -1, nil
	}
	if len(options) == 0 {
		return 0, nil
	}
	for i, o := range options {
		if strings.TrimSpace(o) == strings.TrimSpace(s.Note) {
			return i, nil
		}
	}
	// The card answered yes without an option: the first.
	return 0, nil
}

// AskRides asks the person to pick one of the rides, or with one ride
// whether to book it: the pick's index, -1 when they said no, or all true
// when they picked "all of them" (the rides marked All). Guide's gateway
// writes the buttons, and the pick lets that booking (or one in each app
// for all of them) through without another card.
func (e *Engine) AskRides(ctx context.Context, summary, details string, choices []rideChoice) (i int, all bool, err error) {
	rides := make([]map[string]any, len(choices))
	for i, c := range choices {
		rides[i] = map[string]any{"app": c.App, "ride": c.Label, "fare": c.Rupee}
		if c.Min > 0 {
			rides[i]["min"] = c.Min
		}
		if c.Tag != "" && len(choices) > 1 {
			rides[i]["tag"] = c.Tag
		}
		if c.All {
			rides[i]["all"] = true
		}
	}
	args := map[string]any{"summary": summary, "rides": rides}
	if details != "" {
		args["details"] = details
	}
	s, err := e.call(ctx, "phone_request_approval", args)
	if err != nil {
		return -1, false, err
	}
	if s.Error != "" {
		return -1, false, fmt.Errorf("phone_request_approval: %s: %s", s.Error, s.Message)
	}
	if s.Status == "approval_denied" || s.Decision == "deny" {
		return -1, false, nil
	}
	if len(choices) == 1 {
		return 0, false, nil
	}
	note := strings.TrimSpace(s.Note)
	for i, c := range choices {
		if c.label() == note {
			return i, false, nil
		}
	}
	if strings.HasPrefix(note, allPrefix) && len(allOf(choices)) >= 2 {
		return -1, true, nil
	}
	return -1, false, fmt.Errorf("phone_request_approval: the pick %q is none of the rides", s.Note)
}

// AskPlan asks the person once to allow booking on several apps (the
// gateway's ride plan): true on yes.
func (e *Engine) AskPlan(ctx context.Context, summary string, apps []string, maxFare, maxBookings int) (bool, error) {
	s, err := e.call(ctx, "phone_request_approval", map[string]any{
		"summary":   summary,
		"ride_plan": map[string]any{"apps": apps, "max_fare": maxFare, "max_bookings": maxBookings},
	})
	if err != nil {
		return false, err
	}
	return s.Status != "approval_denied" && s.Decision != "deny" && s.Error == "", nil
}

// Handoff hands the phone to the person and waits until they hand it back:
// what they said, if anything.
func (e *Engine) Handoff(ctx context.Context, reason string) (string, error) {
	e.note("hand over: %s", reason)
	if e.trace != nil {
		e.trace.add("hand over: %s", reason)
		e.saveTrace(e.trace)
	}
	s, err := e.call(ctx, "phone_handoff", map[string]any{"reason": reason})
	if err != nil {
		return "", err
	}
	if s.Status == "approval_denied" {
		return "", ErrStopped
	}
	return s.Note, nil
}

// Reach does the app's steps until one of the goals' screens shows, and
// returns it with the screen it is. vars fill the steps' ${…}.
func (e *Engine) Reach(ctx context.Context, a *App, goals []string, vars map[string]string, timeout time.Duration) (*Screen, *ScreenDef, error) {
	deadline := time.Now().Add(timeout)
	visits := map[string]int{}
	unknown := 0
	last := "" // the screen acted on last
	reopened := 0
	e.tries = 0
	e.picked = map[string]bool{}
	// model: where the fixed steps run out, the model on the phone, if
	// there is one, takes a step (step.go) before the screen is given up.
	// Its thinking time does not count against timeout.
	var ms modelSteps
	model := func(s *Screen) (bool, error) {
		acted, took, err := e.modelStep(ctx, a, s, goals[0], vars, &ms)
		deadline = deadline.Add(took)
		return acted, err
	}
	for {
		if time.Now().After(deadline) {
			s, _ := e.Observe(ctx, 0)
			e.dump(s, a, "timed out reaching "+strings.Join(goals, "/"))
			return s, nil, ErrTimeout
		}
		s, err := e.Observe(ctx, 0)
		if r := (*Resumed)(nil); errors.As(err, &r) {
			visits, unknown, last, e.tries = map[string]int{}, 0, "", 0
			continue
		}
		if err != nil {
			return s, nil, err
		}
		def := a.Identify(s)
		e.traceScreen(a, s, def, goals)
		if done, err := e.interrupt(ctx, a, s, def); err != nil {
			return s, def, err
		} else if done {
			continue
		}
		if def == nil && reopened < maxReopen && elsewhere(a, s) {
			// Guide's own screen, or another app, is in front: the app went
			// behind it (a card or the request left in front, or the app
			// closed). Open it again before calling the screen unknown.
			reopened++
			e.note("%s is not in front (%s): open it again", a.Name, s.App)
			if err := e.Launch(ctx, a); err != nil {
				return s, nil, err
			}
			e.sleep(ctx)
			continue
		}
		if def == nil {
			// Still loading, or a screen Guide does not know: look twice more
			// before handing it over.
			unknown++
			if unknown < 3 {
				e.sleep(ctx)
				continue
			}
			if acted, err := model(s); err != nil {
				return s, nil, err
			} else if acted {
				unknown = 2 // the next unknown screen goes to the model at once
				e.sleep(ctx)
				continue
			}
			if err := e.unknownScreen(ctx, a, s, "a screen the flow does not know"); err != nil {
				return s, nil, err
			}
			visits, unknown, last, e.tries = map[string]int{}, 0, "", 0
			continue
		}
		unknown = 0
		for _, g := range goals {
			if def.IsA(g) {
				return s, def, nil
			}
		}
		acts, ok := def.actions(goals[0])
		if !ok {
			if acted, err := model(s); err != nil {
				return s, def, err
			} else if acted {
				e.sleep(ctx)
				continue
			}
			if err := e.unknownScreen(ctx, a, s, "screen "+def.Name+" has no step toward "+goals[0]); err != nil {
				return s, def, err
			}
			visits = map[string]int{}
			continue
		}
		waiting := len(acts) == 1 && acts[0].Wait > 0
		visits[def.Name]++
		// The same screen again right after acting on it: what was done
		// changed nothing (a tap the app ignored, or not done). Try another
		// way (do reads e.tries) before giving the screen up.
		if !waiting && def.Name == last {
			e.tries++
		} else {
			e.tries = 0
		}
		last = def.Name
		if !waiting && (e.tries >= maxTries || visits[def.Name] > 6) {
			why := fmt.Sprintf("stuck on screen %s: it stayed the same after %d tries", def.Name, e.tries+1)
			if e.lastTap != "" {
				why += "; last tap not done: " + e.lastTap
			}
			if acted, err := model(s); err != nil {
				return s, def, err
			} else if acted {
				visits, last, e.tries = map[string]int{}, "", 0
				e.sleep(ctx)
				continue
			}
			if err := e.stuck(ctx, a, s, why); err != nil {
				return s, def, err
			}
			visits, last, e.tries = map[string]int{}, "", 0
			continue
		}
		e.log().Info("flow step", "app", a.Name, "screen", def.Name, "goal", goals[0], "try", e.tries+1)
		if err := e.do(ctx, a, s, def, acts, vars); err != nil {
			var r *Resumed
			if errors.As(err, &r) {
				visits, last, e.tries = map[string]int{}, "", 0
				continue
			}
			if errors.Is(err, errTapNotDone) {
				// Read the screen again and try again, another way.
				continue
			}
			if errors.Is(err, errNotThere) {
				if acted, err := model(s); err != nil {
					return s, def, err
				} else if acted {
					visits, last, e.tries = map[string]int{}, "", 0
					e.sleep(ctx)
					continue
				}
				if err := e.unknownScreen(ctx, a, s, err.Error()); err != nil {
					return s, def, err
				}
				visits, last, e.tries = map[string]int{}, "", 0
				continue
			}
			return s, def, err
		}
	}
}

// errNotThere: a step's button is not on the screen.
var errNotThere = errors.New("not on the screen")

// do runs a screen's steps.
func (e *Engine) do(ctx context.Context, a *App, s *Screen, def *ScreenDef, acts []Action, vars map[string]string) error {
	last := Element{}
	for i, act := range acts {
		if act.If != "" && vars[act.If] == "" || act.Unless != "" && vars[act.Unless] != "" {
			continue
		}
		var err error
		switch {
		case act.Tap != nil:
			el, ok := Find(s, *act.Tap)
			if !ok && s.Keyboard {
				// The keyboard may cover it: put the keyboard away.
				if err := e.Key(ctx, "back"); err != nil {
					return err
				}
				if s, err = e.Observe(ctx, 0); err != nil {
					return err
				}
				el, ok = Find(s, *act.Tap)
			}
			if !ok {
				if act.Optional {
					break
				}
				return fmt.Errorf("%s: %w: %s", def.Name, errNotThere, targetText(*act.Tap))
			}
			_, err = e.Tap(ctx, el, a.Name+": "+def.Name)
			last = el
		case act.Type != "":
			ref := 0
			if act.Into != nil {
				el, ok := Find(s, *act.Into)
				if !ok {
					return fmt.Errorf("%s: %w: field %s", def.Name, errNotThere, targetText(*act.Into))
				}
				ref, last = el.Ref, el
				if v := varName(act.Type); e.picked[v] && holdsPlace(el.Label, vars[v]) {
					// The suggestion was tapped and the field now says the
					// place (Uber): typing it again only starts over.
					e.log().Info("flow: the field already says the place; waiting for the next screen", "screen", def.Name, "field", el.Label)
					_, err := e.Observe(ctx, 2500)
					return err
				}
			}
			_, err = e.Type(ctx, ref, fill(act.Type, vars), act.Submit)
		case act.Key != "":
			err = e.Key(ctx, act.Key)
		case act.Pick != "" && act.Sure && e.tries > 0:
			// Tapping the place itself changed nothing: take the next way
			// (the search).
			e.log().Info("flow: the place's row changed nothing; searching instead", "screen", def.Name)
		case act.Pick != "" && act.Sure:
			var tapped bool
			if tapped, err = e.surePick(ctx, s, act, vars[act.Pick]); err == nil && tapped {
				e.markPicked(act.Pick)
				return nil
			}
		case act.Pick != "":
			if err = e.pickPlace(ctx, act, vars[act.Pick], last); err == nil {
				e.markPicked(act.Pick)
			}
		case act.Vehicle:
			err = e.tapVehicle(ctx, a, s, vars["vehicle"])
		}
		if err != nil {
			return err
		}
		if act.Wait > 0 {
			if _, err := e.Observe(ctx, act.Wait); err != nil {
				return err
			}
		}
		if (act.Tap != nil || act.Type != "" || act.Key != "") && i < len(acts)-1 {
			// The next step reads the screen the last one left.
			ns, err := e.Observe(ctx, 0)
			if err != nil {
				return err
			}
			s = ns
		}
	}
	return nil
}

func (e *Engine) markPicked(v string) {
	if e.picked == nil {
		e.picked = map[string]bool{}
	}
	e.picked[v] = true
}

// varName is the var a text names when it is only that var: "${drop}" is
// drop.
func varName(text string) string {
	if strings.HasPrefix(text, "${") && strings.HasSuffix(text, "}") {
		return text[2 : len(text)-1]
	}
	return ""
}

// holdsPlace reports whether a field's text is the place: every word of a
// one-word place, two or more words of a longer one.
func holdsPlace(label, place string) bool {
	if place == "" {
		return false
	}
	sc := PlaceScore(place, label)
	return sc >= 2 || sc == 1 && len(strings.Fields(Norm(Latin(place)))) == 1
}

// pickPlace taps the suggestion that is the place, below the field typed
// into (or among the ones the action names), asking the person when two
// fit as well or none fits well.
func (e *Engine) pickPlace(ctx context.Context, act Action, place string, field Element) error {
	if place == "" {
		return nil
	}
	for try := 0; ; try++ {
		s, err := e.Observe(ctx, 1500)
		if err != nil {
			return err
		}
		var cands []Element
		if act.Among != nil {
			cands = FindAll(s, *act.Among)
		} else {
			// Typing may open a search of its own, its field elsewhere: the
			// suggestions are below the field being typed in now.
			top := field.Y
			for _, el := range s.Elements {
				if el.Role == "input" && el.Has("focused") {
					top = el.Y
					break
				}
			}
			for _, el := range s.Elements {
				if el.Label == "" || el.Has("editable") || el.Y <= top || el.Role == "image" || el.Role == "ocr" {
					continue
				}
				cands = append(cands, el)
			}
		}
		// The apps list their best match first: among the suggestions that
		// have every word of the place, the first; else the one that fits
		// best, when only one does.
		full := len(strings.Fields(Norm(Latin(place)))) + 1
		best, second, bi := 0, 0, -1
		for i, c := range cands {
			sc := PlaceScore(place, c.Label)
			switch {
			case sc > best:
				best, second, bi = sc, best, i
			case sc > second:
				second = sc
			}
		}
		if bi >= 0 && (best >= full || best >= 2 && best > second) {
			_, err := e.Tap(ctx, cands[bi], "the place "+place)
			return err
		}
		if len(cands) == 0 || bi < 0 {
			if try < 2 {
				continue // the suggestions are still coming
			}
			return fmt.Errorf("%w: no suggestion for %s", errNotThere, place)
		}
		// Not clear: the person picks, from the first suggestions.
		var opts []string
		var els []Element
		for _, c := range cands {
			if PlaceScore(place, c.Label) == 0 && len(opts) >= 2 {
				continue
			}
			opts = append(opts, oneLine(c.Label, 60))
			els = append(els, c)
			if len(opts) == 5 {
				break
			}
		}
		if len(opts) < 2 {
			_, err := e.Tap(ctx, els[0], "the place "+place)
			return err
		}
		i, err := e.Ask(ctx, e.Lang.sayf(sayWhichPlace, place), "", opts)
		if err != nil {
			return err
		}
		if i < 0 {
			return ErrDeclined
		}
		_, err = e.Tap(ctx, els[i], "the place "+place)
		return err
	}
}

// surePick taps, among the places listed below the element act.Below
// finds (an app's recent and saved places under its search bar), the one
// that has all of the place, when exactly one does; it reports whether it
// tapped. It never asks: when it is not sure, the search does the rest.
func (e *Engine) surePick(ctx context.Context, s *Screen, act Action, place string) (bool, error) {
	if place == "" || vaguePlace(place) {
		return false, nil
	}
	top := -1
	if act.Below != nil {
		b, ok := Find(s, *act.Below)
		if !ok {
			return false, nil
		}
		top = b.Y
	}
	var hit []Element
	for _, el := range s.Elements {
		if el.Label == "" || el.Y <= top || el.Has("editable") || el.Role == "input" || el.Role == "image" || el.Role == "ocr" {
			continue
		}
		if placeCovers(place, el.Label) {
			hit = append(hit, el)
		}
	}
	if len(hit) != 1 {
		return false, nil
	}
	_, err := e.Tap(ctx, hit[0], "the place "+place)
	return err == nil, err
}

// tapVehicle taps the fare list's row of the vehicle.
func (e *Engine) tapVehicle(ctx context.Context, a *App, s *Screen, vehicle string) error {
	for _, f := range ReadFares(a, s) {
		if f.Kind == vehicle || strings.EqualFold(f.Label, vehicle) {
			_, err := e.Tap(ctx, f.El, a.Name+": "+f.Label)
			return err
		}
	}
	return fmt.Errorf("%w: no %s in the fare list", errNotThere, vehicle)
}

// stuck gives up a known screen that nothing Guide did changed: as
// unknownScreen, but the app is left out as stuck while reading fares.
func (e *Engine) stuck(ctx context.Context, a *App, s *Screen, why string) error {
	if e.collecting {
		e.dump(s, a, why)
		return &CantDrive{App: a.Name, Why: why, Stuck: true}
	}
	return e.unknownScreen(ctx, a, s, why)
}

// maxReopen is how often Reach opens the app again when another screen is
// in front of it.
const maxReopen = 2

// ownScreenRule is the gateway's rule that hides Guide's own screens
// (policy.RulePinkyApps).
const ownScreenRule = "Guide's own apps"

// overApps sit over the app they serve (a permission or location dialog):
// opening the app again would not move them.
var overApps = map[string]bool{
	"android": true, "com.android.systemui": true, "com.google.android.gms": true,
	"com.android.permissioncontroller": true, "com.google.android.permissioncontroller": true,
}

// elsewhere reports whether the screen in front is not the app a's, in a
// way that opening a again fixes: Guide's own screen, which the gateway
// hides, or another app such as the home screen. A screen hidden by any
// other rule (a payment app, an app the person blocked) is the person's.
func elsewhere(a *App, s *Screen) bool {
	if a == nil || s == nil || a.Package == "" {
		return false
	}
	if s.AppID == "" {
		return s.App == "blocked app" && strings.Contains(s.Message, ownScreenRule)
	}
	return s.AppID != a.Package && !overApps[s.AppID]
}

// unknownScreen hands the person a screen the flow does not know: it never
// guesses. They carry on themselves and hand it back (Resume), and the flow
// reads the screen again.
func (e *Engine) unknownScreen(ctx context.Context, a *App, s *Screen, why string) error {
	e.dump(s, a, why)
	if e.collecting {
		return &CantDrive{App: a.Name, Why: why}
	}
	e.handoffs++
	if e.handoffs > maxHandoffs {
		return ErrGaveUp
	}
	_, err := e.Handoff(ctx, e.Lang.say(sayTakeItFromHere))
	return err
}

// dump keeps the screen a step failed on, for whoever fixes the flow: in
// the log, and in DumpDir when set.
func (e *Engine) dump(s *Screen, a *App, why string) {
	name := ""
	if a != nil {
		name = a.Name
	}
	text := dumpText(s)
	e.log().Warn("flow: screen dump", "app", name, "why", why, "screen", text)
	if e.DumpDir == "" {
		return
	}
	if err := os.MkdirAll(e.DumpDir, 0o700); err != nil {
		return
	}
	f := filepath.Join(e.DumpDir, time.Now().Format("20060102-150405")+"-"+safeName(name)+".txt")
	os.WriteFile(f, []byte("app: "+name+"\nwhy: "+why+"\n\n"+text+"\n"), 0o600)
}

// dumpText is the screen as the flow saw it, one element a line with its
// id: what a flow's targets are written from.
func dumpText(s *Screen) string {
	if s == nil {
		return "(no screen)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "app %s (%s) %dx%d keyboard=%v\n", s.App, s.AppID, s.Width, s.Height, s.Keyboard)
	if s.Message != "" {
		fmt.Fprintf(&b, "note %q\n", firstLine(s.Message))
	}
	for _, ev := range s.Events {
		fmt.Fprintf(&b, "event %q\n", ev)
	}
	for _, el := range s.Elements {
		fmt.Fprintf(&b, "[%d] %s %q @%d,%d", el.Ref, el.Role, el.Label, el.X, el.Y)
		for _, st := range el.States {
			b.WriteString(" " + st)
		}
		if el.ID != "" {
			b.WriteString(" id=" + el.ID)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func safeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "screen"
	}
	return b.String()
}

func (e *Engine) sleep(ctx context.Context) {
	select {
	case <-time.After(e.poll()):
	case <-ctx.Done():
	}
}

func (e *Engine) note(format string, args ...any) {
	e.steps = append(e.steps, fmt.Sprintf(format, args...))
	e.log().Debug("flow: " + fmt.Sprintf(format, args...))
}

func targetText(t Target) string {
	var parts []string
	if len(t.ID) > 0 {
		parts = append(parts, "id "+strings.Join(t.ID, "|"))
	}
	if len(t.Text) > 0 {
		parts = append(parts, strconv.Quote(strings.Join(t.Text, "|")))
	}
	if t.Role != "" {
		parts = append(parts, t.Role)
	}
	return strings.Join(parts, " ")
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
