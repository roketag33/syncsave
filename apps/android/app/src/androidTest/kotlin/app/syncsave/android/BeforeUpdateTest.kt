package app.syncsave.android

import android.view.KeyEvent
import org.junit.Assert.assertEquals
import org.junit.Test

/** A console in use, right before it goes to the next version (app.sh). */
class BeforeUpdateTest : WithThePc() {
    @Test
    fun aConsoleInUse() {
        startWithThePc("melonds")
        host("play", "case" to "melonds", "words" to "comet at level 3")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        assertEquals("up_to_date", game(synced(), "melonds", "Comet Quest").state)
        // A setting of the player, to find again.
        app.getSharedPreferences("settings", 0).edit().putString("kept", "by the update").commit()
        host("publish", "version" to "0.1.1", "apk" to "version-0.1.1.apk")
        pad("settings")
        pad("updates")
        pad("updates")
        press(KeyEvent.KEYCODE_BUTTON_B)
        await("the newer version") { it.update == "0.1.1" }
        report("avant la mise à jour : version ${version()}, reliée, dossier de melonDS autorisé")
    }
}
