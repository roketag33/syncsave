package app.syncsave.android

import org.junit.Assert.assertEquals
import org.junit.Test

/** Another process, then another start of the system: the console is still
 *  linked to the account of the PC, without a new pairing (E10-REQ-12). */
class AfterKillTest {
    @Test
    fun theConsoleIsStillLinked() {
        open()
        // SyncSave opens on who plays; one press is enough.
        awaitScreen(Screen.PLAYERS)
        assertEquals("player-main", focused())
        samePlayer()
        await("the answer of the Service") { it.licence.startsWith("android.licence.trial") }
        assertEquals(1, host("devices").lines().count { it.endsWith("|true|false") })
        // E10-REQ-23: the folder too, without a new choice.
        val games = awaitGames("melonds")
        assertEquals(null, games.failure)
        assertEquals(3, games.games.count { it.status == "known" })
        report("compte et dossier de melonDS retrouvés après la fin du processus")
    }
}
