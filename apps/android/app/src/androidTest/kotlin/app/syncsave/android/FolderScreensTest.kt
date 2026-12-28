package app.syncsave.android

import android.os.SystemClock
import android.view.KeyEvent
import app.syncsave.core.mobile.Mobile
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/** Pictures of the screens of the folders, on small consoles. */
@RunWith(Parameterized::class)
class FolderScreensTest(private val size: String, private val density: Int, private val language: String) {
    @After
    fun restore() {
        shell("wm size reset")
        shell("wm density reset")
    }

    @Test
    fun everyScreen() {
        freshFolders(language)
        install("melonds", "retrosite")
        store("melonds-apart", "saves", "Saves")
        store("melonds-apart", "games", "Roms")
        pad("start")
        awaitScreen(Screen.HOME)
        // The answer of the Service draws the screen again: a press at that
        // moment would be lost.
        await("the licence") { it.licence.startsWith("android.licence.trial") }
        // The picker at the size of the emulator; then the size of a console.
        pad("find")
        pad("emulator-melonds")
        pad("pick")
        pickFolder("Saves")
        awaitGames("melonds")
        shell("wm size $size")
        shell("wm density $density")
        SystemClock.sleep(2_000)
        val shots = "$size-$language-folders"
        picture("$shots-4-to-confirm")
        pad("show")
        picture("$shots-5-games-folder")
        onMain { app.session.problem(Mobile.ProblemWrongGames) }
        picture("$shots-6-wrong")
        press(KeyEvent.KEYCODE_BUTTON_B)
        pad("game-0")
        picture("$shots-7-game")
        press(KeyEvent.KEYCODE_BUTTON_B)
        press(KeyEvent.KEYCODE_BUTTON_B)
        picture("$shots-1-home")
        pad("find")
        picture("$shots-2-emulators")
        pad("emulator-retroarch")
        picture("$shots-3-folder")
        press(KeyEvent.KEYCODE_BUTTON_B)
        press(KeyEvent.KEYCODE_BUTTON_B)
        withdraw("melonds", "saves")
        pad("app-melonds")
        pad("again")
        await("the failure", 30) { m -> !m.scanning && m.linkedApp?.failure != null }
        picture("$shots-8-lost")
        val profiles = listOf(Profile("eden", "1", 12), Profile("eden", "2", 1))
        val blocked = Game("snes", "x", "Star Runner", "blocked", "catalog.unknown_core", mapOf("ref" to "Star Runner"), "", emptyList())
        for ((name, linked) in listOf(
            "9-profiles" to Linked("melonds", true, profiles = profiles),
            "a-empty" to Linked("melonds", true),
            "b-known" to Linked("melonds", true, games = (1..9).map { blocked.copy(name = "Comet Quest $it", status = "known") } + blocked),
        )) {
            onMain { app.session.preview(linked) }
            picture("$shots-$name")
        }
        // The cross goes down the whole list.
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        repeat(12) { if (focused() != "game-9") press(KeyEvent.KEYCODE_DPAD_DOWN) }
        assertEquals("game-9", focused())
        press(KeyEvent.KEYCODE_BUTTON_A)
        picture("$shots-c-blocked")
    }

    companion object {
        // 4.7 and 5.5 inches in 16:9, then 3.92 inches in 1240x1080, the
        // screen of the Retroid Pocket Classic.
        @JvmStatic
        @Parameterized.Parameters(name = "{0} {2}")
        fun cases() = listOf(
            arrayOf("1334x750", 320, "fr"), arrayOf("1334x750", 320, "es"), arrayOf("1920x1080", 400, "fr"), arrayOf("1920x1080", 400, "en"),
            arrayOf("1240x1080", 320, "fr"), arrayOf("1240x1080", 320, "es"), arrayOf("1240x1080", 320, "en"),
        )
    }
}
