package flow

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// App is one app's flow file (flows/<app>.json): the screens Guide knows
// in it, how to tell each one, and what to do there for each goal.
// docs/FLOWS.md says how to write one.
type App struct {
	Name    string `json:"name"`
	Package string `json:"package"`
	Kind    string `json:"kind"` // ride or shop
	// Verified: the screens were checked on a real phone with this
	// version of the app. Flows nobody has checked say so in the summary.
	Verified bool   `json:"verified"`
	Checked  string `json:"checked,omitempty"` // the app version and date it was checked with
	// Vehicles are the words the app's fare list names each kind of ride
	// with: bike, auto, cab (the cheapest car), and any others.
	Vehicles map[string][]string `json:"vehicles,omitempty"`
	// Add is a shop's Add button on each product of its search results.
	Add     *Target     `json:"add,omitempty"`
	Screens []ScreenDef `json:"screens"`
}

// ScreenDef is a screen of the app.
type ScreenDef struct {
	Name string `json:"name"`
	When When   `json:"when"`
	// Is says what reaching this screen means: fares, searching,
	// assigned, no_driver, driver_cancelled, cancelled, results, cart,
	// signin. A goal is reached at a screen that is it.
	Is []string `json:"is,omitempty"`
	// Do is what to do here for a goal: its actions, by goal; "*" for any
	// goal with none of its own. Waiting screens (searching) wait.
	Do map[string][]Action `json:"do,omitempty"`
}

// Action is one thing to do on a screen.
type Action struct {
	Tap *Target `json:"tap,omitempty"`
	// Type types the text, with ${drop}, ${pickup}, ${item} filled in, into
	// the field Into finds, or the focused field.
	Type   string  `json:"type,omitempty"`
	Into   *Target `json:"into,omitempty"`
	Submit bool    `json:"submit,omitempty"`
	// Key presses a key: back or enter.
	Key string `json:"key,omitempty"`
	// Wait waits this many milliseconds for the screen to change.
	Wait int `json:"wait,omitempty"`
	// Pick taps the suggestion that is the place in this variable (drop or
	// pickup), among the elements Among finds (default: those below the
	// field typed into), asking the person when it is not clear which.
	Pick  string  `json:"pick,omitempty"`
	Among *Target `json:"among,omitempty"`
	// Vehicle taps the fare list's row of the ride the person picked.
	Vehicle bool `json:"vehicle,omitempty"`
	// If and Unless do the action only when the variable is set, or not.
	If     string `json:"if,omitempty"`
	Unless string `json:"unless,omitempty"`
	// Optional: when Tap finds nothing, go on instead of stopping.
	Optional bool `json:"optional,omitempty"`
}

// Is reports whether the screen means k.
func (d *ScreenDef) IsA(k string) bool {
	for _, i := range d.Is {
		if i == k {
			return true
		}
	}
	return false
}

// actions returns what to do here for goal, and whether there is
// anything.
func (d *ScreenDef) actions(goal string) ([]Action, bool) {
	if a, ok := d.Do[goal]; ok {
		return a, true
	}
	a, ok := d.Do["*"]
	return a, ok
}

// Identify returns the first of the app's screens that s is.
func (a *App) Identify(s *Screen) *ScreenDef {
	if s == nil || a.Package != "" && s.AppID != "" && s.AppID != a.Package {
		return nil
	}
	for i := range a.Screens {
		if a.Screens[i].When.Fits(s) {
			return &a.Screens[i]
		}
	}
	return nil
}

// Vehicle returns the kinds of ride a fare label is, by the app's words:
// "bike", "auto", "cab"; "" when none.
func (a *App) Vehicle(label string) string {
	best, kind := 0, ""
	for k, words := range a.Vehicles {
		if w := wordsFit(label, words, false); w > best {
			best, kind = w, k
		}
	}
	return kind
}

// Rules are the screens that get in the way in any app (rules.json).
type Rules struct {
	Rules []Rule `json:"rules"`
}

// Rule is one kind of screen in the way, and what clears it.
type Rule struct {
	Name string `json:"name"`
	When When   `json:"when"`
	// Do: tap (Tap, or Back when nothing fits), back, signin, offline,
	// fare_changed, handoff.
	Do  string  `json:"do"`
	Tap *Target `json:"tap,omitempty"`
	// Unknown keeps the rule to screens that are none of the app's own,
	// for words like Close that the app's own screens also have.
	Unknown bool `json:"unknown,omitempty"`
}

// Library is every flow Guide has.
type Library struct {
	Apps  []*App
	Rules Rules
}

//go:embed flows/*.json
var builtin embed.FS

// Builtin returns the flows Guide comes with.
func Builtin() (*Library, error) { return Load(builtin, "flows") }

// Load reads flows/*.json from fsys: rules.json and one file per app.
func Load(fsys fs.FS, dir string) (*Library, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	lib := &Library{}
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		if path.Base(n) == "rules.json" {
			if err := strictJSON(b, &lib.Rules); err != nil {
				return nil, fmt.Errorf("%s: %w", n, err)
			}
			continue
		}
		var a App
		if err := strictJSON(b, &a); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if err := a.check(); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		lib.Apps = append(lib.Apps, &a)
	}
	return lib, nil
}

func strictJSON(b []byte, v any) error {
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

// check finds the mistakes a flow file can have that JSON does not catch.
func (a *App) check() error {
	if a.Name == "" || a.Package == "" {
		return fmt.Errorf("a flow needs its app's name and package")
	}
	if a.Kind != "ride" && a.Kind != "shop" {
		return fmt.Errorf("kind is ride or shop, not %q", a.Kind)
	}
	seen := map[string]bool{}
	for _, s := range a.Screens {
		if s.Name == "" || seen[s.Name] {
			return fmt.Errorf("screen %q: every screen needs a name of its own", s.Name)
		}
		seen[s.Name] = true
		if len(s.When.All) == 0 && len(s.When.Any) == 0 {
			return fmt.Errorf("screen %s: when needs all or any", s.Name)
		}
		for g, acts := range s.Do {
			for i, act := range acts {
				n := 0
				for _, set := range []bool{act.Tap != nil, act.Type != "", act.Key != "", act.Wait > 0, act.Pick != "", act.Vehicle} {
					if set {
						n++
					}
				}
				// Type may come with nothing else; a tap with a wait is fine.
				if n == 0 || n > 2 || n == 2 && act.Wait == 0 {
					return fmt.Errorf("screen %s, goal %s, action %d: one of tap, type, key, wait, pick or vehicle", s.Name, g, i+1)
				}
			}
		}
	}
	return nil
}

// App returns the flow of the app with this name or package.
func (l *Library) App(name string) *App {
	for _, a := range l.Apps {
		if strings.EqualFold(a.Name, name) || a.Package == name {
			return a
		}
	}
	return nil
}

// Kind returns the flows of the apps of a kind, in file order.
func (l *Library) Kind(kind string) []*App {
	var out []*App
	for _, a := range l.Apps {
		if a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

// fill puts the variables into text: ${drop} and the like.
func fill(text string, vars map[string]string) string {
	for k, v := range vars {
		text = strings.ReplaceAll(text, "${"+k+"}", v)
	}
	return text
}
