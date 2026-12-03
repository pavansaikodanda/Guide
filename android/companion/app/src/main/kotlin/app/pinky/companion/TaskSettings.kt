package app.pinky.companion

import android.content.Context
import org.json.JSONObject

/**
 * How Guide runs a task on the phone: its limits, and whether it reads the
 * person's notes. Guide does every task by fixed steps (the flows), so
 * there is no model, service or key to choose.
 */
class TaskSettings(context: Context) {

    private val prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    var maxSteps: Int
        get() = prefs.getInt("max_steps", DEFAULT_STEPS).takeIf { it > 0 } ?: DEFAULT_STEPS
        set(v) = prefs.edit().putInt("max_steps", v).apply()

    var maxMinutes: Int
        get() = prefs.getInt("max_minutes", DEFAULT_MINUTES).takeIf { it > 0 } ?: DEFAULT_MINUTES
        set(v) = prefs.edit().putInt("max_minutes", v).apply()

    /** Whether tasks read the person's notes and may suggest new ones (MemoryActivity); off leaves the notes as they are. */
    var useMemory: Boolean
        get() = prefs.getBoolean("use_memory", true)
        set(v) = prefs.edit().putBoolean("use_memory", v).apply()

    /** Whether the person put off the task screen's card about battery limits (Battery); Settings still has them. */
    var batteryPutOff: Boolean
        get() = prefs.getBoolean("battery_put_off", false)
        set(v) = prefs.edit().putBoolean("battery_put_off", v).apply()

    /** The core's start command for a task. */
    fun startRequest(task: String): JSONObject = taskRequest("start").put("task", task)

    /**
     * A command of the core that runs a task with these settings: start,
     * and the schedules' schedule_due and schedule_run, whose task is the
     * schedule's.
     */
    fun taskRequest(cmd: String): JSONObject = CoreClient.cmd(
        cmd,
        "max_steps" to maxSteps,
        "max_minutes" to maxMinutes,
        "no_memory" to !useMemory,
    )

    companion object {
        private const val PREFS = "task"
        private const val DEFAULT_STEPS = 100
        private const val DEFAULT_MINUTES = 20

        /** The limits Settings offers. */
        val STEP_CHOICES = listOf(25, 50, 100, 200, 500)
        val MINUTE_CHOICES = listOf(5, 10, 20, 30, 60)
    }
}
