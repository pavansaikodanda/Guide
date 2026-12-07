//go:build llm && cgo

package llm_test

import (
	"context"
	"os"
	"testing"

	"github.com/pavansaikodanda/Guide/internal/flow"
	"github.com/pavansaikodanda/Guide/internal/llm"
)

// A model that writes nonsense (the random test model) never puts a place
// the person didn't say into a ride.
func TestANonsenseModelKeepsTheRules(t *testing.T) {
	path := os.Getenv("GUIDE_TEST_MODEL")
	if path == "" {
		t.Skip("GUIDE_TEST_MODEL is not set")
	}
	m, err := llm.OpenReader(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	flow.SetModelReader(func(ctx context.Context, text string) (flow.Slots, error) {
		s, err := llm.Read(ctx, m, text)
		return flow.Slots(s), err
	})
	defer flow.SetModelReader(nil)
	for _, text := range []string{"Ameerpet ki auto book cheyyi", "book a cab to the airport from Kukatpally", "hello"} {
		got, want := flow.ReadIntent(context.Background(), text, nil), flow.ParseIntent(text, nil)
		if got.Kind != want.Kind || got.To != want.To && got.To != "" {
			t.Logf("%q: model %+v, rules %+v", text, got, want)
		}
		if got.Kind != want.Kind && want.Kind != "" {
			t.Errorf("%q: kind %q, rules said %q", text, got.Kind, want.Kind)
		}
	}
}
