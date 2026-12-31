package app.syncsave.android

import android.app.job.JobInfo
import android.app.job.JobScheduler
import android.os.Build
import android.view.KeyEvent
import androidx.test.uiautomator.By
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import java.util.regex.Pattern

/** The version the console has. */
fun version(): String = app.packageManager.getPackageInfo(app.packageName, 0).versionName!!.removeSuffix("-e2e")

/** The newer version, found, refused or put off (story 10.7). Android ends the
 *  application it updates, and this test with it: app.sh plays the updates that
 *  succeed. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class UpdateTest {
    private val jobs get() = app.getSystemService(JobScheduler::class.java)
    private val before = version()

    private fun publish(version: String, vararg more: Pair<String, String>) {
        host("publish", "version" to version, *more)
    }

    private fun permission(given: Boolean) {
        shell("appops set ${app.packageName} REQUEST_INSTALL_PACKAGES ${if (given) "allow" else "default"}")
    }

    private fun startLinked(language: String = "en") {
        permission(false)
        fresh(language)
        pad("start")
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
    }

    /** The player opens SyncSave a day later. */
    private fun nextDay() {
        app.getSharedPreferences("updates", 0).edit().remove("boot").commit()
        press(KeyEvent.KEYCODE_HOME)
        eventually("SyncSave behind", 30) { true.takeIf { !onMain { app.session.shows } } }
        open()
    }

    private fun asked() = app.getSharedPreferences("updates", 0).contains("boot")

    private fun nothingChanged() {
        assertEquals(before, version())
        assertEquals(emptyList<Int>(), app.packageManager.packageInstaller.mySessions.map { it.sessionId })
        assertFalse("a file is left", java.io.File(app.stateDir, "updates").list().orEmpty().any())
        assertTrue(onMain { app.session.model }.linked)
    }

    /** A line on the home screen, only for a newer version signed by the key
     *  of the distribution; and the setting that stops it all. */
    @Test
    fun a_theNewerVersionIsProposed() {
        startLinked()
        publish("0.0.9")
        nextDay()
        eventually("the answer of the Service") { true.takeIf { asked() } }
        assertEquals("an older version", "", onMain { app.session.model }.update)

        publish("0.1.1", "wrong" to "key")
        nextDay()
        Thread.sleep(3_000)
        val m = onMain { app.session.model }
        assertEquals("signed by another key", "" to null, m.update to m.problem)
        assertFalse("a refusal counts as an answer", asked())

        publish("0.1.1")
        nextDay()
        await("the newer version") { it.update == "0.1.1" }
        awaitText(text("android.update.ready"))
        picture("update-home")
        val job = jobs.getPendingJob(Later.UPDATE)!!
        assertTrue(job.isPeriodic && job.isPersisted && job.isRequireDeviceIdle)
        assertEquals(JobInfo.NETWORK_TYPE_UNMETERED, job.networkType)

        pad("settings")
        awaitText(text("android.settings.updates_on"))
        pad("updates")
        awaitText(text("android.settings.updates_off"))
        assertNull(jobs.getPendingJob(Later.UPDATE))
        press(KeyEvent.KEYCODE_BUTTON_B)
        assertNull(device.findObject(By.text(text("android.update.start"))))
        nextDay()
        Thread.sleep(2_000)
        assertFalse("asked although it is off", asked())
        pad("settings")
        pad("updates")
        press(KeyEvent.KEYCODE_BUTTON_B)
        await("the newer version again") { it.update == "0.1.1" }
        assertNotNull(jobs.getPendingJob(Later.UPDATE))
        nothingChanged()
        report("mise à jour : proposée une fois signée et plus récente ; ni une ancienne, ni une autre clé ; le réglage l'arrête")
    }

    /** The page of Android is announced; back without a permission, nothing
     *  starts. A file that is not the one signed never reaches Android. */
    @Test
    fun b_aFalseFileIsRefused() {
        startLinked()
        publish("0.1.1", "apk" to "version-0.1.1.apk", "wrong" to "content")
        nextDay()
        await("the newer version") { it.update == "0.1.1" }
        pad("update")
        awaitText(text("android.update.allow_title"))
        picture("update-allow")
        assertEquals("allow", focused())
        pad("allow")
        eventually("the page of Android", 60) { device.currentPackageName?.takeIf { it.contains("settings") } }
        device.pressBack()
        activity()
        assertEquals(UpdateStep.ALLOW, onMain { app.session.model }.updating)

        permission(true)
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.HOME)
        pad("update")
        await("the refusal", 60) { it.screen == Screen.UPDATE && it.updating == UpdateStep.FAILED }
        awaitText(text("android.update.failed"))
        picture("update-failed")
        nothingChanged()
        press(KeyEvent.KEYCODE_BUTTON_B)
        await("the line stays") { it.screen == Screen.HOME && it.update == "0.1.1" }
        report("fichier modifié : refusé avant l'installateur d'Android, rien ne change")
    }

    /** E10-REQ-69: the right file, signed by another Android key. */
    @Test
    fun c_anotherAndroidKeyIsRefusedByAndroid() {
        startLinked()
        permission(true)
        publish("0.1.1", "apk" to "other-key.apk")
        nextDay()
        await("the newer version") { it.update == "0.1.1" }
        pad("update")
        val yes = By.text(Pattern.compile("update|install", Pattern.CASE_INSENSITIVE)).pkg(Pattern.compile(".*packageinstaller"))
        eventually("the refusal of Android", 90) {
            if (Build.VERSION.SDK_INT < 31) runCatching { device.findObject(yes)?.click() }
            Thread.sleep(500)
            true.takeIf { onMain { app.session.model }.updating == UpdateStep.FAILED }
        }
        assertEquals("android.update.refused", onMain { app.session.model }.updateProblem)
        nothingChanged()
        report("autre clé Android : refusée par Android, compte et version gardés")
    }

    /** The words of each step, on the screens of the consoles. */
    @Test
    fun d_theScreens() {
        for ((size, density) in listOf("1240x1080" to 320, "1280x960" to 400, "1080x2280" to 440)) for (language in listOf("en", "fr", "es")) {
            shell("wm size $size")
            shell("wm density $density")
            try {
                Thread.sleep(2_000)
                startLinked(language)
                publish("0.1.1")
                nextDay()
                await("the newer version") { it.update == "0.1.1" }
                picture("$size-$language-update-1-home")
                for ((i, step) in UpdateStep.entries.withIndex()) {
                    onMain { app.session.preview(step, "android.update.refused") }
                    picture("$size-$language-update-${i + 2}-${step.name.lowercase()}")
                }
            } finally {
                shell("wm size reset")
                shell("wm density reset")
            }
        }
    }
}
