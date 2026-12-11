package app.pinky.companion

import android.app.ActivityManager
import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import org.json.JSONObject
import java.io.File

/**
 * How Guide's reading model stands, from the files the core keeps in
 * models/ (internal/standalone/libcore/model.go): the model, a download cut
 * off, and status.json, which the core writes again every few seconds
 * until the model is ready. Read from any of the app's processes.
 */
object ReadingModel {
    private const val DIR = "models"
    private const val STATUS = "status.json"

    // The core writes the status every 3 s while it is not ready: older
    // than this is a core that stopped.
    private const val FRESH_MS = 10_000L

    // The core picks the 4B model (about 2500 MB), which also works the
    // ride apps, on a phone with this much memory or more, and the 0.6B
    // (about 640 MB), which only reads requests, on a smaller one
    // (libcore bigPhone and pickModel).
    private const val BIG_PHONE = 5_000_000L * 1024
    private const val BIG_MB = 2500
    private const val SMALL_MB = 640
    private const val STEPS_FILE = "Qwen3-4B-Q4_K_M.gguf"

    /** About the model's size on this phone, for the screens before the download says. */
    fun aboutMb(context: Context): Int {
        val am = context.getSystemService(ActivityManager::class.java) ?: return BIG_MB
        val info = ActivityManager.MemoryInfo().also { am.getMemoryInfo(it) }
        return if (info.totalMem in 1 until BIG_PHONE) SMALL_MB else BIG_MB
    }

    /** Whether the model on the phone also works the ride apps. */
    fun takesSteps(context: Context): Boolean = File(File(context.filesDir, DIR), STEPS_FILE).exists()

    enum class Kind { NONE, WAITING, DOWNLOADING, CHECKING, LOADING, READY, FAILED, PAUSED }

    data class State(val kind: Kind, val have: Long = 0, val total: Long = 0, val error: String = "")

    fun read(context: Context): State {
        val dir = File(context.filesDir, DIR)
        val files = dir.listFiles().orEmpty()
        val model = files.firstOrNull { it.name.endsWith(".gguf") }
        val part = files.firstOrNull { it.name.endsWith(".gguf.part") }
        val j = try {
            JSONObject(File(dir, STATUS).readText())
        } catch (_: Exception) {
            null
        }
        val s = j?.optString("state").orEmpty()
        val total = j?.optLong("total") ?: 0L
        val fresh = j != null && System.currentTimeMillis() - j.optLong("at") < FRESH_MS
        if (s == "ready" && model != null) return State(Kind.READY)
        if (fresh) {
            when (s) {
                "waiting" -> return State(Kind.WAITING, part?.length() ?: 0, total)
                "downloading" -> return State(Kind.DOWNLOADING, j!!.optLong("have"), total)
                "checking" -> return State(Kind.CHECKING, total, total)
                "loading" -> return State(Kind.LOADING)
                "failed" -> return State(Kind.FAILED, part?.length() ?: 0, total, j!!.optString("error"))
            }
        }
        // The core is not running: the model loads when Guide starts.
        if (model != null) return State(Kind.READY)
        if (part != null) return State(Kind.PAUSED, part.length(), total)
        if (s == "failed") return State(Kind.FAILED, error = j!!.optString("error"))
        return State(Kind.NONE)
    }

    /** Says the core could not start, where the screens look. */
    fun writeFailure(context: Context, error: String) {
        val dir = File(context.filesDir, DIR).apply { mkdirs() }
        val j = JSONObject().put("state", "failed").put("error", error).put("at", System.currentTimeMillis())
        try {
            File(dir, STATUS).writeText(j.toString())
        } catch (_: Exception) {
        }
    }

    enum class Net { NONE, FREE, METERED }

    /** The phone's network now: Wi-Fi or another that costs no data is FREE. */
    fun network(context: Context): Net {
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return Net.NONE
        val caps = cm.getNetworkCapabilities(cm.activeNetwork) ?: return Net.NONE
        if (!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) return Net.NONE
        return if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)) Net.FREE else Net.METERED
    }

    /** Whole megabytes, for the screens. */
    fun mb(bytes: Long): Long = bytes / 1_000_000
}
