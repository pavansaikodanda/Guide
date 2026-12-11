package flow

import (
	"strings"
	"unicode"
)

// Place is a place Guide knows by name: what it types into a ride app's
// search, and the ways people say it.
type Place struct {
	Name    string   // as the apps know it: "Ameerpet"
	Aliases []string // other spellings, Telugu among them
}

// places are Hyderabad's common pick-up and drop points. A place not here
// is typed as the person said it, and the app's own suggestions (its
// recent places among them) decide.
var places = []Place{
	{"KPHB Colony", []string{"KPHB", "కేపీహెచ్‌బీ", "కెపిహెచ్బి", "kphb colony"}},
	{"Ameerpet", []string{"అమీర్‌పేట్", "అమీర్పేట", "amirpet", "ameerpet metro"}},
	{"HITEC City", []string{"hitech city", "hi tech city", "hitec", "హైటెక్ సిటీ", "హైటెక్ సిటి", "hitec city"}},
	{"Secunderabad Railway Station", []string{"secunderabad station", "సికింద్రాబాద్ స్టేషన్", "secunderabad railway station"}},
	{"Secunderabad", []string{"సికింద్రాబాద్", "sikindrabad"}},
	{"Kukatpally", []string{"కూకట్‌పల్లి", "కూకట్పల్లి", "kukatpalli"}},
	{"Gachibowli", []string{"గచ్చిబౌలి", "gachibouli"}},
	{"Madhapur", []string{"మాదాపూర్", "madapur"}},
	{"Kondapur", []string{"కొండాపూర్"}},
	{"Miyapur", []string{"మియాపూర్"}},
	{"Begumpet", []string{"బేగంపేట్", "బేగంపేట", "begampet"}},
	{"Banjara Hills", []string{"బంజారా హిల్స్", "banjara hills"}},
	{"Jubilee Hills", []string{"జూబ్లీ హిల్స్", "jubilee hills", "jublee hills"}},
	{"Dilsukhnagar", []string{"దిల్‌సుఖ్‌నగర్", "దిల్సుఖ్ నగర్", "dilsukh nagar"}},
	{"LB Nagar", []string{"ఎల్బీ నగర్", "ఎల్‌బీ నగర్", "l b nagar"}},
	{"Mehdipatnam", []string{"మెహదీపట్నం", "mehdipatnam"}},
	{"Charminar", []string{"చార్మినార్"}},
	{"Koti", []string{"కోఠి", "కోటి"}},
	{"Abids", []string{"అబిడ్స్"}},
	{"Uppal", []string{"ఉప్పల్"}},
	{"Nampally Railway Station", []string{"nampally station", "నాంపల్లి స్టేషన్", "hyderabad deccan station"}},
	{"Nampally", []string{"నాంపల్లి"}},
	{"Kacheguda Railway Station", []string{"kacheguda station", "కాచిగూడ స్టేషన్", "kacheguda"}},
	{"Rajiv Gandhi International Airport", []string{"airport", "shamshabad airport", "rgia", "ఎయిర్‌పోర్ట్", "ఎయిర్పోర్ట్", "విమానాశ్రయం", "shamshabad"}},
	{"Lingampally", []string{"లింగంపల్లి"}},
	{"Manikonda", []string{"మణికొండ"}},
	{"Tarnaka", []string{"తార్నాక"}},
	{"Malkajgiri", []string{"మల్కాజ్‌గిరి", "మల్కాజిగిరి"}},
	{"Panjagutta", []string{"పంజాగుట్ట", "punjagutta"}},
	{"Somajiguda", []string{"సోమాజిగూడ"}},
	{"Himayatnagar", []string{"హిమాయత్‌నగర్", "himayat nagar"}},
	{"Moosapet", []string{"మూసాపేట్"}},
	{"Chandanagar", []string{"చందానగర్"}},
	{"Nizampet", []string{"నిజాంపేట్"}},
}

// Saved is a place of the person's own, from their notes in Guide: what
// they call it, and the address the app is given.
type Saved struct {
	Kind    string // home, hospital, son, daughter, office, temple, or the name they gave
	Address string
}

