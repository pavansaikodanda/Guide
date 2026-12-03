# Google Play: what's done and what's left

Guide builds in two versions ("flavors"):

| | **sideload** | **play** |
|---|---|---|
| App id | `app.pinky.companion` | `app.pinky.companion.play` |
| How it books | an AI model the person sets up, or the flows | the flows only ([FLOWS.md](FLOWS.md)), no AI model and no API key |
| Updates itself | yes, from GitHub releases | no, Play updates it |
| Asks to lift battery limits | yes | no |
| Accessibility disclosure before the service starts | no | yes |
| Built by the workflow as | `guide-debug.apk`, `guide-release.apk` | `guide-play-debug.apk`, `guide-play-release.aab` |

Both can be installed side by side.

Nothing here means Play will approve the app. Play reviews apps that use the
Accessibility API case by case, and an app that operates other apps for a
person is the kind it looks at closely. This page lists what the play build
already does and what only you can do in the Play Console.

## Done in the code

- **Prominent disclosure and consent.** Before Accessibility is turned on,
  the play build shows a full screen (ConsentActivity) in English or Telugu.
  It says what Guide reads (the text and buttons of the app on screen), why
  (to book the ride or order the person asked for), what leaves the phone
  (nothing; no AI service), that it never pays, and how to turn it off. It
  has **Not now** and **I agree, turn it on**. Only the second opens Android's
  Accessibility settings. If the service is turned on some other way
  without that agreement, it shows the screen and turns itself off.
- **`isAccessibilityTool="false"`** in the service's config. Guide isn't a
  tool for people with disabilities in Play's sense, so it doesn't claim to
  be one.
- **Permissions removed from the play build:** `REQUEST_INSTALL_PACKAGES`
  (no self-updates) and `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` (no battery
  dialog).
- **No AI calls.** The play core is built with the `play` Go build tag. The
  AI model can't be chosen or reached, and the model settings are hidden.
- **Payment stays with the person.** The same rules as the sideload build:
  pay and add-money buttons are refused, and banking, UPI and wallet apps
  are blocked.
- **An App Bundle.** The workflow builds `guide-play-release.aab` when
  signing is set up.

## Left for you

1. **Play Console account and app listing.** Create the app with the id
   `app.pinky.companion.play`, or change `applicationIdSuffix` in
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
6. **Data safety form.** Answer it from what the play build actually sends.
   Check this yourself before you fill it in: the flows make no network
   calls of their own, but confirm the play core and app make none (no
   telemetry, crash reports or update checks) with a network log on a
   phone.
7. **Exact alarms.** The app still asks for `SCHEDULE_EXACT_ALARM` for
   scheduled tasks. Play limits that permission. Either explain it in the
   declaration or remove it from `src/play/AndroidManifest.xml` the same way
   as the other two, and accept inexact alarms.
8. **Content rating, target audience and store listing** (screenshots in
   English and Telugu, description). Don't describe it as an accessibility
   tool.
9. **Check the flows on a phone first.** None is checked yet (FLOWS.md).
   A review build that hands over most screens will look broken.

## Not checked here

The Android build itself didn't run on this computer: there's no Android
SDK. The Gradle flavors, the play manifest and the AAB are built only by
the GitHub workflow. Run it once and install `guide-play-debug.apk` before
relying on any of this.
