//go:build play

package standalone

import (
	"strings"
	"testing"
)

// TestPlayCoreStartsATaskWithoutAModel: the phone's core (built with
// -tags play, as scripts/androidcore.sh builds it) starts, says
// it needs no key, and runs a task with no key, no model and no call to
// any model service.
func TestPlayCoreStartsATaskWithoutAModel(t *testing.T) {
	h := newHarness(t)
	ctl := h.dial(t)
	if st := ctl.do(map[string]any{"cmd": "state"}).State; st == nil || !st.Device.Ready {
		t.Fatalf("state: %+v", st)
	}
	sub := h.dial(t)
	sub.send(map[string]any{"cmd": "subscribe"})
	sub.read()
	if r := ctl.do(map[string]any{"cmd": "start", "task": "hello"}); !r.OK {
		t.Fatalf("start with no key or model: %+v", r)
	}
	st := sub.until("the end", func(s State) bool { return s.Agent != nil && !s.Agent.Running })
	if st.Agent.End == "" || st.Agent.Summary == "" || !st.Agent.KeyOptional {
		t.Fatalf("agent: %+v", st.Agent)
	}
	h.api.mu.Lock()
	defer h.api.mu.Unlock()
	if h.api.n != 0 {
		t.Fatalf("the play core called a model %d times", h.api.n)
	}
}

// TestPlayCoreBooksSaiSuryaWithoutAKey starts the request typed on the
// phone, "book me a cab to Sai Surya Residency" in Telugu, as the app
// sends it now: the limits only, no key, service or model. The core reads
// it as a ride (not "I didn't understand") and calls no model. The fake
// phone has no ride app, so the task then ends without booking.
func TestPlayCoreBooksSaiSuryaWithoutAKey(t *testing.T) {
	h := newHarness(t)
	ctl := h.dial(t)
	sub := h.dial(t)
	sub.send(map[string]any{"cmd": "subscribe"})
	sub.read()
	r := ctl.do(map[string]any{"cmd": "start", "task": "నాకు సాయి సూర్య రెసిడెన్సీకి క్యాబ్ బుక్ చేయి",
		"max_steps": 100, "max_minutes": 20, "no_memory": false})
	if !r.OK {
		t.Fatalf("start with no key: %+v", r)
	}
	st := sub.until("the end", func(s State) bool { return s.Agent != nil && !s.Agent.Running })
	if strings.Contains(st.Agent.Summary, "అర్థం కాలేదు") || strings.Contains(st.Agent.Summary, "didn't understand") {
		t.Fatalf("the request wasn't understood: %+v", st.Agent)
	}
	t.Logf("summary: %s", st.Agent.Summary)
	h.api.mu.Lock()
	defer h.api.mu.Unlock()
	if h.api.n != 0 {
		t.Fatalf("the play core called a model %d times", h.api.n)
	}
}
