// Package llm runs an open language model on the phone itself, with
// llama.cpp, to read what a person asked for when Guide's rules can't
// (internal/flow, ReadIntent), and to pick a step in a ride app where the
// fixed steps run out on the way to the fares (Step; internal/flow,
// step.go). Nothing leaves the phone: the model file is downloaded once
// (Fetch) and runs on the phone's CPU.
//
// The model runs only in a core built with the llm build tag and linked
// against llama.cpp (scripts/androidcore.sh). Without it, Open says
// ErrUnavailable and Guide reads requests with its rules alone.
package llm

import (
	"context"
	"errors"
)

// ErrUnavailable: this core has no llama.cpp in it.
var ErrUnavailable = errors.New("llm: this build has no on-device model")

// Model is a loaded model. Complete is safe to call from one goroutine at
// a time; Reader serialises its calls.
type Model interface {
	// Complete continues the prompt (after the system prompt that Open
	// was given) with output that the GBNF grammar allows, up to max
	// tokens.
	Complete(ctx context.Context, prompt, grammar string, max int) (string, error)
	Close()
}
