package flow

import (
	"strings"
)

// Intent is what a person asked for, read by rules (ParseIntent), with the
// on-device model's places when there is one (ReadIntent).
type Intent struct {
	Kind    string   // ride or shop; "" when not understood
	Vehicle string   // bike, auto or cab; "" for any
	From    string   // what to type for the pick-up; "" for where the phone is
	To      string   // what to type for the drop
	Apps    []string // the apps they named, by flow name
	Item    string   // what to buy, in English
	Lang    Lang
}

var (
	appWords = map[string][]string{
		"Rapido":      {"rapido", "ర్యాపిడో", "రాపిడో"},
		"Uber":        {"uber", "ఉబర్", "ఊబర్"},
		"Ola":         {"ola", "ఓలా"},
		"Blinkit":     {"blinkit", "బ్లింకిట్", "blink it"},
		"Namma Yatri": {"namma yatri", "nammayatri", "yatri", "నమ్మ యాత్రి", "యాత్రి"},
		"inDrive":     {"indrive", "indriver", "in drive", "ఇన్‌డ్రైవ్", "ఇన్డ్రైవ్"},
	}
	vehicleWords = map[string][]string{
		"bike": {"bike", "bikes", "two wheeler", "scooter", "బైక్", "బైకు", "bandi"},
		"auto": {"auto", "autos", "rickshaw", "auto rickshaw", "ఆటో", "ఆటోలో"},
		"cab":  {"cab", "cabs", "car", "taxi", "sedan", "క్యాబ్", "కారు", "కార్", "టాక్సీ"},
	}
	fromAfter  = []string{"from"}                                         // from X
	fromBefore = []string{"nunchi", "nundi", "nunchii", "నుంచి", "నుండి"} // X nunchi
	toAfter    = []string{"to", "till", "upto"}                           // to X
	toBefore   = []string{"ki", "ku", "kee", "కి", "కు", "కీ", "దాకా", "daaka", "varaku", "వరకు"}
	// filler are words that say nothing about places or things.
	filler = []string{
		"book", "booking", "please", "pls", "a", "an", "the", "me", "for", "ride", "get", "call", "need", "want", "i",
		"now", "immediately", "quick", "by", "on", "in", "via", "using", "with", "go", "going", "take", "order", "buy",
		"cheyyi", "cheyyandi", "chey", "cheyi", "cheyandi", "చెయ్యి", "చేయి", "చేయండి", "చెయ్యండి",
		"cheyyu", "cheyu", "cheyy", "చెయ్", "చేయ్", "చెయ్యు", "చేయు", "చెయ్యవా", "చేయవా", "cheyyava", "cheyava", "బుక్", "బుక్‌",
		"kavali", "kaavali", "kaavaali", "కావాలి", "vellali", "vellaali", "veltanu", "వెళ్ళాలి", "వెళ్లాలి", "వెళ్తాను",
		"lo", "లో", "naaku", "naku", "నాకు", "maaku", "maku", "మాకు", "maa", "మా", "naa", "నా", "oka", "ఒక", "okati", "ఒకటి", "teppinchu", "teppinchandi", "తెప్పించు",
		"తెప్పించండి", "konu", "konandi", "కొను", "కొనండి", "pampu", "పంపు", "ippudu", "ఇప్పుడు", "vehicle", "ride",
		// Asking rather than telling: "book cheyyagalava?", "can you book".
		"చేస్తావా", "చేస్తారా", "చేయగలవా", "చెయ్యగలవా", "చేయగలరా", "చేసిపెట్టు", "చేసిపెట్టండి", "చేసి", "పెట్టు", "పెట్టండి",
		"కావాలా", "కదా", "chestava", "chestaava", "chestara", "cheyagalava", "cheyyagalava", "chesi", "pettu", "pettandi",
		"kavala", "kaavaala", "can", "could", "will", "would", "you", "plz", "kindly", "just",
	}
	teluguMarkers = []string{"cheyyi", "cheyyandi", "kavali", "kaavali", "nunchi", "nundi", "vellali", "teppinchu", "konu",
		"paalu", "intiki", "abbayi", "ammayi", "aaspatri", "lo", "ki", "ku"}
	shopWords = []string{"teppinchu", "teppinchandi", "తెప్పించు", "తెప్పించండి", "konu", "కొను", "order", "buy", "grocery",
		"groceries", "kirana", "కిరాణా", "saamaanu", "సామాను"}
	// groceries are things people order often, said in Telugu, and what
	// to search the shop for.
	groceries = map[string][]string{
		"milk":     {"paalu", "palu", "పాలు"},
		"curd":     {"perugu", "పెరుగు", "dahi"},
		"eggs":     {"guddu", "guddlu", "gudlu", "గుడ్డు", "గుడ్లు", "egg"},
		"bread":    {"bread", "బ్రెడ్"},
		"rice":     {"biyyam", "బియ్యం"},
		"oil":      {"nune", "నూనె"},
		"sugar":    {"chakkera", "panchadara", "చక్కెర", "పంచదార"},
		"salt":     {"uppu", "ఉప్పు"},
		"tea":      {"tea podi", "టీ పొడి", "chai patti"},
		"coffee":   {"coffee podi", "కాఫీ పొడి"},
		"onion":    {"ullipayalu", "ullipaya", "ఉల్లిపాయలు", "ఉల్లిపాయ"},
		"tomato":   {"tamata", "టమాటా", "టమాట", "tomatoes"},
		"potato":   {"bangaladumpa", "aloo", "బంగాళదుంప", "బంగాళాదుంప", "potatoes"},
		"banana":   {"aratipandu", "aratipallu", "అరటిపండు", "అరటిపండ్లు", "bananas"},
		"atta":     {"godhuma pindi", "గోధుమ పిండి", "wheat flour"},
		"dal":      {"pappu", "పప్పు", "toor dal"},
		"medicine": {"mandulu", "మందులు"},
	}
)

