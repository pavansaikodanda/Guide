package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Slots is what the model read in a request, in the request's own words.
// Guide checks each word against the request before it uses them
// (flow.ReadIntent): a small model can make things up.
type Slots struct {
	Kind    string `json:"kind"`    // ride, shop or none
	To      string `json:"to"`      // the drop, as written
	From    string `json:"from"`    // the pick-up, as written; "" for here
	Vehicle string `json:"vehicle"` // bike, auto, cab or ""
	Item    string `json:"item"`    // what to buy, in English
}

const system = `You read one request that someone said to a phone helper in Hyderabad, India. It may be in English, in Telugu script, or in Telugu written in English letters, or a mix.
Reply with one JSON object and nothing else:
- kind: "ride" for a cab, auto or bike ride; "shop" for buying things; "none" for anything else.
- to: where they want to go, copied exactly as written in the request, without words such as to, ki, ku, కి, కు, daaka, varaku. Keep the whole place name, with its area. "" when they don't say.
- from: where the ride starts, copied exactly as written, without from, nunchi, నుంచి. "" when they don't say.
- vehicle: "bike", "auto", "cab", or "" when they don't say.
- item: for shopping, the thing to buy in English. Otherwise "".
Never invent a place that is not in the request.`

var examples = [][2]string{
	{"Book an auto to Ameerpet", `{"kind":"ride","to":"Ameerpet","from":"","vehicle":"auto","item":""}`},
	{"Rapido lo Gachibowli DLF ki bike book cheyyi", `{"kind":"ride","to":"Gachibowli DLF","from":"","vehicle":"bike","item":""}`},
	{"నాకు కూకట్‌పల్లి నుంచి సికింద్రాబాద్ స్టేషన్‌కి క్యాబ్ కావాలి", `{"kind":"ride","to":"సికింద్రాబాద్ స్టేషన్","from":"కూకట్‌పల్లి","vehicle":"cab","item":""}`},
	{"I need to go to Apollo hospital jubilee hills now", `{"kind":"ride","to":"Apollo hospital jubilee hills","from":"","vehicle":"","item":""}`},
	{"amma ni KPHB 6th phase nunchi Inorbit mall daaka drop cheyyali", `{"kind":"ride","to":"Inorbit mall","from":"KPHB 6th phase","vehicle":"","item":""}`},
	{"take me home", `{"kind":"ride","to":"home","from":"","vehicle":"","item":""}`},
	{"Blinkit lo 2 litres paalu teppinchu", `{"kind":"shop","to":"","from":"","vehicle":"","item":"milk"}`},
	{"what time is it", `{"kind":"none","to":"","from":"","vehicle":"","item":""}`},
}

// grammar allows only the JSON object above, keys in that order.
const grammar = `root ::= "{\"kind\":" kind ",\"to\":" str ",\"from\":" str ",\"vehicle\":" veh ",\"item\":" str "}"
kind ::= "\"ride\"" | "\"shop\"" | "\"none\""
veh ::= "\"bike\"" | "\"auto\"" | "\"cab\"" | "\"\""
str ::= "\"" [^"\\\x7F\x00-\x1F]{0,60} "\""
`

// maxTokens ends an answer that runs on; a real model closes the JSON
// in well under that, and Guide falls back to its rules when it doesn't.
const maxTokens = 160

func turn(role, text string) string { return "<|im_start|>" + role + "\n" + text + "<|im_end|>\n" }

// Prefix is the part of every prompt that never changes: Open evaluates it
// once.
func Prefix() string {
	var b strings.Builder
	b.WriteString(turn("system", system))
	for _, e := range examples {
		b.WriteString(turn("user", e[0]))
		b.WriteString(turn("assistant", e[1]))
	}
	return b.String()
}

// prompt is one request after the prefix. The empty think block turns
// Qwen3's thinking off.
func prompt(text string) string {
	return turn("user", clean(text)) + "<|im_start|>assistant\n<think>\n\n</think>\n\n"
}

// clean keeps the request from writing the prompt's own markers and from
// running on.
func clean(text string) string {
	text = strings.NewReplacer("<|", "< |", "|>", "| >", "\n", " ").Replace(strings.TrimSpace(text))
	if r := []rune(text); len(r) > 300 {
		text = string(r[:300])
	}
	return text
}

// Read asks the model what text asks for.
func Read(ctx context.Context, m Model, text string) (Slots, error) {
	out, err := m.Complete(ctx, prompt(text), grammar, maxTokens)
	if err != nil {
		return Slots{}, err
	}
	var s Slots
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		return Slots{}, fmt.Errorf("llm: the model wrote %q: %w", out, err)
	}
	for _, f := range []*string{&s.To, &s.From, &s.Item} {
		*f = strings.TrimSpace(*f)
	}
	return s, nil
}

// OpenReader loads the model at path with the request prompt evaluated.
func OpenReader(path string, threads int) (Model, error) { return Open(path, Prefix(), threads) }
