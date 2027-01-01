package app.syncsave.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** The next version, over the one before: the account, the folders and the
 *  settings are there, without a gesture (E10-REQ-70). */
class AfterUpdateTest {
    @Test
    fun everythingIsStillThere() {
        assertTrue("version ${version()}", version() in listOf("0.1.1", "0.1.2"))
        open()
        awaitScreen(Screen.HOME)
        await("the answer of the Service") { it.licence.startsWith("android.licence.trial") }
        assertEquals("one device, never paired again", 1, host("devices").lines().count { it.endsWith("|true|false") })
        val games = awaitGames("melonds")
        assertEquals(null, games.failure)
        assertEquals(3, games.games.count { it.status == "known" })
        assertEquals("by the update", app.getSharedPreferences("settings", 0).getString("kept", null))
        assertEquals("en", onMain { Texts(app).language })
        assertFalse("the file of the update is left", java.io.File(app.stateDir, "updates").exists())
        report("version ${version()} : compte, dossier de melonDS et réglages retrouvés sans rien refaire")
    }
}
