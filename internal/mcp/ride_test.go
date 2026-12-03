package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestRequestApprovalRideSchema: phone_request_approval offers options and
// ride_plan to the agent.
func TestRequestApprovalRideSchema(t *testing.T) {
	h := newHarness(t)
	c := h.connect(t, "claude-code")
	tools, err := c.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range tools.Tools {
		if tl.Name != "phone_request_approval" {
			continue
		}
		b, _ := json.Marshal(tl.InputSchema)
		for _, want := range []string{`"options"`, `"ride_plan"`, `"max_fare"`, `"max_bookings"`, `"apps"`} {
			if !strings.Contains(string(b), want) {
				t.Errorf("schema lacks %s: %s", want, b)
			}
		}
		return
	}
	t.Fatal("no phone_request_approval")
}
