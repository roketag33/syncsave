package app.syncsave.android

import android.os.SystemClock
import android.provider.DocumentsContract
import android.view.KeyEvent
import app.syncsave.core.mobile.Mobile
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters

/** Who plays, which game, which save: the way through SyncSave, against the
 *  real Service and a fake emulator. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class PathTest : WithThePc() {
    private val theirs = "comet at level 3"

    /** melonDS linked, its save received, on the home screen. */
    private fun melonDS() {
        startWithThePc("melonds")
        host("play", "case" to "melonds", "words" to theirs)
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        assertEquals("up_to_date", game(synced(), "melonds", "Comet Quest").state)
    }

    /** With the finger, which is quicker; one name is typed with the gamepad. */
    private fun type(word: String) = word.forEach { touch("key-${it.uppercaseChar().code}") }

    /** The emulator saves a game that had no save. */
    private fun firstSave(words: String) {
        DocumentsContract.createDocument(app.contentResolver, document("melonds", "nds"), "application/octet-stream", DS_SAVE.removePrefix("nds/"))!!
        saves("melonds", DS_SAVE, progress("melonds", words))
    }

    private fun names() = onMain { app.session.model.game!!.playthroughs.map { it.name } }

    /** Names a new save, and begins it from nothing. */
    private fun begin(name: String) {
        pad("add")
        type(name)
        pad("save")
        pad("zero")
        await("the new save", 60) { m -> m.screen == Screen.GAME && !m.busy && m.game!!.playthroughs.any { it.active && it.name == name } }
    }

    private fun nothingOpened() {
        SystemClock.sleep(2_000)
        assertEquals("the emulator opened", app.packageName, device.currentPackageName)
        assertNull("melonDS runs", shell("pidof $MELON").trim().ifEmpty { null })
    }

    /** Who plays is asked when the player opens SyncSave, and only then. */
    @Test
    fun a_whoPlaysComesFirst() {
        startWithThePc("melonds")
        assertEquals("never while it is being set up", Screen.HOME, onMain { app.session.model.screen })
        store("melonds", "saves", "Roms")
        link("melonds")
        assertEquals("nor back from the picker of Android", Screen.GAMES, onMain { app.session.model.screen })
        pad("done")
        synced()

        // Alone too: one press, and no wait even without the Service.
        openedAgain()
        awaitScreen(Screen.PLAYERS)
        awaitText(text("android.players.unnamed", "n" to 1))
        awaitText(text("android.players.new"))
        awaitText(text("android.players.give_name"))
        assertEquals("player-main", focused())
        host("mode", "m" to "hang")
        val start = SystemClock.elapsedRealtime()
        press(KeyEvent.KEYCODE_BUTTON_A)
        awaitScreen(Screen.HOME, 2)
        val waited = SystemClock.elapsedRealtime() - start
        assertTrue("$waited ms", waited < 2_000)
        assertTrue("the games show at once", onMain { app.session.model.titles.isNotEmpty() })
        host("mode", "m" to "up")
        synced()

        // Android shows its screen again: nothing is asked.
        device.setOrientationLeft()
        SystemClock.sleep(2_000)
        activity()
        assertEquals("after a rotation", Screen.HOME, onMain { app.session.model.screen })
        device.setOrientationNatural()
        SystemClock.sleep(2_000)
        am("start -W -a android.intent.action.MAIN -c android.intent.category.HOME")
        open()
        assertEquals("back from the home screen of the console", Screen.HOME, onMain { app.session.model.screen })
        synced()

        // Back from a game, even when Android closed SyncSave meanwhile.
        val old = activity()
        playGame()
        awaitEmulator(MELON, 60)
        am("force-stop $MELON")
        app.session.awaitCore(60)
        onMain {
            old.finishAndRemoveTask()
            app.startSession()
        }
        open()
        awaitScreen(Screen.HOME, 30)
        synced()

        // From the games, "Back" goes to who plays.
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.PLAYERS)
        report("« Qui joue ? » à chaque ouverture, même seul ; un appui suffit ($waited ms, Service muet) ; ni réglages, ni rotation, ni retour de jeu")
    }

    /** Two players on a console: each finds their own saves, and a name asks
     *  for nothing but the gamepad. */
    @Test
    fun b_twoPlayers() {
        melonDS()
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.PLAYERS)
        pad("rename")
        "LEO".forEach { pad("key-${it.code}") }
        assertEquals("Leo", onMain { app.session.model.draft })
        pad("save")
        await("the name") { it.screen == Screen.PLAYERS && !it.busy && it.players.single().name == "Leo" }
        awaitText("Leo")

        // "Back" creates no one; neither does an empty name.
        pad("add")
        pad("save")
        awaitText(text("android.name.first"))
        type("zoe")
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.PLAYERS)
        assertEquals(1, onMain { app.session.model.players.size })
        pad("add")
        type("zoe")
        pad("save")
        val two = await("the new player") { it.screen == Screen.PLAYERS && !it.busy && it.players.size == 2 }
        assertEquals("nobody else plays yet", "main", two.player)
        assertEquals("player-${two.players[1].id}", focused())
        press(KeyEvent.KEYCODE_BUTTON_A)
        val m = await("the games of the new player", 60) { it.screen == Screen.HOME && !it.busy && it.players.size == 2 && it.player != "main" }
        awaitText(text("android.games.of", "name" to "Zoe"))
        assertEquals(listOf("Leo" to 0, "Zoe" to 1), m.players.map { it.name to it.rank })
        assertFalse("the save of Leo is left to Zoe", shell("ls /sdcard/Roms/nds").lines().any { it == DS_SAVE.removePrefix("nds/") })
        synced()

        // The player of this console has the ring when it opens again.
        openedAgain()
        awaitScreen(Screen.PLAYERS)
        assertEquals("player-${m.player}", focused())
        pad("player-main")
        await("the games of Leo", 60) { it.screen == Screen.HOME && !it.busy && it.player == "main" }
        awaitText(text("android.games.of", "name" to "Leo"))
        assertEquals(theirs, saved("melonds", DS_SAVE))
        report("deux joueurs : un nom à la manette, chacun sa sauvegarde, l'anneau sur le dernier")
    }

    /** The name comes first, and "Back" writes nothing. */
    @Test
    fun c_aNewSaveHasAName() {
        melonDS()
        openGame("Comet Quest")
        pad("add")
        assertEquals(Screen.RENAME, onMain { app.session.model.screen })
        assertEquals("the keyboard waits for the first letter", "key-65", focused())
        pad("save")
        awaitText(text("android.name.first"))
        assertEquals(Screen.RENAME, onMain { app.session.model.screen })
        type("kids")
        pad("save")
        awaitScreen(Screen.NEW_SAVE)
        awaitText(text("android.begin.how"))
        press(KeyEvent.KEYCODE_BUTTON_B)
        assertEquals("Kids", await("the name again") { it.screen == Screen.RENAME }.draft)
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.GAME)
        assertEquals(1, names().size)
        assertEquals(theirs, saved("melonds", DS_SAVE))

        // A copy: the same content, apart.
        pad("add")
        type("copy")
        pad("save")
        awaitText(text("android.begin.copy", "name" to text("android.saves.first")))
        pad("copy")
        await("the copy", 60) { m -> m.screen == Screen.GAME && !m.busy && m.game!!.playthroughs.size == 2 }
        assertEquals(listOf("", "Copy"), names())
        assertEquals(currentSave(), focused())
        assertEquals(theirs, saved("melonds", DS_SAVE))

        // From the beginning: the game finds nothing.
        begin("Kids")
        assertEquals(listOf("", "Copy", "Kids"), names())
        assertFalse(shell("ls /sdcard/Roms/nds").lines().any { it == DS_SAVE.removePrefix("nds/") })

        // Any of them can be named later.
        pad("rename")
        awaitText(text("android.saves.which"))
        pad("save-main")
        type("mine")
        pad("save")
        await("the name", 60) { it.screen == Screen.GAME && !it.busy && it.game!!.playthroughs[0].name == "Mine" }
        report("nouvelle sauvegarde : le nom d'abord, puis du début ou en copie ; « Retour » n'écrit rien")
    }

    /** "Play" on another save opens the emulator on that one only. */
    @Test
    fun d_playAnotherSave() {
        melonDS()
        openGame("Comet Quest")
        begin("Kids")
        pad("save-main")
        awaitEmulator(MELON, 60)
        assertEquals("the emulator opened before the save", theirs, saved("melonds", DS_SAVE))
        assertEquals("main", onMain { app.session.model }.folders[0].games.first { it.name == "Comet Quest" }.holds)
        report("« Jouer » sur une autre sauvegarde : en place avant l'ouverture de l'émulateur")
    }

    /** The emulator is still open: nothing opens, nothing is written; once
     *  closed, the same press goes on. */
    @Test
    fun e_theEmulatorIsStillOpen() {
        melonDS()
        openGame("Comet Quest")
        begin("Kids")
        am("start -W -n $LIST")
        assertFalse("melonDS did not run", stopped(MELON))
        open()
        await("the saves", 60) { it.screen == Screen.GAME && !it.scanning && !it.busy }
        pad("save-main")
        await("the emulator to close", 60) { it.gate?.step == Step.CLOSE && !it.busy }
        awaitText(text("android.gate.close_save", "name" to "melonDS", "save" to text("android.saves.first")))
        awaitText(text("android.gate.play_held", "save" to "Kids"))
        assertEquals("close", focused())
        SystemClock.sleep(1_500)
        assertEquals(app.packageName, device.currentPackageName)
        assertFalse("written while melonDS runs", shell("ls /sdcard/Roms/nds").lines().any { it == DS_SAVE.removePrefix("nds/") })
        pad("close")
        forceStop(MELON)
        awaitEmulator(MELON, 60)
        assertEquals(theirs, saved("melonds", DS_SAVE))
        report("émulateur encore ouvert : rien ne s'ouvre ni ne s'écrit ; fermé, la sauvegarde choisie s'ouvre")
    }

    /** Without a connection, then with a progress the licence holds back. */
    @Test
    fun f_theSaveCannotComeNow() {
        melonDS()
        openGame("Comet Quest")
        begin("Kids")
        firstSave("kids at level 1")
        host("mode", "m" to "down")
        pad("save-main")
        await("the refusal", 60) { it.gate?.step == Step.HELD && !it.busy }
        awaitText(text("android.held.offline"))
        assertEquals("retry", focused())
        nothingOpened()
        assertEquals("kids at level 1", saved("melonds", DS_SAVE))

        host("mode", "m" to "up")
        host("licence", "state" to "trial_ended")
        pad("retry")
        await("the refusal", 60) { it.gate?.step == Step.HELD && !it.busy && it.gate?.refused == Mobile.RefusedLicence }
        awaitText(text("android.held.licence"))
        nothingOpened()
        assertEquals("kids at level 1", saved("melonds", DS_SAVE))

        host("licence", "state" to "active")
        pad("retry")
        awaitEmulator(MELON, 60)
        assertEquals(theirs, saved("melonds", DS_SAVE))
        report("hors ligne, puis progression retenue par la licence : l'émulateur reste fermé et l'écran le dit ; ensuite, « Réessayer » suffit")
    }

    /** Two versions of the save in place: the choice comes first. */
    @Test
    fun g_aConflictComesFirst() {
        melonDS()
        openGame("Comet Quest")
        begin("Kids")
        press(KeyEvent.KEYCODE_BUTTON_B)
        synced()
        openGame("Comet Quest")
        pad("save-main")
        awaitEmulator(MELON, 60)
        am("force-stop $MELON")
        open()
        synced()
        saves("melonds", DS_SAVE, progress("melonds", "level 5, here"))
        host("play", "case" to "melonds", "words" to "level 6, on the PC")
        openGame("Comet Quest")
        val kids = onMain { app.session.model.game!!.playthroughs.first { it.name == "Kids" }.id }
        pad("save-$kids")
        await("the two versions", 60) { it.gate?.step == Step.CONFLICT && !it.busy }
        assertEquals("choose", focused())
        nothingOpened()
        assertEquals("level 5, here", saved("melonds", DS_SAVE))

        // It waits: who plays does not come before it.
        openedAgain()
        press(KeyEvent.KEYCODE_BUTTON_B)
        openedAgain()
        SystemClock.sleep(1_500)
        assertTrue("${onMain { app.session.model.screen }}", onMain { app.session.model.screen } in listOf(Screen.HOME, Screen.GAME))
        report("conflit : l'émulateur reste fermé, le choix passe avant, et « Qui joue ? » ne le cache pas")
    }
}
