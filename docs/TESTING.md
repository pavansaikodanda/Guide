# Testing ride booking

How Guide's ride booking is tested: what the automated tests check, what
only a phone can show, and how to try it on a phone without paying for a
ride by mistake.

## Last run: 3 December 2026, on a cloud Linux computer

- Go tests: 3,085 passed, 78 skipped, 1 failed, in 46 packages. The one
  failure is `internal/update` TestHelperKeepsWhatItCannotMoveBack. It fails
  only when run as root, because root can delete a read-only file. It passes
  when run as a normal user, and it fails the same way on unmodified Pinky.
- Android app: not built. The Android SDK comes from dl.google.com, and that
  computer's network refused the download (403). The Kotlin unit tests need
  the SDK too, so they didn't run either.
- Emulator and screen recordings: none. That computer has no KVM, so an
  Android emulator can't start, and there is nothing to record. No
  recording was made.
- Walkthrough video: [docs/demo/guide-ride-walkthrough.mp4](demo/guide-ride-walkthrough.mp4)
  shows these scenarios as a drawn mockup, made from Guide's own card
  wording and rules with sample fares. It is not a recording of the app.

"Automated" below means a Go test checks it on every run. "Phone" means it
depends on the ride apps' real screens, the speech engines or the model's
choices, so only a run on a phone shows it.

## Scenarios

### 1. Compare fares across apps

- Steps: say "KPHB ki cab book cheyyi" with Rapido, Uber and Ola installed
  and signed in.
- Expected: Guide opens each app with the same pickup and drop and notes
  each vehicle's fare and time to pickup. It skips any app that isn't
  installed or asks you to sign in.
- Automated: the system prompt carries these steps (pilot TestRidePrompt):
  pass. App guides for Rapido, Uber and Ola load (guides tests): pass.
- Phone: whether the agent finds the fares on each app's real screens. Not
  run yet.

### 2. Pick one ride

- Steps: after the comparison, a card lists every ride, cheapest first, as
  "App Vehicle ₹fare, N min", and reads it aloud. Tap one.
- Expected: Guide books the ride you tapped. "None of these" ends the task.
  The card waits 3 minutes for an answer.
- Automated (gateway TestChoiceCard, mcp TestRequestApprovalRideSchema,
  standalone TestNeedOptionsJSON, TestOptions): pass. These check that:
  - the options reach the card;
  - a tap returns that option;
  - a yes with no pick, or a no, books nothing;
  - 1 option, or more than 6, is refused;
  - the card waits 3 minutes.
- Phone: the large option buttons on the card and the read-aloud. Not run
  yet.

### 3. Book on several apps and keep the cheapest

- Steps: book one ride. If no driver accepts in 3 to 5 minutes, a card asks
  "Book up to N rides in Rapido, Uber and Ola, ₹X or less each, and cancel
  the extras while cancelling is free?". Say yes.
- Expected:
  - Guide books the same trip in the other apps with no more cards.
  - Once a driver accepts, Guide cancels the bookings still looking for a
    driver, which is free.
  - If more than one driver has accepted, Guide keeps the cheapest and
    cancels the rest.
  - A cancel that shows a fee asks you first.
- Automated (gateway TestRidePlanConsent, TestRidePlan,
  TestRidePlanRebookCap): pass. These check that:
  - the card's question is Guide's own wording, not the agent's;
  - only a yes sets the plan;
  - bookings at or under the cap go through, and above it they ask;
  - apps outside the plan ask;
  - cancelling goes through while the screen shows no fare or fee, and a
    fee in English or Telugu asks;
  - paying is still refused.
- Phone: which driver accepts first, and keeping the cheapest. That is the
  agent's own judgement. Not run yet.

### 4. Driver cancels: book again

- Steps: during a booking, the driver cancels.
- Expected: if the app looks for another driver by itself, Guide waits.
  Otherwise it books again, at most twice, then stops and tells you.
- Automated (gateway TestRidePlanRebookCap): pass. Rebookings count
  against max_bookings, and the next one past it asks you.
- Phone: telling a driver's cancel apart on each app's screen. Not run yet.

### 5. Fare cap and surge: ask again

- Steps: the fare goes up between the comparison and the booking, or goes
  above the plan's cap.
- Expected: more than ₹5 above the ride you picked asks you again. Above the
  plan's cap, the booking card asks with the new fare.
