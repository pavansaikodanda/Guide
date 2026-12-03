package flow

import (
	"context"
	"errors"
)

// FareChanged: the app shows a new fare before booking and the person
// said no to it.
var errFareRefused = errors.New("the person said no to the new fare")

// interrupt clears a screen in the way by the shared rules (rules.json):
// promotions, rating and update prompts, permission prompts, offers to
// turn on notifications. It reports whether it did something, so that the
// screen is read again. A sign-in screen ends the app's flow (ErrSignIn),
// and so does no internet after a few looks (ErrOffline); a new fare asks
// the person again.
func (e *Engine) interrupt(ctx context.Context, a *App, s *Screen, def *ScreenDef) (bool, error) {
	if def != nil && def.IsA("signin") {
		return false, ErrSignIn
	}
	if e.Lib == nil {
		return false, nil
	}
	for _, r := range e.Lib.Rules.Rules {
		if r.Unknown && def != nil || !r.When.Fits(s) {
			continue
		}
		e.log().Info("flow: screen in the way", "rule", r.Name)
		switch r.Do {
		case "tap":
			if r.Tap != nil {
				if el, ok := Find(s, *r.Tap); ok {
					_, err := e.Tap(ctx, el, "close "+r.Name)
					return true, err
				}
			}
			return true, e.Key(ctx, "back")
		case "back":
			return true, e.Key(ctx, "back")
		case "signin":
			return false, ErrSignIn
		case "offline":
			e.offline++
			if e.offline > 3 {
				return false, ErrOffline
			}
			_, err := e.Observe(ctx, 8000)
			return true, err
		case "fare_changed":
			fare := FirstRupees(s.Text())
			ok, err := e.Ask(ctx, e.Lang.sayf(sayFareChanged, appName(a), fare), "", nil)
			if err != nil {
				return false, err
			}
			if ok < 0 {
				e.Key(ctx, "back")
				return false, errFareRefused
			}
			if r.Tap != nil {
				if el, found := Find(s, *r.Tap); found {
					_, err := e.Tap(ctx, el, "accept the new fare")
					return true, err
				}
			}
			return true, nil
		case "handoff":
			_, err := e.Handoff(ctx, e.Lang.say(sayTakeItFromHere))
			return true, err
		}
	}
	e.offline = 0
	return false, nil
}

func appName(a *App) string {
	if a == nil {
		return ""
	}
	return a.Name
}
