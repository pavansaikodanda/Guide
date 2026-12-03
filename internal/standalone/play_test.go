//go:build play

package standalone

import "testing"

// TestPlayCoreStartsATaskWithoutAModel: the Google Play core (built with
// -tags play, as scripts/androidcore.sh builds jniLibs-play) starts, says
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
