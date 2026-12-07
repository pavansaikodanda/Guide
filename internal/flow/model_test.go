package flow

import (
	"context"
	"errors"
	"testing"
)

func withModel(t *testing.T, r ModelReader) {
	SetModelReader(r)
	t.Cleanup(func() { SetModelReader(nil) })
}

func reads(s Slots, err error) ModelReader {
	return func(context.Context, string) (Slots, error) { return s, err }
}

func TestModelFindsThePlaceTheRulesMissed(t *testing.T) {
	text := "my daughter stays near Inorbit mall, can you get me an auto there"
	withModel(t, reads(Slots{Kind: "ride", To: "Inorbit mall", Vehicle: "auto"}, nil))
	in := ReadIntent(context.Background(), text, nil)
	if in.Kind != "ride" || in.Vehicle != "auto" || in.To == "" {
		t.Fatalf("got %+v", in)
	}
	if want := Resolve("Inorbit mall", nil); in.To != want {
		t.Errorf("to %q, want %q", in.To, want)
	}
}

func TestModelPlaceMustBeTheRequestsWords(t *testing.T) {
	text := "book an auto to Ameerpet"
	rules := ParseIntent(text, nil)
	for _, s := range []Slots{
		{Kind: "ride", To: "Banjara Hills"},  // made up
		{Kind: "ride", To: "Ameerpet metro"}, // one word made up
		{Kind: "ride", To: "to"},             // nothing of a place
		{Kind: "none", To: "Ameerpet"},       // not a ride
	} {
		withModel(t, reads(s, nil))
		if in := ReadIntent(context.Background(), text, nil); in.To != rules.To || in.Kind != rules.Kind {
			t.Errorf("%+v: got %+v, want the rules' %+v", s, in, rules)
		}
	}
}

func TestModelSpanLosesItsEdges(t *testing.T) {
	text := "Rapido lo Gachibowli DLF ki bike book cheyyi"
	withModel(t, reads(Slots{Kind: "ride", To: "Gachibowli DLF ki"}, nil))
	in := ReadIntent(context.Background(), text, nil)
	if in.To != Resolve("Gachibowli DLF", nil) || in.Vehicle != "bike" || len(in.Apps) != 1 {
		t.Fatalf("got %+v", in)
	}
}

func TestModelTeluguScript(t *testing.T) {
	text := "కూకట్‌పల్లి నుంచి సికింద్రాబాద్ స్టేషన్‌కి క్యాబ్ బుక్ చేయి"
	withModel(t, reads(Slots{Kind: "ride", To: "సికింద్రాబాద్ స్టేషన్", From: "కూకట్‌పల్లి"}, nil))
	in := ReadIntent(context.Background(), text, nil)
	if in.To != Resolve("సికింద్రాబాద్ స్టేషన్", nil) || in.From != Resolve("కూకట్‌పల్లి", nil) || in.Vehicle != "cab" {
		t.Fatalf("got %+v", in)
	}
}

func TestModelErrorKeepsTheRules(t *testing.T) {
	text := "auto to Ameerpet"
	withModel(t, reads(Slots{}, errors.New("no model")))
	if got, want := ReadIntent(context.Background(), text, nil), ParseIntent(text, nil); got.To != want.To || got.Kind != want.Kind {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestShopStaysWithTheRules(t *testing.T) {
	called := false
	withModel(t, func(context.Context, string) (Slots, error) { called = true; return Slots{}, nil })
	if in := ReadIntent(context.Background(), "Blinkit lo paalu teppinchu", nil); in.Kind != "shop" || called {
		t.Fatalf("got %+v, model called %v", in, called)
	}
}
