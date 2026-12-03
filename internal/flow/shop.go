package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Shop searches the shop for the thing, lets the person pick from what it
// lists, puts it in the cart and opens the cart. Paying stays the
// person's: the task ends there, with the phone theirs.
func (e *Engine) Shop(ctx context.Context, in Intent) (Outcome, error) {
	if in.Item == "" {
		return Outcome{Summary: e.Lang.say(sayNotUnderstood)}, nil
	}
	shops := e.Lib.Kind("shop")
	if len(in.Apps) > 0 {
		shops = filterApps(shops, in.Apps)
	}
	var lastErr error
	for _, a := range shops {
		out, err := e.shopIn(ctx, a, in)
		switch {
		case err == nil:
			return out, nil
		case errors.Is(err, ErrMissing):
			continue
		case errors.Is(err, ErrSignIn):
			return Outcome{Summary: e.Lang.sayf(sayNeedSignIn, a.Name)}, nil
		}
		lastErr = err
		if errors.Is(err, ErrStopped) || errors.Is(err, ErrDeclined) || errors.Is(err, ErrOffline) {
			break
		}
	}
	if lastErr != nil {
		return Outcome{}, lastErr
	}
	return Outcome{Summary: e.Lang.sayf(sayNoItems, in.Item)}, nil
}

func (e *Engine) shopIn(ctx context.Context, a *App, in Intent) (Outcome, error) {
	if a.Add == nil {
		return Outcome{}, fmt.Errorf("%s: the flow names no Add button", a.Name)
	}
	if err := e.Launch(ctx, a); err != nil {
		return Outcome{}, err
	}
	vars := map[string]string{"item": in.Item}
	s, _, err := e.Reach(ctx, a, []string{"results"}, vars, reachFares)
	if err != nil {
		return Outcome{}, err
	}
	products := ReadProducts(s, *a.Add)
	if len(products) == 0 {
		e.dump(s, a, "search results without products")
		return Outcome{Summary: e.Lang.sayf(sayNoItems, in.Item)}, nil
	}
	if len(products) > 6 {
		products = products[:6]
	}
	opts := make([]string, len(products))
	for i, p := range products {
		opts[i] = p.Option()
	}
	i, err := e.Ask(ctx, e.Lang.sayf(sayPickItem, in.Item), "", opts)
	if err != nil {
		return Outcome{}, err
	}
	if err := e.heard(in); err != nil {
		return Outcome{}, err
	}
	if i < 0 {
		return Outcome{Summary: e.Lang.say(sayDeclined)}, nil
	}
	// The screen may have moved while the card was up: find the product's
	// Add button again by its name.
	s, err = e.Observe(ctx, 0)
	if err != nil {
		return Outcome{}, err
	}
	add := products[i].Add
	for _, p := range ReadProducts(s, *a.Add) {
		if p.Name == products[i].Name {
			add = p.Add
		}
	}
	if _, err := e.Tap(ctx, add, a.Name+": add "+products[i].Name); err != nil {
		return Outcome{}, err
	}
	if _, _, err := e.Reach(ctx, a, []string{"cart"}, vars, reachBooking); err != nil {
		return Outcome{}, err
	}
	name := strings.TrimSpace(products[i].Name)
	return Outcome{Done: true, Summary: e.Lang.sayf(sayCartReady, name)}, nil
}
