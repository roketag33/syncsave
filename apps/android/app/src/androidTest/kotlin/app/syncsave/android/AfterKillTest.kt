package app.syncsave.android

import org.junit.Assert.assertEquals
import org.junit.Test

/** Another process, then another start of the system: the console is still
 *  linked to the account of the PC, without a new pairing (E10-REQ-12). */
class AfterKillTest {
    @Test
    fun theConsoleIsStillLinked() {
        open()
        awaitScreen(Screen.HOME)
        await("the answer of the Service") { it.licence.startsWith("android.licence.trial") }
        assertEquals(1, host("devices").lines().count { it.endsWith("|true|false") })
        report("compte retrouvé après la fin du processus")
    }
}
