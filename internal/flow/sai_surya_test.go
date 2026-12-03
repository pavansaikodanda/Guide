package flow

import "testing"

// TestSaiSuryaResidencyCab is the request typed on the phone in the
// report that led to this build: "book me a cab to Sai Surya Residency",
// in Telugu. నాకు ("for me") once came out as a drop called "Naa", and
// the residency as the pick-up.
func TestSaiSuryaResidencyCab(t *testing.T) {
	for _, say := range []string{
		"నాకు సాయి సూర్య రెసిడెన్సీకి క్యాబ్ బుక్ చేయి",
		"సాయి సూర్య రెసిడెన్సీకి క్యాబ్ బుక్ చేయి",
		"naaku Sai Surya Residency ki cab book cheyi",
	} {
		in := ParseIntent(say, nil)
		if in.Kind != "ride" || in.Vehicle != "cab" || in.To != "Sai Surya Residency" || in.From != "" || len(in.Apps) != 0 || in.Lang != Telugu {
			t.Errorf("%q: got %+v, want a cab ride to Sai Surya Residency from where the phone is, in Telugu", say, in)
		}
	}
	// The ride apps' suggestion for it is picked by its words.
	if PlaceScore("Sai Surya Residency", "Sai Surya Residency, Kukatpally, Hyderabad") == 0 {
		t.Error("the residency's suggestion doesn't match its name")
	}
}
