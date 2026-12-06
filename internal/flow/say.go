package flow

import "fmt"

// Lang is the language Guide speaks to the person in: the one they asked
// in (Telugu, in its script or in English letters), else English.
type Lang int

const (
	English Lang = iota
	Telugu
)

type saying int

const (
	sayTookOver saying = iota
	sayTakeItFromHere
	sayWhichPlace
	sayFareChanged
	sayPickRide
	sayPickRideDetails
	sayRidePlan
	sayBooked
	sayBookedNoDriver
	sayNoRides
	sayNeedSignIn
	sayOffline
	sayGaveUp
	sayDeclined
	sayStopped
	sayNotUnderstood
	sayNoDrop
	sayPickItem
	sayCartReady
	sayNoItems
	sayDriverCancelled
	sayCancelFee
	sayCancelledExtra
	sayAppStuck
	sayAppUnknown
	sayBookOne
	sayPickAll
	sayNothingBooked
	sayThisOne
)

// sayings: Telugu, then English. %s and %d are filled in order.
var sayings = map[saying][2]string{
	sayTookOver:       {"మీరు ఫోన్ తీసుకున్నారు. అయ్యాక 'కొనసాగించు' నొక్కండి.", "You have the phone. Tap Resume when you're done."},
	sayTakeItFromHere: {"ఈ స్క్రీన్ నాకు తెలియదు. మీరు ఇక్కడి నుంచి కానివ్వండి, అయ్యాక 'కొనసాగించు' నొక్కండి.", "I don't know this screen. Please carry on from here, then tap Resume."},
	sayWhichPlace:     {"%s: వీటిలో ఏది?", "Which one is %s?"},
	sayFareChanged:    {"%s లో ఛార్జి ఇప్పుడు ₹%d అయింది. బుక్ చేయనా?", "%s now shows ₹%d. Book it?"},
	sayPickRide:       {"ఏది బుక్ చేయాలి? మొదటిది తక్కువ ధర, తర్వాత త్వరగా వచ్చేది.", "Which ride should I book? Best price first, then the quickest."},
	sayPickRideDetails: {"%s కి. డబ్బు మీరే కడతారు; నేను కట్టను.",
		"To %s. You pay the driver yourself; I never pay."},
	sayRidePlan: {"%s లో ఇంకా డ్రైవర్ దొరకలేదు. %s లో కూడా బుక్ చేయనా? ఒక్కోటి ₹%d లోపు. ముందు వచ్చిన తక్కువ ధర రైడ్ ఉంచి, మిగతావి ఉచితంగా రద్దు చేస్తాను.",
		"No driver yet on %s. Shall I also book on %s, each at most ₹%d? I'll keep the cheapest driver who accepts and cancel the others for free."},
	sayBooked: {"%s %s బుక్ అయింది. %s డబ్బు మీరే కట్టండి.",
		"%s %s is booked. %s You pay the driver yourself."},
	sayBookedNoDriver: {"%s %s బుక్ చేశాను, కానీ ఇంకా డ్రైవర్ దొరకలేదు. యాప్‌లో చూడండి.",
		"I booked %s %s, but no driver has accepted yet. Keep an eye on the app."},
	sayNoRides:         {"ఏ యాప్‌లోనూ రైడ్ ధరలు దొరకలేదు. %s", "I couldn't get fares from any ride app. %s"},
	sayThisOne:         {"%s సరేనా?", "%s: is this the one?"},
	sayBookOne:         {"%s బుక్ చేయనా?", "Book %s?"},
	sayAppStuck:        {"%s లో నేను నొక్కినా స్క్రీన్ మారలేదు; దాన్ని వదిలేశాను.", "%s didn't respond to my taps, so I left it out."},
	sayAppUnknown:      {"%s లో ఒక స్క్రీన్ నాకు తెలియలేదు; దాన్ని వదిలేశాను.", "%s showed a screen I don't know, so I left it out."},
	sayNeedSignIn:      {"%s లో సైన్ ఇన్ కావాలి; దాన్ని వదిలేశాను.", "%s needs you to sign in, so I left it out."},
	sayOffline:         {"ఫోన్‌కి ఇంటర్నెట్ లేదు. తర్వాత మళ్ళీ అడగండి.", "The phone has no internet. Ask me again later."},
	sayGaveUp:          {"ఈ యాప్ స్క్రీన్లు నాకు తెలియనివి వచ్చాయి, అందుకే ఆపేశాను.", "The app showed screens I don't know, so I stopped."},
	sayDeclined:        {"మీరు వద్దన్నారు, ఏమీ బుక్ చేయలేదు.", "You said no, so I didn't book anything."},
	sayStopped:         {"ఆపేశాను.", "Stopped."},
	sayNotUnderstood:   {"అర్థం కాలేదు. ఇలా చెప్పండి: 'KPHB నుంచి అమీర్‌పేట్ కి ఆటో బుక్ చెయ్యి' లేదా 'బ్లింకిట్ లో పాలు'.", "I didn't understand. Try: 'Auto from KPHB to Ameerpet' or 'Milk on Blinkit'."},
	sayNoDrop:          {"ఎక్కడికి వెళ్ళాలి? 'అమీర్‌పేట్ కి ఆటో' లాగా చెప్పండి.", "Where to? Say something like 'Auto to Ameerpet'."},
	sayPickItem:        {"%s: ఏది కావాలి?", "Which %s?"},
	sayCartReady:       {"%s కార్ట్‌లో పెట్టాను. డబ్బు మీరే కట్టండి; ఫోన్ మీకు ఇస్తున్నాను.", "%s is in the cart. Paying is yours: the phone is yours now."},
	sayNoItems:         {"%s దొరకలేదు.", "I couldn't find %s."},
	sayDriverCancelled: {"డ్రైవర్ రద్దు చేశారు; మళ్ళీ బుక్ చేస్తున్నాను.", "The driver cancelled; booking again."},
	sayCancelFee:       {"%s రద్దు చేస్తే ఛార్జి పడుతుంది. రద్దు చేయనా?", "Cancelling %s now costs a fee. Cancel it anyway?"},
	sayPickAll:         {"'All' నొక్కితే %d యాప్‌లలోనూ బుక్ చేసి, ముందు వచ్చిన డ్రైవర్‌ని ఉంచి మిగతావి ఉచితంగా రద్దు చేస్తాను.", "'All' books it in all %d apps, keeps the first driver who accepts and cancels the others for free."},
	sayNothingBooked:   {"ఏ యాప్‌లోనూ బుక్ కాలేదు.", "None of the apps took the booking."},
	sayCancelledExtra:  {"మిగతా బుకింగ్‌లు రద్దు చేశాను: %s.", "I cancelled the other bookings: %s."},
}

func (l Lang) say(k saying) string {
	s := sayings[k]
	if l == Telugu {
		return s[0]
	}
	return s[1]
}

func (l Lang) sayf(k saying, args ...any) string { return fmt.Sprintf(l.say(k), args...) }
