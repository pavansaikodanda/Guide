package flow

import (
	"context"
	"strings"
	"sync/atomic"
	"time"
)

// Slots are what a small language model on the phone read from a
// request. Its words are checked against the request before Guide uses
// them: a place must be words the person said.
type Slots struct {
	Kind    string `json:"kind"`
	To      string `json:"to"`
	From    string `json:"from"`
	Vehicle string `json:"vehicle"`
	Item    string `json:"item"`
}

// ModelReader reads a request with a language model.
type ModelReader func(ctx context.Context, text string) (Slots, error)

var modelReader atomic.Pointer[ModelReader]

// SetModelReader lets ReadIntent ask a model; nil goes back to rules only.
func SetModelReader(r ModelReader) {
	if r == nil {
		modelReader.Store(nil)
		return
	}
	modelReader.Store(&r)
}

// modelWait is how long a request waits for the model before the rules
// answer alone.
var modelWait = 15 * time.Second

// ReadIntent reads a request by rules, then, for a ride, lets the model
// find the places the rules missed or cut wrong. Without a model, or when
// it fails, it is ParseIntent.
func ReadIntent(ctx context.Context, text string, saved []Saved) Intent {
	in := ParseIntent(text, saved)
	p := modelReader.Load()
	if p == nil || in.Kind == "shop" {
		return in
	}
	ctx, cancel := context.WithTimeout(ctx, modelWait)
	defer cancel()
	s, err := (*p)(ctx, text)
	if err != nil {
		return in
	}
	return withSlots(in, s, text, saved)
}

// withSlots takes the model's places when they are the person's own
// words. The apps and the vehicle stay as the rules read them.
func withSlots(in Intent, s Slots, text string, saved []Saved) Intent {
	if in.Kind == "shop" || s.Kind != "ride" {
		return in
	}
	to, ok := spanIn(s.To, text)
	if !ok {
		return in
	}
	in.Kind = "ride"
	in.To = Resolve(to, saved)
	if from, ok := spanIn(s.From, text); ok && from != to {
		in.From = Resolve(from, saved)
	} else if in.From == in.To {
		in.From = ""
	}
	return in
}

// spanIn trims what says nothing of a place off a span's ends (to, ki,
// from, nunchi, an app, a vehicle, filler) and keeps it only when every
// word left is a word of the request.
func spanIn(span, text string) (string, bool) {
	said := map[string]bool{}
	for _, t := range tokens(text) {
		for _, w := range strings.Fields(t.norm) {
			said[w] = true
			said[Key(Latin(w))] = true
		}
	}
	toks := tokens(span)
	edge := func(t token) bool {
		return isAny(t, filler) || isAny(t, fromAfter) || isAny(t, fromBefore) || isAny(t, toAfter) ||
			isAny(t, toBefore) || wordIn(t, appWords) != "" || wordIn(t, vehicleWords) != ""
	}
	for len(toks) > 0 && edge(toks[0]) {
		toks = toks[1:]
	}
	for len(toks) > 0 && edge(toks[len(toks)-1]) {
		toks = toks[:len(toks)-1]
	}
	if len(toks) == 0 {
		return "", false
	}
	var raw []string
	for _, t := range toks {
		for _, w := range strings.Fields(t.norm) {
			if !said[w] && !said[Key(Latin(w))] {
				return "", false
			}
		}
		raw = append(raw, t.raw)
	}
	return strings.Join(raw, " "), true
}
