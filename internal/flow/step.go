package flow

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// StepPicker asks a language model on the phone what to do on a screen
// that the fixed steps could not move: prompt is the screen as a short
// numbered list (stepPrompt), and the answer is one line: "tap N",
// "type N drop", "type N pickup", "back", "wait" or "stuck".
type StepPicker func(ctx context.Context, prompt string) (string, error)

var stepPicker atomic.Pointer[StepPicker]

// SetStepPicker lets Reach ask a model when its steps run out; nil goes
// back to handing the screen over.
func SetStepPicker(p StepPicker) {
	if p == nil {
		stepPicker.Store(nil)
		return
	}
	stepPicker.Store(&p)
}

const (
	// maxModelSteps is how many steps the model takes in one Reach before
	// the screen is given up as before.
	maxModelSteps = 8
	// maxChoices keeps the list, and so each step, short.
	maxChoices = 30
	maxLabel   = 48
	maxWords   = 8
	maxDone    = 6
)

// stepWait is how long one step waits for the model.
var stepWait = 90 * time.Second

// stepGoals are the goals the model may work toward: the fare list is
// read only. Booking, paying, cancelling and signing in stay on the fixed
// steps and the person's yes.
var stepGoals = map[string]bool{"fares": true}

// neverWords keep a thing off the model's list, whatever else it says:
// paying, signing in, and what reaches someone. bookWords and cancelWords
// keep buttons off too ("Confirm pickup" requests the ride), but not a
// field to type in ("Choose destination").
var (
	neverWords = append(append([]string{"Pay", "UPI", "Wallet", "OTP", "Verify", "Call", "SOS", "Emergency",
		"Share", "Delete", "Remove", "Logout", "Log out", "Subscribe", "Membership", "Tip", "Rate", "Report",
		"చెల్లించు", "రద్దు", "भुगतान"}, payWords...), signinWords...)
	commitWords = append(append([]string{}, bookWords...), cancelWords...)
)

// never reports whether the model must not see el.
func never(el Element) bool {
	if hasWord(el.Label, neverWords) {
		return true
	}
	input := el.Role == "input" || el.Has("editable")
	return !input && hasWord(el.Label, commitWords)
}

// hasWord reports whether label has one of words as a word, or a phrase
// of words.
func hasWord(label string, words []string) bool {
	l := " " + strings.ToLower(wordsOnly(label)) + " "
	for _, w := range words {
		if w = strings.ToLower(wordsOnly(w)); w != "" && strings.Contains(l, " "+w+" ") {
			return true
		}
	}
	return false
}

// wordsOnly turns what is not a letter or a digit into spaces.
func wordsOnly(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r > 0x7f && r != 0xa0)
	}), " ")
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxLabel {
		s = string(r[:maxLabel]) + "…"
	}
	return s
}

// choices are the screen's elements the model may act on, in screen
// order, numbered from 1 by their place in the list.
func choices(s *Screen) []Element {
	var out []Element
	for _, el := range s.Elements {
		if el.Ref == 0 || el.Has("disabled") || never(el) {
			continue
		}
		input := el.Role == "input" || el.Has("editable")
		if strings.TrimSpace(el.Label) == "" && !input {
			continue
		}
		if el.Role == "text" && !el.Has("clickable") {
			continue
		}
		out = append(out, el)
		if len(out) == maxChoices {
			break
		}
	}
	return out
}

// stepPrompt is the screen for the model: what it is after, what it did
// on this screen already, and what it may act on.
func stepPrompt(a *App, s *Screen, cs []Element, vars map[string]string, done []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "App: %s\n", a.Name)
	from := "where the person is now"
	if vars["pickup"] != "" {
		from = strconv.Quote(vars["pickup"])
	}
	fmt.Fprintf(&b, "Goal: show the ride fares from %s to %q.\n", from, vars["drop"])
	if s.Keyboard {
		b.WriteString("The keyboard is open.\n")
	}
	if len(done) > 0 {
		b.WriteString("Done already:\n")
		for _, d := range done {
			fmt.Fprintf(&b, "- %s\n", d)
		}
	}
	b.WriteString("On the screen:\n")
	for i, el := range cs {
		fmt.Fprintf(&b, "%d %s", i+1, el.Role)
		if el.Label != "" {
			fmt.Fprintf(&b, " %q", short(el.Label))
		}
		for _, st := range el.States {
			if st == "focused" || st == "selected" || st == "checked" {
				b.WriteString(" " + st)
			}
		}
		b.WriteByte('\n')
	}
	var words []string
	for _, el := range s.Elements {
		if el.Ref == 0 || el.Role == "text" && !el.Has("clickable") {
			if l := short(el.Label); l != "" && len(words) < maxWords {
				words = append(words, strconv.Quote(l))
			}
		}
	}
	if len(words) > 0 {
		b.WriteString("Words: " + strings.Join(words, ", ") + "\n")
	}
	return b.String()
}

