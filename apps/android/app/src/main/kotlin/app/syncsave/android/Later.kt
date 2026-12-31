package app.syncsave.android

import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent

/** What Android runs for SyncSave without its interface (story 10.5): short
 *  jobs, once there is a network, and nothing in between. No service stays
 *  open, so nothing weighs on a game. */
class Later(private val context: Context) {
    private val jobs = context.getSystemService(JobScheduler::class.java)
    private val notifications = context.getSystemService(NotificationManager::class.java)
    private val prefs = context.getSharedPreferences("background", Context.MODE_PRIVATE)

    private fun job(id: Int) = JobInfo.Builder(id, ComponentName(context, SyncJob::class.java))
        .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true)

    /** Keeps the regular job, or takes every job of the saves away. */
    fun arrange(on: Boolean) {
        if (!on) return listOf(REGULAR, SOON, PLAYED).forEach(jobs::cancel)
        // Scheduled again, it would start its wait again.
        if (jobs.getPendingJob(REGULAR) == null) jobs.schedule(job(REGULAR).setPeriodic(EVERY).build())
    }

    /** The newer version of SyncSave comes once a day at most, while nobody uses
     *  the console, over a network that is not counted (story 10.7). */
    fun arrangeUpdates(on: Boolean) {
        if (!on) return jobs.cancel(UPDATE)
        if (jobs.getPendingJob(UPDATE) != null) return
        jobs.schedule(
            JobInfo.Builder(UPDATE, ComponentName(context, SyncJob::class.java)).setPeriodic(DAY).setPersisted(true)
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_UNMETERED).setRequiresDeviceIdle(true).setRequiresBatteryNotLow(true).build(),
        )
    }

    private fun once(id: Int, after: Long) {
        jobs.schedule(job(id).setMinimumLatency(after).setBackoffCriteria(RETRY, JobInfo.BACKOFF_POLICY_EXPONENTIAL).build())
    }

    /** The interface leaves with something to send: not for the time of a page
     *  of Android that SyncSave opens itself. */
    fun soon() = once(SOON, LEAVE)

    /** A game opened: its first saves do not wait for the regular job. */
    fun afterPlay() = once(PLAYED, PLAY)

    /** The interface shows: it does it all, and says it all. */
    fun opened() {
        jobs.cancel(SOON)
        notifications.cancel(REGULAR)
    }

    /** Says once that games ask for the player, where Android lets SyncSave
     *  notify; it never asks for that. The home screen says it anyway. */
    @SuppressLint("MissingPermission", "NotificationPermission")
    fun tell(games: List<String>) {
        val now = games.sorted().joinToString(", ")
        if (now == prefs.getString("told", "")) return
        prefs.edit().putString("told", now).apply()
        if (now.isEmpty()) return notifications.cancel(REGULAR)
        if (!notifications.areNotificationsEnabled()) return
        val texts = Texts(context)
        notifications.createNotificationChannel(NotificationChannel(CHANNEL, texts["android.background.channel"], NotificationManager.IMPORTANCE_LOW))
        val open = Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        notifications.notify(REGULAR, Notification.Builder(context, CHANNEL)
            .setSmallIcon(R.drawable.ic_mark).setContentTitle(texts["android.background.attention"]).setContentText(now)
            .setContentIntent(PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_IMMUTABLE)).setAutoCancel(true).build())
    }

    companion object {
        const val REGULAR = 1
        const val SOON = 2
        const val PLAYED = 3
        const val UPDATE = 4
        private const val CHANNEL = "attention"
        private const val MINUTE = 60_000L

        /** The shortest period Android accepts. */
        const val EVERY = 15 * MINUTE
        private const val DAY = 24 * 60 * MINUTE
        private const val PLAY = 5 * MINUTE
        private const val LEAVE = MINUTE / 2
        private const val RETRY = MINUTE
    }
}

/** Runs a synchronisation or an update for Android, in the one session of the process. */
class SyncJob : JobService() {
    private val session get() = (application as SyncSaveApp).session

    override fun onStartJob(job: JobParameters): Boolean {
        if (job.jobId == Later.UPDATE) session.backgroundUpdate { jobFinished(job, false) }
        else session.background { waits -> jobFinished(job, waits && job.jobId != Later.REGULAR) }
        return true
    }

    /** True: what was cut goes on later. */
    override fun onStopJob(job: JobParameters): Boolean {
        if (job.jobId == Later.UPDATE) session.stopBackgroundUpdate() else session.stopBackground()
        return true
    }
}

/** Another version of SyncSave took the place of the one before: its jobs are
 *  planned again, without a window nor a notification. */
class Replaced : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        val wait = goAsync()
        (context.applicationContext as SyncSaveApp).session.planAgain { wait.finish() }
    }
}
