package app.pinky.companion

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.provider.Settings
import java.io.File

/**
 * The Play build's prominent disclosure (Google Play's policy on the
 * Accessibility API): before Android's accessibility settings open, it
 * says in plain words what Guide's service reads, what it does with it and
 * that nothing leaves the phone, and asks the person to agree. Only "I
 * agree" opens the settings; "Not now" closes it and nothing is turned on.
 * The service reads nothing until they agreed (PinkyAccessibilityService).
 */
class ConsentActivity : Activity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val look = Look(this)
        val col = look.column()
        col.addView(look.header(getString(R.string.consent_title)), look.matchWrap())
        val card = look.card()
        for (id in listOf(R.string.consent_what, R.string.consent_why, R.string.consent_data, R.string.consent_money, R.string.consent_off)) {
            card.addView(look.text(getString(id)).apply { setPadding(0, look.dp(6), 0, look.dp(6)) }, look.matchWrap())
        }
        card.addView(
            look.buttons(
                look.button(getString(R.string.consent_decline), Look.Kind.PLAIN) { finish() },
                look.button(getString(R.string.consent_accept), Look.Kind.PRIMARY) {
                    Consent.accept(this)
                    look.open(Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS))
                    finish()
                },
            ),
            look.matchWrap(),
        )
        col.addView(card, look.below(12))
        look.setScreen(col)
    }
}

/**
 * Whether the person agreed to the disclosure, and when they agree. A file,
 * not preferences: the agreement is given in the screen's process and
 * read in the service's, and preferences a process has read stay as it
 * read them.
 */
object Consent {
    private const val FILE = "accessibility_disclosure_v1"

    fun accepted(context: Context): Boolean = File(context.filesDir, FILE).exists()

    fun accept(context: Context) {
        File(context.filesDir, FILE).writeText("agreed\n")
    }
}
