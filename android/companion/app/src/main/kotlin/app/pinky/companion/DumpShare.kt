package app.pinky.companion

import android.app.Activity
import android.content.ContentValues
import android.content.Intent
import android.os.Environment
import android.provider.MediaStore
import android.widget.Toast
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.concurrent.thread

/**
 * Sends the screens Guide saved while doing tasks (the core's flow-dumps
 * folder: each run's trace, and each screen it could not get past), so a
 * flow that fails on this phone can be fixed from what the app really
 * shows. Only when the person asks, from Settings: the newest files go into
 * one text file in Downloads, which they share with whomever they choose.
 * The screens hold what the apps showed, such as places and fares.
 */
object DumpShare {
    private const val MAX_BYTES = 1_500_000

    fun share(activity: Activity) {
        val app = activity.applicationContext
        thread(name = "dump-share") {
            val result = runCatching { write(activity) }
            activity.runOnUiThread {
                val uri = result.getOrNull()
                when {
                    result.isFailure -> Toast.makeText(app, R.string.phone_dumps_failed, Toast.LENGTH_LONG).show()
                    uri == null -> Toast.makeText(app, R.string.phone_dumps_none, Toast.LENGTH_LONG).show()
                    else -> {
                        val send = Intent(Intent.ACTION_SEND).apply {
                            type = "text/plain"
                            putExtra(Intent.EXTRA_STREAM, uri)
                            putExtra(Intent.EXTRA_SUBJECT, activity.getString(R.string.phone_dumps_subject))
                            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        }
                        runCatching {
                            activity.startActivity(Intent.createChooser(send, activity.getString(R.string.phone_dumps)))
                        }.onFailure {
                            Toast.makeText(app, R.string.phone_dumps_saved, Toast.LENGTH_LONG).show()
                        }
                    }
                }
            }
        }
    }

    /** Writes the newest dumps into Downloads; null when there are none. */
    private fun write(activity: Activity): android.net.Uri? {
        val dir = File(activity.filesDir, "flow-dumps")
        val files = dir.listFiles()?.filter { it.isFile }?.sortedByDescending { it.name }.orEmpty()
        if (files.isEmpty()) return null
        val sb = StringBuilder()
        sb.append("Guide ${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE}), Android ${android.os.Build.VERSION.RELEASE}\n\n")
        for (f in files) {
            val text = f.readText()
            if (sb.length + text.length > MAX_BYTES) break
            sb.append("===== ").append(f.name).append(" =====\n").append(text).append("\n")
        }
        val name = "guide-screens-" + SimpleDateFormat("yyyyMMdd-HHmmss", Locale.ROOT).format(Date()) + ".txt"
        val values = ContentValues().apply {
            put(MediaStore.Downloads.DISPLAY_NAME, name)
            put(MediaStore.Downloads.MIME_TYPE, "text/plain")
            put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS)
        }
        val resolver = activity.contentResolver
        val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values) ?: error("no Downloads")
        resolver.openOutputStream(uri)?.use { it.write(sb.toString().toByteArray()) } ?: error("cannot write")
        return uri
    }
}
