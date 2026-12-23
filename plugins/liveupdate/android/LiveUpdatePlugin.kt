package dev.mygo

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Build
import android.os.IBinder
import android.provider.Settings
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import org.json.JSONObject

private const val TAG = "liveupdate"

class LiveUpdatePlugin : MyGoPlugin {
    private val context get() = PluginHost.context

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "show" -> {
                LiveUpdateService.show(context, LiveUpdate(args))?.let { reply.failure(it) } ?: reply.success(null)
            }
            "stop" -> {
                LiveUpdateService.stop(context)
                reply.success(null)
            }
            "check" -> check(reply)
            "openSettings" -> {
                openSettings()
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    private fun check(reply: PluginReply) {
        val answer = {
            val nm = NotificationManagerCompat.from(context)
            reply.success(
                JSONObject()
                    .put("notifications", nm.areNotificationsEnabled())
                    .put("supported", Build.VERSION.SDK_INT >= 36)
                    .put("promoted", Build.VERSION.SDK_INT >= 36 && nm.canPostPromotedNotifications())
                    .put("promotable", LiveUpdateService.promotable),
            )
        }
        if (Build.VERSION.SDK_INT >= 33) {
            PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) { answer() }
        } else {
            answer()
        }
    }

    private fun openSettings() {
        val host: Context = PluginHost.activity ?: return
        val app = Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, host.packageName)
        if (Build.VERSION.SDK_INT >= 36 && NotificationManagerCompat.from(host).areNotificationsEnabled()) {
            val promoted = Intent(Settings.ACTION_APP_NOTIFICATION_PROMOTION_SETTINGS)
                .setData(Uri.fromParts("package", host.packageName, null))
                .putExtra(Settings.EXTRA_APP_PACKAGE, host.packageName)
            try {
                host.startActivity(promoted)
                return
            } catch (_: ActivityNotFoundException) {
                // Some systems have no such page.
            }
        }
        host.startActivity(app)
    }
}

/** What the notification says, as Go's Progress. */
internal class LiveUpdate(args: JSONObject) {
    val title: String = args.optString("title")
    val text: String = args.optString("text")
    val chip: String = args.optString("chip")
    val notificationId: String = args.optString("notificationId")
}

/**
 * Holds the notification, and the process with it. Its type, dataSync, may run
 * 6 hours a day in the background; then Android calls onTimeout.
 */
class LiveUpdateService : Service() {
    companion object {
        private const val CHANNEL = "liveupdate"
        private const val ID = 0x6e73 // "ns"

        private var current: LiveUpdate? = null
        private var running = false
        // The user swiped the notification away: this run of work shows no more.
        private var dismissed = false
        internal var promotable = false
            private set

        /** Shows an update, starting the service for the first; returns why it could not. */
        internal fun show(context: Context, update: LiveUpdate): PluginFailure? {
            current = update
            if (running) {
                if (!dismissed) context.getSystemService(NotificationManager::class.java).notify(ID, build(context, update))
                return null
            }
            return try {
                context.startForegroundService(Intent(context, LiveUpdateService::class.java))
                running = true
                dismissed = false
                null
            } catch (e: Exception) {
                // Android refuses one started from the background.
                Log.w(TAG, "start: ${e.message}")
                PluginFailure("NotAllowed", e.message ?: "")
            }
        }

        internal fun stop(context: Context) {
            current = null
            if (running) {
                // Not stopService: a service started and stopped before it
                // calls startForeground crashes the app.
                context.startService(Intent(context, LiveUpdateService::class.java))
            }
        }

        private fun build(context: Context, update: LiveUpdate): Notification {
            val nm = context.getSystemService(NotificationManager::class.java)
            if (nm.getNotificationChannel(CHANNEL) == null) {
                // Silent, yet above IMPORTANCE_MIN, which is never promoted.
                nm.createNotificationChannel(
                    NotificationChannel(CHANNEL, "回答进度", NotificationManager.IMPORTANCE_DEFAULT).apply {
                        setSound(null, null)
                        enableVibration(false)
                    },
                )
            }
            val open = Intent(context, MyGoActivity::class.java)
                .putExtra("mygo.notification", update.notificationId)
                .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
            val dismiss = Intent(context, LiveUpdateService::class.java).putExtra("dismissed", true)
            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            val n = NotificationCompat.Builder(context, CHANNEL)
                .setSmallIcon(context.applicationInfo.icon)
                .setContentTitle(update.title)
                .setContentText(update.text)
                .setShortCriticalText(update.chip)
                .setStyle(NotificationCompat.ProgressStyle().setProgressIndeterminate(true))
                .setCategory(NotificationCompat.CATEGORY_PROGRESS)
                .setContentIntent(PendingIntent.getActivity(context, ID, open, flags))
                .setDeleteIntent(PendingIntent.getService(context, ID, dismiss, flags))
                .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
                .setOnlyAlertOnce(true)
                .setOngoing(true)
                .setRequestPromotedOngoing(true)
                .build()
            val qualifies = Build.VERSION.SDK_INT >= 36 && NotificationCompat.hasPromotableCharacteristics(n)
            if (Build.VERSION.SDK_INT >= 36 && qualifies != promotable) Log.i(TAG, "promotable: $qualifies")
            promotable = qualifies
            return n
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.getBooleanExtra("dismissed", false) == true) {
            dismissed = true
            return START_NOT_STICKY
        }
        // Even one about to stop must show first.
        val n = build(this, current ?: LiveUpdate(JSONObject().put("title", applicationInfo.loadLabel(packageManager).toString())))
        try {
            if (Build.VERSION.SDK_INT >= 29) startForeground(ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC) else startForeground(ID, n)
        } catch (e: Exception) {
            Log.w(TAG, "foreground: ${e.message}")
            end()
            return START_NOT_STICKY
        }
        if (current == null) end()
        return START_NOT_STICKY
    }

    override fun onTimeout(startId: Int, fgsType: Int) {
        // Android ends the app unless the service stops at once.
        end()
        PluginHost.emit("liveupdate", "timeout")
    }

    override fun onDestroy() {
        running = false
        super.onDestroy()
    }

    private fun end() {
        running = false
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }
}
