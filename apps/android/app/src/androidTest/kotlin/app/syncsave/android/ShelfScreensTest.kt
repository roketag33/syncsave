package app.syncsave.android

import android.os.SystemClock
import android.view.View
import org.junit.After
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.Parameterized

/** Pictures of the shelf, with no game, one, a few and many, as cartridges, as
 *  covers, and with covers that are missing; no text is cut. */
@RunWith(Parameterized::class)
class ShelfScreensTest(private val size: String, private val density: Int) {
    @After
    fun restore() {
        onMain { app.session.drawn = null }
        shell("wm size reset")
        shell("wm density reset")
    }

    private fun show(name: String, language: String, m: Model) {
        onMain {
            app.session.preview { Model() }
            app.session.preview { m }
        }
        SystemClock.sleep(600)
        if (m.screen == Screen.HOME) {
            var where = ""
            val (left, right, width) = onMain {
                val root = androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
                    .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED).first().window.decorView
                val carts = (m.titles.indices.map { "title-$it" } + "missing").mapNotNull { root.findViewWithTag<CartView>(it) }
                val at = carts.single { it.chosen }.let { v -> IntArray(2).also(v::getLocationOnScreen)[0] to v.width }
                where = carts.joinToString { "${it.tag} ${it.left}+${it.width}${if (it.chosen) "*" else ""}" } + " scrolled " + ((carts[0].parent as View).parent as View).scrollX
                Triple(at.first, at.first + at.second, root.width)
            }
            assertTrue("$size $language $name: the game chosen is out of sight, $left to $right of $width; $where", left >= 0 && right <= width)
        }
        picture("etagere-$size-$language-$name")
    }

    @Test
    fun everyShelf() {
        fresh()
        install("melonds") // its games open by themselves
        shell("wm size $size")
        shell("wm density $density")
        SystemClock.sleep(2_000)
        onMain { app.session.drawn = ShelfGames::draw }
        // The first picture after a change of size may still be the old screen.
        onMain { app.session.preview { Model(screen = Screen.LOADING) } }
        SystemClock.sleep(3_000)
        val sources = Covers(available = true, allowed = false, answered = false, source = "Jaquettes Exemple", url = "https://jaquettes.example/")
        for (language in listOf("fr", "en", "es")) {
            onMain { Texts(app).language = language }
            show("0-jeux", language, ShelfGames.model(emptyList()))
            for (n in listOf(1, 6, 40, 300)) {
                val games = ShelfGames.some(n)
                val icons = ShelfGames.images(games, { true }, { it % 3 != 2 })
                show("$n-jeux-sans-images", language, ShelfGames.model(games))
                show("$n-jeux-cartouches", language, ShelfGames.model(games, Look.CARTS, icons))
                show("$n-jeux-jaquettes", language, ShelfGames.model(games, Look.COVERS, icons))
                show("$n-jeux-melange", language, ShelfGames.model(games, Look.COVERS, ShelfGames.images(games, { it % 2 == 0 }, { it % 3 != 2 })))
            }
            val games = ShelfGames.some(40)
            val images = ShelfGames.images(games, { it % 2 == 0 }, { it % 3 != 2 })
            val carts = ShelfGames.model(games, Look.CARTS, images)
            show("autre-sauvegarde", language, carts.copy(game = games[0], taken = "save1"))
            show("accord", language, carts.copy(look = Look.COVERS, covers = sources))
            show("renommer", language, carts.copy(game = games[0], renaming = true))
            show("jeu-manque", language, carts.copy(missing = true))
            show("au-milieu", language, ShelfGames.model(ShelfGames.some(300), Look.CARTS, ShelfGames.images(ShelfGames.some(300), { false }, { it % 4 == 1 })).let { it.copy(game = it.titles[150].second) })
            val twenty = List(20) { ShelfGames.save(it, if (it == 3) "Celle où on ne prend ni épée ni bouclier jusqu'au bout" else "Essai ${it + 1}", it * 30L) }
            val long = ShelfGames.game(900, "gc", "Les extraordinaires aventures de la petite comète et de ses amis", twenty)
            show("noms-longs-20-sauvegardes", language, ShelfGames.model(listOf(long) + games.take(5)).copy(game = long))
            val closed = ShelfGames.game(901, "snes", "Soleil couchant", ShelfGames.three).copy(opens = false)
            show("ouvrir-emulateur", language, ShelfGames.model(emptyList()).copy(folders = listOf(Linked(ShelfGames.other.id, true, games = listOf(closed) + games.take(3)))))
            val states = listOf("conflict", "failed", "local_changes", "behind").mapIndexed { i, s -> ShelfGames.game(910 + i, "nds", "Comète ${i + 1}", listOf(ShelfGames.save(0, "", 5L + i)), s) }
            for (g in states.take(2)) show("etat-${g.state}", language, ShelfGames.model(states).copy(game = g))
            show("hors-ligne", language, carts.copy(problem = "android.error.offline"))
            show("recue", language, carts.copy(notice = "android.home.received", received = "Royaume de minuit"))
            show("reglages", language, carts.copy(screen = Screen.SETTINGS, covers = sources.copy(allowed = true, answered = true)))
        }
    }

    companion object {
        // The Retroid Pocket Classic, a telephone held upright, a console of
        // 4.7 inches in 750p.
        @JvmStatic
        @Parameterized.Parameters(name = "{0}")
        fun cases() = listOf(arrayOf("1240x1080", 320), arrayOf("1080x2280", 440), arrayOf("1334x750", 320))
    }
}