- Automated: a fare above the cap asks (TestRidePlan "over the cap"), and a
  booking with no fare on the screen asks: pass. The ₹5 recheck is in the
  prompt (TestRidePrompt): pass.
- Phone: the recheck itself is the agent's. Not run yet.

### 6. Read back the OTP and the vehicle

- Steps: a driver accepts.
- Expected: the result card and the voice give the app, the vehicle, its
  model, colour and plate, the driver's name, the OTP or PIN, the time to
  pickup and the fare. It's in Telugu script when you asked in Telugu
  (also in English letters), and in Hindi or English otherwise.
- Automated: the trip OTP stays readable in ride apps and is still hidden in
  other apps and notifications (policy TestRideCodesShown): pass. A Telugu
  request in English letters gets a Telugu-script summary (pilot
  TestRomanTelugu, TestScriptLanguage, TestRidePrompt): pass.
- Phone: the Telugu text-to-speech voice. Not run yet.

### 7. Bank and UPI apps are blocked, paying is refused

- Steps: anything that would open a bank, UPI or wallet app, or press Pay,
  Add money or a UPI or wallet button in a ride app.
- Expected: refused. You always pay the driver yourself.
- Automated (policy TestIndianFinanceAppsBlocked, TestRidePaymentsDenied,
  TestRideBookingsAsk; gateway TestRideTitle): pass. These check that:
  - Indian bank, UPI and wallet apps are blocked;
  - paying in a ride app is refused, also in Hindi and Telugu;
  - booking asks with the ride and fare on the card, and Always allow can't
    turn that off.

### 8. Telugu and English voice

- Steps: tap the microphone and say "KPHB ki cab book cheyyi",
  "కేపీహెచ్‌బీ కి క్యాబ్ బుక్ చెయ్యి", or "Book a cab to KPHB".
- Expected: voice input listens for Telugu first, and on Android 14 and
  later also Indian English and Hindi. The agent types the place in English
  (KPHB, Ameerpet, HITEC City). It asks with options when the app suggests
  more than one place.
- Automated: Telugu and Hindi button words are read as booking or paying
  (policy TestIndicWords), and the prompt's place and word mappings are
  covered by TestRidePrompt: pass.
- Phone: speech recognition and the place search. Not run yet.

### 9. Stop, answer by voice, or do it by hand

