package flow

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Fare is a ride an app offers: its kind, as the app names it, the fare
// and how far off the nearest one is.
type Fare struct {
	App   string
	Kind  string // bike, auto, cab
	Label string // the app's name for it: "Bike", "Uber Go"
	Rupee int
	Min   int     // minutes away; 0 when the app does not say
	El    Element // its row, to tap
}

// Option is the fare as the choice card shows it: "Rapido Bike ₹62 · 4 min".
func (f Fare) Option() string {
	s := f.App + " " + f.Label + " ₹" + strconv.Itoa(f.Rupee)
	if f.Min > 0 {
		s += " · " + strconv.Itoa(f.Min) + " min"
	}
	return s
}

var (
	rupees   = regexp.MustCompile(`(?:₹|Rs\.?|INR)\s?(\d[\d,]*)`)
	minutes  = regexp.MustCompile(`(?i)(\d+)\s*(?:min|mins|minutes|నిమి)`)
	otp      = regexp.MustCompile(`(?i)(?:otp|pin|ఓటీపీ|ఓటిపి)\D{0,8}(\d{4,6})\b`)
	digits4  = regexp.MustCompile(`^\s*(\d{4,6})\s*$`)
	plate    = regexp.MustCompile(`\b([A-Z]{2})[\s-]?(\d{1,2})[\s-]?([A-Z]{1,3})[\s-]?(\d{3,4})\b`)
	nameLike = regexp.MustCompile(`^[A-Z][a-zA-Z]+(?: [A-Z][a-zA-Z.]*){0,2}$`)
)

// FirstRupees is the first rupee amount in the text, 0 for none.
func FirstRupees(text string) int {
	m := rupees.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	return n
}

// ReadFares reads an app's fare list: each label of a ride kind the app
// names (App.Vehicles), with the fare and minutes on its row. A row is
// the elements whose centres lie within a row's height of the label.
func ReadFares(a *App, s *Screen) []Fare {
	const rowHeight = 70
	var out []Fare
	seen := map[string]bool{}
	for _, el := range s.Elements {
		kind := a.Vehicle(el.Label)
		if kind == "" {
			continue
		}
		label := vehicleLabel(a, el.Label)
		if seen[label] {
			continue
		}
		f := Fare{App: a.Name, Kind: kind, Label: label, El: el}
		// The label may carry the fare itself ("Bike ₹62 · 4 min").
		f.Rupee = FirstRupees(el.Label)
		f.Min = firstMinutes(el.Label)
		if f.Rupee == 0 || f.Min == 0 {
			best := rowHeight + 1
			for _, o := range s.Elements {
				d := abs(o.Y - el.Y)
				if d > rowHeight || o.Label == el.Label {
					continue
				}
				if r := FirstRupees(o.Label); r > 0 && f.Rupee == 0 && d < best {
					f.Rupee, best = r, d
				}
				if m := firstMinutes(o.Label); m > 0 && f.Min == 0 {
					f.Min = m
				}
			}
		}
		if f.Rupee == 0 {
			continue
		}
		seen[label] = true
		out = append(out, f)
	}
	return out
}

// vehicleLabel is the app's own name of the ride in a label: its words
// up to the fare.
func vehicleLabel(a *App, label string) string {
	l := label
	if i := rupees.FindStringIndex(l); i != nil {
		l = l[:i[0]]
	}
	if i := minutes.FindStringIndex(l); i != nil {
		l = l[:i[0]]
	}
	l = strings.Trim(strings.TrimSpace(l), "·-|,")
	if l == "" {
		return label
	}
	return oneLine(l, 30)
}

func firstMinutes(text string) int {
	m := minutes.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// Cheapest sorts fares cheapest first, and for one fare the nearest first.
func Cheapest(fares []Fare) []Fare {
	out := append([]Fare(nil), fares...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rupee != out[j].Rupee {
			return out[i].Rupee < out[j].Rupee
		}
		return out[i].Min < out[j].Min
	})
	return out
}

// Driver is what the app shows once a driver accepted.
type Driver struct {
	OTP   string
	Plate string
	Name  string
	Min   int
	Rupee int
}

// ReadDriver reads the driver's screen: the OTP (or PIN), the number
// plate, the driver's name when it can tell, minutes away and fare.
func ReadDriver(s *Screen) Driver {
	var d Driver
	for i, el := range s.Elements {
		if d.OTP == "" {
			if m := otp.FindStringSubmatch(el.Label); m != nil {
				d.OTP = m[1]
			} else if Norm(el.Label) == "otp" || Norm(el.Label) == "pin" {
				// "OTP" then "4821" as two elements.
				for _, o := range s.Elements[i+1:] {
					if m := digits4.FindStringSubmatch(o.Label); m != nil && abs(o.Y-el.Y) < 120 {
						d.OTP = m[1]
						break
					}
				}
			}
		}
		if d.Plate == "" {
			if m := plate.FindStringSubmatch(strings.ToUpper(el.Label)); m != nil {
				d.Plate = m[1] + " " + m[2] + " " + strings.TrimSpace(m[3]+" "+m[4])
				// The driver's name is often the line above or below the plate.
				for _, o := range s.Elements {
					if o.Label != el.Label && abs(o.Y-el.Y) < 110 && nameLike.MatchString(strings.TrimSpace(o.Label)) && !notName(o.Label) {
						d.Name = strings.TrimSpace(o.Label)
						break
					}
				}
			}
		}
		if d.Min == 0 {
			d.Min = firstMinutes(el.Label)
		}
		if d.Rupee == 0 {
			d.Rupee = FirstRupees(el.Label)
		}
	}
	return d
}

// notName are words a name-like line can be that are not a driver's name.
func notName(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "cancel", "call", "chat", "share", "safety", "help", "support", "message", "cash", "pay", "otp", "pin",
		"bike", "auto", "cab", "trip details", "share trip", "cancel ride", "your ride", "captain", "driver":
		return true
	}
	return false
}

// Product is a thing a shop lists: its name, price and its Add button.
type Product struct {
	Name  string
	Rupee int
	Add   Element
}

// Option is the product as the choice card shows it.
func (p Product) Option() string { return oneLine(p.Name, 48) + " ₹" + strconv.Itoa(p.Rupee) }

// ReadProducts reads a shop's search results: each Add button, with the
// name and price of its card (the nearest text above it in its column).
func ReadProducts(s *Screen, add Target) []Product {
	var out []Product
	for _, b := range FindAll(s, add) {
		p := Product{Add: b}
		bestPrice := 1 << 30
		for _, o := range s.Elements {
			if o.Label == "" || abs(o.X-b.X) > 260 || o.Y > b.Y+40 || b.Y-o.Y > 520 {
				continue
			}
			d := b.Y - o.Y
			if r := FirstRupees(o.Label); r > 0 {
				if abs(d) < bestPrice {
					p.Rupee, bestPrice = r, abs(d)
				}
				continue
			}
			// The name is the card's longest line of words: not its size
			// (500 ml), its delivery time (8 MINS) or a button.
			l := strings.TrimSpace(o.Label)
			if len([]rune(l)) < 4 || o.Role == "button" || l[0] >= '0' && l[0] <= '9' || minutes.MatchString(l) {
				continue
			}
			if d > 0 && len([]rune(l)) > len([]rune(p.Name)) {
				p.Name = l
			}
		}
		if p.Name == "" || p.Rupee == 0 {
			continue
		}
		out = append(out, p)
	}
	return out
}
