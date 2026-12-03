package app.pinky.companion

import android.content.Context
import android.speech.tts.TextToSpeech
import android.util.Log
import java.util.Locale

/**
 * Reads aloud what an elder has to hear: a card's question with its
 * options, and what the task came to (a ride's OTP, vehicle and driver).
 * Text in Telugu script is read in Telugu, Devanagari in Hindi, the rest in
 * Indian English. It uses the phone's own text-to-speech engine; a phone
 * without the Telugu voice reads in its default language.
 */
object Speaker {

    private var tts: TextToSpeech? = null
    private var ready = false
    private var pending: String? = null

    fun say(context: Context, text: String) {
        val t = text.trim()
        if (t.isEmpty()) return
        val engine = tts
        if (engine == null) {
            pending = t
            tts = TextToSpeech(context.applicationContext) { status ->
                ready = status == TextToSpeech.SUCCESS
                if (!ready) Log.w(TAG, "text-to-speech did not start: $status")
                pending?.let { p -> pending = null; if (ready) speak(p) }
            }
            return
        }
        if (ready) speak(t) else pending = t
    }

    fun stop() {
        tts?.stop()
    }

    fun shutdown() {
        tts?.shutdown()
        tts = null
        ready = false
        pending = null
    }

    private fun speak(text: String) {
        val engine = tts ?: return
        val r = engine.setLanguage(localeOf(text))
        if (r == TextToSpeech.LANG_MISSING_DATA || r == TextToSpeech.LANG_NOT_SUPPORTED) {
            Log.w(TAG, "no voice for ${localeOf(text)}; reading in the default language")
            engine.setLanguage(Locale.getDefault())
        }
        engine.setSpeechRate(0.9f) // a little slower, for elders
        engine.speak(text, TextToSpeech.QUEUE_FLUSH, null, "guide")
    }

    /** The language to read text in, by its script. */
    fun localeOf(text: String): Locale {
        var telugu = 0
        var devanagari = 0
        for (c in text) {
            when (c) {
                in 'ఀ'..'౿' -> telugu++
                in 'ऀ'..'ॿ' -> devanagari++
            }
        }
        return when {
            telugu > 0 && telugu >= devanagari -> Locale.forLanguageTag("te-IN")
            devanagari > 0 -> Locale.forLanguageTag("hi-IN")
            else -> Locale.forLanguageTag("en-IN")
        }
    }

    private const val TAG = "GuideSpeaker"
}
