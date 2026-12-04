package app.pinky.companion

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.View
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONObject
import java.io.Closeable

/**
 * Settings for Guide on the phone, in the task screen's process (":ui"):
 * a task's limits; the person's notes; when Guide asks; Guide's settings in
 * Android; its version. Guide does every task by fixed steps (the flows),
 * so there is no AI model, service or key to set.
 *
 * The limits are kept here (TaskSettings). When Guide asks belongs to the
 * core (policy.Preset), so it changes only while the core runs. Like the
 * task screen, this one is closed to agents (Look).
 */
class SettingsActivity : Activity() {

    private val main = Handler(Looper.getMainLooper())
    private lateinit var look: Look
    private lateinit var settings: TaskSettings
    private var sub: Closeable? = null

    private var coreUp = false // the core answers, so when Pinky asks can change
    private var backgroundOn = false // the core's state.shell.on
    private var known = false // the core answered, or could not be reached, at least once
    private var preset = 0 // the core's policy.Preset; 0 until it says
    private var open: Open? = null // the dialog opened last, to open again with the screen

    private lateinit var stepsRow: Look.Row
    private lateinit var timeRow: Look.Row
    private val presets = ArrayList<Pair<Int, Look.Choice>>()
    private lateinit var presetNote: TextView
    private lateinit var accessibilityRow: Look.Row
    private lateinit var batteryRow: Look.Row
    private lateinit var backgroundRow: Look.Row
    private lateinit var floatingRow: Look.Row

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        look = Look(this)
        settings = TaskSettings(this)

        val col = look.column()
        col.addView(look.header(getString(R.string.phone_settings)), look.matchWrap())

        stepsRow = look.row(getString(R.string.phone_steps_limit), desc = getString(R.string.phone_steps_limit_desc)) { chooseSteps() }
        timeRow = look.row(getString(R.string.phone_time_limit), desc = getString(R.string.phone_time_limit_desc)) { chooseTime() }
        addGroup(col, R.string.phone_section_limits, stepsRow.view, timeRow.view)

        val memoryRow = look.row(getString(R.string.phone_memory), desc = getString(R.string.phone_memory_desc)) {
            startActivity(Intent(this, MemoryActivity::class.java))
        }
        addGroup(col, R.string.phone_memory, memoryRow.view)

        for ((id, title, desc) in PRESETS) {
            presets += id to look.choice(getString(title), getString(desc)) { setPreset(id) }
        }
        addGroup(col, R.string.phone_section_ask, *presets.map { it.second.view }.toTypedArray())
        presetNote = look.note(getString(R.string.phone_preset_core_down))
        col.addView(presetNote, look.matchWrap())

        accessibilityRow = look.row(getString(R.string.phone_accessibility), desc = getString(R.string.phone_accessibility_desc)) {
            look.openAccessibility()
        }
        val appInfo = look.row(getString(R.string.phone_app_info), desc = getString(R.string.phone_app_info_desc)) {
            look.openAppInfo()
        }
        batteryRow = look.row(getString(R.string.phone_battery), desc = getString(R.string.phone_battery_desc)) {
            if (Battery.unrestricted(this)) Battery.openAppInfo(this) else Battery.askUnrestricted(this)
        }
        backgroundRow = look.row(getString(R.string.phone_bg_title), desc = getString(R.string.phone_bg_row_desc)) {
            look.open(Intent(this, BackgroundActivity::class.java))
        }
        floatingRow = look.row(getString(R.string.phone_floating), desc = getString(R.string.phone_floating_desc)) {
            QuickAccess.setBubble(this, !QuickAccess.bubbleOn(this))
            render()
        }
        val phoneRows = mutableListOf(accessibilityRow.view, batteryRow.view, backgroundRow.view, floatingRow.view)
        // Only on phones whose vendor adds the switch; whether it is on cannot be read.
        if (Battery.hasAutostart()) {
            phoneRows += look.row(getString(R.string.phone_autostart), desc = getString(R.string.phone_autostart_desc)) {
                Battery.openAutostart(this)
            }.view
        }
        phoneRows += appInfo.view
        addGroup(col, R.string.phone_section_phone, *phoneRows.toTypedArray())

        val version = look.row(getString(R.string.phone_version), "${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})")
        val dumps = look.row(getString(R.string.phone_dumps), desc = getString(R.string.phone_dumps_desc)) {
            DumpShare.share(this)
        }
        addGroup(col, R.string.phone_section_about, version.view, dumps.view)

