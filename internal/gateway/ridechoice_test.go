package gateway

import (
	"context"
	"strings"
	"testing"
	"time"
)

// decideWith answers the next need with d and note, after check.
func decideWith(t *testing.T, g *Gateway, d Decision, note string, check func(NeedView)) {
	t.Helper()
	go func() {
		n := waitNeed(t, g)
		if check != nil {
			check(n)
		}
		if err := g.Decide(n.ID, d, note); err != nil {
			t.Error(err)
		}
	}()
}

var rideOptions = []string{"Rapido Bike ₹45, 3 min", "Uber Moto ₹52, 4 min", "Ola Auto ₹78, 5 min"}

// TestChoiceCard: a question with options shows them on the card, gives an
// elder three minutes, and returns the pick as the note; a yes with no pick
// or a no picks nothing.
func TestChoiceCard(t *testing.T) {
	ctx := context.Background()
	g, _ := newTestGateway(t, func(o *Options) { o.MaxBlock = 5 * time.Second })
	s, _ := connect(t, g, "KPHB ki cab book cheyyi")

	decideWith(t, g, AllowOnce, "uber moto ₹52, 4 min", func(n NeedView) {
		if len(n.Options) != 3 || n.Options[1] != rideOptions[1] || n.AllowTask || n.AlwaysAllow {
			t.Errorf("need %+v", n)
		}
		if left := time.Until(n.Deadline); left < 2*time.Minute {
			t.Errorf("an elder has %s to answer", left)
		}
	})
	res := s.RequestApproval(ctx, ApprovalRequest{Summary: "KPHB కి. ఏది బుక్ చేయాలి?", Options: rideOptions})
	mustStatus(t, res, StatusSettled)
	if res.Note != rideOptions[1] {
		t.Fatalf("picked %+v", res)
	}

	decideWith(t, g, AllowOnce, "", nil)
	res = s.RequestApproval(ctx, ApprovalRequest{Summary: "Which ride?", Options: rideOptions})
	mustStatus(t, res, StatusDenied)
	if !strings.Contains(res.Message, "without picking") {
		t.Fatalf("yes without a pick: %+v", res)
	}

	decideWith(t, g, Deny, "", nil)
	res = s.RequestApproval(ctx, ApprovalRequest{Summary: "Which ride, again?", Options: rideOptions})
	mustStatus(t, res, StatusDenied)

	for _, bad := range []ApprovalRequest{
		{Summary: "Which?", Options: []string{"Only one"}},
		{Summary: "Which?", Options: rideOptions, Ride: &RidePlan{Apps: []string{"Uber"}, MaxFare: 100, MaxBookings: 1}},
		{Summary: "Plan?", Ride: &RidePlan{Apps: []string{"Uber"}, MaxFare: 100, MaxBookings: 9}},
	} {
		if res := s.RequestApproval(ctx, bad); res.Error != ErrInvalidArgument {
			t.Errorf("%+v: %+v", bad, res)
		}
	}
}

// TestRidePlanConsent: the plan's card says what the yes allows in the
// gateway's words, not the agent's; only a yes sets the plan for the task.
func TestRidePlanConsent(t *testing.T) {
	ctx := context.Background()
	g, _ := newTestGateway(t, func(o *Options) { o.MaxBlock = 5 * time.Second })
	s, _ := connect(t, g, "Book a cab to KPHB")
	plan := &RidePlan{Apps: []string{"Rapido", "Uber", "Ola"}, MaxFare: 120, MaxBookings: 5}
	ride := func() *RidePlan {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, l := range s.leases {
			return l.ride
		}
		return nil
	}

	decideWith(t, g, Deny, "", nil)
	res := s.RequestApproval(ctx, ApprovalRequest{Summary: "No driver yet. Book on all three?", Ride: plan})
	mustStatus(t, res, StatusDenied)
	if ride() != nil {
		t.Fatal("a no set the plan")
	}

	want := "Book up to 5 rides in Rapido, Uber and Ola, ₹120 or less each, and cancel the extras while cancelling is free?"
	decideWith(t, g, AllowOnce, "", func(n NeedView) {
		if n.Title != want || n.Rule != RuleRidePlan || !strings.Contains(n.Detail, "No driver yet") {
			t.Errorf("card %q / %q / %q", n.Title, n.Rule, n.Detail)
		}
	})
	res = s.RequestApproval(ctx, ApprovalRequest{Summary: "No driver yet. Book on all three?", Ride: plan})
	mustStatus(t, res, StatusSettled)
	r := ride()
	if r == nil || r.MaxFare != 120 || r.MaxBookings != 5 || !strings.Contains(res.Message, "still refused") {
		t.Fatalf("plan %+v, %+v", r, res)
	}
}
