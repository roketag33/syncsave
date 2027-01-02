package app.syncsave.android

import android.provider.DocumentsContract
import android.view.KeyEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters

/** The emulators of the player and their folders, chosen in the picker of
 *  Android (story 10.4). The last test leaves the console linked, with
 *  melonDS, for AfterKillTest. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class FoldersTest {
    private fun startLinked() {
        freshFolders()
        pad("start")
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
    }

    private fun openPicker(emulator: String) {
        openFolder(emulator)
        pad("pick")
    }

    /** E10-REQ-19. */
    @Test
    fun a_theEmulatorsInstalledAreProposed() {
        startLinked()
        assertEquals("find", focused())
        pad("find")
        awaitText(text("android.emulators.none"))
        press(KeyEvent.KEYCODE_BUTTON_B)
        install("melonds", "eden")
        pad("find")
        val m = await("the emulators installed") { m -> m.emulators.count { it.installed != null } == 2 }
        assertEquals(listOf("melonds", "eden"), m.emulators.filter { it.installed != null }.map { it.id })
        assertFalse(m.others)
        assertEquals("emulator-melonds", focused())
        pad("others")
        awaitText("RetroArch")
        report("émulateurs installés proposés : melonDS et Eden ; RetroArch, absent, sous « Un autre émulateur »")

        // Only one: no question, and a way to another one.
        uninstall("eden")
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.HOME)
        openFolder("melonds")
        awaitText(text("android.guide.melonds"))
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.HOME)
        openFolder("melonds")
        pad("others")
        awaitText(text("android.emulators.title"))
        awaitText("RetroArch")
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.HOME)
        report("un seul émulateur installé : son dossier vient sans question, les autres restent à un bouton")
    }

    /** E10-REQ-21: the picker opens on the folder of the games, named as it
     *  is on the console, and the player only accepts it. */
    @Test
    fun a_thePickerOpensOnTheGames() {
        startLinked()
        install("melonds")
        store("melonds", "saves", "Roms")
        val before = state("Roms")
        openFolder("melonds")
        awaitText(text("android.folder.ready", "folder" to "nds"))
        pad("pick")
        pickFolder()
        val games = awaitGames("melonds")
        assertEquals("primary:Roms/nds", DocumentsContract.getTreeDocumentId(treeUri("melonds", "saves")))
        assertEquals(3, games.games.count { it.status == "known" })
        assertEquals("the folder changed", before, state("Roms"))
        report("le sélecteur s'ouvre sur Roms/nds : deux appuis suffisent")
    }

    /** E10-REQ-21 to 26, 30, 34, with the factory setting of melonDS: the
     *  saves are beside the games. */
    @Test
    fun b_melonDSBesideTheGames() {
        startLinked()
        install("melonds")
        store("melonds", "saves", "Roms")
        val before = state("Roms")
        openPicker("melonds")
        openStorage()
        pickFolder("Music")
        awaitText(text("android.wrong.melonds"))
        assertEquals("retry", focused())
        assertNull(onMain { app.session.model.linkedApp })
        // The folder above the one of the DS games is right too.
        awaitText(text("android.folder.ready", "folder" to "nds"))
        pad("retry")
        openStorage()
        pickFolder("Roms")
        val games = awaitGames("melonds")
        assertEquals(Screen.GAMES, onMain { app.session.model.screen })
        assertEquals(emptyList<Game>(), games.games.filter { it.status != "known" })
        assertEquals(pcSaves("melonds"), lines(games))
        assertEquals("done", focused())
        awaitText("Comet Quest")
        pad("done")
        awaitScreen(Screen.HOME)
        assertTrue("${focused()}", "${focused()}".startsWith("title-"))
        assertEquals("the folder changed", before, state("Roms"))
        report("melonDS, réglage d'usine : ${games.games.size} jeux reliés aux mêmes Sauvegardes que le Démon Linux ; dossier intact")
    }

    /** A folder of games that holds none is not proposed twice. */
    @Test
    fun b_theFolderFoundIsEmpty() {
        startLinked()
        install("melonds")
        store("melonds-apart", "saves", "Saves")
        shell("mkdir -p /sdcard/Roms/nds")
        openPicker("melonds")
        pickFolder()
        awaitText(text("android.wrong.melonds"))
        awaitText(text("android.folder.how"))
        pad("retry")
        pickFolder("Saves")
        assertEquals(3, awaitGames("melonds").games.size)
    }

    /** E10-REQ-27, 28: a folder of saves of its own, then the games. */
    @Test
    fun c_melonDSWithAFolderOfSaves() {
        startLinked()
        install("melonds")
        store("melonds-apart", "saves", "Saves")
        store("melonds-apart", "games", "Roms")
        val before = state("Roms") + state("Saves")
        openPicker("melonds")
        openStorage()
        pickFolder("Saves")
        val alone = awaitGames("melonds")
        assertTrue(alone.needsGames && alone.games.size == 3 && alone.games.all { it.status == "confirm" && it.key.isEmpty() })
        assertEquals("show", focused())
        pad("show")
        pad("pick")
        pickFolder() // on the DS games
        val games = await("the games recognised", 60) { m -> !m.scanning && m.folders[0].games.count { it.status == "known" } == 2 }.folders[0]
        assertEquals(pcSaves("melonds-apart"), lines(games))

        // The last one has no game: left aside, taken back, then confirmed.
        assertEquals("Lost Level", games.games[0].name)
        val status = { wanted: String -> await("$wanted", 30) { m -> !m.busy && !m.scanning && m.folders[0].games.first { it.name == "Lost Level" }.status == wanted } }
        pad("game-0")
        pad("ignore")
        status("ignored")
        pad("game-2")
        pad("unignore")
        status("confirm")
        pad("game-0")
        pad("confirm")
        status("known")
        assertEquals("the folders changed", before, state("Roms") + state("Saves"))
        report("melonDS avec un dossier de sauvegardes : à confirmer sans les jeux, reconnues avec")
    }

    /** RetroArch of its site keeps its saves in the shared storage, the one of
     *  Google Play behind its documents provider. */
    @Test
    fun d_retroArchInItsTwoBuilds() {
        startLinked()
        store("retroarch", "saves", "RetroArch")
        store("retroarch", "games", "Roms")
        install("retrosite")
        openPicker("retroarch")
        pickFolder()
        awaitGames("retroarch")
        pad("show")
        pad("pick")
        pickFolder() // on Roms: RetroArch plays many systems
        assertEquals("primary:Roms", DocumentsContract.getTreeDocumentId(treeUri("retroarch", "games")))
        val site = await("the games recognised", 60) { m -> !m.scanning && m.folders[0].games.isNotEmpty() && m.folders[0].games.all { it.status == "known" } }.folders[0]
        assertEquals(pcSaves("retroarch"), lines(site))

        uninstall("retrosite")
        install("retroplay")
        fill("retroplay", "retroarch")
        pad("change")
        pad("pick")
        // The picker opens on the folder used before, in the shared storage.
        openRoot("RetroArch")
        pickFolder()
        val play = await("the games of the other build", 60) { m ->
            !m.busy && !m.scanning && treeUri("retroarch", "saves").authority == "com.retroarch.documents" && m.folders[0].read
        }.folders[0]
        assertEquals(pcSaves("retroarch"), lines(play))
        assertEquals(emptyList<String>(), journal("retroplay", "changed"))
        assertEquals(emptyList<String>(), journal("retroplay", "opened").filter { "state" in it || "bios" in it })
        report("RetroArch : versions du site et de Google Play reliées aux mêmes Sauvegardes que le Démon Linux")
    }

    /** E10-REQ-29: the profile is asked once; E10-REQ-31, 32: an access lost,
     *  then an emulator removed, show and change nothing. */
    @Test
    fun e_edenItsProfilesAndItsLoss() {
        startLinked()
        install("eden")
        fill("eden", "eden-two-profiles")
        openPicker("eden")
        pickFolder()
        val asked = awaitGames("eden")
        assertEquals(2, asked.profiles.size)
        assertEquals(emptyList<Game>(), asked.games)
        val mine = asked.profiles.indexOfFirst { it.saves == 2 }
        pad("profile-$mine")
        val games = await("the games", 60) { m -> !m.busy && !m.scanning && m.folders[0].games.size == 2 }.folders[0]
        assertEquals(pcSaves("eden-two-profiles", asked.profiles[mine].id), lines(games))
        assertEquals(emptyList<String>(), journal("eden", "changed"))
        assertEquals(emptyList<String>(), journal("eden", "opened").filter { "keys" in it || "nca" in it })

        val bindings = { java.io.File(app.stateDir, "state.json").readText().substringAfter("\"bindings\"").substringBefore("\"kept_bases\"") }
        val before = bindings()
        withdraw("eden", "saves")
        pad("again")
        await("the failure", 30) { m -> !m.scanning && m.folders[0].failure == "android.linked.lost" }
        awaitText(text("console.global.failed"))
        assertEquals("allow", focused())
        assertEquals(before, bindings())
        pad("allow")
        pad("pick")
        pickFolder()
        val back = await("the games again", 60) { m -> !m.busy && !m.scanning && m.folders[0].failure == null && m.folders[0].read }.folders[0]
        assertEquals("the profile is asked again", games.games, back.games)

        uninstall("eden")
        pad("again")
        await("the failure", 30) { m -> !m.scanning && m.folders[0].failure == "android.linked.gone" }
        assertEquals(before, bindings())
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitText(text("console.global.failed"))
        report("Eden : profil demandé une fois ; accès retiré puis désinstallation affichés, liaisons gardées")
    }

    /** The reading can be stopped, and started again. */
    @Test
    fun f_theReadingStops() {
        startLinked()
        install("melonds")
        store("melonds", "saves", "Roms")
        openPicker("melonds")
        pickFolder()
        awaitGames("melonds")
        onMain {
            app.session.scan()
            assertTrue(app.session.model.scanning)
            app.session.stopScan()
        }
        awaitText(text("android.scan.stopped"))
        assertEquals(3, onMain { app.session.model.linkedApp!!.games.size })
        pad("again")
        await("the end of the reading", 30) { !it.scanning && it.notice == null }
        assertEquals(3, awaitGames("melonds").games.size)
    }

    /** Leaves the console linked to the account of the PC, with melonDS. */
    @Test
    fun z_staysLinked() {
        freshFolders()
        install("melonds")
        store("melonds", "saves", "Roms")
        pad("join")
        host("pair", "code" to await("a code") { it.code != null }.code!!)
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
        openPicker("melonds")
        pickFolder()
        assertEquals(3, awaitGames("melonds").games.size)
    }
}