        look.setScreen(col)
    }

    override fun onStart() {
        super.onStart()
        sub = CoreClient.subscribe(this, { st -> main.post { onState(st) } }, { main.post { onDown() } })
    }

    // The screen is made anew when it is turned, or its theme or language
    // changes: the dialog open then opens again.

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        val o = open
        if (o != null && look.dialogOpen()) outState.putString(STATE_OPEN, o.name)
    }

    override fun onRestoreInstanceState(savedInstanceState: Bundle) {
        super.onRestoreInstanceState(savedInstanceState)
        val o = savedInstanceState.getString(STATE_OPEN)?.let { runCatching { Open.valueOf(it) }.getOrNull() }
        when (o) {
            Open.STEPS -> chooseSteps()
            Open.TIME -> chooseTime()
            null -> {}
        }
    }

    override fun onResume() {
        super.onResume()
        // The person may come back from Android's settings.
        render()
    }

    override fun onStop() {
        sub?.close()
        sub = null
        super.onStop()
    }

    override fun onDestroy() {
        look.dismissDialog()
        main.removeCallbacksAndMessages(null)
        super.onDestroy()
    }

    private fun onState(st: JSONObject) {
        val p = st.optInt("preset", 0)
        val bg = st.optJSONObject("shell")?.optBoolean("on") == true
        if (coreUp && p == preset && bg == backgroundOn) return
        coreUp = true
        known = true
        preset = p
        backgroundOn = bg
        render()
    }

    private fun onDown() {
        if (known && !coreUp) return
        coreUp = false
        known = true
        render()
    }

    private fun render() {
        stepsRow.value.say(Words.steps(resources, settings.maxSteps))
        timeRow.value.say(Words.minutes(resources, settings.maxMinutes))

        for ((id, c) in presets) {
            c.radio.isChecked = id == preset
            look.enable(c.view, coreUp)
        }
        presetNote.shown(known && !coreUp)

        accessibilityRow.value.say(getString(if (look.serviceOn()) R.string.phone_on else R.string.phone_off))
        floatingRow.value.say(getString(if (QuickAccess.bubbleOn(this)) R.string.phone_on else R.string.phone_off))
        val unrestricted = Battery.unrestricted(this)
        batteryRow.value.say(getString(if (unrestricted) R.string.phone_battery_unrestricted else R.string.phone_battery_optimized))
        batteryRow.value.setTextColor(if (unrestricted) look.ink3 else look.accent)
        backgroundRow.value.say(getString(if (backgroundOn) R.string.phone_on else R.string.phone_off))
    }

    // A task's limits.

    private fun chooseSteps() {
        open = Open.STEPS
        chooseLimit(R.string.phone_steps_limit, TaskSettings.STEP_CHOICES, settings.maxSteps, { Words.steps(resources, it) }) {
            settings.maxSteps = it
        }
    }

    private fun chooseTime() {
        open = Open.TIME
        chooseLimit(R.string.phone_time_limit, TaskSettings.MINUTE_CHOICES, settings.maxMinutes, { Words.minutes(resources, it) }) {
            settings.maxMinutes = it
        }
    }

    private fun <T> chooseLimit(title: Int, choices: List<T>, cur: T, label: (T) -> String, set: (T) -> Unit) {
        // A value set some other way stays on the list, first.
        val options = if (cur in choices) choices else listOf(cur) + choices
        look.choose(getString(title), options.map(label), options.indexOf(cur)) { i ->
            set(options[i])
            render()
        }
    }

    // When Pinky asks.

    private fun setPreset(id: Int) {
        if (!coreUp || id == preset) return
        val was = preset
        preset = id
        render()
        CoreClient.send(CoreClient.cmd("preset", "preset" to id)) { err ->
            // The core's next state says what holds; until then, the old choice.
            if (err != null) {
                main.post {
                    preset = was
                    render()
                }
            }
        }
    }

    // Helpers.

    private fun addGroup(col: LinearLayout, title: Int, vararg rows: View) {
        col.addView(look.section(getString(title)), look.matchWrap())
        val g = look.group()
        for (r in rows) look.addRow(g, r)
        col.addView(g, look.matchWrap())
    }

    // The dialogs, as the screen keeps the one open when it is made anew.
    private enum class Open { STEPS, TIME }

    companion object {
        private const val STATE_OPEN = "open_dialog"

        // policy.Preset's values, as desktop Pinky lists them.
        private val PRESETS = listOf(
            Triple(1, R.string.phone_preset_commits, R.string.phone_preset_commits_desc), // PresetCommits
            Triple(2, R.string.phone_preset_payments, R.string.phone_preset_payments_desc), // PresetPayments
            Triple(3, R.string.phone_preset_every, R.string.phone_preset_every_desc), // PresetEvery
        )
    }
}
