package flow

import "testing"

func TestBuiltinFlowsLoad(t *testing.T) {
	lib, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Kind("ride")) != 5 || len(lib.Kind("shop")) != 1 {
		t.Fatalf("ride %d shop %d", len(lib.Kind("ride")), len(lib.Kind("shop")))
	}
	if len(lib.Rules.Rules) < 8 {
		t.Fatalf("rules: %d", len(lib.Rules.Rules))
	}
	generic := App{Name: "generic", Package: "generic", Kind: "ride", Screens: genericRide}
	if err := generic.check(); err != nil {
		t.Errorf("the screens every ride app has: %v", err)
	}
	for _, a := range lib.Apps {
		if a.Verified {
			t.Errorf("%s: no flow has been checked on a phone yet, so none may say it was", a.Name)
		}
	}
}
