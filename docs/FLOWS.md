# Flows: booking without a cloud AI model

Guide books rides and shops with no cloud AI model and no API key. It
follows written steps instead: "on this screen, tap that; then on the next
screen, type the drop". Each app's steps are a JSON file in
[internal/flow/flows](../internal/flow/flows). The phone's core is built
with the `play` Go build tag, which leaves every AI service's client out.
The one model it has reads the request on the phone itself (below).

This page says how the flows work, how to write or fix one, and how to
check one on a phone.

## How a task runs

1. **Read the request by rules.** `ParseIntent` reads Telugu (in its script
   or in English letters) and English: the vehicle (bike, auto, cab), the
   apps named, the pick-up and the drop, or the things to buy. "Ameerpet ki
   auto", "KPHB nunchi Ameerpet ki bike kavali", "book a cab to the airport
   from Kukatpally", "paalu teppinchu". Saved places come from the person's
   notes in Guide: a note `Home: Flat 302, KPHB Phase 1` makes "intiki" and
   "home" mean that address (also hospital, son, daughter, office, temple).
   A request it can't read gets "I didn't understand", with an example, in
   the person's language. It never guesses a place.

   For a ride, an open model on the phone then reads the same words
   (`ReadIntent`, internal/flow/model.go): Qwen3 (Apache 2.0) on llama.cpp
   (MIT), in internal/llm. A phone with about 6 GB of memory or more gets
   Qwen3 4B in 4-bit (about 2.5 GB); a smaller one gets Qwen3 0.6B (about
   640 MB), which only reads requests (libcore `pickModel`). It finds the
   drop and pick-up in longer sentences the rules cut wrong ("my daughter
   stays near Inorbit mall, get me an auto there"). Its answer is held to a
   fixed JSON shape (a grammar), and a place it gives is used only when
   every word of it is a word the person said; a place it made up is
   dropped. The apps and the vehicle stay as the rules read them, and
   shopping is rules only. With no model yet, or when it fails or takes
   over 15 seconds, the rules answer alone.

   With the 4B model, the same model also takes steps in a ride app where
   the fixed steps run out on the way to the fare list (internal/flow,
   step.go): on a screen no flow knows, a screen that has no step toward
   the fares, or one that stays the same after the steps were tried. It
   gets a short numbered list of the screen's buttons and fields, at most
   30, and answers one of tap N, type N drop, type N pickup, back, wait or
   stuck (a grammar again). The list leaves out anything that books,
   confirms, requests, cancels, pays or signs in, and the model types only
   the drop or the pick-up the person said. It works toward the fare list
   only: booking, paying and cancelling stay on the fixed steps and the
   person's yes. It takes at most 8 steps an app, stops when it repeats a
   step three times, and its thinking time does not count against the
   flow's own time limit. When it says stuck, the app is left out (or
   handed over) as before. Each step is in the trace that Send app screens
   shares.

   The model is not in the APK, which grows only by llama.cpp's code. The
   core downloads it once (about 2.5 GB, or 640 MB) into the app's own storage, by
   itself only while the phone is on Wi-Fi or another network that costs no
   data, picks the download up where it stopped, and keeps it only when its
   SHA-256 matches the one Hugging Face gives for the file. Opening Guide
   starts the download, without waiting for the Accessibility service, and
   Guide's screen shows how it stands, with Download now, which asks before
   it uses mobile data. Nothing the person says is sent anywhere. `GUIDE_LLAMA=off scripts/androidcore.sh` builds a core
   without it.
2. **Every step looks at the screen first.** The engine reads the screen,
   clears anything in the way (rules.json), works out which of the app's
   screens it is, and does that screen's steps toward the goal. Then it
   looks again. It doesn't assume a tap worked: it goes by what the screen
   shows next.
