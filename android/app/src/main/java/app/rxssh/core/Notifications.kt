package app.rxssh.core

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import app.rxssh.MainActivity
import app.rxssh.R
import app.rxssh.ui.I18n

object Notifications {
    const val CHANNEL_ACTIVE = "active"
    const val CHANNEL_DONE = "done"
    const val ID_SERVICE = 1001
    private var nextId = 2000

    fun createChannels(ctx: Context) {
        if (Build.VERSION.SDK_INT < 26) return
        val nm = ctx.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL_ACTIVE, I18n.t("notif.channelActive"), NotificationManager.IMPORTANCE_LOW))
        nm.createNotificationChannel(NotificationChannel(CHANNEL_DONE, I18n.t("notif.channelDone"), NotificationManager.IMPORTANCE_DEFAULT))
    }

    private fun openApp(ctx: Context): PendingIntent {
        val i = Intent(ctx, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val flags = PendingIntent.FLAG_UPDATE_CURRENT or (if (Build.VERSION.SDK_INT >= 23) PendingIntent.FLAG_IMMUTABLE else 0)
        return PendingIntent.getActivity(ctx, 0, i, flags)
    }

    fun active(ctx: Context, text: String): Notification =
        NotificationCompat.Builder(ctx, CHANNEL_ACTIVE)
            .setSmallIcon(R.drawable.ic_stat)
            .setContentTitle("RX SSH")
            .setContentText(text)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setContentIntent(openApp(ctx))
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()

    fun downloadDone(name: String, ok: Boolean) {
        val ctx = Core.app
        if (Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) return
        val n = NotificationCompat.Builder(ctx, CHANNEL_DONE)
            .setSmallIcon(R.drawable.ic_stat)
            .setContentTitle(I18n.t(if (ok) "notif.downloaded" else "notif.downloadKept"))
            .setContentText(name)
            .setAutoCancel(true)
            .setContentIntent(openApp(ctx))
            .build()
        try {
            NotificationManagerCompat.from(ctx).notify(nextId++, n)
        } catch (_: SecurityException) {
        }
    }
}