// ParseIntent reads a request in Telugu (in its script or English
// letters) or English: a ride with its places and vehicle, or things to
// buy. saved are the person's own places.
func ParseIntent(text string, saved []Saved) Intent {
	in := Intent{Lang: langOf(text)}
	toks := tokens(text)

	// The apps and vehicles named; then they are no longer words of a place.
	var rest []token
	for _, t := range toks {
		if app := wordIn(t, appWords); app != "" {
			if !contains(in.Apps, app) {
				in.Apps = append(in.Apps, app)
			}
			continue
		}
		if v := wordIn(t, vehicleWords); v != "" {
			if in.Vehicle == "" {
				in.Vehicle = v
			}
			continue
		}
		rest = append(rest, t)
	}

	shop := contains(in.Apps, "Blinkit")
	for _, t := range rest {
		if isAny(t, shopWords) {
			shop = true
		}
	}
	if item := groceryIn(rest); item != "" && in.Vehicle == "" {
		shop = true
	}
	if shop && in.Vehicle == "" {
		in.Kind = "shop"
		in.Item = itemOf(rest)
		in.Apps = filter(in.Apps, func(a string) bool { return a == "Blinkit" })
		return in
	}

	from, to := places2(rest)
	in.From = Resolve(from, saved)
	in.To = Resolve(to, saved)
	// A place alone is a ride only when the words say so (to, ki, book,
	// vellali) or it is a place Guide knows: "hello" is not a ride to Hello.
	_, known := KnownPlace(to)
	if in.Vehicle != "" || len(in.Apps) > 0 || in.To != "" && (known || savedKind(to) != "" || rideSaid(rest)) {
		in.Kind = "ride"
	} else {
		in.From, in.To = "", ""
	}
	return in
}

// rideWords say a ride is meant, with or without a vehicle.
var rideWords = []string{"book", "booking", "ride", "go", "going", "drop", "take", "reach", "vellali", "vellaali", "veltanu",
	"velli", "వెళ్ళాలి", "వెళ్లాలి", "వెళ్తాను", "బుక్", "బుక్‌", "dimpu", "దింపు"}

func rideSaid(toks []token) bool {
	for _, t := range toks {
		if isAny(t, rideWords) || isAny(t, toAfter) || isAny(t, toBefore) || isAny(t, fromAfter) || isAny(t, fromBefore) {
			return true
		}
	}
	return false
}

// token is a word of the request: as written, and normalised.
type token struct{ raw, norm string }

// tokens splits the request into words, and a Telugu postposition stuck to
// its word (అమీర్‌పేట్‌కి) into a word of its own.
func tokens(text string) []token {
	var out []token
	for _, raw := range strings.Fields(strings.NewReplacer(",", " ", ".", " ", "?", " ", "!", " ").Replace(text)) {
		raw = strings.Trim(raw, "\"'()")
		if raw == "" {
			continue
		}
		stem, post := splitPost(raw)
		if stem != "" {
			out = append(out, token{stem, Norm(stem)})
		}
		if post != "" {
			out = append(out, token{post, Norm(post)})
		}
	}
	return out
}

