package flow

import (
	"strings"
	"unicode"
)

// Telugu words are read without a model: in English letters (Latin), and
// as a sound skeleton (Key) that spellings of the same word share, so that
// "అమీర్‌పేట్", "Ameerpet" and "amirpet" are one place.

var teluguConsonants = map[rune]string{
	'క': "k", 'ఖ': "kh", 'గ': "g", 'ఘ': "gh", 'ఙ': "n",
	'చ': "ch", 'ఛ': "chh", 'జ': "j", 'ఝ': "jh", 'ఞ': "n",
	'ట': "t", 'ఠ': "th", 'డ': "d", 'ఢ': "dh", 'ణ': "n",
	'త': "t", 'థ': "th", 'ద': "d", 'ధ': "dh", 'న': "n",
	'ప': "p", 'ఫ': "ph", 'బ': "b", 'భ': "bh", 'మ': "m",
	'య': "y", 'ర': "r", 'ఱ': "r", 'ల': "l", 'ళ': "l", 'వ': "v",
	'శ': "sh", 'ష': "sh", 'స': "s", 'హ': "h",
}

var teluguVowels = map[rune]string{
	'అ': "a", 'ఆ': "aa", 'ఇ': "i", 'ఈ': "ee", 'ఉ': "u", 'ఊ': "oo",
	'ఋ': "ru", 'ఎ': "e", 'ఏ': "e", 'ఐ': "ai", 'ఒ': "o", 'ఓ': "o", 'ఔ': "au",
}

var teluguSigns = map[rune]string{
	'ా': "aa", 'ి': "i", 'ీ': "ee", 'ు': "u", 'ూ': "oo", 'ృ': "ru",
	'ె': "e", 'ే': "e", 'ై': "ai", 'ొ': "o", 'ో': "o", 'ౌ': "au",
}

const (
	virama   = '్'
	anusvara = 'ం'
	visarga  = 'ః'
	zwnj     = '‌'
	zwj      = '‍'
)

// HasTelugu reports whether the text has Telugu letters.
func HasTelugu(s string) bool {
	for _, r := range s {
		if r >= 0x0C00 && r <= 0x0C7F {
			return true
		}
	}
	return false
}

// Latin writes Telugu text in English letters; other text stays as it is.
// A word spelt with the names of English letters, as people write
// acronyms (కేపీహెచ్‌బీ), comes out as the acronym (KPHB).
func Latin(s string) string {
	var out []string
	for _, w := range strings.Fields(s) {
		if a, ok := acronym(w); ok {
			out = append(out, a)
			continue
		}
		out = append(out, latinWord(w))
	}
	return strings.Join(out, " ")
}

func latinWord(w string) string {
	var b strings.Builder
	rs := []rune(w)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if c, ok := teluguConsonants[r]; ok {
			b.WriteString(c)
			next := rune(0)
			if i+1 < len(rs) {
				next = rs[i+1]
			}
			switch {
			case next == virama:
				i++
			case teluguSigns[next] != "":
				b.WriteString(teluguSigns[next])
				i++
			default:
				b.WriteString("a")
			}
			continue
		}
		switch {
		case teluguVowels[r] != "":
			b.WriteString(teluguVowels[r])
		case r == anusvara:
			// m before p, b, m; n elsewhere.
			if i+1 < len(rs) && strings.ContainsAny(teluguConsonants[rs[i+1]], "pbm") {
				b.WriteString("m")
			} else {
				b.WriteString("n")
			}
		case r == visarga:
			b.WriteString("h")
		case r == zwnj || r == zwj || r == virama:
		case r >= 0x0C66 && r <= 0x0C6F: // Telugu digits
			b.WriteRune('0' + (r - 0x0C66))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// letterNames are English letters as Telugu writes their names.
var letterNames = []struct{ name, letter string }{
	{"డబ్ల్యూ", "W"}, {"ఎక్స్", "X"}, {"హెచ్", "H"}, {"క్యూ", "Q"}, {"జెడ్", "Z"},
	{"ఎఫ్", "F"}, {"ఎల్", "L"}, {"ఎమ్", "M"}, {"ఎం", "M"}, {"ఎన్", "N"}, {"ఆర్", "R"},
	{"ఎస్", "S"}, {"బీ", "B"}, {"సీ", "C"}, {"డీ", "D"}, {"జీ", "G"}, {"జే", "J"},
	{"కే", "K"}, {"పీ", "P"}, {"టీ", "T"}, {"యూ", "U"}, {"వీ", "V"}, {"వై", "Y"},
	{"ఏ", "A"}, {"ఈ", "E"}, {"ఐ", "I"}, {"ఓ", "O"},
}

// acronym reads a word made of letter names (at least two): కేపీహెచ్‌బీ
// is KPHB. A postposition after them (కి, కు, లో) stays out of it.
func acronym(w string) (string, bool) {
	w = strings.Map(func(r rune) rune {
		if r == zwnj || r == zwj {
			return -1
		}
		return r
	}, w)
	var b strings.Builder
	n := 0
	for w != "" {
		hit := false
		for _, l := range letterNames {
			if strings.HasPrefix(w, l.name) {
				b.WriteString(l.letter)
				w = w[len(l.name):]
				n++
				hit = true
				break
			}
		}
		if !hit {
			return "", false
		}
	}
	return b.String(), n >= 2
}

// Key is a word's sound skeleton: Latin, lower case, long vowels short,
// doubled letters single and aspirates plain, so that the ways people
// spell a Telugu word in English letters meet.
func Key(s string) string {
	s = strings.ToLower(Latin(s))
	// A word's last y is said i: Kukatpally, Kukatpalli.
	ws := strings.Fields(s)
	for i, w := range ws {
		if strings.HasSuffix(w, "y") && len(w) > 2 {
			ws[i] = w[:len(w)-1] + "i"
		}
	}
	s = strings.Join(ws, " ")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	k := b.String()
	for _, p := range [][2]string{
		{"aa", "a"}, {"ee", "i"}, {"ii", "i"}, {"oo", "u"}, {"uu", "u"},
		{"ph", "f"}, {"w", "v"}, {"z", "j"}, {"q", "k"}, {"c", "k"}, {"kh", "k"}, {"gh", "g"},
		{"th", "t"}, {"dh", "d"}, {"bh", "b"}, {"sh", "s"}, {"kk", "k"},
	} {
		k = strings.ReplaceAll(k, p[0], p[1])
	}
	var d strings.Builder
	var last rune
	for _, r := range k {
		if r != last {
			d.WriteRune(r)
		}
		last = r
	}
	return d.String()
}
