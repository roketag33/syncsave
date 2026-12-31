package app.syncsave.android

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.os.SystemClock
import android.provider.Settings
import app.syncsave.core.mobile.Mobile
import app.syncsave.core.mobile.Updater
import java.io.File
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/** Where the update the player asked for stands. */
enum class UpdateStep { ALLOW, DOWNLOAD, INSTALL, FAILED }

/** The updates of the application (story 10.7): what Android has to say about
 *  them. The Core finds, downloads and verifies the new version. */
class Updates(private val context: Context) {
    private val prefs = context.getSharedPreferences("updates", Context.MODE_PRIVATE)
    private val packages = context.packageManager

    /** False for the trial build, which holds no permission to install. */
    val possible = BuildConfig.UPDATES

    var automatic: Boolean
        get() = prefs.getBoolean("automatic", true)
        set(value) = prefs.edit().putBoolean("automatic", value).apply()

    /** The newer version found, "" when none; forgotten once another version
     *  runs, however it came. */
    var found: String
        get() = if (prefs.getInt("by", 0) == BuildConfig.VERSION_CODE) prefs.getString("found", "").orEmpty() else ""
        set(value) = prefs.edit().putInt("by", BuildConfig.VERSION_CODE).putString("found", value).apply()

    /** True once after an update. */
    fun justDone(): Boolean {
        val before = prefs.getInt("runs", 0)
        if (before != BuildConfig.VERSION_CODE) prefs.edit().putInt("runs", BuildConfig.VERSION_CODE).apply()
        return before in 1 until BuildConfig.VERSION_CODE
    }

    private val boot get() = Settings.Global.getInt(context.contentResolver, Settings.Global.BOOT_COUNT, 0)

    /** A day without an answer of the Service, on the clock that counts from
     *  the start of the console: no date is read (INV-16). */
    fun due() = prefs.getInt("boot", -1) != boot || SystemClock.elapsedRealtime() - prefs.getLong("asked", 0) >= DAY

    fun asked() = prefs.edit().putInt("boot", boot).putLong("asked", SystemClock.elapsedRealtime()).apply()

    /** Android 12 and later may update an application that updates itself
     *  without a question. */
    val alone = Build.VERSION.SDK_INT >= 31

    /** The player let SyncSave install applications. */
    fun allowed() = possible && packages.canRequestPackageInstalls()

    /** The player went to give it. Android 11 ends the process at that moment:
     *  the next one goes on with the update. */
    var waits: Boolean
        get() = prefs.getBoolean("waits", false)
        set(value) = prefs.edit().putBoolean("waits", value).commit().let {}

    /** The page of Android that gives it. */
    fun permission() = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}"))

    /** The screen is off: nobody plays. */
    fun nobodyPlays() = !context.getSystemService(PowerManager::class.java).isInteractive

    /** Gives one verified APK to Android. may is asked again just before the
     *  point of no return; ask shows the question of Android, and is null when
     *  nobody is there to answer; since tells how long the player has been back
     *  in SyncSave, in ms, 0 when away. */
    inner class Install(
        private val may: () -> Boolean,
        private val ask: ((Intent) -> Unit)? = null,
        private val since: () -> Long = { 0L },
    ) : Updater {
        /** Called by the Core, on the thread of the updates. */
        override fun install(path: String, version: String): String =
            runCatching { give(File(path)) }.getOrDefault(Mobile.ProblemUpdate)

        private fun give(apk: File): String {
            val installer = packages.packageInstaller
            // What an update cut short left behind.
            for (old in installer.mySessions) runCatching { installer.abandonSession(old.sessionId) }
            if (!may()) return Mobile.UpdateLater
            // Android refuses another key too, but may close SyncSave first.
            if (!sameKey(apk)) return Mobile.ProblemUpdateKey
            val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
                // Android refuses an APK of another name or of another key.
                setAppPackageName(context.packageName)
                setSize(apk.length())
                setInstallReason(PackageManager.INSTALL_REASON_USER)
                if (alone) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
            val id = installer.createSession(params)
            val answers = LinkedBlockingQueue<Intent>()
            val receiver = object : BroadcastReceiver() {
                override fun onReceive(context: Context, intent: Intent) {
                    answers += intent
                }
            }
            listen(receiver)
            try {
                installer.openSession(id).use { session ->
                    session.openWrite("base", 0, apk.length()).use { out ->
                        apk.inputStream().use { it.copyTo(out) }
                        session.fsync(out)
                    }
                    if (!may()) {
                        session.abandon()
                        return Mobile.UpdateLater
                    }
                    // Android writes its answer in this intent.
                    val flags = PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0
                    session.commit(PendingIntent.getBroadcast(context, id, Intent(ANSWER).setPackage(context.packageName), flags).intentSender)
                }
                return answer(installer, id, answers)
            } finally {
                context.unregisterReceiver(receiver)
            }
        }

        /** False when the APK surely carries another key than this application;
         *  a key that followed ours says so. */
        private fun sameKey(apk: File): Boolean {
            val flag = PackageManager.GET_SIGNING_CERTIFICATES
            val next = packages.getPackageArchiveInfo(apk.path, flag)?.signingInfo ?: return true
            val ours = packages.getPackageInfo(context.packageName, flag).signingInfo ?: return true
            val known = next.apkContentsSigners.orEmpty().toList() + next.signingCertificateHistory.orEmpty()
            return ours.apkContentsSigners.orEmpty().any { it in known }
        }

        @SuppressLint("UnspecifiedRegisterReceiverFlag") // before Android 13, there is none
        private fun listen(receiver: BroadcastReceiver) {
            val filter = IntentFilter(ANSWER)
            if (Build.VERSION.SDK_INT >= 33) context.registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
            else context.registerReceiver(receiver, filter)
        }

        /** Android ends this process when it installs: only a refusal, or a
         *  question, comes back. */
        private fun answer(installer: PackageInstaller, id: Int, answers: LinkedBlockingQueue<Intent>): String {
            val end = SystemClock.elapsedRealtime() + AT_MOST
            var asked = false
            while (SystemClock.elapsedRealtime() < end && !(asked && since() > BACK)) {
                val a = answers.poll(1, TimeUnit.SECONDS) ?: continue
                when (a.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
                    PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                        @Suppress("DEPRECATION")
                        val question = a.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                        if (ask == null || question == null) break
                        asked = true
                        ask.invoke(question)
                    }
                    PackageInstaller.STATUS_SUCCESS -> return Mobile.UpdateDone
                    PackageInstaller.STATUS_FAILURE_ABORTED -> return Mobile.UpdateLater
                    PackageInstaller.STATUS_FAILURE_STORAGE -> return Mobile.ProblemUpdateSpace
                    PackageInstaller.STATUS_FAILURE_BLOCKED, PackageInstaller.STATUS_FAILURE_CONFLICT,
                    PackageInstaller.STATUS_FAILURE_INCOMPATIBLE, PackageInstaller.STATUS_FAILURE_INVALID,
                    -> return Mobile.ProblemUpdateKey
                    else -> return Mobile.ProblemUpdate
                }
            }
            // The question was left without an answer.
            runCatching { installer.abandonSession(id) }
            return Mobile.UpdateLater
        }
    }

    private companion object {
        const val ANSWER = "app.syncsave.android.UPDATE_ANSWER"
        const val DAY = 24 * 60 * 60_000L
        const val AT_MOST = 3 * 60_000L

        /** Back in SyncSave for that long, the player closed the question. */
        const val BACK = 30_000L
    }
}