// splitPost cuts కి, కు or నుంచి off the end of a Telugu word. A saved
// place's word that ends so stays whole (ఇంటికి is home), and so does a
// word that says nothing of places: నాకు is "for me", not a drop at నా.
func splitPost(w string) (string, string) {
	if !HasTelugu(w) || savedKind(w) != "" || isAny(token{w, Norm(w)}, filler) {
		return w, ""
	}
	for _, p := range []string{"నుంచి", "నుండి", "కి", "కు", "కీ"} {
		if strings.HasSuffix(w, p) && len(w) > len(p)+3 {
			stem := strings.TrimRight(strings.TrimSuffix(w, p), "‌‍")
			return stem, p
		}
	}
	return w, ""
}

// places2 finds the pick-up and drop in the words: "from X to Y", "to Y
// from X", "X to Y", "X nunchi Y ki", "Y ki".
func places2(toks []token) (from, to string) {
	type chunk struct {
		words []string
		role  string // from, to, or ""
	}
	var chunks []chunk
	cur := chunk{}
	pending := "" // a from or to that comes before its place
	flush := func(role string) {
		if len(cur.words) > 0 {
			if role != "" {
				cur.role = role
			} else if pending != "" {
				cur.role = pending
			}
			chunks = append(chunks, cur)
			pending = ""
		}
		cur = chunk{}
	}
	for _, t := range toks {
		switch {
		case isAny(t, fromAfter):
			flush("")
			pending = "from"
		case isAny(t, toAfter):
			flush("")
			pending = "to"
		case isAny(t, fromBefore):
			flush("from")
		case isAny(t, toBefore):
			if len(cur.words) == 0 {
				continue // "ki" after a place word kept whole
			}
			flush("to")
		case isAny(t, filler):
		default:
			cur.words = append(cur.words, t.raw)
		}
	}
	flush("")
	var free []string
	for _, c := range chunks {
		p := strings.Join(c.words, " ")
		switch {
		case c.role == "from" && from == "":
			from = p
		case c.role == "to" && to == "":
			to = p
		default:
			free = append(free, p)
		}
	}
	// A place said with no word for which way: "Ameerpet auto" is the drop,
	// "KPHB to Ameerpet"'s first place the pick-up.
	for _, p := range free {
		switch {
		case to == "":
			to = p
		case from == "":
			from = p
		}
	}
	if from != "" && to == "" {
		// "from KPHB" alone: the place is where they are; no drop yet.
	}
	return from, to
}

func groceryIn(toks []token) string {
	for _, t := range toks {
		for item, words := range groceries {
			if t.norm == item || isAny(t, words) {
				return item
			}
		}
	}
	return ""
}

// itemOf is what to search the shop for: the groceries named, in English,
// and other words as they are.
func itemOf(toks []token) string {
	var words []string
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if isAny(t, shopWords) || isAny(t, filler) || isAny(t, toBefore) {
			continue
		}
		// Two-word names: "tea podi".
		if i+1 < len(toks) {
			two := token{t.raw + " " + toks[i+1].raw, Norm(t.raw + " " + toks[i+1].raw)}
			if g := groceryIn([]token{two}); g != "" {
				words = append(words, g)
				i++
				continue
			}
		}
		if g := groceryIn([]token{t}); g != "" {
			words = append(words, g)
			continue
		}
		words = append(words, Latin(t.raw))
	}
	return strings.Join(words, " ")
}

func langOf(text string) Lang {
	if HasTelugu(text) {
		return Telugu
	}
	for _, t := range tokens(text) {
		if isAny(t, teluguMarkers) || groceryIn([]token{t}) != "" && t.norm != "milk" && t.norm != "bread" {
			return Telugu
		}
	}
	return English
}

func wordIn(t token, words map[string][]string) string {
	for k, ws := range words {
		if isAny(t, ws) {
			return k
		}
	}
	return ""
}

func isAny(t token, words []string) bool {
	for _, w := range words {
		if t.norm == Norm(w) {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

func filter(list []string, keep func(string) bool) []string {
	var out []string
	for _, l := range list {
		if keep(l) {
			out = append(out, l)
		}
	}
	return out
}
