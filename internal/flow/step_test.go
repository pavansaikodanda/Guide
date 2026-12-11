package flow

import (
	"context"
	"strings"
	"sync"
	"testing"
)

// picker answers the model's steps in order and keeps the prompts.
type picker struct {
	mu      sync.Mutex
	answers []string
	prompts []string
}

func (p *picker) pick(_ context.Context, prompt string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prompts = append(p.prompts, prompt)
	if len(p.answers) == 0 {
		return "stuck", nil
	}
	a := p.answers[0]
	p.answers = p.answers[1:]
	return a, nil
}

func withPicker(t *testing.T, p *picker) {
	SetStepPicker(p.pick)
	t.Cleanup(func() { SetStepPicker(nil) })
}

// rapidoNew: after the drop, Rapido shows a screen no flow knows, with
// the place to pick and a book button.
func rapidoNew(p *fakePhone) {
	p.next["rapido suggestions|tap|Ameerpet Metro Station, Ameerpet, Hyderabad"] = "rapido new"
	p.add("rapido new", rapido, el("text", "Pick one of these", 540, 300),
		el("button", "Ameerpet Metro Station, Hyderabad", 540, 600),
		el("button", "Pay with UPI", 540, 1900), el("button", "Book now", 540, 2200))
	p.next["rapido new|tap|Ameerpet Metro Station, Hyderabad"] = "rapido fares"
}

func TestModelStepsPastAScreenTheFlowDoesNotKnow(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	rapidoNew(p)
	p.answers = []string{"Rapido Auto ₹95 · 3 min"}
	m := &picker{answers: []string{"tap 1"}}
	withPicker(t, m)
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if !out.Done {
		t.Fatalf("not done: %s\ncalls: %v\nprompts: %q", out.Summary, p.calls, m.prompts)
	}
	if !p.did(`tap rapido new "Ameerpet Metro Station, Hyderabad"`) {
		t.Errorf("the model's tap was not made: %v", p.calls)
	}
	if len(m.prompts) != 1 {
		t.Fatalf("asked the model %d times", len(m.prompts))
	}
	pr := m.prompts[0]
	for _, want := range []string{"App: Rapido", `"Ameerpet"`, `1 button "Ameerpet Metro Station, Hyderabad"`, "Pick one of these"} {
		if !strings.Contains(pr, want) {
			t.Errorf("prompt lacks %q:\n%s", want, pr)
		}
	}
	for _, never := range []string{"Book now", "UPI"} {
		if strings.Contains(pr, never) {
			t.Errorf("the model was shown %q:\n%s", never, pr)
		}
	}
	if len(p.handoffs) != 0 {
		t.Errorf("handed over: %v", p.handoffs)
	}
}

func TestModelStuckLeavesTheAppOutAsBefore(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	rapidoNew(p)
	m := &picker{answers: []string{"stuck"}}
	withPicker(t, m)
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if out.Done || len(p.handoffs) != 0 || len(m.prompts) != 1 {
		t.Fatalf("done %v, handoffs %v, asked %d: %s", out.Done, p.handoffs, len(m.prompts), out.Summary)
	}
	for _, c := range p.calls {
		if strings.HasPrefix(c, "tap rapido new") {
			t.Errorf("acted without the model: %s", c)
		}
	}
}

func TestModelStepsStopRepeatingAndAtTheLimit(t *testing.T) {
	p := newFakePhone(t)
	rapidoTrip(p)
	rapidoNew(p)
	delete(p.next, "rapido new|tap|Ameerpet Metro Station, Hyderabad") // the tap changes nothing
	m := &picker{answers: []string{"tap 1", "tap 1", "tap 1", "tap 1"}}
	withPicker(t, m)
	e := testEngine(t, p)
	out := e.Run(context.Background(), "Book an auto to Ameerpet", nil)
	if out.Done || len(m.prompts) != 3 {
		t.Fatalf("done %v, asked %d times, want 3", out.Done, len(m.prompts))
	}
}

func TestModelNeverSeesWhatBooksPaysOrSignsIn(t *testing.T) {
	s := &Screen{Full: true, Elements: []Element{
		{Ref: 1, Role: "input", Label: "Choose destination"},
		{Ref: 2, Role: "button", Label: "Book Auto"},
		{Ref: 3, Role: "button", Label: "Confirm pickup"},
		{Ref: 4, Role: "button", Label: "Proceed to pay"},
		{Ref: 5, Role: "button", Label: "Cancel"},
		{Ref: 6, Role: "button", Label: "Get OTP"},
		{Ref: 7, Role: "button", Label: "Booking history"},
		{Ref: 8, Role: "button", Label: "Ameerpet Metro"},
		{Ref: 9, Role: "button", Label: "Saved", States: []string{"disabled"}},
		{Ref: 0, Role: "ocr", Label: "₹95"},
		{Ref: 10, Role: "text", Label: "Recent places"},
		{Ref: 11, Role: "button", Label: "బుక్ చేయండి"},
	}}
	var got []string
	for _, el := range choices(s) {
		got = append(got, el.Label)
	}
	want := "Choose destination|Booking history|Ameerpet Metro"
	if strings.Join(got, "|") != want {
		t.Errorf("choices %q, want %s", got, want)
	}
}

func TestParseStep(t *testing.T) {
	vars := map[string]string{"drop": "Ameerpet"}
	for _, c := range []struct {
		out  string
		want step
		ok   bool
	}{
		{"tap 3", step{Kind: "tap", N: 3}, true},
		{" type 1 drop\n", step{Kind: "type", N: 1, Value: "drop"}, true},
		{"type 1 pickup", step{}, false}, // no pick-up was said
		{"tap 9", step{}, false},         // not on the list
		{"tap 0", step{}, false},
		{"back", step{Kind: "back"}, true},
		{"wait", step{Kind: "wait"}, true},
		{"stuck", step{Kind: "stuck"}, true},
		{"book 2", step{}, false},
		{"", step{}, false},
	} {
		got, ok := parseStep(c.out, 4, vars)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%q: got %+v %v, want %+v %v", c.out, got, ok, c.want, c.ok)
		}
	}
}
