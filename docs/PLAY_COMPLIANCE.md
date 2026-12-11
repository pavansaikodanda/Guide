# Google Play: what's done and what's left

Guide builds in one version:

| | |
|---|---|
| App id | `app.pinky.companion` (`app.pinky.companion.dev` for debug builds) |
| How it books | the flows only ([FLOWS.md](FLOWS.md)), no AI service and no API key |
| Reads requests | by rules, and a small open model that runs on the phone (downloaded once on Wi-Fi) |
| Updates itself | no, Play (or a new `guide.apk`) updates it |
| Asks to lift battery limits | no dialog; Settings opens Android's battery list |
| Accessibility disclosure before the service starts | yes |
| Built by the workflow as | `guide-debug.apk`, `guide-release.apk`, `guide-release.aab` |

Earlier builds came in two flavors, `sideload` (with an AI model and a key)
and `play` (`app.pinky.companion.play`). Both are gone; their code is only
in git history.

Nothing here means Play will approve the app. Play reviews apps that use the
Accessibility API case by case, and an app that operates other apps for a
person is the kind it looks at closely. This page lists what the build
already does and what only you can do in the Play Console.

## Done in the code

- **Prominent disclosure and consent.** Before Accessibility is turned on,
  Guide shows a full screen (ConsentActivity) in English or Telugu.
  It says what Guide reads (the text and buttons of the app on screen), why
  (to book the ride or order the person asked for), what leaves the phone
  (nothing; the reading model runs on the phone), that it never pays, and how to turn it off. It
  has **Not now** and **I agree, turn it on**. Only the second opens Android's
  Accessibility settings. If the service is turned on some other way
  without that agreement, it shows the screen and turns itself off.
- **`isAccessibilityTool`** is on (`accessibility_tool` in
  `res/values/bools.xml`). Ola, and any app that sets
  `filterTouchesWhenObscured`, is hidden from a service that is not an
  accessibility tool on Android 14 and later: Guide reads an empty screen
  and its taps are dropped. Play reserves the flag for apps built for
  people with disabilities and may refuse it for Guide. For a Play upload
  without that claim, set `accessibility_tool` to false; Ola, and apps like
  it, then stop working on Android 14 and later.
- **Permissions removed:** `REQUEST_INSTALL_PACKAGES` (no self-updates)
  and `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` (no battery dialog).
- **No AI calls and no API key.** The phone's core is built with the
  `play` Go build tag, which leaves every model's client out. The app has
  no model, key, cost or update screens. A test
  (`internal/driver/android/companion/nokey_test.go`) fails if any of it
  comes back.
- **An on-device model, downloaded once.** The core runs Qwen3 4B, or
  Qwen3 0.6B on a phone with less memory (Apache 2.0), with llama.cpp
  (MIT) to read the request and, with the 4B, to take steps toward a ride
  app's fare list; the request and the screens stay on the phone. The app
  downloads the model (about 2.5 GB, or 640 MB) from Hugging
  Face on Wi-Fi, or on mobile data once the person says yes, which is why it
  asks for `ACCESS_NETWORK_STATE`. While Guide's screen is open the
  download runs in a `dataSync` foreground service (ModelService) with a
  notification: declare that foreground service type in Play Console's App
  content.
  Play's Data safety form: the download sends no user data. Check whether
  Play's AI-generated content policy asks anything of an app whose model
  only fills in a form and writes nothing the person sees.
- **Payment stays with the person.** Pay and add-money buttons are refused,
  and banking, UPI and wallet apps are blocked.
- **An App Bundle.** The workflow builds `guide-release.aab` when signing is
  set up.

## Left for you

1. **Play Console account and app listing.** Create the app with the id
   `app.pinky.companion`, or change `applicationId` in
   `android/companion/app/build.gradle.kts` first. The id can't change after
   the first upload.
2. **Upload key.** Play App Signing needs an upload key. Put it in the
   workflow's secrets (README, "Build the app"). Never commit it.
3. **Accessibility API declaration** (Play Console › App content ›
   Permissions declaration). Say what the app does with Accessibility, why
   no other API can do it, and that the person turns it on after the
   disclosure. Describe the real behaviour: it reads and taps other apps'
   screens to book a ride or fill a cart that the person asked for.
4. **Demo video for the declaration.** A screen recording from a real phone
   that shows the disclosure screen, the person agreeing, turning
   on the service, and one booking from start to the read-back. It has to
   be a real recording. The walkthrough in `docs/demo` is a drawn mockup
   and can't be used for this.
5. **Privacy policy URL.** A public page that says what Guide reads on
   screen, that it stays on the phone, what it keeps on the phone (notes,
   saved places, task history), and how to delete it.
6. **Data safety form.** Answer it from what the app actually sends.
   Check this yourself before you fill it in: the flows make no network
   calls of their own, but confirm the core and app make none (no
   telemetry, crash reports or update checks) with a network log on a
   phone.
7. **Exact alarms.** The app still asks for `SCHEDULE_EXACT_ALARM` for
   scheduled tasks. Play limits that permission. Either explain it in the
   declaration or remove it from `src/main/AndroidManifest.xml` and accept inexact alarms.
8. **Content rating, target audience and store listing** (screenshots in
   English and Telugu, description). Don't describe it as an accessibility
   tool.
9. **Check the flows on a phone first.** None is checked yet (FLOWS.md).
   A review build that hands over most screens will look broken.

## Not checked here

The Android build itself didn't run on this computer: there's no Android
SDK. The APK and the AAB are built only by the GitHub workflow. Run it once
and install `guide-debug.apk` (or the release's `guide.apk`) before relying
on any of this.
