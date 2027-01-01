package app.syncsave.android

import android.app.NotificationManager
import android.app.job.JobInfo
import android.app.job.JobScheduler
import android.os.Bundle
import android.os.SystemClock
import android.view.KeyEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters

/** The saves follow without the interface (story 10.5). app.sh plays the same
 *  after the end of the process, and after a start of the system. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class BackgroundTest : WithThePc() {
    private val jobs get() = app.getSystemService(JobScheduler::class.java)
    private fun ofSaves() = jobs.allPendingJobs.filter { it.id != Later.UPDATE }
    private val runs get() = app.session.backgroundRuns

    /** Runs a job now, as Android does later, and waits for its end. */
    private fun run(id: Int = Later.REGULAR) {
        away()
        val before = runs
        val said = shell("cmd jobscheduler run -f ${app.packageName} $id")
        eventually("the job $id: $said", 30) { true.takeIf { runs > before } }
        rested()
    }

    /** The state of the Core is at rest: nothing runs on its thread. */
    private fun rested() = eventually("the end of the synchronisation", 60) { true.takeIf { !app.session.inBackground } }

    /** Android tells an activity late that it does not show any more; what it
     *  left to send then goes. */
    private fun away() {
        eventually("SyncSave behind", 30) { true.takeIf { !onMain { app.session.shows } } }
        if (jobs.getPendingJob(Later.SOON) != null) shell("cmd jobscheduler run -f ${app.packageName} ${Later.SOON}")
        eventually("the job of the leaving", 60) { true.takeIf { jobs.getPendingJob(Later.SOON) == null } }
        rested()
    }

    private fun home() {
        am("start -W -a android.intent.action.MAIN -c android.intent.category.HOME")
        eventually("SyncSave behind", 30) { true.takeIf { !onMain { app.session.shows } } }
    }

    /** melonDS linked and up to date, then SyncSave left. */
    private fun melonDS() {
        startWithThePc("melonds")
        host("play", "case" to "melonds", "words" to "comet at level 3")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        assertEquals("up_to_date", game(synced(), "melonds", "Comet Quest").state)
    }

    /** E10-REQ-47, 51, 52: a game opened from the launcher; what the PC sends
     *  waits until Android says that the emulator is stopped. */
    @Test
    fun a_theGamePlayedLeavesAndTheOneOfThePcWaits() {
        melonDS()
        val regular = jobs.getPendingJob(Later.REGULAR)!!
        assertTrue(regular.isPeriodic && regular.isPersisted)
        assertEquals(15 * 60_000L, regular.intervalMillis)
        assertNotNull("no network asked", regular.requiredNetwork)
        am("start -W -n $LIST")
        saves("melonds", DS_SAVE, progress("melonds", "level 4, on the console"))
        val before = others("Roms", DS_SAVE)
        run()
        assertEquals("level 4, on the console", host("played"))

        host("play", "case" to "melonds", "words" to "level 5, on the PC")
        assertFalse(stopped(MELON))
        run()
        assertEquals("written while melonDS runs", "level 4, on the console", saved("melonds", DS_SAVE))
        // The usage access proves a game left, never enough here.
        usageAccess(true)
        run()
        assertEquals("written on a game left", "level 4, on the console", saved("melonds", DS_SAVE))
        // Under melonDS, SyncSave would come back to the front.
        home()
        am("force-stop $MELON")
        run()
        assertEquals("level 5, on the PC", saved("melonds", DS_SAVE))
        assertTrue("melonDS was woken", stopped(MELON))
        assertEquals("the folder changed", before, others("Roms", DS_SAVE))
        assertFalse("the interface opened", onMain { app.session.shows })
        report("sans l'interface : la partie jouée part, celle du PC n'arrive qu'une fois melonDS arrêté")
    }

    /** An emulator that serves its own folder: read while it runs, left alone
     *  once stopped. */
    @Test
    fun b_anEmulatorAtRestIsNotWoken() {
        val path = host("path", "case" to "eden")
        startWithThePc("eden")
        fill("eden", "eden")
        host("play", "case" to "eden", "words" to "level 1, on the PC")
        write("eden", path, progress("eden", "level 1, on the PC"))
        link("eden")
        pad("done")
        val before = synced().folders[0].games.map { "${it.status} ${it.state} ${it.why}" }
        home()
        away()
        val name = PACKAGES.getValue("eden")
        am("force-stop $name")
        host("play", "case" to "eden", "words" to "level 2, on the PC")
        run()
        assertTrue("Eden was woken: $before, ${app.getSharedPreferences("background", 0).all}", stopped(name))
        // Opened again, it is read, and only read.
        val old = content("eden", path).toList()
        run()
        assertEquals("written while Eden runs", old, content("eden", path).toList())
        assertEquals(emptyList<String>(), journal("eden", "changed"))

        // The access is lost: what is known of the games stays.
        val bindings = { java.io.File(app.stateDir, "state.json").readText().substringAfter("\"bindings\"").substringBefore("\"kept_bases\"") }
        val known = bindings()
        withdraw("eden", "saves")
        run()
        assertEquals(known, bindings())
        report("Eden arrêté : ni lu ni réveillé ; ouvert : lu, rien d'écrit")
    }

    /** E10-REQ-50: nothing without a network; it goes on by itself after. */
    @Test
    fun c_theNetworkComesBack() {
        melonDS()
        val connection = Connection(app) {}
        fun airplane(on: Boolean) {
            shell("cmd connectivity airplane-mode ${if (on) "enable" else "disable"}")
            eventually("the network, airplane mode $on", 90) { true.takeIf { connection.there != on } }
        }
        try {
            airplane(true)
            host("mode", "m" to "down")
            // Played, then sent without a network: it waits.
            saves("melonds", DS_SAVE, progress("melonds", "level 6, offline"))
            pad("sync")
            await("the synchronisation", 60) { m -> m.screen == Screen.HOME && !m.busy && !m.scanning && m.folders[0].games.any { it.state == "upload_pending" } }
            home()
            assertNotNull("nothing is planned", jobs.getPendingJob(Later.SOON))
            val before = runs
            SystemClock.sleep(5_000)
            assertEquals("a job without a network", before, runs)
            host("mode", "m" to "up")
            airplane(false)
            eventually("the save sent", 120) { true.takeIf { host("played") == "level 6, offline" } }
            assertFalse("the interface opened", onMain { app.session.shows })
        } finally {
            host("mode", "m" to "up")
            airplane(false)
        }
        report("réseau coupé puis rendu : la partie part seule, sans rouvrir SyncSave")
    }

    /** One synchronisation at a time, and the choice of the player. */
    @Test
    fun d_theInterfaceAndTheChoiceOfThePlayer() {
        melonDS()
        val before = runs
        shell("cmd jobscheduler run -f ${app.packageName} ${Later.REGULAR}")
        SystemClock.sleep(3_000)
        assertEquals("a second synchronisation beside the interface", before, runs)

        pad("settings")
        awaitText(text("android.settings.background_on"))
        pad("background")
        awaitText(text("android.settings.background_off"))
        assertEquals("background", focused())
        assertEquals(emptyList<JobInfo>(), ofSaves())
        saves("melonds", DS_SAVE, progress("melonds", "level 7, kept"))
        home()
        SystemClock.sleep(1_000)
        assertEquals(emptyList<JobInfo>(), ofSaves())
        shell("cmd jobscheduler run -f ${app.packageName} ${Later.REGULAR}")
        SystemClock.sleep(3_000)
        assertEquals(before, runs)
        assertEquals("comet at level 3", host("played"))

        open()
        pad("background")
        awaitText(text("android.settings.background_on"))
        assertNotNull(jobs.getPendingJob(Later.REGULAR))
        press(KeyEvent.KEYCODE_BUTTON_B)
        report("interface ouverte : une seule synchro ; réglage sur non : aucun travail, rien n'est envoyé")
    }

    /** "Play" plans a job of its own; a conflict met without the interface
     *  waits for the player, and is told only where Android allows it. */
    @Test
    fun e_afterPlayAndAConflict() {
        melonDS()
        pad("play-melonds")
        awaitEmulator(MELON)
        assertNotNull(jobs.getPendingJob(Later.PLAYED))
        saves("melonds", DS_SAVE, progress("melonds", "level 8, on the console"))
        host("play", "case" to "melonds", "words" to "level 9, on the PC")
        if (android.os.Build.VERSION.SDK_INT >= 33) assertFalse(app.getSystemService(NotificationManager::class.java).areNotificationsEnabled())
        run(Later.PLAYED)
        assertEquals("level 8, on the console", saved("melonds", DS_SAVE))
        assertEquals("level 9, on the PC", host("played"))
        val told = app.getSystemService(NotificationManager::class.java).activeNotifications.size
        assertEquals(if (android.os.Build.VERSION.SDK_INT >= 33) 0 else 1, told)
        open()
        await("the conflict", 60) { m -> !m.scanning && m.folders.any { l -> l.games.any { it.state == "conflict" } } }
        assertEquals(0, app.getSystemService(NotificationManager::class.java).activeNotifications.size)
        assertNull(onMain { app.session.model.problem })
        report("« Jouer » planifie l'envoi ; deux parties différentes attendent le joueur, rien n'est écrasé")
    }

    private fun write(flavor: String, path: String, data: ByteArray) = control(flavor, "write", Bundle().apply {
        putString("path", path)
        putByteArray("data", data)
    })

    private fun content(flavor: String, path: String): ByteArray =
        control(flavor, "read", Bundle().apply { putString("path", path) }).getByteArray("data")!!
}