// step is one answer of the model.
type step struct {
	Kind  string // tap, type, back, wait or stuck
	N     int    // the choice, from 1
	Value string // type's var: drop or pickup
}

// parseStep reads an answer; ok is false for anything but a step Guide
// may take on this list.
func parseStep(out string, n int, vars map[string]string) (step, bool) {
	f := strings.Fields(strings.ToLower(out))
	if len(f) == 0 {
		return step{}, false
	}
	switch f[0] {
	case "back", "wait", "stuck":
		return step{Kind: f[0]}, len(f) == 1
	case "tap", "type":
		if len(f) < 2 {
			return step{}, false
		}
		i, err := strconv.Atoi(f[1])
		if err != nil || i < 1 || i > n {
			return step{}, false
		}
		st := step{Kind: f[0], N: i}
		if f[0] == "tap" {
			return st, len(f) == 2
		}
		if len(f) != 3 || f[2] != "drop" && f[2] != "pickup" || vars[f[2]] == "" {
			return step{}, false
		}
		st.Value = f[2]
		return st, true
	}
	return step{}, false
}

// modelSteps is Reach's record of the model's steps.
type modelSteps struct {
	noted bool // said that there is no model
	n     int
	done  []string
	last  string
	same  int
}

// modelStep lets the model take one step on a screen the fixed steps
// gave up: acted says it did, took how long the model thought, which
// Reach adds to its time. Without a model, on another goal, after
// maxModelSteps, or when the model says stuck or answers what Guide may
// not do, it acts on nothing and the screen goes on to the person as
// before.
func (e *Engine) modelStep(ctx context.Context, a *App, s *Screen, goal string, vars map[string]string, ms *modelSteps) (acted bool, took time.Duration, err error) {
	p := stepPicker.Load()
	if p == nil && stepGoals[goal] && !ms.noted {
		// Say so once, for whoever reads the trace.
		ms.noted = true
		e.log().Info("flow: no model on the phone for steps", "app", a.Name)
		if e.trace != nil {
			e.trace.add("no model for steps: it is not downloaded or not loaded, or the phone has the small one")
		}
	}
	if p == nil || !stepGoals[goal] || ms.n >= maxModelSteps || s == nil || !s.Full || vars["drop"] == "" {
		return false, 0, nil
	}
	cs := choices(s)
	if len(cs) == 0 {
		return false, 0, nil
	}
	ms.n++
	prompt := stepPrompt(a, s, cs, vars, ms.done)
	start := time.Now()
	mctx, cancel := context.WithTimeout(ctx, stepWait)
	out, err := (*p)(mctx, prompt)
	cancel()
	took = time.Since(start)
	if ctx.Err() != nil {
		return false, took, ctx.Err()
	}
	out = strings.TrimSpace(out)
	e.log().Info("flow: model step", "app", a.Name, "answer", out, "took", took.Round(100*time.Millisecond), "err", err)
	if e.trace != nil {
		e.trace.add("model step %d (%s): %q err=%v", ms.n, took.Round(100*time.Millisecond), out, err)
	}
	if err != nil {
		return false, took, nil
	}
	st, ok := parseStep(out, len(cs), vars)
	if !ok || st.Kind == "stuck" {
		return false, took, nil
	}
	if out == ms.last {
		ms.same++
	} else {
		ms.last, ms.same = out, 0
	}
	if ms.same >= 2 {
		// The same step three times: it changes nothing.
		return false, took, nil
	}
	var line string
	switch st.Kind {
	case "tap":
		el := cs[st.N-1]
		line = fmt.Sprintf("tapped %d %q", st.N, short(el.Label))
		_, err = e.Tap(ctx, el, a.Name+": "+short(el.Label))
	case "type":
		el := cs[st.N-1]
		line = fmt.Sprintf("typed the %s into %d", st.Value, st.N)
		_, err = e.Type(ctx, el.Ref, vars[st.Value], false)
	case "back":
		line = "pressed back"
		err = e.Key(ctx, "back")
	case "wait":
		line = "waited"
		e.sleep(ctx)
	}
	if errors.Is(err, errTapNotDone) {
		line += " (it did not work)"
		err = nil
	}
	if err != nil {
		return false, took, err
	}
	ms.done = append(ms.done, line)
	if len(ms.done) > maxDone {
		ms.done = ms.done[len(ms.done)-maxDone:]
	}
	return true, took, nil
}