3. **It never hands the phone over while reading fares.** A tap that
   leaves the screen as it was is tried again a different way: a recent
   place under the search bar that does nothing sends Guide to the search
   bar to type the drop, and a tap the app answers as stale is made again
   at the same point. An app whose screens Guide can't get past (stuck
   after three tries, or a screen no flow describes) is left out of the
   comparison, and the summary says which and why ("Ola didn't respond to
   my taps, so I left it out"). The screen is saved for whoever fixes the
   flow (below). Guide never taps something it can't name.
4. **The person decides once.** They say where to; Guide reads every
   app's fares and asks one question on a compare card: the best price
   first ("Best price · Rapido Auto ₹95 · 3 min"), the quickest next when
   it is another ride, then each other app's ride of the same kind, then
   the rest. When two apps or more have that kind of ride, the card ends
   with "All 3: Rapido, Uber, Ola · first driver wins": Guide books it in
   each app, keeps the first driver who accepts and cancels the others
   while cancelling is free. With one ride it asks "Book Ola Mini for
   ₹246?". That pick is the booking's yes: Guide's gateway writes the
   buttons and lets that booking through (one per app for "all") while
   the app shows that ride at that fare or less. A dearer fare, a cancel
   with a fee, or booking on more apps asks again. Paying, adding
   money and banking apps stay refused by the same rules.

A ride: open each ride app installed, reach its fare list, read every fare,
ask which to book, book it, wait for a driver, read back the OTP, vehicle,
plate and driver. No driver: ask once to book on more apps under a cap;
keep the first driver, cancel the rest while cancelling is free; book again
if a driver cancels. A shop (Blinkit): search the item, ask which product,
add it to the cart, open the cart, and stop. The person pays.

## A flow file

One file per app, `flows/<app>.json`. A short example:

```json
{
  "name": "Rapido",
  "package": "com.rapido.passenger",
  "kind": "ride",
  "verified": false,
  "checked": "Not yet checked on a phone.",
  "vehicles": {"bike": ["Bike", "Bike Lite"], "auto": ["Auto"], "cab": ["Cab Economy", "Cab"]},
  "screens": [
    {
      "name": "home",
      "is": ["idle"],
      "when": {"any": [{"text": ["Where are you going?", "Where to?"]}]},
      "do": {
        "fares": [
          {"tap": {"text": ["Where are you going?", "Where to?"]}},
          {"type": "${drop}", "into": {"role": "input", "state": "editable"}},
          {"pick": "drop"}
        ]
      }
    },
    {
      "name": "fare list",
      "is": ["fares"],
      "when": {"all": [{"text": ["Bike", "Auto", "Cab"]}, {"text": ["₹"]}]},
      "do": {"book": [{"vehicle": true}, {"tap": {"text": ["Book"], "role": "button", "area": "bottom"}}]}
    }
  ]
}
```

- `kind` is `ride` or `shop`. `package` is the app's Android package.
- `verified` says whether someone checked these screens on a real phone.
  `checked` says with which app version and when. An unchecked flow says so
  in the task's summary.
- `vehicles` are the words the app's fare list uses for each kind of ride.
  Guide reads the fares by these and by the ₹ amounts beside them.
- `add` (shops only) finds the Add button on each search result.

### Any ride app: the common screens

Every ride app has the same few screens: a search bar ("Where to?", "Where
are you going?"), a destination field, its suggestions, a fare list with a
button that books, a wait for a driver, a driver on the way with an OTP or
PIN, and cancelling. [generic.go](../internal/flow/generic.go) tells these
apart by what they say, in English, Telugu and Hindi, not by any one app's
layout, so a ride app needs no screens of its own to work. Namma Yatri's and
inDrive's files only name the app and its rides.

An app's own screens come first, and the common ones fill in what it
doesn't know. So a file only has to describe where an app differs.

- **Home.** When one of the recent or saved places under the search bar
  has every word of the drop (Mind Space in "Raheja Mindspace"), Guide taps
  it. When none or more than one does, or the drop is only a kind of place
  ("railway station"), it taps the search bar instead.
- **Destination field.** An input whose hint or label says where to, or the
  focused field when it says nothing. It types the drop and picks the
  suggestion, as `pick` does below.
- **Fare list.** A screen where Guide can read at least one fare (a ride's
  name and a ₹ amount on its row) and a button that books, confirms,
  requests or chooses. A screen with a pay or add-money button is never the
  fare list. Ride names come from the app's `vehicles`, then from common
  ones (Moto, Mini, Sedan, Hatchback, Auto and the like).
- **Driver on the way.** An OTP or PIN, or words like "is on the way". A
  sign-in screen's OTP is a sign-in, not a driver.

What the common screens can't promise: an app whose screens show no text
to read (only pictures), an unusual step such as choosing between drivers'
offers on inDrive, and words they don't know. Those screens are handed to
the person, as any unknown screen is. None of this has been checked on a
real phone.

### Screens

A screen has a `name`, a `when` that tells it apart, what it `is`, and what
to `do` on it for each goal. The first screen whose `when` fits is the one,
so put the narrow ones (a cancel dialog) before the broad ones (the home
screen).

`is` says what reaching the screen means: `idle`, `fares`, `searching`,
`assigned`, `no_driver`, `driver_cancelled`, `cancel_fee`, `cancelled`,
`results`, `cart`, `signin`.

`do` maps a goal to its steps. `"*"` is for any goal without its own. The
goals Guide asks for:

| Goal | Used for | Done at a screen that is |
|---|---|---|
| `fares` | reaching the fare list | `fares` |
| `book` | booking the picked ride | `searching`, `assigned`, `no_driver` |
| `await` | waiting for a driver | `assigned`, `no_driver`, `driver_cancelled` |
| `cancel` | cancelling a booking | `cancelled`, `idle`, `cancel_fee` |
| `cancel_anyway` | cancelling after the person said yes to the fee | `cancelled`, `idle` |
| `results` | a shop's search results | `results` |
| `cart` | a shop's cart | `cart` |

A screen with no steps toward the goal, one that stays the same after
three tries, or one Guide has been on six times, counts as stuck: while
reading fares the app is left out; after the person's pick it is handed
over. A waiting screen (a search
for drivers) has one step, `{"wait": 3000}`, and is never counted as stuck.

### When

```json
"when": {
  "all":  [ ...targets, every one must be on the screen ],
  "any":  [ ...targets, at least one ],
  "none": [ ...targets, none of them ],
  "keyboard": "shown",
  "fares": 1
}
```

`fares` asks for at least that many fares Guide can read on the screen.

### Targets

A target finds one element. Everything given must fit.

- `id`: resource ids, whole (`com.rapido.passenger:id/where_to`) or the part
  after `:id/` (`where_to`). The surest way, when the app has them.
- `text`: words in the element's label, any one of them, as whole words.
  `"Book Bike"` fits "Book Bike ₹62". `exact: true` asks for the whole
  label. `loose: true` also lets a phrase start a word ("where to" fits
  "Where to go?", "book" fits "Booking"). A label already carries a field's
  hint and description. Put the Telugu and Hindi wording in too when the app
  has it.
- `role`: button, input, text, image, list, switch, checkbox, tab or link.
- `state`: editable, selected and the like.
- `area`: top or bottom (the outer fifths), upper or lower (the halves),
  left or right.
- `nth`: the nth match in reading order, from 1. `lowest: true`: the one
  lowest on the screen.

### Actions

Each action does one thing (a `wait` may go with a tap):

- `{"tap": target}`; with `"optional": true` it goes on when the target
  isn't there.
- `{"type": "${drop}", "into": target, "submit": true}`: types into the
  field (`${drop}`, `${pickup}`, `${item}`). With no `into`, the focused
  field.
- `{"pick": "drop"}`: taps the suggestion that matches the place typed,
  among those below the field (or `among`). When it isn't clear which, it
  asks the person.
- `{"vehicle": true}`: taps the fare row of the ride the person picked.
- `{"key": "back"}` or `{"key": "enter"}`.
- `{"wait": 2000}`: waits for the screen to change.
- `"if": "pickup"` or `"unless": "pickup"`: only when the variable is set,
  or not.

### rules.json: what gets in the way

Rules clear screens that can show up in any app: permission dialogs,
"rate your ride", "update available", promotions, no internet, a changed
fare, a sign-in. Each has a `when` and a `do`:

- `tap`: taps `tap` (or presses Back when it isn't there).
- `back`: presses Back.
- `offline`: stops and tells the person there's no internet.
- `fare_changed`: asks the person again with the new fare.
- `signin`: the person isn't signed in, so Guide skips that app and says so.
  It never signs in.
- `handoff`: hands the screen over.

When Guide's own screen or another app is in front of the app a flow is
driving (a card or the request left on top, or the app closed), Guide
opens the app again, up to twice, before it calls the screen unknown. A
permission or location dialog, or an app hidden by any other rule, such
as a payment app, is left alone.

`"unknown": true` keeps a rule to screens that aren't the app's own, for
words like "Close" that the app's own screens also have.

## Writing or fixing a flow

1. **Get the real screens.** Run Guide on the phone with the app. Each
   screen Guide hands over or gets stuck on is written to the log as
   `flow: screen dump`, with every element's role, label, id and position.
   On the phone each dump is also saved as a text file in the app's
   `flow-dumps` folder, with a trace of every run (each screen Guide read,
   which of the app's screens it took it for, and every tap and typing
   with the phone's answer). The trace is saved at the end of the run and
   at each hand-over, so it is there while the person still holds the
   phone. A screen the gateway hides (Guide's own, or an app a rule
   blocks) shows as `app blocked app ()` with a `note` naming the rule.
   **Settings › Send app screens** puts the newest of them in one file in
   Downloads and opens the share sheet. On a computer, set
   `GUIDE_FLOW_DUMPS=/some/folder`.
2. **Write the `when` from what's always there** on that screen: an id if
   the app has one, otherwise a heading. Avoid prices, names and times.
3. **Write the steps.** Prefer ids, then exact words, then role and area.
4. **Try it without rebuilding** (computer only): set `GUIDE_FLOWS` to a
   folder with your `rules.json` and app files. Guide uses that folder in
   place of the built-in flows when it loads. A broken file falls back to
   the built-in flows, and the log says why.
5. **Add a test** in [internal/flow/flow_test.go](../internal/flow/flow_test.go)
   with the fake phone in `fake_test.go`: describe the screens you saw and
   how taps move between them, then check what Guide tapped and typed. A
   test with a dump's real labels keeps the flow from breaking later.
6. **Run** `go test ./internal/flow/...`. Loading checks every file (unknown
   fields, missing names, steps that do two things), so a mistake shows as
   a test failure, not on the phone.
7. Once it worked on a real phone, set `verified` to true and write the
   app version and date in `checked`.

## Which flows are checked

None yet. Rapido, Uber, Ola, Namma Yatri, inDrive and Blinkit were written
from how those apps' screens are described, and the common ride screens from
what ride apps usually say, not from a phone. Expect the first run on each app
to hand over a few screens. Each handover is a dump that says exactly what
to fix. See [TESTING.md](TESTING.md) for how to try a ride without booking
one by mistake.
