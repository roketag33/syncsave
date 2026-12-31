package app.syncsave.android

import android.content.Intent
import android.os.Build
import android.os.SystemClock
import android.view.KeyEvent
import app.syncsave.core.mobile.App
import app.syncsave.core.mobile.AppConfig
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import java.io.File

/** The account of the console, against the real Service of the host. The
 *  last test leaves the console linked to the account of the PC, for
 *  AfterKillTest. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class AccountTest {
    private val model = Build.MODEL

    private fun startWithThePad() {
        pad("start")
        awaitScreen(Screen.HOME)
    }

    /** E10-REQ-07, 10, 14, 17: an account without a word typed, then the
     *  licence as the Core judges it. */
    @Test
    fun a_startOnThisConsoleWithTheGamepad() {
        fresh()
        assertEquals("join", focused())
        startWithThePad()
        assertEquals("$model|android|false|false", host("devices"))
        awaitText(text("console.linked"))
        awaitText(text("android.licence.trial_other", "n" to 14))
        for ((state, key) in listOf("active" to "active", "trial_ended" to "trial_ended", "refunded" to "refunded")) {
            host("licence", "state" to state)
            pad("check")
            awaitText(text("android.licence.$key"))
        }
        report("compte créé à la manette, sans saisie ; licence d'essai, active, terminée et remboursée affichées")
    }

    /** E10-REQ-08, 09: the code of the PC, its QR code, its renewal; a
     *  rotation and a visit elsewhere keep the pairing. */
    @Test
    fun b_joinTheAccountOfThePc() {
        fresh()
        pad("join")
        val code = await("a code") { it.code != null }.code!!
        awaitText(text("console.pairing.title"))
        assertEquals("http://127.0.0.1:8080/account", readQr())

        // A rotation.
        device.setOrientationNatural()
        val portrait = activity().resources.displayMetrics.let { it.heightPixels > it.widthPixels }
        device.setOrientationLeft()
        eventually("the other orientation") {
            activity().takeIf { a -> a.resources.displayMetrics.let { it.heightPixels > it.widthPixels } != portrait }
        }
        assertEquals("the code after a rotation", code, onMain { app.session.model.code })
        focused()
        device.setOrientationNatural()

        // A visit to the home screen, longer than two polls.
        app.startActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        SystemClock.sleep(5_000)
        open()
        assertEquals("the code after the background", code, onMain { app.session.model.code })

        // The code expires: another one comes by itself, the old one is dead.
        host("expire")
        val renewed = await("a new code") { it.code != null && it.code != code }.code!!
        assertEquals("pairing_code_expired", host("pair", "code" to code))

        // Approved while the application is away.
        app.startActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        SystemClock.sleep(1_000)
        assertEquals("android", host("pair", "code" to renewed))
        open()
        awaitScreen(Screen.HOME)
        assertEquals("$model|android|true|false", host("devices"))
        report("console reliée au compte du PC par un code ; rotation, arrière-plan et code expiré passés")
    }

    /** E10-REQ-11, INV-9: said, tried again, and never more than 10 s. */
    @Test
    fun c_withoutTheNetwork() {
        fresh()
        host("mode", "m" to "down")
        pad("join")
        await("the failure") { it.problem == "android.error.offline" }
        assertEquals("retry", focused())
        awaitText(text("android.offline.waiting"))
        host("mode", "m" to "up")
        pad("retry")
        val code = await("a code") { it.code != null && it.problem == null }.code

        // The network goes while the code shows: it stays, and so does the wait.
        host("mode", "m" to "down")
        val cut = await("the failure") { it.problem == "android.error.offline" }
        assertEquals(code, cut.code)
        host("mode", "m" to "up")
        await("the end of the failure") { it.problem == null && it.code == code }
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.WELCOME)

        // A Service that takes the call and never answers.
        host("mode", "m" to "hang")
        val start = SystemClock.elapsedRealtime()
        pad("start")
        await("the end of the call", 12) { it.problem == "android.error.offline" && !it.busy }
        val waited = SystemClock.elapsedRealtime() - start
        assertTrue("the screen came back after $waited ms", waited < 10_500)

        // B leaves a call in progress at once.
        pad("join")
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.WELCOME, 2)
        host("mode", "m" to "up")
        startWithThePad()
        report("sans réseau : dit, réessayé ; un Service muet rend l'écran en $waited ms")
    }

    /** A console that wakes up: its screen comes before its Wi-Fi. The code,
     *  then the home screen, come back without a press. */
    @Test
    fun c_theNetworkComesBack() {
        val connection = Connection(app) {}
        fun airplane(on: Boolean) {
            shell("cmd connectivity airplane-mode ${if (on) "enable" else "disable"}")
            eventually("the network, airplane mode $on", 90) { true.takeIf { connection.there != on } }
        }
        fresh()
        try {
            airplane(true)
            host("mode", "m" to "down")
            pad("join")
            await("the failure") { it.problem == "android.error.offline" && !it.busy }
            assertEquals("retry", focused())
            awaitText(text("android.offline.waiting"))
            host("mode", "m" to "up")
            // Without a network, nothing is asked in a loop.
            SystemClock.sleep(7_000)
            assertNull(onMain { app.session.model.code })
            airplane(false)
            val code = await("the code", 10) { it.code != null && it.problem == null }.code!!
            host("pair", "code" to code)
            awaitScreen(Screen.HOME)
            await("the licence") { it.licence.startsWith("android.licence.trial") }

            airplane(true)
            host("mode", "m" to "down")
            pad("check")
            await("the failure") { it.problem == "android.error.offline" && !it.busy }
            awaitText(text("android.offline.waiting"))
            host("mode", "m" to "up")
            airplane(false)
            await("the end of the failure", 10) { it.problem == null && !it.busy }
        } finally {
            host("mode", "m" to "up")
            airplane(false)
        }
        report("retour du réseau : le code d'appairage, puis l'accueil, reviennent sans appui")
    }

    /** E10-REQ-15, 17: name, language, account space, removal, by the pad. */
    @Test
    fun d_settingsAndRemovalWithTheGamepad() {
        fresh()
        startWithThePad()
        pad("settings")
        pad("name")
        awaitScreen(Screen.RENAME)
        pad("key-66")
        pad("capitals")
        pad("key-79")
        pad("key-89")
        pad("erase")
        assertEquals(model + "Bo", onMain { app.session.model.draft })
        pad("save")
        awaitScreen(Screen.SETTINGS)
        assertEquals("${model}Bo|android|false|false", host("devices"))
        awaitText(text("android.settings.name", "name" to "${model}Bo"))

        pad("language")
        awaitText("Réglages")
        pad("account")
        val link = await("the link") { it.link != null }.link!!
        assertTrue(link.startsWith("http://127.0.0.1:8080/"))
        assertEquals(link, readQr())
        press(KeyEvent.KEYCODE_BUTTON_B)
        pad("about")
        awaitText(BuildConfig.VERSION_NAME)
        press(KeyEvent.KEYCODE_BUTTON_B)

        // Out of reach: the console stays linked.
        host("mode", "m" to "down")
        pad("unpair")
        assertEquals("cancel", focused())
        pad("confirm")
        awaitText(text("console.unpair.offline"))
        assertTrue(host("devices").endsWith("|false"))
        host("mode", "m" to "up")
        pad("retry")
        awaitScreen(Screen.WELCOME)
        awaitText(text("android.unpaired"))
        assertTrue(host("devices").endsWith("|true"))
        report("nom, langue, espace compte et désappairage à la manette ; hors réseau, la console reste reliée")
    }

    /** E10-REQ-17: the same with the finger alone. */
    @Test
    fun e_theSameWithTheFinger() {
        fresh()
        touch("start")
        awaitScreen(Screen.HOME)
        touch("settings")
        awaitScreen(Screen.SETTINGS)
        touch("name")
        touch("key-90")
        touch("save")
        awaitScreen(Screen.SETTINGS)
        assertTrue(host("devices").startsWith("${model}Z|"))
        touch("account")
        await("the link") { it.link != null }
        touch("back")
        touch("about")
        touch("back")
        touch("unpair")
        touch("cancel")
        awaitScreen(Screen.SETTINGS)
        touch("unpair")
        touch("confirm")
        awaitScreen(Screen.WELCOME)
        touch("join")
        await("a code") { it.code != null }
        touch("back")
        awaitScreen(Screen.WELCOME)
        // The gesture of Android.
        touch("join")
        await("a code") { it.code != null }
        device.pressBack()
        awaitScreen(Screen.WELCOME)
        report("tout le parcours au doigt")
    }

    /** INV-9: removed from the PC, the console says so and can join again. */
    @Test
    fun f_removedFromThePc() {
        fresh()
        pad("join")
        host("pair", "code" to await("a code") { it.code != null }.code!!)
        awaitScreen(Screen.HOME)
        host("remove")
        pad("check")
        awaitText(text("android.removed"))
        pad("join")
        await("a code") { it.code != null }
    }

    /** The certificates of the system serve the Core: the address answers,
     *  though it is no SyncSave Service. The certificate authority is the
     *  one of the real Service. */
    @Test
    fun g_theCoreTrustsTheCertificatesOfTheSystem() {
        val config = AppConfig()
        config.stateDir = File(app.cacheDir, "tls").path
        config.serviceURL = "https://letsencrypt.org"
        config.deviceName = "TLS"
        config.bootID = "1"
        val core = App(config)
        val problem = (1..3).map { core.create().problem }.first { it != "android.error.offline" }
        assertEquals("android.error.generic", problem)
        // Without an address, a clear message (E10-REQ-06).
        config.serviceURL = ""
        assertEquals("android.error.no_service", App(config).join().problem)
    }

    /** Leaves the console linked to the account of the PC. */
    @Test
    fun z_staysLinked() {
        fresh()
        pad("join")
        host("pair", "code" to await("a code") { it.code != null }.code!!)
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
        val state = File(app.stateDir, "state.json").readText()
        assertTrue("the first launch is not measured", state.contains("first_launch"))
        // Private: no other user of the system reads it.
        assertEquals(0, android.system.Os.stat(app.stateDir.path).st_mode and 0x3f)
        assertFalse(shell("cat ${app.stateDir.path}/state.json").contains("player"))
    }
}
