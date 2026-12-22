package app.syncsave.trial

import app.syncsave.core.mobile.Documents
import app.syncsave.core.mobile.Save
import app.syncsave.core.mobile.Saves
import app.syncsave.core.mobiletest.Mobiletest
import app.syncsave.saf.SafDocuments
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** What one provider does that another does not. */
class QuirksTest {
    private fun driver(place: Place): Documents = SafDocuments(context, place.tree(context)!!)

    @Before
    fun clean() = Place.entries.forEach(::reset)

    private fun create(d: Documents, path: String, text: String) {
        android.os.ParcelFileDescriptor.AutoCloseOutputStream(android.os.ParcelFileDescriptor.adoptFd(d.create(path)))
            .use { it.write(text.toByteArray()) }
    }

    /** The name is taken between the look of the driver and the creation. */
    @Test
    fun creationUnderAnotherNameLeavesNothing() {
        for (place in listOf(Place.FOLDERS, Place.FILES, Place.NAMES)) {
            val d = driver(place)
            control(place, "collide")
            assertThrows(Exception::class.java) { d.create("/Jeu.srm") }
            assertEquals("$place", listOf("Jeu.srm"), names(place, "names"))
            control(place, "collide")
            assertThrows(Exception::class.java) { d.createFolder("/dossier.d") }
            assertEquals("$place", listOf("Jeu.srm", "dossier.d"), names(place, "names"))
        }
        report("FOLDERS, FILES, NAMES: création sous un autre nom refusée, rien laissé")
    }

    @Test
    fun renamingToAnotherNameGivesTheOldNameBack() {
        val d = driver(Place.NAMES)
        create(d, "/nouveau.srm", "new")
        control(Place.NAMES, "collide")
        assertThrows(Exception::class.java) { d.rename("/nouveau.srm", "/Jeu.srm") }
        assertEquals(listOf("Jeu.srm", "nouveau.srm"), names(Place.NAMES, "names"))
        report("NAMES: renommage sous un autre nom refusé, ancien nom rendu")
    }

    /** A limit, not a guarantee: Eden and RetroArch replace a file that takes
     *  the name after the last look, and nothing tells the driver. */
    @Test
    fun renamingMayReplaceAFileCreatedAtTheLastMoment() {
        for (place in listOf(Place.FOLDERS, Place.FILES)) {
            val d = driver(place)
            create(d, "/nouveau.srm", "new")
            control(place, "collide")
            val refused = runCatching { d.rename("/nouveau.srm", "/Jeu.srm") }.isFailure
            assertFalse("$place", refused)
            assertEquals("$place", listOf("Jeu.srm"), names(place, "names"))
        }
        report("FOLDERS, FILES: LIMITE, un fichier créé entre le contrôle et le renommage est remplacé sans signe")
    }

    /** A provider without renaming, or that lies: the write fails, whole. */
    @Test
    fun withoutRenamingNothingIsWritten() {
        for (mode in listOf("noRename", "lie")) {
            reset(Place.FILES)
            val d = driver(Place.FILES)
            create(d, "/Jeu.srm", "progress")
            control(Place.FILES, mode)
            assertThrows(Exception::class.java) { d.rename("/Jeu.srm", "/ancien.srm") }
            assertEquals(mode, listOf("Jeu.srm"), names(Place.FILES, "names"))
            val failure = runCatching { suiteOf(Place.FILES).run("write, " + Mobiletest.KindFile) }.exceptionOrNull()
            assertTrue("$mode: ${failure?.message}", failure?.message.orEmpty().contains("move the save file aside"))
            val left = names(Place.FILES, "names").filter { it.startsWith("write-file/") }
            assertTrue("$mode: $left", "write-file/Jeu Invent (France).srm" in left && left.none { ".syncsave-" in it })
        }
        report("FILES: sans renommage (RetroArch d'avant octobre 2025) ou renommage menteur, écriture refusée, sauvegarde intacte")
    }

    @Test
    fun twoRootsOrOne() {
        control(Place.FILES, "twoRoots")
        val roots = context.packageManager.resolveContentProvider(Place.FILES.authority, 0)
        assertEquals(FAKES, roots?.packageName)
        outside(Place.FILES).write("/user/saves/Jeu.srm", "x".toByteArray())
        val id = Saves(driver(Place.FILES)).versionID(Save().apply { dir = "/user/saves"; setFile("Jeu.srm") })
        assertTrue(id.startsWith("sha256:"))
    }

    /** The emulator dies while the driver holds its provider: this process
     *  survives, and the next call starts the provider again. */
    @Test
    fun theDeathOfTheProviderIsSurvived() {
        val d = driver(Place.FOLDERS)
        create(d, "/Jeu.srm", "progress")
        val saves = Saves(d)
        val save = Save().apply { dir = "/"; setFile("Jeu.srm") }
        val id = saves.versionID(save)
        repeat(3) {
            shell("am force-stop $FAKES")
            assertTrue(eventually { runCatching { saves.versionID(save) }.getOrNull() == id })
        }
        report("FOLDERS: mort du fournisseur survécue, accès toujours là après un arrêt forcé")
    }

    /** Criterion 11: what FLAG_STOPPED of another application says. */
    @Test
    fun stoppedFlag() {
        fun launch() {
            shell("am start -W -n $FAKES/.GameActivity")
        }
        fun stop() {
            shell("am force-stop $FAKES")
            assertTrue("FLAG_STOPPED stays false after a forced stop", eventually { stopped() })
        }
        launch()
        assertTrue("FLAG_STOPPED stays true after a launch", eventually { !stopped() })
        stop()
        Thread.sleep(2_000)
        val alone = stopped()
        val d = driver(Place.FOLDERS)
        Saves(d).versionID(Save().apply { dir = "/"; setFile("Jeu.srm") })
        Thread.sleep(2_000)
        val afterAccess = stopped()
        stop()
        launch()
        assertTrue("FLAG_STOPPED stays true after a launch", eventually { !stopped() })
        shell("input keyevent KEYCODE_HOME")
        Thread.sleep(2_000)
        val inBackground = stopped()
        report(
            "FLAG_STOPPED: vrai après un arrêt forcé (toujours vrai 2 s après: $alone), faux après un lancement; " +
                "après une simple lecture par SAF: $afterAccess; jeu quitté par le bouton Accueil: $inBackground",
        )
    }
}