The floating Guide has its own controls now: a mic, Stop ("ఆపు · Stop")
and "నేను చేస్తాను" (I'll do it myself) on the bubble while a task runs,
and a mic and Stop on every card.

- **Stop anytime.** Tap Stop on the bubble or on a card, or tap the mic
  and say "aagu", "ఆపు", "aapandi" or "stop". Expected: the task stops at
  once, the card goes, Guide says "ఆపేశాను. Stopped." and taps nothing more.
- **Answer a card by voice.** On a choice card, tap the mic and say
  "rendodi", "the second one", "Munch", "మంచ్" or "Snickers": that option is
  picked, as its tap would. "vaddu", "none of these" or "ఏదీ వద్దు" picks none.
  A name that fits two options ("Nestle", "auto") is not picked: Guide says it
  didn't catch that, and the card stays. On a booking card, "avunu", "sare"
  or "yes" is Allow for that one card only, never "for this task"; "vaddu"
  or "no" is Deny. Paying stays refused whatever is said.
- **Do it by hand.** Tap "నేను చేస్తాను", or "నేనే ఎంచుకుంటాను · I'll pick
  myself" on a choice card, or say "nenu chestanu". Expected: Guide pauses,
  the bubble says "మీ వంతు · Your turn" and stays open, and no card covers
  the app. Pick items yourself, then tap "కొనసాగించు · Resume" (or the mic
  and "kaanivvu" or "continue"): Guide carries on from the screen as you left
  it, without redoing your picks.
- **Talk to a running task.** Tap the mic on the bubble with no card up:
  Guide holds still while you speak, then goes on with what you said.
- Automated: VoiceWordsTest (stop words, Telugu and English places and
  names, none of these, yes and no per card, by hand and resume): pass,
  with all 43 app unit tests, on a cloud Linux computer with the Kotlin
  compiler and Android 16's framework classes.
- Phone only, not run yet: how well the phone's recognizer hears Telugu;
  the bubble's width with three buttons on a small screen; the app in front
  coming back after the voice window (Guide waits 0.7 s); Stop in the middle
  of a tap; and Resume picking up from a hand-picked cart.

### 10. Steps instead of an AI model, with no API key

Guide reads the request by rules and follows the written steps in
[internal/flow/flows](../internal/flow/flows) ([FLOWS.md](FLOWS.md)).

- **Compare, book and read back.** "Book an auto to Ameerpet" opens each
  ride app, reads the fare lists, asks which ride, books the pick after a
  yes, and reads back the OTP, plate and driver.
- **A screen the steps don't know.** Expected: Guide says "ఈ స్క్రీన్ నాకు
  తెలియదు. మీరు ఇక్కడి నుంచి కానివ్వండి" (or "I don't know this screen. Please
  carry on from here") and shows Resume. It taps
  nothing on that screen. After Resume it reads the screen again and goes on.
- **Not signed in.** Expected: that app is skipped and named in the
  summary. Guide never signs in.
- **No driver.** One yes to book on another app under a fare cap; the extra
  booking is cancelled once a driver accepts.
- **Cancel, new fare, no internet.** Cancel goes through the reason screen;
  a changed fare asks again; no internet stops with a message.
- **Blinkit.** "paalu teppinchu" searches milk, asks which product, puts it
  in the cart and stops. Paying is the person's.
- **Requests.** Telugu script, Telugu in English letters and English, saved
  places from notes ("intiki" means the Home note), and "hello" is not a
  ride. "నాకు సాయి సూర్య రెసిడెన్సీకి క్యాబ్ బుక్ చేయి" is a cab to Sai Surya
  Residency, with no pick-up given.
- **No key anywhere.** Fresh install, no setup but Accessibility: Start runs
  the task straight away. Home and Settings show no model, cost, key or
  update rows. Automated: `nokey_test.go` scans the app's code, screens,
  strings and manifest, and the list of Go files the phone's core is built
  from.
- **Any ride app.** Ola's home screen as it was on the phone, with "నాకు
  మైండ్ స్పేస్ క్యాబ్ బుక్ చేస్తావా": Guide reads the drop as Mind Space and
  taps the recent "Raheja Mindspace" place, typing nothing. A drop that is
  none of the recent places goes through the search; "railway station" is
  searched, not taken from the recent places. Fake apps shaped like Uber
  (a search field with no words, Choose buttons, Confirm pickup, a PIN),
  Namma Yatri (no screens of its own) and inDrive (fields on the home
  screen; drivers' offers handed to the person) book through the common
  screens. A sign-in OTP is not taken for a driver's. Automated:
  `generic_test.go`.
- **A tap the app ignores (Pavan's report, 2026-12-04).** Ola's home with
  "నాకు mindspace కి cab book chey", through the phone's own core: when the
  recent Mindspace row takes the tap, Guide reads the fares; when it
  doesn't, Guide types "Mindspace" in the search bar and picks the
  suggestion. Only Mini is a cab, so the one question is "Book Ola Mini for
  ₹246?", and a yes taps Book Mini with no second card and no handover. An
  app that takes no tap at all is left out with a line in the summary.
  Automated: `internal/standalone/ola_play_test.go` (`-tags play`),
  `generic_test.go`, and `TestPickedRide` in the gateway.
- Automated: these run against a fake phone in `internal/flow` and
  `internal/pilot` (flow_test.go, generic_test.go, flowmodel_test.go), in
  both builds: pass.
- Phone only, not run yet: every app's real screens. No flow is checked on
  a phone, so expect handovers on the first run, each with a screen dump to
  fix the flow from.

## Trying it on a phone without booking a real ride

1. Install the APK. Turn on Guide's accessibility service.
2. Ask for a ride, by voice.
3. Check the ride card. Your pick, or your yes to the one ride, books it:
   Guide asks nothing more unless the fare went up. To try it without
   booking, answer **No**.
4. To test the full flow, pick the cheapest short trip and let it book. If
   you don't want the ride, cancel while it is still looking for a driver.
   Check the app's cancel screen for a fee first.
5. If an app was left out, its screens are in the app's `flow-dumps`
   folder: send them over to fix its flow.

Record your screen with Android's own screen recorder (Quick Settings ›
Screen record) to keep a video of each run.
