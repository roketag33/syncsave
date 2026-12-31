package app.syncsave.android

import app.syncsave.core.mobile.Mobile
import org.junit.Assert.assertEquals
import org.junit.Test

/** What the screens an emulator showed prove (E10-REQ-37), without any
 *  emulator: L is its list, G its game, S a screen it does not name, H the
 *  home screen, B the start of the console. */
class ClosureTest {
    private fun after(story: String): Long {
        val screens = Screens("emu", listOf("L"), listOf("G"))
        for (c in story) when (c) {
            'B' -> screens.started()
            'H' -> screens.shown("home", "H")
            else -> screens.shown("emu", c.toString())
        }
        return screens.state
    }

    @Test
    fun screens() {
        for ((story, state) in listOf(
            "" to Mobile.EmulatorOpen,
            "H" to Mobile.EmulatorOpen, // the journal says nothing of the start
            "L" to Mobile.EmulatorOpen,
            "B" to Mobile.EmulatorStopped,
            "BH" to Mobile.EmulatorStopped,
            "BL" to Mobile.EmulatorLeft,
            "BLG" to Mobile.EmulatorOpen,
            "BLGH" to Mobile.EmulatorOpen, // left with the home button
            "BLGHG" to Mobile.EmulatorOpen,
            "BLGL" to Mobile.EmulatorLeft,
            "GL" to Mobile.EmulatorLeft,
            "BLGLHLH" to Mobile.EmulatorLeft,
            "BLGLG" to Mobile.EmulatorOpen,
            // Another application opened the game apart: the list comes over it.
            "BHGHL" to Mobile.EmulatorOpen,
            "BLHGHL" to Mobile.EmulatorOpen,
            "BLGHGL" to Mobile.EmulatorLeft,
            // Its settings, opened from the list or from the game.
            "BLS" to Mobile.EmulatorOpen,
            "BLSL" to Mobile.EmulatorLeft,
            "BLSSL" to Mobile.EmulatorLeft,
            "BLSHL" to Mobile.EmulatorOpen,
            "BLGSL" to Mobile.EmulatorOpen,
            "BLGSGL" to Mobile.EmulatorLeft,
            "BLGB" to Mobile.EmulatorStopped,
        )) assertEquals(story, state, after(story))
        // Without named screens, only the start proves something.
        val eden = Screens("emu", emptyList(), emptyList())
        eden.started()
        assertEquals(Mobile.EmulatorStopped, eden.state)
        eden.shown("emu", "Main")
        assertEquals(Mobile.EmulatorOpen, eden.state)
    }
}
