package app.syncsave.android

import android.content.pm.ApplicationInfo
import android.net.Uri
import android.os.SystemClock
import android.provider.DocumentsContract
import android.view.KeyEvent
import androidx.test.uiautomator.By
import androidx.test.uiautomator.BySelector
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import java.util.regex.Pattern

const val MELON = "me.magnum.melonds"
const val LIST = "$MELON/$MELON.ui.romlist.RomListActivity"
const val MELON_GAME = "$MELON/$MELON.ui.emulator.EmulatorActivity"
const val DS_SAVE = "nds/Comet Quest.sav"

/** A console and a PC of one account, against the real Service, with fake
 *  emulators. */
abstract class WithThePc {
    @Before
    fun withoutTheUsageAccess() = usageAccess(false)

    @After
    fun up() {
        usageAccess(false)
        runCatching { host("mode", "m" to "up") }
    }

    protected fun usageAccess(given: Boolean) {
        shell("appops set ${app.packageName} GET_USAGE_STATS ${if (given) "allow" else "default"}")
    }

    /** A console of the account of the PC, where the emulator ran already. */
    protected fun startWithThePc(vararg emulators: String) {
        freshFolders()
        install(*emulators)
        pad("join")
        host("pair", "code" to await("a code") { it.code != null }.code!!)
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
    }

    /** Runs a command of the shell from the home screen, then waits. */
    protected fun am(command: String) {
        shell("am $command")
        SystemClock.sleep(1_500)
    }

    protected fun stopped(name: String) =
        app.packageManager.getApplicationInfo(name, 0).flags and ApplicationInfo.FLAG_STOPPED != 0

    protected fun link(emulator: String, vararg path: String) {
        openFolder(emulator)
        pad("pick")
        pickFolder(*path)
        awaitGames(emulator)
    }

    /** The synchronisation that starts on the home screen is over. */
    protected fun synced(): Model {
        SystemClock.sleep(300)
        return await("the end of the synchronisation", 60) { it.screen == Screen.HOME && !it.busy && !it.scanning && it.folders.all { l -> l.read } }
    }

    protected fun game(m: Model, id: String, name: String) = m.folders.first { it.id == id }.games.first { it.name == name }

    /** Takes a game on the shelf; the ring is then on "Play". */
    protected fun openGame(name: String) {
        pad("title-" + onMain { app.session.model.titles.indexOfFirst { it.second.name == name } })
        await("the saves of $name") { it.screen == Screen.HOME && it.game?.name == name }
        assertEquals("play", focused())
    }

    /** "Play" on the save the game opens already. */
    protected fun playGame(name: String = "Comet Quest") {
        openGame(name)
        press(KeyEvent.KEYCODE_BUTTON_A)
    }

    /** Takes another save, which changes nothing, then plays. */
    protected fun playSave(id: String) {
        pad("save-$id")
        assertEquals("play", focused())
        assertEquals(id, onMain { app.session.model.taken })
        press(KeyEvent.KEYCODE_BUTTON_A)
    }

    /** SyncSave is closed, then opened by the player. */
    protected fun openedAgain() {
        val old = activity()
        onMain { old.finishAndRemoveTask() }
        eventually("the end of the activity", 30) { true.takeIf { onMain { old.isDestroyed } } }
        open()
    }

    // The emulator that writes its own save.

    protected fun document(id: String, path: String): Uri {
        val tree = treeUri(id, "saves")
        // The picker opened on the folder of the DS games, inside Roms.
        val roms = DocumentsContract.getTreeDocumentId(tree).removeSuffix("/nds")
        return DocumentsContract.buildDocumentUriUsingTree(tree, "$roms/$path")
    }

    protected fun words(data: ByteArray) = data.dropLastWhile { it == 0.toByte() || it == 0xFF.toByte() }.toByteArray().decodeToString()

    protected fun saved(id: String, path: String) =
        words(app.contentResolver.openInputStream(document(id, path))!!.use { it.readBytes() })

    protected fun progress(case: String, words: String): ByteArray =
        java.net.URL("http://127.0.0.1:8090/progress?case=$case&words=${java.net.URLEncoder.encode(words, "UTF-8")}").readBytes()

    protected fun saves(id: String, path: String, data: ByteArray) =
        app.contentResolver.openOutputStream(document(id, path), "wt")!!.use { it.write(data) }

    /** Everything in a folder but one file: its content and its date. */
    protected fun others(folder: String, but: String) = shell("find /sdcard/$folder -type f -exec md5sum {} +").lines().filter { !it.endsWith(but) }.sorted()

    protected fun awaitEmulator(name: String, seconds: Int = 30) =
        eventually("$name on the screen", seconds) { true.takeIf { device.currentPackageName == name } }

    /** The player closes the emulator on the page of Android, then comes back. */
    protected fun forceStop(name: String) {
        eventually("the page of Android", 30) { device.currentPackageName?.takeIf { it.contains("settings") } }
        val stop = By.text(Pattern.compile("force stop", Pattern.CASE_INSENSITIVE)).enabled(true)
        // The dialog of Android 14 says neither that it can be clicked nor its id.
        val ok = By.text(Pattern.compile("ok", Pattern.CASE_INSENSITIVE))
        val start = SystemClock.elapsedRealtime()
        val done = mutableListOf<String>()
        val click = { what: String, button: BySelector ->
            val r = runCatching { device.findObject(button)?.click() != null } // the screen may change under it
            done += "$what at ${SystemClock.elapsedRealtime() - start} ms: ${r.exceptionOrNull() ?: r.getOrNull()}"
            SystemClock.sleep(1_000)
        }
        try {
            // The settings of Android, just started, are slow on a runner.
            eventually("the end of $name", 120) {
                if (!stopped(name)) click("ok", ok)
                if (!stopped(name)) click("stop", stop)
                true.takeIf { stopped(name) }
            }
        } catch (e: AssertionError) {
            shell("screencap -p /sdcard/SyncSaveScreens/failed-force-stop.png")
            throw AssertionError("on ${device.currentPackageName}: ${done.takeLast(8)}", e)
        }
        report("page d'Android : $name arrêté en ${SystemClock.elapsedRealtime() - start} ms, ${done.size} gestes")
        eventually("SyncSave again", 30) {
            if (device.currentPackageName?.contains("settings") == true) device.pressBack()
            SystemClock.sleep(700)
            true.takeIf { device.currentPackageName?.contains("settings") != true }
        }
    }
}
