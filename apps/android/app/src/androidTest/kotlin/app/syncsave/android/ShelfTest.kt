package app.syncsave.android

import android.os.Debug
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.DocumentsContract
import android.view.KeyEvent
import android.view.View
import android.view.Window
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.FixMethodOrder
import org.junit.Test
import org.junit.runners.MethodSorters
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

/** The shelf with a gamepad and with a finger, its pictures, and what it
 *  costs. */
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class ShelfTest : WithThePc() {
    @After
    fun restore() {
        onMain { app.session.drawn = null }
    }

    private val games = ShelfGames.some(6)

    private fun shelf(m: Model) {
        fresh()
        install("melonds")
        onMain {
            app.session.drawn = ShelfGames::draw
            app.session.preview { m }
        }
        eventually("the shelf") { true.takeIf { shows("missing") } }
    }

    private fun view(tag: String): View = onMain { activityNow().window.decorView.findViewWithTag<View>(tag)!! }
    private fun activityNow() = androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
        .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED).first()

    private fun name() = onMain { app.session.model.game?.name }

    /** The games by where they stand. */
    private fun order() = onMain {
        val root = activityNow().window.decorView
        app.session.model.titles.indices.mapNotNull { root.findViewWithTag<View>("title-$it") }.sortedBy { it.left }.map { (it as CartView).game!!.game }
    }

    /** E10-REQ-16, 17: everything with the gamepad. */
    @Test
    fun a_withTheGamepad() {
        shelf(ShelfGames.model(games, Look.CARTS, ShelfGames.images(games, { it % 2 == 0 }, { true })))
        val order = order()
        assertEquals("the last one played comes first", games[0], order[0])
        assertEquals("with its console, then console by console", order.map { it.system }.distinct().size, order.zipWithNext().count { (a, b) -> a.system != b.system } + 1)
        assertEquals("title-0", focused())

        // Along the shelf: nothing is pressed, the game under it follows.
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        assertEquals(order[1].name, name())
        awaitText(order[1].name)
        press(KeyEvent.KEYCODE_DPAD_LEFT)
        press(KeyEvent.KEYCODE_DPAD_LEFT)
        assertEquals("it stops at its end", "title-0", focused())
        repeat(order.size + 2) { press(KeyEvent.KEYCODE_DPAD_RIGHT) }
        assertEquals("missing", focused())
        awaitText(text("android.games.missing_body").take(20))
        press(KeyEvent.KEYCODE_BUTTON_A)
        assertEquals("app-melonds", focused())
        press(KeyEvent.KEYCODE_BUTTON_B)
        assertEquals("missing", focused())

        // The triggers go from a console to the next one, around.
        press(KeyEvent.KEYCODE_BUTTON_R1)
        assertEquals("the first console", setOf(order[0].system), order().map { it.system }.toSet())
        assertTrue("${focused()}", "${focused()}".startsWith("title-"))
        press(KeyEvent.KEYCODE_BUTTON_L1)
        assertEquals(games.size, order().size)
        press(KeyEvent.KEYCODE_BUTTON_L2)
        assertEquals("the last console", setOf(order.last().system), order().map { it.system }.toSet())
        press(KeyEvent.KEYCODE_BUTTON_R2)
        assertEquals(games.size, order().size)

        // Cartridges, covers, and back: the same game, at the same place.
        pad("title-0")
        press(KeyEvent.KEYCODE_BUTTON_B)
        val middle = { view("title-0").let { v -> IntArray(2).also(v::getLocationOnScreen)[0] + v.width / 2 } }
        val before = middle()
        press(KeyEvent.KEYCODE_BUTTON_Y)
        assertEquals(Look.COVERS, onMain { app.session.model.look })
        assertEquals("title-0", focused())
        awaitText(text("android.shelf.carts"))
        assertEquals("a box", true, onMain { (view0() as CartView).boxed })
        assertTrue("moved from $before to ${middle()}", kotlin.math.abs(middle() - before) < view("title-0").width / 3)
        press(KeyEvent.KEYCODE_BUTTON_X)
        assertEquals(Look.CARTS, onMain { app.session.model.look })
        assertEquals("a cartridge never shows a cover", false, onMain { (view0() as CartView).boxed })

        // A goes to "Play"; a save taken changes nothing; B goes back up.
        press(KeyEvent.KEYCODE_BUTTON_A)
        assertEquals("play", focused())
        pad("save-save1")
        assertEquals("play", focused())
        assertEquals("save1", onMain { app.session.model.taken })
        awaitText(text("android.shelf.keeps", "name" to "100 %", "current" to "Sans mourir").take(30))
        press(KeyEvent.KEYCODE_BUTTON_B)
        assertEquals("title-0", focused())
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        assertEquals("another game: nothing is taken", null, onMain { app.session.model.taken })
        walk("look-covers")
        press(KeyEvent.KEYCODE_BUTTON_B)
        assertTrue("${focused()}".startsWith("title-"))
        press(KeyEvent.KEYCODE_BUTTON_B)
        awaitScreen(Screen.PLAYERS)
        report("étagère à la manette : croix, gâchettes, A vers « Jouer », B pour remonter, Y pour passer des cartouches aux jaquettes")
    }

    private fun view0(): View = activityNow().window.decorView.findViewWithTag("title-0")

    /** Everything with the finger. */
    @Test
    fun b_withTheFinger() {
        shelf(ShelfGames.model(games, Look.CARTS, ShelfGames.images(games, { true }, { true })))
        touch("look-covers")
        await("the covers") { it.look == Look.COVERS }
        val second = order()[1]
        touch("title-${games.indexOf(second)}")
        await("the game touched") { it.game?.name == second.name }
        awaitText(second.name)
        touch("console-1")
        eventually("one console") { true.takeIf { order().map { it.system }.toSet().size == 1 } }
        touch("console-0")
        eventually("every console") { true.takeIf { order().size == games.size } }
        touch("title-0")
        touch("save-save2")
        await("the save touched") { it.taken == "save2" }
        touch("look-carts")
        await("the cartridges") { it.look == Look.CARTS }
        device.pressBack()
        awaitScreen(Screen.PLAYERS)
        report("étagère au doigt : un jeu, une console, une sauvegarde, l'interrupteur")
    }

    /** INV-1, AD-26: the cover the player has beside a game shows, read through
     *  the folder they authorised, which does not change. */
    @Test
    fun c_theCoverBesideTheGame() {
        startWithThePc("melonds")
        store("melonds", "saves", "Roms")
        link("melonds")
        // Another launcher puts it there, beside the games.
        val folder = DocumentsContract.createDocument(app.contentResolver, document("melonds", "nds"), DocumentsContract.Document.MIME_TYPE_DIR, "covers")!!
        val file = DocumentsContract.createDocument(app.contentResolver, folder, "image/png", "Comet Quest.png")!!
        app.contentResolver.openOutputStream(file, "wt")!!.use { it.write(ShelfGames.draw("cover|3|0.9|Comet Quest")) }
        val before = state("Roms")
        pad("done")
        synced()
        val m = await("the cover", 30) { m -> m.images.values.any { it.cover.isNotEmpty() } }
        assertEquals("a cover of the player has no source", "", m.images.values.first { it.cover.isNotEmpty() }.source)
        walk("title-" + onMain { app.session.model.titles.indexOfFirst { it.second.name == "Comet Quest" } })
        press(KeyEvent.KEYCODE_BUTTON_Y)
        eventually("the box") { true.takeIf { onMain { (activityNow().currentFocus as? CartView)?.boxed } == true } }
        picture("etagere-vraie-jaquette")
        assertEquals("the folder changed", before, state("Roms"))
        report("jaquette à côté du jeu : lue dans le dossier autorisé, montrée en mode « Jaquettes », dossier intact")
    }

    /** AD-27: asked once, when covers are wanted; nothing waits for the answer. */
    @Test
    fun d_theAgreement() {
        startWithThePc("melonds")
        store("melonds", "saves", "Roms")
        link("melonds")
        pad("done")
        synced()
        await("what the catalogue allows", 30) { it.covers?.available == true }
        assertFalse("asked with cartridges", shows("covers-yes"))
        press(KeyEvent.KEYCODE_BUTTON_Y)
        awaitText(text("android.covers.ask"))
        pad("covers-no")
        await("the answer") { it.covers?.answered == true && !it.covers!!.allowed }
        assertFalse("asked again", shows("covers-yes"))
        assertEquals("the covers stay", Look.COVERS, onMain { app.session.model.look })
        // Changed in the settings, and kept.
        pad("settings")
        pad("covers")
        await("the new answer") { it.covers?.allowed == true }
        assertFalse("on a network the player pays for", onMain { app.session.coversAnywhere })
        awaitText(text("android.settings.covers_anywhere_off"))
        SystemClock.sleep(1_000)
        app.session.awaitCore(60)
        onMain { app.startSession() }
        onMain { activityNow().recreate() }
        await("the answer kept", 60) { it.covers?.allowed == true && it.look == Look.COVERS }
        report("jaquettes à télécharger : demandé une fois, jamais en mode « Cartouches » ; la réponse se change dans les réglages et se garde")
    }

    /** In milliseconds, from a change to its picture on the screen, and the part
     *  of it that keeps the main thread. */
    private fun drawn(act: () -> Unit): Pair<Long, Long> {
        val done = CountDownLatch(1)
        var start = 0L
        var acted = 0L
        var end = 0L
        onMain {
            start = SystemClock.elapsedRealtimeNanos()
            act()
            acted = SystemClock.elapsedRealtimeNanos()
            val root = activityNow().window.decorView
            root.viewTreeObserver.registerFrameCommitCallback {
                end = SystemClock.elapsedRealtimeNanos()
                done.countDown()
            }
            root.invalidate()
        }
        assertTrue("a frame", done.await(20, TimeUnit.SECONDS))
        return (end - start) / 1_000_000 to (acted - start) / 1_000_000
    }

    private fun memory(): Int {
        repeat(2) { Runtime.getRuntime().gc() }
        SystemClock.sleep(700)
        return Debug.MemoryInfo().also(Debug::getMemoryInfo).totalPss / 1024
    }

    /** What the shelf costs on this emulator, which has no graphics card;
     *  nothing moves at rest. */
    @Test
    fun e_measures() {
        for (n in listOf(1, 40, 300)) {
            val games = ShelfGames.some(n)
            val m = ShelfGames.model(games, Look.COVERS, ShelfGames.images(games, { it % 4 != 3 }, { true }))
            fresh()
            onMain {
                app.session.drawn = ShelfGames::draw
                app.session.preview { m.copy(screen = Screen.SETTINGS) }
            }
            SystemClock.sleep(1_000)
            val before = memory()
            val (first, held) = drawn { app.session.preview { m } }
            SystemClock.sleep(1_500)
            val open = memory()
            onMain { app.session.preview { m.copy(screen = Screen.SETTINGS) } }
            SystemClock.sleep(300)
            val (again, _) = drawn { app.session.preview { m } }
            SystemClock.sleep(1_000)
            val steps = (1..minOf(30, n)).map {
                drawn { activityNow().dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_DPAD_RIGHT)) }
            }.sortedBy { it.first }
            SystemClock.sleep(1_500)
            val after = memory()
            val (turned, _) = drawn { app.session.look(Look.CARTS) }
            SystemClock.sleep(1_500)
            // At rest, not one picture is drawn again.
            val frames = AtomicInteger()
            val watch = Window.OnFrameMetricsAvailableListener { _, _, _ -> frames.incrementAndGet() }
            onMain { activityNow().window.addOnFrameMetricsAvailableListener(watch, Handler(Looper.getMainLooper())) }
            SystemClock.sleep(3_000)
            onMain { activityNow().window.removeOnFrameMetricsAvailableListener(watch) }
            assertEquals("frames drawn at rest", 0, frames.get())
            assertTrue("$n games: shown in $first ms", first < 3_000)
            assertTrue("$n games: ${after - before} MB", after - before < 120)
            report(
                "étagère de $n jeux : affichée en $first ms (fil principal $held ms), revenue en $again ms, un pas en ${steps[steps.size / 2].first} ms " +
                    "(au pire ${steps.last().first}), cartouches en $turned ms ; mémoire $before Mo avant, $open Mo affichée, $after Mo après ${steps.size} pas ; 0 image dessinée au repos",
            )
        }
    }
}
