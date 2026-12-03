# Guide

Guide is a phone agent for people who find apps hard to use: it books a ride, and later more, on their own Android phone while they watch, and asks them before anything that books or costs money.

It runs on the phone itself through Android's Accessibility service. No root, no computer and no USB cable.

## What it does today

**Booking a bike, auto or cab** in Rapido, Uber and Ola:

- Compares the ride apps on the phone for the same pickup and drop, and picks the cheapest (or the quicker one when fares are close).
- Asks before booking, on a card that names the ride and its fare: "Book “Bike” for ₹45?". Booking and cancelling always ask, whatever else the person allowed.
- Never pays. Buttons that pay or add money in a ride app are refused, and bank, UPI and wallet apps (YONO SBI, BHIM, Google Pay, PhonePe, Paytm, CRED and others) are blocked. The rider pays the driver.
- Reads back the trip's OTP or PIN, the vehicle, its number plate and the driver's name once a driver accepts.
- Understands buttons in Hindi and Telugu as well as English.

## Demo

A 90-second [walkthrough of ride booking](docs/demo/guide-ride-walkthrough.mp4), drawn from Guide's own wording and rules. It's a mockup, not a recording from a phone. See [docs/demo](docs/demo/README.md) and [docs/TESTING.md](docs/TESTING.md).

## Building

Guide is Go (the core, `internal/`) and Kotlin (the Android app, `android/companion`). `make check` builds, vets and tests the Go code. The Android app needs the Android SDK; see `android/companion`.

## Credits

Guide is based on [Pinky](https://github.com/DIYgod/pinky) by DIYgod, under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