// savedWords are the words for each kind of saved place, as people say
// them in English, in Telugu letters and in English letters.
var savedWords = map[string][]string{
	"home":     {"home", "house", "my house", "illu", "inti", "intiki", "intlo", "ఇల్లు", "ఇంటికి", "ఇంటి", "మా ఇంటికి", "ఇంటికీ"},
	"hospital": {"hospital", "aaspatri", "aspatri", "asupatri", "davakhana", "ఆసుపత్రి", "ఆస్పత్రి", "హాస్పిటల్", "దవాఖానా", "హాస్పిటల్‌కి"},
	"son":      {"son", "son's house", "sons house", "son house", "abbayi", "abbai", "koduku", "అబ్బాయి", "కొడుకు", "అబ్బాయి ఇంటికి", "అబ్బాయి ఇల్లు", "abbayi intiki", "koduku intiki"},
	"daughter": {"daughter", "daughter's house", "daughters house", "ammayi", "ammai", "kuthuru", "kooturu", "అమ్మాయి", "కూతురు", "అమ్మాయి ఇంటికి", "ammayi intiki"},
	"office":   {"office", "aafeesu", "ఆఫీసు", "ఆఫీస్"},
	"temple":   {"temple", "gudi", "గుడి", "గుడికి"},
	"recent":   {"last place", "same place", "malli akkadiki", "మళ్ళీ అక్కడికి"},
}

// SavedFromNotes reads the person's saved places from their notes:
// "Home: Flat 302, KPHB Phase 1", "Hospital is Apollo, Jubilee Hills",
// "Recent: Ameerpet Metro". Other notes are left alone.
func SavedFromNotes(notes []string) []Saved {
	var out []Saved
	for _, n := range notes {
		n = strings.TrimSpace(n)
		label, addr, ok := strings.Cut(n, ":")
		if !ok {
			label, addr, ok = cutWord(n, " is ")
		}
		if !ok {
			label, addr, ok = cutWord(n, " = ")
		}
		if !ok {
			continue
		}
		label, addr = strings.TrimSpace(label), strings.Trim(strings.TrimSpace(addr), ".")
		if addr == "" || len([]rune(label)) > 40 {
			continue
		}
		kind := savedKind(label)
		if kind == "" {
			continue
		}
		out = append(out, Saved{Kind: kind, Address: addr})
	}
	return out
}

func cutWord(s, sep string) (string, string, bool) {
	i := strings.Index(strings.ToLower(s), sep)
	if i < 0 {
		return "", "", false
	}
	return s[:i], s[i+len(sep):], true
}

// savedKind says which kind of saved place a label names ("my home",
// "Amma's hospital", "son's house"), "" for none.
func savedKind(label string) string {
	l := " " + Norm(label) + " "
	l = strings.ReplaceAll(l, " my ", " ")
	best, kind := 0, ""
	for k, words := range savedWords {
		for _, w := range words {
			w = Norm(w)
			if strings.Contains(l, " "+w+" ") && len(w) > best {
				best, kind = len(w), k
			}
		}
	}
	return kind
}

// Resolve turns the words a person used for a place into what to type in
// the app: a saved place's address, a known place's name, or their own
// words in English letters.
func Resolve(words string, saved []Saved) string {
	words = strings.TrimSpace(words)
	if words == "" {
		return ""
	}
	if k := savedKind(words); k != "" {
		for i := len(saved) - 1; i >= 0; i-- { // the newest note wins
			if saved[i].Kind == k {
				return saved[i].Address
			}
		}
	}
	if p, ok := KnownPlace(words); ok && !saysMore(words, p) {
		return p.Name
	}
	return titleCase(Latin(words))
}

// saysMore reports whether words have a word that is not of the place's
// name or its other names: "KPHB phase 2 colony" is a part of KPHB Colony,
// and is typed as said, not as KPHB Colony.
func saysMore(words string, p Place) bool {
	known := map[string]bool{}
	for _, a := range append([]string{p.Name}, p.Aliases...) {
		for _, w := range strings.Fields(Norm(Latin(a))) {
			known[Key(w)] = true
		}
	}
	for _, w := range strings.Fields(Norm(Latin(words))) {
		if !known[Key(w)] {
			return true
		}
	}
	return false
}

