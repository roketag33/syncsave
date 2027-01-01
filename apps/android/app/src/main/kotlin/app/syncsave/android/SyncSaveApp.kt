package app.syncsave.android

import android.app.Application
import android.os.Build
import android.provider.Settings
import app.syncsave.core.mobile.AppConfig
import java.io.File

/** Holds the session, which outlives the activity: a rotation or a visit to
 *  another application does not cut a pairing. */
class SyncSaveApp : Application() {
    lateinit var session: Session
        private set

    /** The state of the Core: private, and out of the backups of Android. */
    val stateDir: File get() = File(noBackupFilesDir, "state")

    override fun onCreate() {
        super.onCreate()
        startSession()
    }

    /** Starts a session on the state kept on this device. */
    internal fun startSession() {
        session = Session(this) {
            val config = AppConfig()
            config.stateDir = stateDir.path
            config.serviceURL = BuildConfig.SERVICE_URL
            config.deviceName = Build.MODEL
            config.bootID = Settings.Global.getInt(contentResolver, Settings.Global.BOOT_COUNT, 0).toString()
            config.updates = BuildConfig.UPDATES
            config.version = BuildConfig.RELEASE_VERSION
            if (BuildConfig.E2E) {
                config.licenceKeys = asset("licence-keys.json")
                config.releaseKeys = asset("release-keys.json")
                config.noCovers = true
            }
            config
        }
    }

    private fun asset(name: String) = assets.open(name).reader().use { it.readText() }
}
