package app.rxssh

import android.app.Application
import app.rxssh.core.Core
import app.rxssh.core.Notifications
import app.rxssh.ui.I18n
import app.rxssh.ui.UiPrefs

class RxApp : Application() {
    override fun onCreate() {
        super.onCreate()
        I18n.load(this)
        UiPrefs.load(this)
        Core.init(this)
        Notifications.createChannels(this)
    }
}
