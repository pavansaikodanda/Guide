package app.pinky.companion

import app.pinky.companion.VoiceWords.Answer
import app.pinky.companion.VoiceWords.Card
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class VoiceWordsTest {

    // The choice card from Blinkit, as the phone showed it.
    private val chocolates = listOf(
        "Cadbury Dairy Milk Milkinis 34g ₹36",
        "Nestle Munch Max 115.5g ₹54",
        "Nestle KitKat Delights 50g ₹90",
        "Snickers Miniatures 9 pcs ₹120",
        "Amul Almondo 200g ₹210",
    )
    private val rides = listOf("Rapido Bike ₹62 · 4 min", "Rapido Auto ₹118 · 6 min", "Ola Auto ₹131 · 3 min", "Uber Go ₹214 · 5 min")

    @Test
    fun stopsInTeluguEnglishAndHindi() {
        for (w in listOf("stop", "Stop!", "aagu", "Aagu", "ఆగు", "ఆగండి", "ఆపు", "ఆపండి", "aapu", "aapandi", "please stop", "stop it", "guide aagu", "ruko")) {
            assertTrue(w, VoiceWords.isStop(w))
        }
        // On any card, stop wins over the answer.
        assertEquals(Answer.Stop, VoiceWords.answer("aapu", Card.CHOICE, chocolates))
        assertEquals(Answer.Stop, VoiceWords.answer("stop", Card.APPROVAL))
    }

    @Test
    fun aLongSentenceIsNotAStop() {
        assertFalse(VoiceWords.isStop("bus stop daggara aagi untanu ani driver ki cheppu"))
        assertFalse(VoiceWords.isStop(""))
        assertFalse(VoiceWords.isStop("Munch"))
    }

    @Test
    fun picksByPlace() {
        assertEquals(1, VoiceWords.pick("rendodi", chocolates))
        assertEquals(1, VoiceWords.pick("రెండోది", chocolates))
        assertEquals(1, VoiceWords.pick("the second one", chocolates))
        assertEquals(1, VoiceWords.pick("number 2", chocolates))
        assertEquals(1, VoiceWords.pick("2", chocolates))
        assertEquals(0, VoiceWords.pick("modatidi", chocolates))
        assertEquals(0, VoiceWords.pick("one", chocolates))
        assertEquals(2, VoiceWords.pick("మూడోది", chocolates))
        assertEquals(3, VoiceWords.pick("naalugodi", chocolates))
        assertEquals(4, VoiceWords.pick("aidodi", chocolates))
        // There is no sixth option.
        assertNull(VoiceWords.pick("aarodi", chocolates))
    }

    @Test
    fun picksByName() {
        assertEquals(1, VoiceWords.pick("Munch", chocolates))
        assertEquals(1, VoiceWords.pick("మంచ్", chocolates))
        assertEquals(1, VoiceWords.pick("munch kaavaali", chocolates))
        assertEquals(2, VoiceWords.pick("kit kat", chocolates))
        assertEquals(2, VoiceWords.pick("కిట్ కాట్", chocolates))
        assertEquals(3, VoiceWords.pick("Snickers", chocolates))
        assertEquals(3, VoiceWords.pick("స్నికర్స్", chocolates))
        assertEquals(4, VoiceWords.pick("amul", chocolates))
        assertEquals(0, VoiceWords.pick("dairy milk", chocolates))
        assertEquals(0, VoiceWords.pick("cadbury", chocolates))
        assertEquals(0, VoiceWords.pick("డైరీ మిల్క్", chocolates))
    }

    @Test
    fun anAnswerThatFitsTwoOptionsIsUnclear() {
        // Two Nestle bars, two autos: say which.
        assertNull(VoiceWords.pick("nestle", chocolates))
        assertNull(VoiceWords.pick("auto", rides))
        assertEquals(Answer.Unclear, VoiceWords.answer("auto", Card.CHOICE, rides))
        assertEquals(1, VoiceWords.pick("rapido auto", rides))
        assertEquals(2, VoiceWords.pick("ola auto", rides))
        assertEquals(0, VoiceWords.pick("bike", rides))
        assertEquals(3, VoiceWords.pick("uber", rides))
    }

    @Test
    fun pricesAndSizesDoNotPick() {
        assertNull(VoiceWords.pick("50", chocolates))
        assertNull(VoiceWords.pick("g", chocolates))
        assertNull(VoiceWords.pick("something sweet", chocolates))
    }

    @Test
    fun noneOfTheseOnAChoice() {
        for (w in listOf("none of these", "vaddu", "వద్దు", "edi vaddu", "ఏదీ వద్దు", "nothing", "no")) {
            assertEquals(w, Answer.No, VoiceWords.answer(w, Card.CHOICE, chocolates))
        }
        assertEquals(Answer.Pick(1), VoiceWords.answer("rendodi", Card.CHOICE, chocolates))
    }

    @Test
    fun yesAndNoOnAnApproval() {
        for (w in listOf("yes", "avunu", "అవును", "sare", "సరే", "ok", "haan", "cheyyi")) {
            assertEquals(w, Answer.Yes, VoiceWords.answer(w, Card.APPROVAL))
        }
        for (w in listOf("no", "vaddu", "వద్దు", "kaadu", "కాదు", "nahi")) {
            assertEquals(w, Answer.No, VoiceWords.answer(w, Card.APPROVAL))
        }
        // A sentence is not a yes: the card stays for a clear answer.
        assertEquals(Answer.Unclear, VoiceWords.answer("yes but book the cheaper one", Card.APPROVAL))
        assertEquals(Answer.Unclear, VoiceWords.answer("hmm", Card.APPROVAL))
    }

    @Test
    fun doneOnAHandoff() {
        assertEquals(Answer.Yes, VoiceWords.answer("aipoyindi", Card.HANDOFF))
        assertEquals(Answer.Yes, VoiceWords.answer("అయిపోయింది", Card.HANDOFF))
        assertEquals(Answer.Yes, VoiceWords.answer("done", Card.HANDOFF))
        assertEquals(Answer.No, VoiceWords.answer("vaddu", Card.HANDOFF))
    }

    @Test
    fun manualAndResume() {
        for (w in listOf("nenu chestanu", "నేను చేస్తాను", "I'll do it myself", "let me do it", "manual")) {
            assertEquals(w, Answer.Manual, VoiceWords.answer(w))
            assertEquals(w, Answer.Manual, VoiceWords.answer(w, Card.CHOICE, chocolates))
        }
        for (w in listOf("continue", "resume", "kaanivvu", "కానివ్వు", "nuvve cheyyi")) {
            assertEquals(w, Answer.Resume, VoiceWords.answer(w))
        }
    }

    @Test
    fun otherWordsSteerTheTask() {
        assertEquals(Answer.Other("Munch kaadu, Snickers teesko"), VoiceWords.answer(" Munch kaadu, Snickers teesko "))
        assertEquals(Answer.Unclear, VoiceWords.answer("   "))
    }

    @Test
    fun teluguScriptInEnglishLetters() {
        assertEquals("aapu", VoiceWords.latin("ఆపు"))
        assertEquals("manch", VoiceWords.latin("మంచ్"))
        assertEquals("rendoodi", VoiceWords.latin("రెండోది"))
        assertEquals("neenu cheestaanu", VoiceWords.latin("నేను చేస్తాను"))
        assertEquals(VoiceWords.key("snickers"), VoiceWords.key(VoiceWords.latin("స్నికర్స్")))
    }
}
