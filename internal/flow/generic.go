package flow

// The screens every ride app has, told by what they say rather than by any
// one app's layout: the destination search, its suggestions, the fare list
// and its booking button, the wait for a driver, the driver on the way and
// cancelling. An app's own file (flows/<app>.json) only overrides these, so
// a ride app Guide has no file for, or a screen its file does not know,
// still goes on by these words. When none fits while reading fares, that
// app is left out; it never guesses.

// genericVehicles are the words ride apps commonly name each kind of ride
// with, for fare labels an app's own words miss.
var genericVehicles = map[string][]string{
	"bike": {"Bike", "Moto", "Bike Taxi", "Two Wheeler", "Bike Lite", "Uber Moto", "Scooty"},
	"auto": {"Auto", "Auto Rickshaw", "Rickshaw", "E Rickshaw"},
	"cab": {"Cab", "Car", "Mini", "Sedan", "Prime", "Go", "Uber Go", "XL", "SUV", "Premier", "Hatchback",
		"Economy", "Comfort", "Taxi", "AC Cab", "Non AC Taxi", "Cab Economy"},
}

// The words of each kind of thing a ride app shows, in English, Telugu and
// Hindi.
var (
	dropWords = []string{
		"Where to", "Where are you going", "Where do you want to go", "Where would you like to go",
		"Search destination", "Search for a destination", "Search drop", "Enter destination", "Enter drop",
		"Drop location", "Drop point", "Your destination", "Going to", "Choose destination", "Set destination",
		"Add destination", "Search location", "Search for a location", "Search for a place", "Search places",
		"Enter location", "Enter a location", "Drop off", "Dropoff", "Drop-off", "Where to go",
		"ఎక్కడికి", "గమ్యస్థానం", "డ్రాప్",
		"कहाँ जाना है", "कहां जाना है", "मंज़िल", "गंतव्य", "ड्रॉप",
	}
	// A field may say less than a search bar does.
	dropFieldWords = append([]string{"To", "Destination", "Drop"}, dropWords...)
	dropIDs        = []string{"where_to", "search_bar", "tv_where_to", "drop_location", "et_drop", "dropEditText", "destination"}
	pickupWords    = []string{"Pickup", "Pick up", "Pick-up", "Current location", "Your location", "From", "Enter pickup",
		"పికప్", "पिकअप"}
	// bookWords are the fare list's button that books the ride picked. It
	// never pays: the pay words keep a screen from being the fare list.
	bookWords = []string{"Book", "Confirm", "Request", "Choose", "Find a driver", "Find driver", "Ride now",
		"బుక్", "बुक"}
	payWords    = []string{"Add money", "Proceed to pay", "Pay now", "Recharge", "Top up"}
	signinWords = []string{"Enter your mobile number", "Enter mobile number", "Enter your phone number",
		"What's your phone number", "Login with mobile number", "Continue with Google", "Get OTP", "Verify OTP",
		"Enter OTP", "Log in", "Login", "Sign in"}
	cancelWords    = []string{"Cancel ride", "Cancel booking", "Cancel trip", "Cancel request", "Cancel search", "Cancel"}
	yesCancel      = []string{"Yes, cancel", "Yes cancel", "Cancel ride", "Cancel booking", "Cancel trip", "Cancel anyway", "Confirm"}
	keepWords      = []string{"No", "Keep ride", "Keep my ride", "Keep booking", "Don't cancel", "Go back", "No, go back", "No, keep ride", "Wait for driver"}
	searchingWords = []string{"Looking for", "Searching for", "Finding your", "Finding a", "Connecting you", "Allocating",
		"Waiting for drivers", "Waiting for a driver", "Contacting drivers", "Matching you"}
	arrivingWords = []string{"is on the way", "on the way to you", "is arriving", "arriving in", "will reach you",
		"has arrived", "Driver arriving", "Meet at the pickup", "Your ride is confirmed", "Ride confirmed", "is coming"}
	driverCancelledWords = []string{"Driver cancelled", "driver canceled", "Captain cancelled", "cancelled by driver",
		"cancelled by captain", "Your driver cancelled", "Your driver canceled", "Partner cancelled"}
	noDriverWords = []string{"No drivers available", "No cabs available", "No captains", "No driver found",
		"couldn't find a driver", "could not find a driver", "couldn't find a ride", "All our drivers are busy",
		"No bikes available", "No autos available", "No rides available", "No nearby drivers", "No cars available"}
	againWords = []string{"Try again", "Retry", "Book again", "Request again", "Rebook", "Search again"}
)

func loose(words ...[]string) *Target {
	var all []string
	for _, w := range words {
		all = append(all, w...)
	}
	return &Target{Text: all, Loose: true}
}

func button(words []string) *Target {
	t := loose(words)
	t.Role = "button"
	return t
}

