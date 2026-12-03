package app.pinky.companion

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Log

/**
 * Listens once for the floating Guide's mic (Overlays): an invisible
 * activity over the app in front that runs the phone's speech recognizer
 * (QuickAccess.voiceIntent) and hands what it heard back. It runs in the
 * accessibility service's process, so that the answer reaches the overlay
 * that asked.
 */
class VoiceActivity : Activity() {

    private var asked = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        asked = savedInstanceState?.getBoolean(STATE_ASKED) ?: false
        if (asked) return
        asked = true
        Speaker.stop()
        try {
            @Suppress("DEPRECATION")
            startActivityForResult(QuickAccess.voiceIntent(), REQ)
        } catch (e: ActivityNotFoundException) {
            Log.w(TAG, "no speech recognizer", e)
            finishWith("")
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putBoolean(STATE_ASKED, asked)
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION")
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == REQ) finishWith(if (resultCode == RESULT_OK) QuickAccess.heard(data) else "")
    }

    private fun finishWith(heard: String) {
        finish()
        @Suppress("DEPRECATION")
        overridePendingTransition(0, 0)
        deliver(heard)
    }

    override fun onDestroy() {
        super.onDestroy()
        // Gone without an answer (the person left with Home): nothing heard.
        if (isFinishing && !delivered) deliver("")
    }

    companion object {
        private const val TAG = "GuideVoice"
        private const val REQ = 7
        private const val STATE_ASKED = "asked"

        /** How long the app in front takes to come back after the recognizer's window. */
        const val SETTLE_MS = 700L

        private val main = Handler(Looper.getMainLooper())
        private var waiting: ((String) -> Unit)? = null
        private var delivered = true

        /**
         * Listens once and calls heard on the main thread with what the
         * person said ("" when nothing), after the app in front is back.
         * A new ask replaces one that has not been answered.
         */
        fun listen(context: Context, heard: (String) -> Unit) {
            waiting = heard
            delivered = false
            val intent = Intent(context, VoiceActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_NO_ANIMATION or Intent.FLAG_ACTIVITY_MULTIPLE_TASK)
            try {
                context.startActivity(intent)
            } catch (e: RuntimeException) {
                Log.w(TAG, "could not listen", e)
                deliver("")
            }
        }

        private fun deliver(text: String) {
            if (delivered) return
            delivered = true
            val f = waiting ?: return
            waiting = null
            main.postDelayed({ f(text) }, SETTLE_MS)
        }
    }
}
