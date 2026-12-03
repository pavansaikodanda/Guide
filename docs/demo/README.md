# Ride booking walkthrough (mockup)

[guide-ride-walkthrough.mp4](guide-ride-walkthrough.mp4), 109 seconds, 1920x1080, with a voiceover, about 15 MB.

This is a drawn walkthrough, not a screen recording. The phone screens were
drawn by a script from Guide's own wording and rules. The app has not been
recorded on a phone yet: see [TESTING.md](../TESTING.md). Fares, the driver,
the vehicle, the plate and the OTP are sample data.

What it shows, in order:

1. Asking by voice in Telugu: "KPHB ki cab book cheyyi".
2. Comparing fares in Rapido, Uber and Ola for the same pickup and drop.
3. The choice card, read aloud, with large buttons and "None of these".
4. The booking card: "Book “Book Bike” for ₹45?", with Deny and Allow.
5. No driver after a few minutes: the ride plan card, "Book up to 4 rides in
   Rapido, Uber and Ola, ₹80 or less each, and cancel the extras while
   cancelling is free?".
6. One driver accepts, and the bookings still searching are cancelled for
   free. A cancel that shows a fee asks first.
7. The driver cancels, and Guide books again, at most twice.
8. The OTP, vehicle, plate and driver, shown and read in Telugu.
9. Bank, UPI and wallet apps blocked, and a Pay button refused.

The cards say "Guide asks", as the app does.

## Voiceover

The narration is in English. The elder's request, the choice question and
the read-back of the OTP are spoken in Telugu. Both are basic offline
synthetic voices, not the voices the phone uses:

- English: SVOX Pico (pico2wave, en-US).
- Telugu: eSpeak NG (voice `te`).

Neural voices were not reachable from the computer that made the video.
The phone itself reads cards aloud with Android's own text-to-speech.

## Fonts

- Inter, by Rasmus Andersson, SIL Open Font License 1.1.
- Noto Sans Telugu, by Google, SIL Open Font License 1.1.

The music and sound effects were synthesized for this video. The music is
lowered under the voice.
