package llm

import (
	"context"
	"strings"
)

// The step prompt: the model takes one step in a ride app toward the
// fares, from a short numbered list of the screen's buttons and fields
// that Guide has already cut down (internal/flow, step.go). Guide checks
// the answer again before it acts on it.
const stepSystem = `You work a ride app on an Android phone for an older person in Hyderabad, India, one step at a time. The only goal is to see the fares for their ride. You never book, pay, cancel or sign in: those buttons are not on the list.
Each turn you get the app, the goal, the steps already done, and the screen's buttons and fields, numbered. Reply with one step and nothing else:
- tap N: tap thing N.
- type N drop: type the drop place into field N. type N pickup: type the pick-up place into field N.
- back: go back one screen.
- wait: the screen is still loading.
- stuck: nothing on the list moves toward the fares.
Ride apps work like this: tap the "Where to?" or drop field, type the drop place, then tap the search result that best matches the drop place. When a pick-up place is given, set it the same way. The fares show once the places are set. Close a popup or an offer with its close, skip or not now button. Never do a step again that did not work.`

var stepExamples = [][2]string{
	{`App: Uber
Goal: show the ride fares from where the person is now to "Ameerpet".
On the screen:
1 button "Menu"
2 button "Where to?"
3 button "Ride"
4 button "Package"
Words: "Suggestions"`, "tap 2"},
	{`App: Uber
Goal: show the ride fares from where the person is now to "Ameerpet".
The keyboard is open.
Done already:
- tapped 2 "Where to?"
On the screen:
1 button "Back"
2 input "Current location"
3 input "Where to?" focused
4 button "Set location on map"`, "type 3 drop"},
	{`App: Ola
Goal: show the ride fares from where the person is now to "Ameerpet".
The keyboard is open.
Done already:
- typed the drop into 2
On the screen:
1 input "Current location"
2 input "Ameerpet" focused
3 button "Ameerpet Metro Station, Ameerpet, Hyderabad"
4 button "Ameerpet, Hyderabad, Telangana"
5 button "Select on map"`, "tap 3"},
	{`App: Rapido
Goal: show the ride fares from where the person is now to "Ameerpet".
On the screen:
1 button "Close"
2 button "Try Rapido Parcel"
Words: "Send anything across the city"`, "tap 1"},
}

// stepGrammar allows only the steps above.
const stepGrammar = `root ::= "tap " num | "type " num " " ("drop" | "pickup") | "back" | "wait" | "stuck"
num ::= [1-9] | [1-9] [0-9]
`

// maxStepTokens is enough for the longest step.
const maxStepTokens = 12

// maxStepPrompt keeps a screen with long labels from filling the context.
const maxStepPrompt = 3000

// StepPrefix is the part of every step prompt that never changes.
func StepPrefix() string {
	var b strings.Builder
	b.WriteString(turn("system", stepSystem))
	for _, e := range stepExamples {
		b.WriteString(turn("user", e[0]))
		b.WriteString(turn("assistant", e[1]))
	}
	return b.String()
}

// Step asks the model for one step on the screen that screen describes.
func Step(ctx context.Context, m Model, screen string) (string, error) {
	screen = strings.NewReplacer("<|", "< |", "|>", "| >").Replace(strings.TrimSpace(screen))
	if len(screen) > maxStepPrompt {
		screen = strings.ToValidUTF8(screen[:maxStepPrompt], "")
	}
	out, err := m.Complete(ctx, turn("user", screen)+"<|im_start|>assistant\n<think>\n\n</think>\n\n", stepGrammar, maxStepTokens)
	return strings.TrimSpace(out), err
}
