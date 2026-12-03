package pilot

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestFlowModelDrivesTheLoop plays the task's loop: it answers each tool
// call the flow makes, until the flow finishes.
func TestFlowModelDrivesTheLoop(t *testing.T) {
	m := newFlowModel("Book an auto to Ameerpet", "pixel", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var launched []string
	var results []result
	for i := 0; i < 20; i++ {
		tr, err := m.send(ctx, results, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.calls) != 1 {
			t.Fatalf("turn %d: %d calls", i, len(tr.calls))
		}
		c := tr.calls[0]
		if c.name == finishName {
			if c.args["outcome"] != "failed" || !strings.Contains(c.args["summary"].(string), "ride") {
				t.Fatalf("finish: %v", c.args)
			}
			if strings.Join(launched, ",") != "sinet.startup.inDriver,in.juspay.nammayatri,com.olacabs.customer,com.rapido.passenger,com.ubercab" {
				t.Errorf("launched %v", launched)
			}
			return
		}
		if c.name != "phone_launch" || c.args["device"] != "pixel" {
			t.Fatalf("call %s %v", c.name, c.args)
		}
		launched = append(launched, c.args["app"].(string))
		// None of the ride apps is on this phone.
		results = []result{{id: c.id, text: "error: not_found\nNo such app."}}
	}
	t.Fatal("the flow never finished")
}

func TestFlowModelNotUnderstood(t *testing.T) {
	m := newFlowModel("hello", "pixel", nil)
	tr, err := m.send(context.Background(), nil, "first message")
	if err != nil || len(tr.calls) != 1 || tr.calls[0].name != finishName || tr.calls[0].args["outcome"] != "failed" {
		t.Fatalf("%+v %v", tr, err)
	}
}

func TestSaidIn(t *testing.T) {
	text := personMessages([]Message{{Text: "Ola lo book cheyyi", Quotes: []string{"Which ride?"}}, {Text: "  "}, {Text: "auto"}})
	if got := strings.Join(saidIn(text), "|"); got != "Ola lo book cheyyi|auto" {
		t.Fatalf("saidIn: %q from %q", got, text)
	}
}

func TestFlowConfig(t *testing.T) {
	c := Config{Provider: "Flow"}.Normalize()
	if c.Provider != Flow || c.Service != Flow || c.MaxSteps != flowSteps || !c.KeyOptional() {
		t.Fatalf("%+v", c)
	}
	if r := Check(context.Background(), c, "", nil); !r.OK {
		t.Fatalf("check: %+v", r)
	}
	if _, err := newModel(c, "", nil, "", nil, nil); err == nil {
		t.Fatal("newModel made a model for a flow")
	}
	if !playBuild {
		if c := (Config{}).Normalize(); c.Provider != Anthropic {
			t.Fatalf("default provider %s", c.Provider)
		}
	}
}
