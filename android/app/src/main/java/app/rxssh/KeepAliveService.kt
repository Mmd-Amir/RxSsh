package app.rxssh

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import app.rxssh.core.Notifications
import app.rxssh.ui.I18n

/**
 * Keeps the process alive while a server session is open, so Android does not
 * kill SSH connections and transfers when the screen is off or the user
 * switches apps. Shows a quiet ongoing notification, as Android requires.
 */
class KeepAliveService : Service() {
    private var wake: PowerManager.WakeLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val n = Notifications.active(this, I18n.t("notif.active"))
        val type = if (Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC else 0
        try {
            ServiceCompat.startForeground(this, Notifications.ID_SERVICE, n, type)
        } catch (_: Exception) {
            // Some Android 12+ states forbid starting from the background; the
            // app then simply runs without the extra protection.
            stopSelf()
            return START_NOT_STICKY
        }
        if (wake == null) {
            val pm = getSystemService(Context.POWER_SERVICE) as PowerManager
            wake = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "rxssh:session").apply {
                setReferenceCounted(false)
                acquire(6 * 60 * 60 * 1000L)
            }
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        wake?.let { if (it.isHeld) it.release() }
        wake = null
        super.onDestroy()
    }

    companion object {
        private var holders = 0

        /** Call when a session opens; pair with [release]. */
        fun hold(ctx: Context) {
            holders++
            if (holders == 1) {
                try {
                    ContextCompat.startForegroundService(ctx, Intent(ctx, KeepAliveService::class.java))
                } catch (_: Exception) {
                }
            }
        }

        fun release(ctx: Context) {
            holders = (holders - 1).coerceAtLeast(0)
            if (holders == 0) ctx.stopService(Intent(ctx, KeepAliveService::class.java))
        }
    }
}
