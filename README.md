# Guide

Guide is a phone agent for people who find apps hard to use: it books a ride, and later more, on their own Android phone while they watch, and asks them before anything that books or costs money.

It runs on the phone itself through Android's Accessibility service. No root, no computer and no USB cable.

## What it does today

**Booking a bike, auto or cab** in Rapido, Uber and Ola:

- Compares the ride apps on the phone for the same pickup and drop, then shows every ride and fare on one card, cheapest first, read aloud. The person picks one; "None of these" ends the task.
- Asks before booking, on a card that names the ride and its fare: "Book “Bike” for ₹45?".
- When no driver comes, asks once whether to book in more apps under a fare cap. With a yes, it keeps the first driver who accepts (the cheapest if several do), cancels the others while cancelling is free, and books again if a driver cancels, at most twice. A cancel that shows a fee still asks.
- Never pays. Buttons that pay or add money in a ride app are refused, and bank, UPI and wallet apps (YONO SBI, BHIM, Google Pay, PhonePe, Paytm, CRED and others) are blocked. The rider pays the driver.
- Reads back the trip's OTP or PIN, the vehicle, its number plate and the driver's name once a driver accepts.
- Understands buttons in Hindi and Telugu as well as English, and takes voice requests in Telugu or English.

**No cloud AI and no API key.** Guide follows written steps for each app. It reads requests by rules and by an open model that runs on the phone itself (Qwen3 4B, Apache 2.0, about 2.5 GB, downloaded once on Wi-Fi; Qwen3 0.6B on phones under about 6 GB of memory), so what the person says never leaves the phone. Where the written steps stop on the way to the fares, the 4B model picks the next tap from the screen's buttons, never ones that book, pay or sign in. It hands the phone back in Telugu or English on any screen it doesn't know. There's nothing to sign up for and nothing to pay for: press Start and it runs. See [docs/FLOWS.md](docs/FLOWS.md) and [docs/PLAY_COMPLIANCE.md](docs/PLAY_COMPLIANCE.md). The steps for Rapido, Uber, Ola and Blinkit aren't checked on a phone yet.

## Demo

A 2-minute [walkthrough of ride booking](docs/demo/guide-ride-walkthrough.mp4) with a voiceover in English and Telugu, drawn from Guide's own wording and rules. It's a mockup, not a recording from a phone. See [docs/demo](docs/demo/README.md) and [docs/TESTING.md](docs/TESTING.md).

## Build the app

GitHub builds the Android app with the **Android** workflow
([.github/workflows/android.yml](.github/workflows/android.yml)). It runs only
when you start it by hand, never on a push:

1. Open the repository's **Actions** tab and pick **Android**.
2. Tap **Run workflow**, keep the branch `main`, and tap **Run workflow** again.
3. When the run finishes, download **guide-android** from its **Artifacts**.
   It holds `guide-debug.apk`, and `guide-release.apk` and
   `guide-release.aab` when signing is set up.

Tick **Record the app on an emulator** to also get a short screen recording of
the app starting on an emulator (**guide-emulator-recording**). The emulator is
x86_64, so the app runs there without its arm64 core.

Fill in **Attach the APK to this GitHub release tag** (like `v1.0.0`) to also
attach the app to that release, creating the tag on the commit you built when it
does not exist yet: `guide.apk` (signed when signing is set up, otherwise
debug), plus `guide-release.aab` for Google Play when signing is set up. Leave
it empty for no release.

Installed an earlier Guide that asked for an API key? Uninstall it first
(its id ends in `.play` or `.play.dev`), then install `guide.apk`.

To sign release builds, add these repository secrets (Settings › Secrets and
variables › Actions). Never commit the keystore.

- `COMPANION_KEYSTORE`: the release keystore (PKCS12), base64-encoded
  (`base64 -w0 release.p12`).
- `COMPANION_KEYSTORE_PASSWORD`: its password, which is also the key's.
- `COMPANION_KEY_ALIAS` (optional): the key's alias, `pinky-companion` if unset.

## Building

Guide is Go (the core, `internal/`) and Kotlin (the Android app, `android/companion`). `make check` builds, vets and tests the Go code. The Android app needs the Android SDK; see `android/companion`.

## Credits

Guide is based on [Pinky](https://github.com/DIYgod/pinky) by DIYgod, under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE). The app shows the name Guide; Pinky's internal names (the Android package `app.pinky.companion`, the `cmd/pinky` command, file and log names) are unchanged.
