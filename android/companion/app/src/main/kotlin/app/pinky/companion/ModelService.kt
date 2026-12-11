package app.pinky.companion

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.SystemClock
import android.util.Log

/**
 * Downloads the reading model with Guide's screen open, without waiting for
 * the Accessibility service: it starts the core in this process (where the
 * service runs it too) and keeps the process alive, with a notification
 * that shows the download, until the model is ready or the download has to
 * wait. Started by the screen (TaskActivity), with EXTRA_METERED once the
 * person said yes to mobile data.
 */
class ModelService : Service() {

    private val main = Handler(Looper.getMainLooper())
    private var since = 0L

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val metered = intent?.getBooleanExtra(EXTRA_METERED, false) == true
        try {
            startForeground(NOTIFICATION, notification(null), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } catch (e: Exception) {
            // Android refuses a foreground service started from the background.
            Log.w(TAG, "could not show the download", e)
        }
        Core.start(applicationContext)
        val err = Core.error
        if (err != null) {
            ReadingModel.writeFailure(this, err)
            stop()
            return START_NOT_STICKY
        }
        Core.downloadModel(metered)
        since = SystemClock.uptimeMillis()
        main.removeCallbacks(tick)
        main.post(tick)
        return START_NOT_STICKY
    }

    private val tick = object : Runnable {
        override fun run() {
            val st = ReadingModel.read(this@ModelService)
            // The core takes a moment to say how the download stands.
            val settling = SystemClock.uptimeMillis() - since < SETTLE_MS
            val working = st.kind == ReadingModel.Kind.DOWNLOADING || st.kind == ReadingModel.Kind.CHECKING ||
                st.kind == ReadingModel.Kind.LOADING
            if (st.kind == ReadingModel.Kind.READY || (!working && !settling)) {
                stop()
                return
            }
            if (working) {
                getSystemService(NotificationManager::class.java)?.notify(NOTIFICATION, notification(st))
            }
            main.postDelayed(this, TICK_MS)
        }
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Android 15 limits how long a download may run in the foreground.
        stop()
    }

    private fun stop() {
        main.removeCallbacks(tick)
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        main.removeCallbacks(tick)
        super.onDestroy()
    }

    private fun notification(st: ReadingModel.State?): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        nm?.createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.phone_reader_channel), NotificationManager.IMPORTANCE_LOW),
        )
        val b = Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_pinky)
            .setContentTitle(getString(R.string.phone_reader_notify_title))
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(Notification.CATEGORY_PROGRESS)
            .setContentIntent(
                PendingIntent.getActivity(
                    this, 0, Intent(this, TaskActivity::class.java),
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                ),
            )
        val have = st?.have ?: 0
        val total = st?.total ?: 0
        if (st?.kind == ReadingModel.Kind.DOWNLOADING && total > 0) {
            b.setContentText(getString(R.string.phone_reader_progress, ReadingModel.mb(have), ReadingModel.mb(total)))
            b.setProgress(1000, (have * 1000 / total).toInt(), false)
        } else {
            b.setProgress(0, 0, true)
        }
        return b.build()
    }

    companion object {
        private const val TAG = "PinkyModel"
        const val EXTRA_METERED = "metered"
        private const val CHANNEL = "model"
        private const val NOTIFICATION = 7301
        private const val TICK_MS = 1_000L
        private const val SETTLE_MS = 6_000L

        /** Starts the download; metered is the person's yes to mobile data. */
        fun start(context: Context, metered: Boolean) {
            try {
                context.startForegroundService(Intent(context, ModelService::class.java).putExtra(EXTRA_METERED, metered))
            } catch (e: Exception) {
                Log.w(TAG, "could not start the download", e)
            }
        }
    }
}
