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

    private fun asConsole() {
        shell("wm size $size")
        shell("wm density $density")
        SystemClock.sleep(2_000)
    }

    @Test
    fun everyScreen() {
        freshFolders(language)
        install("melonds")
        store("melonds-apart", "saves", "Saves")
        store("melonds-apart", "games", "Roms")
        pad("start")
        awaitScreen(Screen.HOME)
        // The answer of the Service draws the screen again: a press at that
        // moment would be lost.
        await("the licence") { it.licence.startsWith("android.licence.trial") }
        // What a player with one emulator sees first.
        val shots = "$size-$language-folders"
        asConsole()
        openFolder("melonds")
        picture("$shots-0-only-emulator")
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.HOME)
        restore()
        SystemClock.sleep(2_000)
        install("retrosite")
        // The picker at the size of the emulator; then the size of a console.
        openFolder("melonds")
        pad("pick")
        openStorage()
        pickFolder("Saves")
        awaitGames("melonds")
        asConsole()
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
        openFolder("retroarch")
        picture("$shots-3-folder")
        pad("others")
        picture("$shots-2-emulators")
        press(KeyEvent.KEYCODE_BUTTON_B)
        withdraw("melonds", "saves")
        emulatorPage("melonds")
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
        pad("game-9")
        picture("$shots-c-blocked")
        press(KeyEvent.KEYCODE_BUTTON_B)

        // The states of the games, and the screens before a game (ECR-53).
        val known = blocked.copy(status = "known", message = "", key = "k")
        val states = listOf(
            known.copy(name = "Star Runner", state = "failed", label = "android.state.failed", why = "android.why.write"),
            known.copy(name = "Lost Island", state = "conflict", label = "android.state.conflict", why = "android.why.conflict"),
            known.copy(name = "Comet Quest", state = "behind", label = "android.state.to_receive", why = "android.why.to_close", pending = true),
            known.copy(name = "Pocket Park", state = "upload_pending", label = "android.state.waiting", why = "android.why.to_send"),
            known.copy(name = "Night Garden", state = "up_to_date", label = "android.state.ok", why = "android.why.ok"),
        )
        onMain { app.session.preview(Linked("melonds", true, games = states)) }
        picture("$shots-d-states")
        pad("game-1")
        picture("$shots-e-conflict-game")
        for ((name, shown) in listOf("f-home-attention" to states, "g-home-pending" to states.drop(2), "h-home-ok" to states.takeLast(1))) {
            onMain {
                app.session.preview(Linked("melonds", true, games = shown))
                app.session.preview(Screen.HOME)
            }
            picture("$shots-$name")
        }
        val gate = Gate("melonds", play = true, games = "Comet Quest")
        for ((name, step) in listOf(
            "i-gate-fetch" to gate,
            "j-gate-close" to gate.copy(step = Step.CLOSE),
            "k-gate-offer" to gate.copy(step = Step.CLOSE, asked = true, offer = true),
            "l-gate-conflict" to gate.copy(step = Step.CONFLICT),
            "m-gate-failed" to gate.copy(step = Step.FAILED, why = "android.why.write_retroarch"),
        )) {
            onMain { app.session.preview(Screen.GATE, step) }
            // The focus is on what to do, even after another step.
            assertEquals(mapOf(Step.CLOSE to "close", Step.CONFLICT to "here", Step.FAILED to "retry")[step.step] ?: "back", focused())
            picture("$shots-$name")
        }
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
