package standalone

import (
	"encoding/json"
	"strings"
	"testing"
)

// The phone's card reads a choice's answers from "options".
func TestNeedOptionsJSON(t *testing.T) {
	b, _ := json.Marshal(Need{ID: "n1", Kind: "approval", Title: "Which ride?", Options: []string{"Rapido Bike ₹45, 3 min", "Uber Moto ₹52, 4 min"}})
	if !strings.Contains(string(b), `"options":["Rapido Bike ₹45, 3 min","Uber Moto ₹52, 4 min"]`) {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(Need{ID: "n2", Kind: "approval", Title: "Pay?"})
	if strings.Contains(string(b), "options") {
		t.Fatal(string(b))
	}
}
