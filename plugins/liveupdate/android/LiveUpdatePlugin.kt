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
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Typeface
import android.net.Uri
import android.os.Build
import android.os.IBinder
import android.provider.Settings
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.StyleSpan
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.graphics.drawable.IconCompat
import org.json.JSONObject

private const val TAG = "liveupdate"

class LiveUpdatePlugin : MyGoPlugin {
    private val context get() = PluginHost.context

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            "show" -> {
                LiveUpdateService.show(context, LiveUpdate(args))?.let { reply.failure(it) } ?: reply.success(null)
            }
            "notify" -> {
                val update = LiveUpdate(args)
                if (NotificationManagerCompat.from(context).areNotificationsEnabled()) {
                    postResult(context, update)
                }
                reply.success(null)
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
    val detail: String = args.optString("detail")
    val subtext: String = args.optString("subtext")
    val status: String = args.optString("status")
    val startedAt: Long = args.optLong("startedAt")
}

// The launcher tile has an opaque background. Redraw its search mark alone
// so Android can tint the silhouette on light and dark system surfaces.
private val searchMark by lazy {
    val bitmap = Bitmap.createBitmap(96, 96, Bitmap.Config.ARGB_8888)
    val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        style = Paint.Style.STROKE
        strokeWidth = 9f
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
    }
    Canvas(bitmap).apply {
        drawCircle(41f, 41f, 31f, stroke)
        drawLine(63f, 63f, 85f, 85f, stroke)
        drawPath(Path().apply {
            moveTo(36f, 28f)
            lineTo(49f, 41f)
            lineTo(36f, 54f)
        }, stroke)
    }
    IconCompat.createWithBitmap(bitmap)
}

private fun card(context: Context, channel: String, update: LiveUpdate, request: Int): NotificationCompat.Builder {
    val open = Intent(context, MyGoActivity::class.java)
        .putExtra("mygo.notification", update.notificationId)
        .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
    val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
    val body = SpannableStringBuilder(update.text)
    if (update.detail.isNotBlank()) {
        body.setSpan(StyleSpan(Typeface.BOLD), 0, body.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        body.append('\n').append(update.detail)
    }
    val accent = when (update.status) {
        "completed" -> 0xff117865
        "failed" -> 0xffba463b
        "disconnected" -> 0xffa36316
        else -> 0xff405dc0
    }
    // Keep the preview visible even on systems that initially collapse results.
    val compactResult = update.status.isNotEmpty() && update.detail.isNotBlank()
    return NotificationCompat.Builder(context, channel)
        .setSmallIcon(searchMark)
        .setColor(accent.toInt())
        .setContentTitle(if (compactResult) "${update.title} · ${update.text}" else update.title)
        .setContentText(if (compactResult) update.detail else update.text)
        .setStyle(NotificationCompat.BigTextStyle().setBigContentTitle(update.title).bigText(body))
        .setContentIntent(PendingIntent.getActivity(context, request, open, flags))
        .apply { if (update.subtext.isNotBlank()) setSubText(update.subtext) }
}

private fun postResult(context: Context, update: LiveUpdate) {
    // Keep MyGo's existing channel, per-conversation replacement and click routing.
    val nm = context.getSystemService(NotificationManager::class.java)
    val channel = "mygo"
    if (nm.getNotificationChannel(channel) == null) {
        val name = context.applicationInfo.loadLabel(context.packageManager)
        nm.createNotificationChannel(NotificationChannel(channel, name, NotificationManager.IMPORTANCE_DEFAULT))
    }
    val id = update.notificationId
    val note = card(context, channel, update, id.hashCode()).setAutoCancel(true).build()
    nm.notify(id, 0, note)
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
            val dismiss = Intent(context, LiveUpdateService::class.java).putExtra("dismissed", true)
            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            val n = card(context, CHANNEL, update, ID)
                .setShortCriticalText(update.chip)
                .apply {
                    if (update.startedAt > 0) {
                        setWhen(update.startedAt)
                        setUsesChronometer(true)
                    }
                }
                .setCategory(NotificationCompat.CATEGORY_PROGRESS)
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
