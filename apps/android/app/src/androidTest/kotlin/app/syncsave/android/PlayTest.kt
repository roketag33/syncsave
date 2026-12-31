package app.syncsave.android

import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.os.Bundle
import android.os.SystemClock
import android.provider.DocumentsContract
import android.view.KeyEvent
import androidx.test.uiautomator.By
import androidx.test.uiautomator.BySelector
import app.syncsave.core.mobile.Mobile
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import java.util.regex.Pattern

private const val MELON = "me.magnum.melonds"
private const val LIST = "$MELON/$MELON.ui.romlist.RomListActivity"
private const val GAME = "$MELON/$MELON.ui.emulator.EmulatorActivity"
private const val DS_SAVE = "nds/Comet Quest.sav"

/** "Play": a save of the PC goes on on the console, then comes back (story
 *  10.2), against the real Service, a Daemon of a PC and fake emulators. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class PlayTest {
    @Before
    fun withoutTheUsageAccess() = usageAccess(false)

    @After
    fun up() {
        usageAccess(false)
        runCatching { host("mode", "m" to "up") }
    }

    private fun usageAccess(given: Boolean) {
        shell("appops set ${app.packageName} GET_USAGE_STATS ${if (given) "allow" else "default"}")
    }

    /** A console of the account of the PC, where the emulator ran already. */
    private fun startWithThePc(vararg emulators: String) {
        freshFolders()
        install(*emulators)
        pad("join")
        host("pair", "code" to await("a code") { it.code != null }.code!!)
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
    }

    /** Runs a command of the shell from the home screen, then waits. */
    private fun am(command: String) {
        shell("am $command")
        SystemClock.sleep(1_500)
    }

    private fun stopped(name: String) =
        app.packageManager.getApplicationInfo(name, 0).flags and ApplicationInfo.FLAG_STOPPED != 0

    private fun link(emulator: String, vararg path: String) {
        openFolder(emulator)
        pad("pick")
        pickFolder(*path)
        awaitGames(emulator)
    }

    /** The synchronisation that starts on the home screen is over. */
    private fun synced(): Model {
        SystemClock.sleep(300)
        return await("the end of the synchronisation", 60) { it.screen == Screen.HOME && !it.busy && !it.scanning && it.folders.all { l -> l.read } }
    }

    private fun game(m: Model, id: String, name: String) = m.folders.first { it.id == id }.games.first { it.name == name }

    // The emulator that writes its own save.

    private fun document(id: String, path: String): Uri {
        val tree = treeUri(id, "saves")
        // The picker opened on the folder of the DS games, inside Roms.
        val roms = DocumentsContract.getTreeDocumentId(tree).removeSuffix("/nds")
        return DocumentsContract.buildDocumentUriUsingTree(tree, "$roms/$path")
    }

    private fun words(data: ByteArray) = data.dropLastWhile { it == 0.toByte() || it == 0xFF.toByte() }.toByteArray().decodeToString()

    private fun saved(id: String, path: String) =
        words(app.contentResolver.openInputStream(document(id, path))!!.use { it.readBytes() })

    private fun progress(case: String, words: String): ByteArray =
        java.net.URL("http://127.0.0.1:8090/progress?case=$case&words=${java.net.URLEncoder.encode(words, "UTF-8")}").readBytes()

    private fun saves(id: String, path: String, data: ByteArray) =
        app.contentResolver.openOutputStream(document(id, path), "wt")!!.use { it.write(data) }

    /** Everything in a folder but one file: its content and its date. */
    private fun others(folder: String, but: String) = shell("find /sdcard/$folder -type f -exec md5sum {} +").lines().filter { !it.endsWith(but) }.sorted()

    private fun awaitEmulator(name: String, seconds: Int = 30) =
        eventually("$name on the screen", seconds) { true.takeIf { device.currentPackageName == name } }

    /** The player closes the emulator on the page of Android, then comes back. */
    private fun forceStop(name: String) {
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

    /** E10-REQ-35, 37 to 39, 42, 43, 46, INV-1, INV-2: with the factory
     *  setting of melonDS, its saves among its games, and a game opened once
     *  but never saved. */
    @Test
    fun a_melonDSBothWays() {
        startWithThePc("melonds")
        host("play", "case" to "melonds", "words" to "level 8, on the PC")
        store("melonds-empty", "saves", "Roms")
        am("start -W -n $LIST")
        assertFalse("melonDS did not run", stopped(MELON))
        open()
        link("melonds")
        val before = others("Roms", DS_SAVE)
        pad("done")

        // melonDS stayed in memory: nothing is written, and it is said.
        val waiting = synced()
        val quest = game(waiting, "melonds", "Comet Quest")
        assertTrue("$quest", quest.pending && quest.state == "behind")
        assertEquals("", saved("melonds", DS_SAVE))
        awaitText(text("android.home.pending"))
        assertEquals("play-melonds", focused())
        pad("play-melonds")
        await("the emulator to close", 30) { it.gate?.step == Step.CLOSE && !it.busy }
        awaitText(text("android.gate.close_title", "name" to "melonDS"))
        assertEquals("close", focused())
        assertEquals("", saved("melonds", DS_SAVE))
        assertEquals(before, others("Roms", DS_SAVE))
        pad("close")
        forceStop(MELON)
        awaitEmulator(MELON, 60)
        assertEquals("level 8, on the PC", saved("melonds", DS_SAVE))

        // The player plays, then comes back: nothing to do.
        saves("melonds", DS_SAVE, progress("melonds", "level 9, on the console"))
        open()
        await("the game sent", 60) { m -> !m.scanning && m.folders.any { l -> l.games.any { it.name == "Comet Quest" && it.state == "up_to_date" } } }
        assertEquals("level 9, on the console", host("played"))
        synced()
        awaitText(text("console.global.ok"))
        assertEquals("the folder changed", before, others("Roms", DS_SAVE))
        assertEquals(emptyList<String>(), shell("ls -aR /sdcard/Roms").lines().filter { "syncsave" in it })
        assertEquals(setOf("save.srm 8192"), host("archives").lines().toSet())
        assertTrue(java.io.File(app.stateDir, "state.json").readText().contains("first_sync_duration_ms"))
        report("melonDS : la partie du PC arrive avant l'ouverture, celle de la console repart au retour ; dossier des jeux intact, seules des sauvegardes envoyées")
    }

    /** E10-REQ-37: with the usage access, a game that was left is enough; one
     *  left open is not, nor one another application opened. */
    @Test
    fun b_theUsageAccessSparesClosing() {
        startWithThePc("melonds")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        synced()
        host("play", "case" to "melonds", "words" to "level 2, on the PC")
        usageAccess(true)
        val pending = { m: Model -> game(m, "melonds", "Comet Quest").pending }
        val held = saved("melonds", DS_SAVE)

        // In a game, left with the home button.
        am("start -W -n $LIST --es open emulator.EmulatorActivity")
        open()
        assertTrue("a game in pause", pending(synced()))
        // Opened by another application: the list then comes over the game.
        am("force-stop $MELON")
        am("start -W -n $GAME")
        am("start -W -a android.intent.action.MAIN -c android.intent.category.HOME")
        am("start -W -n $LIST")
        open()
        assertTrue("a game under the list", pending(synced()))
        assertEquals(held, saved("melonds", DS_SAVE))
        assertFalse(stopped(MELON))

        // The game is left: the list comes back.
        am("force-stop $MELON")
        am("start -W -n $LIST --es open emulator.EmulatorActivity")
        device.pressBack()
        SystemClock.sleep(1_500)
        open()
        await("the save received", 60) { m -> !m.scanning && m.folders.any { l -> l.games.any { it.name == "Comet Quest" && it.state == "up_to_date" && it.arrived } } }
        assertFalse("melonDS was stopped", stopped(MELON))
        assertEquals("level 2, on the PC", saved("melonds", DS_SAVE))
        report("accès à l'usage : un jeu quitté suffit ; un jeu en pause, ou ouvert par une autre application, empêche l'écriture")
    }

    /** E10-REQ-36: a Service that never answers. */
    @Test
    fun c_aMuteServiceDoesNotHoldTheGame() {
        startWithThePc("melonds")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        synced()
        val held = saved("melonds", DS_SAVE)
        host("play", "case" to "melonds", "words" to "level 2, on the PC")
        host("mode", "m" to "hang")
        walk("play-melonds")
        val start = SystemClock.elapsedRealtime()
        press(KeyEvent.KEYCODE_BUTTON_A)
        awaitEmulator(MELON, 12)
        val waited = SystemClock.elapsedRealtime() - start
        assertTrue("the game opened after $waited ms", waited < 10_000)
        assertEquals("unverified", game(onMain { app.session.model }, "melonds", "Comet Quest").state)
        assertEquals("android.state.unverified", game(onMain { app.session.model }, "melonds", "Comet Quest").label)
        assertEquals(held, saved("melonds", DS_SAVE))
        host("mode", "m" to "up")
        report("Service muet : jeu ouvert en $waited ms, « Non vérifiée »")
    }

    /** E10-REQ-40, 44: two saves without a common base; the choice made on the
     *  PC then arrives. */
    @Test
    fun d_twoSavesAreBothKept() {
        startWithThePc("melonds")
        host("play", "case" to "melonds", "words" to "level 7, on the PC")
        store("melonds", "saves", "Roms")
        link("melonds")
        // Not an earlier version of the PC, which would only go on from it.
        saves("melonds", DS_SAVE, progress("melonds", "level 5, begun here"))
        val before = state("Roms")
        pad("done")
        assertEquals("conflict", game(synced(), "melonds", "Comet Quest").state)
        awaitText(text("android.home.conflict"))
        pad("play-melonds")
        await("the two saves", 30) { it.gate?.step == Step.CONFLICT && !it.busy }
        assertEquals("choose", focused())
        pad("here")
        awaitEmulator(MELON)
        assertEquals("nothing may be written", before, state("Roms"))
        assertEquals("level 7, on the PC", host("played"))
        host("keep")
        am("force-stop $MELON")
        open()
        await("the save chosen", 60) { m -> !m.scanning && m.folders.any { l -> l.games.any { it.name == "Comet Quest" && it.state == "up_to_date" } } }
        assertEquals("level 7, on the PC", saved("melonds", DS_SAVE))
        report("deux parties sans base commune : rien d'écrit, puis le choix fait sur le PC arrive")
    }

    /** E10-REQ-43, 45: "Sync now" gives each game its state; one fails. */
    @Test
    fun e_oneStatePerGame() {
        startWithThePc("melonds")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        synced()
        saves("melonds", "nds/Île perdue.sav", "cut short".toByteArray())
        saves("melonds", DS_SAVE, progress("melonds", "level 4"))
        pad("sync")
        SystemClock.sleep(300)
        val m = await("the synchronisation", 60) { it.screen == Screen.HOME && !it.busy && !it.scanning }
        assertEquals(
            mapOf("Comet Quest" to "up_to_date", "Île perdue" to "failed", "Deep Cave" to "up_to_date"),
            m.folders[0].games.associate { it.name to it.state },
        )
        awaitText(text("console.global.attention"))
        pad("app-melonds")
        for (label in listOf("android.state.ok", "android.state.failed", "android.state.empty")) awaitText(text(label))
        report("« Synchroniser maintenant » : un état par jeu, l'échec d'un jeu n'arrête pas les autres")
    }

    /** The same path for the emulators behind their own documents provider,
     *  which any reading of their folder wakes. */
    private fun behindItsProvider(id: String, flavor: String, case: String, title: String?, path: String) {
        startWithThePc(flavor)
        fill(flavor, case)
        host("play", "case" to case, "words" to "level 8, on the PC")
        store("retroarch", "games", "Roms")
        link(id)
        if (title != null) {
            pad("show")
            pad("pick")
            pickFolder() // it opens on Roms
            await("the games recognised", 60) { m -> !m.scanning && m.folders[0].games.isNotEmpty() && m.folders[0].games.all { it.status == "known" } }
        }
        // The console joins with the save of the PC, then the PC goes on.
        fill(flavor, case) // the emulator runs now
        write(flavor, path, progress(case, "level 8, on the PC"))
        pad("done")
        synced()
        host("play", "case" to case, "words" to "level 9, on the PC")
        val name = PACKAGES.getValue(flavor)
        pad("play-$id")
        await("the emulator to close", 30) { it.gate?.step == Step.CLOSE && !it.busy }
        val changed = { journal(flavor, "changed") }
        assertEquals(emptyList<String>(), changed())
        pad("close")
        eventually("the page of Android", 30) { device.currentPackageName?.takeIf { it.contains("settings") } }
        am("force-stop $name")
        device.pressBack()
        awaitEmulator(name, 60)
        assertEquals("level 9, on the PC", words(content(flavor, path)))
        assertEquals("only the save changes", emptyList<String>(), changed().filter { "syncsave" !in it && it != path.substringAfterLast('/') && !path.contains(it) })
        write(flavor, path, progress(case, "level 10, on the console"))
        open()
        await("the game sent", 90) { m -> !m.scanning && !m.busy && m.folders[0].games.any { it.arrived || it.state == "up_to_date" } && m.folders[0].games.none { it.state == "local_changes" || it.state == "upload_pending" } }
        assertEquals("level 10, on the console", host("played"))
        assertNull(onMain { app.session.model.problem })
    }

    private fun write(flavor: String, path: String, data: ByteArray) = control(flavor, "write", Bundle().apply {
        putString("path", path)
        putByteArray("data", data)
    })

    private fun content(flavor: String, path: String): ByteArray =
        control(flavor, "read", Bundle().apply { putString("path", path) }).getByteArray("data")!!

    @Test
    fun f_edenBothWays() {
        behindItsProvider("eden", "eden", "eden", null, host("path", "case" to "eden"))
        report("Eden : fermeture lue avant le dossier, partie reçue puis renvoyée")
    }

    @Test
    fun g_retroArchBothWays() {
        behindItsProvider("retroarch", "retroplay", "retroarch", "Star Runner", host("path", "case" to "retroarch"))
        report("RetroArch de Google Play : partie reçue puis renvoyée")
    }

    /** AD-25, INV-4: the player chooses on the console itself and keeps both,
     *  goes from one to the other, then begins a third one. */
    @Test
    fun i_theConsoleDecides() {
        startWithThePc("melonds")
        host("play", "case" to "melonds", "words" to "level 7, on the PC")
        store("melonds", "saves", "Roms")
        link("melonds")
        val mine = "level 5, begun here"
        saves("melonds", DS_SAVE, progress("melonds", mine))
        pad("done")
        synced()
        pad("play-melonds")
        await("the two saves", 30) { it.gate?.step == Step.CONFLICT && !it.busy }
        assertEquals("choose", focused())
        pad("choose")
        val sides = await("the two versions", 30) { it.screen == Screen.CONFLICT && it.sides.size == 2 && !it.busy }.sides
        picture("parties-1-choice")
        pad("both")
        awaitText(text("android.conflict.both_on"))
        pad("take-${sides.indexOfFirst { !it.here }}")
        awaitEmulator(MELON, 60)
        assertEquals("level 7, on the PC", saved("melonds", DS_SAVE))
        am("force-stop $MELON")
        open()
        val at = synced().folders.first { it.id == "melonds" }.games.indexOfFirst { it.name == "Comet Quest" }
        pad("app-melonds")
        pad("game-$at")
        val other = await("its playthroughs") { it.screen == Screen.GAME && it.game?.playthroughs?.size == 2 }
            .game!!.playthroughs.first { !it.active }
        picture("parties-2-game")
        pad("open-${other.id}")
        await("the other playthrough", 60) { m -> !m.busy && m.screen == Screen.GAME && m.game?.playthroughs.orEmpty().any { it.active && it.id == other.id } }
        assertEquals(mine, saved("melonds", DS_SAVE))
        pad("add")
        picture("parties-3-new")
        pad("zero")
        await("a third playthrough", 60) { m -> !m.busy && m.screen == Screen.GAME && m.game?.playthroughs?.size == 3 }
        assertFalse("the game begins from nothing", shell("ls /sdcard/Roms/nds").lines().any { it == DS_SAVE.removePrefix("nds/") })
        report("deux parties gardées depuis la console, puis d'une partie à l'autre, puis une nouvelle")
    }

    /** The home button, and the emulator opened from elsewhere: the proof
     *  falls as soon as SyncSave is not on top. */
    @Test
    fun h_theProofFallsWithTheScreen() {
        startWithThePc("melonds")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        synced()
        val e = onMain { app.session.model.emulators.first { it.id == "melonds" } }
        val closure = Closure(app)
        closure.read(listOf(e))
        val asked = { closure.state("melonds") }
        assertEquals("not on top", Mobile.EmulatorOpen, asked())
        closure.top(true)
        assertEquals(Mobile.EmulatorStopped, asked())
        am("start -W -n $LIST")
        closure.top(false)
        assertEquals(Mobile.EmulatorOpen, asked())
        closure.top(true)
        assertEquals("in memory", Mobile.EmulatorOpen, asked())
        assertEquals("an emulator unknown here", Mobile.EmulatorOpen, closure.state("eden"))
        app.startActivity(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_HOME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
}