// KnownPlace finds a place of the list in the words.
func KnownPlace(words string) (Place, bool) {
	k := Key(words)
	n := Norm(words)
	best, bi := 0, -1
	for i, p := range places {
		for _, a := range append([]string{p.Name}, p.Aliases...) {
			ak := Key(a)
			hit := ak != "" && (k == ak || strings.Contains(k, ak) && len(ak) >= 4) ||
				strings.Contains(" "+n+" ", " "+Norm(a)+" ")
			if hit && len(ak) > best {
				best, bi = len(ak), i
			}
		}
	}
	if bi < 0 {
		return Place{}, false
	}
	return places[bi], true
}

// PlaceScore says how well a suggestion's label is the place: the words of
// the place it has (by their sound skeletons), and more when it starts
// with them. 0 is not at all.
func PlaceScore(place, label string) int {
	pw := strings.Fields(Norm(Latin(place)))
	lw := strings.Fields(Norm(Latin(label)))
	if len(pw) == 0 || len(lw) == 0 {
		return 0
	}
	var lk []string
	for _, w := range lw {
		lk = append(lk, Key(w))
	}
	score := 0
	for _, w := range pw {
		if len(w) < 2 {
			continue
		}
		if keyIn(Key(w), lk) {
			score++
		}
	}
	if score == 0 {
		// Spelt as one word in one and two in the other: "HITEC City",
		// "Hitechcity".
		if strings.Contains(Key(label), Key(place)) && len(Key(place)) >= 4 {
			return 2
		}
		return 0
	}
	if Key(lw[0]) == Key(pw[0]) {
		score++
	}
	if score >= len(pw) {
		score++ // every word of the place
	}
	return score
}

// keyIn reports whether a word's sound skeleton is among the label's: the
// same, or, for a word of five letters or more, one letter off
// (Mindspace, Mindspce).
func keyIn(k string, keys []string) bool {
	for _, l := range keys {
		if l == k || len(k) >= 5 && len(l) >= 5 && oneOff(k, l) {
			return true
		}
	}
	return false
}

// oneOff reports whether a and b differ by one letter changed, added or
// left out.
func oneOff(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) > len(rb) {
		ra, rb = rb, ra
	}
	if len(rb)-len(ra) > 1 {
		return false
	}
	i := 0
	for i < len(ra) && ra[i] == rb[i] {
		i++
	}
	if len(ra) == len(rb) {
		return string(ra[i+1:]) == string(rb[i+1:])
	}
	return string(ra[i:]) == string(rb[i+1:])
}

// placeCovers reports whether a label has all of the place: each of its
// words, or the place written as one word (Mind Space in "Raheja
// Mindspace").
func placeCovers(place, label string) bool {
	pw := strings.Fields(Norm(Latin(place)))
	lw := strings.Fields(Norm(Latin(label)))
	if len(pw) == 0 || len(lw) == 0 {
		return false
	}
	if k := Key(place); len(k) >= 5 && strings.Contains(Key(label), k) {
		return true
	}
	var lk []string
	for _, w := range lw {
		lk = append(lk, Key(w))
	}
	for _, w := range pw {
		if len(w) >= 2 && !keyIn(Key(w), lk) {
			return false
		}
	}
	return true
}

// vaguePlace: a place said only by its kind (railway station, hospital)
// could be any of the recent places of that kind, so it is searched.
func vaguePlace(place string) bool {
	for _, w := range strings.Fields(Norm(Latin(place))) {
		if !isAny(token{w, w}, vagueWords) {
			return false
		}
	}
	return true
}

var vagueWords = []string{"railway", "station", "bus", "stand", "hospital", "airport", "mall", "market", "temple",
	"school", "college", "office", "park", "metro", "the", "main", "road", "hotel", "bank", "clinic"}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		if len(r) > 0 && unicode.IsLower(r[0]) {
			r[0] = unicode.ToUpper(r[0])
		}
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}