// genericRide are the screens, in the order they are told apart: a screen
// that has the words of two is the first.
var genericRide = func() []ScreenDef {
	dropInput := &Target{Role: "input", Text: dropFieldWords, Loose: true, ID: dropIDs}
	pickupInput := &Target{Role: "input", Text: pickupWords, Loose: true}
	home := &Target{Text: dropWords, Loose: true, ID: dropIDs}
	book := button(bookWords)
	book.Lowest = true
	defs := []ScreenDef{
		{Name: "signin", Is: []string{"signin"}, When: When{Any: []Target{*loose(signinWords)}}},
		{
			Name: "cancel fee", Is: []string{"cancel_fee"},
			When: When{All: []Target{*loose([]string{"cancellation fee", "cancellation charge", "cancellation charges"})}},
			Do:   map[string][]Action{"cancel_anyway": {{Tap: button(yesCancel)}}},
		},
		{
			Name: "cancel reason",
			When: When{Any: []Target{*loose([]string{"Why do you want to cancel", "Reason for cancel", "Select a reason", "Tell us why"})}},
			Do: map[string][]Action{"cancel": {
				{Tap: loose([]string{"Booked by mistake", "Requested by accident", "Changed my mind", "My reason is not listed", "Other"})},
				{Tap: button([]string{"Submit", "Cancel ride", "Cancel booking", "Confirm", "Done"}), Optional: true},
			}},
		},
		{
			Name: "cancel confirm",
			When: When{
				All: []Target{*loose([]string{"Cancel ride?", "Cancel booking?", "Cancel trip?", "Cancel your ride?", "Are you sure you want to cancel", "Do you want to cancel"})},
				Any: []Target{{Text: keepWords, Exact: true}},
			},
			Do: map[string][]Action{"cancel": {{Tap: button(yesCancel)}}},
		},
		{
			Name: "driver cancelled", Is: []string{"driver_cancelled"},
			When: When{Any: []Target{*loose(driverCancelledWords)}},
			Do:   map[string][]Action{"book": {{Tap: loose(againWords)}}},
		},
		{
			Name: "no driver", Is: []string{"no_driver"},
			When: When{Any: []Target{*loose(noDriverWords)}},
			Do:   map[string][]Action{"book": {{Tap: loose(againWords)}}},
		},
		{
			Name: "driver on the way", Is: []string{"assigned", "booked"},
			When: When{
				Any:  []Target{{Text: []string{"OTP", "PIN", "Your PIN", "Ride PIN", "Start OTP"}, Exact: true}, *loose(arrivingWords)},
				None: []Target{*loose(signinWords)},
			},
			Do: map[string][]Action{"cancel": {{Tap: loose(cancelWords)}}},
		},
		{
			Name: "looking for a driver", Is: []string{"searching", "booked"},
			When: When{Any: []Target{*loose(searchingWords)}},
			Do: map[string][]Action{
				"await":  {{Wait: 10000}},
				"cancel": {{Tap: loose(cancelWords)}},
			},
		},
		{
			Name: "confirm pickup",
			When: When{Any: []Target{*button([]string{"Confirm pickup", "Confirm pick-up", "Confirm pickup location", "Confirm location"})}},
			Do:   map[string][]Action{"book": {{Tap: button([]string{"Confirm pickup", "Confirm pick-up", "Confirm pickup location", "Confirm location"})}}},
		},
		{
			// A fare Guide can read and a button that books; no pay button,
			// which is the person's to press.
			Name: "fare list", Is: []string{"fares"},
			When: When{Fares: 1, Any: []Target{*book}, None: []Target{
				{Role: "button", Text: payWords},
				{Role: "button", Text: []string{"Pay"}, Exact: true},
			}},
			Do: map[string][]Action{"book": {{Vehicle: true}, {Tap: book}}},
		},
		{
			Name: "drop field",
			When: When{Any: []Target{*dropInput}},
			Do: map[string][]Action{"*": {
				{Type: "${pickup}", Into: pickupInput, If: "pickup"},
				{Pick: "pickup", If: "pickup"},
				{Type: "${drop}", Into: dropInput},
				{Pick: "drop"},
			}},
		},
		{
			// The search opened with its field already focused, and no word
			// on it: the drop goes there. The keyboard may or may not be
			// reported: some phones don't.
			Name: "focused field",
			When: When{
				All:  []Target{{Role: "input", State: "focused"}},
				None: []Target{{Role: "input", State: "focused", Text: pickupWords, Loose: true}},
			},
			Do: map[string][]Action{"*": {
				{Type: "${drop}", Into: &Target{Role: "input", State: "focused"}},
				{Pick: "drop"},
			}},
		},
		{
			// The app's first screen: when one of its recent or saved places
			// under the search bar is plainly the drop, that one; else the
			// search bar.
			Name: "home", Is: []string{"idle"},
			When: When{Any: []Target{*home}},
			Do: map[string][]Action{"*": {
				{Pick: "drop", Sure: true, Below: home},
				{Tap: home},
			}},
		},
	}
	for i := range defs {
		defs[i].Generic = true
	}
	return defs
}()
