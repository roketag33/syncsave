package app.syncsave.android

import android.os.SystemClock
import android.view.KeyEvent
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/** Pictures of every screen, in the three languages, on the screens of small
 *  consoles; no text is cut (E10-REQ-16). */
@RunWith(Parameterized::class)
class ScreensTest(private val size: String, private val density: Int, private val language: String) {
    @After
    fun restore() {
        shell("wm size reset")
        shell("wm density reset")
    }

    @Test
    fun everyScreen() {
        shell("wm size $size")
        shell("wm density $density")
        SystemClock.sleep(2_000)
        val shots = "$size-$language"
        fresh(language)
        picture("$shots-1-welcome")
        pad("join")
        await("a code") { it.code != null }
        picture("$shots-2-pairing")
        assertEquals("http://127.0.0.1:8080/account", readQr())
        host("mode", "m" to "down")
        await("the failure") { it.problem != null }
        picture("$shots-3-offline")
        host("mode", "m" to "up")
        host("pair", "code" to await("a code") { it.code != null && it.problem == null }.code!!)
        awaitScreen(Screen.HOME)
        await("the licence") { it.licence.startsWith("android.licence.trial") }
        picture("$shots-4-home")
        pad("who")
        await("who plays") { it.screen == Screen.PLAYERS && !it.busy && it.players.isNotEmpty() }
        picture("$shots-4b-players")
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.HOME)
        pad("settings")
        picture("$shots-5-settings")
        pad("name")
        picture("$shots-6-name")
        press(KeyEvent.KEYCODE_BUTTON_B)
        pad("account")
        val link = await("the link") { it.link != null }.link
        picture("$shots-7-account")
        assertEquals(link, readQr())
        press(KeyEvent.KEYCODE_BUTTON_B)
        pad("unpair")
        picture("$shots-8-unpair")
        press(KeyEvent.KEYCODE_BUTTON_B)
        pad("about")
        picture("$shots-9-about")
        host("licence", "state" to "refunded")
        press(KeyEvent.KEYCODE_BUTTON_B)
        press(KeyEvent.KEYCODE_BUTTON_B)
        pad("check")
        await("the licence") { it.licence == "android.licence.refunded" }
        checkTexts("$shots refunded")
    }

    companion object {
        // 5.5 inches in 1080p, 4.7 inches in 750p, 3.92 inches in 1240x1080
        // (Retroid Pocket Classic), 3.7 inches in 4:3, and a
        // telephone held upright.
        @JvmStatic
        @Parameterized.Parameters(name = "{0} {2}")
        fun cases() = listOf("1920x1080" to 400, "1334x750" to 320, "1240x1080" to 320, "1280x960" to 400, "1080x2280" to 440)
            .flatMap { (size, density) -> listOf("en", "fr", "es").map { arrayOf(size, density, it) } }
    }
}
