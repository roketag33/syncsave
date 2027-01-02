package app.syncsave.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** What the shelf shows, without a screen. */
class ShelfModelTest {
    private fun game(system: String, title: String, name: String, vararg saved: Long, state: String = "up_to_date") = Game(
        system, title, name, "known", "", emptyMap(), "$system/$title/family/main", emptyList(), state,
        adapter = "a", title = title, playthroughs = saved.mapIndexed { i, at -> Playthrough("p$i", "", i == 0, true, at) },
    )

    private fun shelf(vararg games: Game, images: Map<String, Images> = emptyMap()) = shelfGames(games.map { "app" to it }, images, "other")

    private fun number(v: Double) = if (v % 1.0 == 0.0) "${v.toInt()}" else "$v"
    private fun sized(s: Shape) = listOf(s.w, s.h, s.x, s.y, s.lw, s.lh)

    /** The same cartridge, the same label, the same letters and the same box as
     *  on a PC: the values are those that its own tests check. */
    @Test
    fun theValuesOfThePc() {
        val lines = File("../../../contracts/shelf/shelf-values.tsv").readLines().filter { it.isNotEmpty() }
        val kinds = HashMap<String, Int>()
        for (line in lines) {
            val (kind, a, b) = line.split('\t')
            kinds.merge(kind, 1, Int::plus)
            val found: List<Any> = when (kind) {
                "shape" -> listOf(a) + sized(SHAPES.getValue(a)) + if (SHAPES.getValue(a).round) "round" else "flat"
                "console" -> shelf(game(a, "X", "X"))[0].let { listOf(a, it.shape, it.console, it.short, number(it.box)) }
                "label" -> labelOf(a).let { listOf(a, it.first, it.second) }
                "name" -> SHAPES.getValue(a).let { listOf(a, b, number(letterOf(b, it)), if (fitsBig(b, it)) "big" else "small") }
                "box" -> listOf<Any>(a, b) + sized(boxOf(a.toDouble(), b.toInt()))
                "order" -> {
                    val games = shelf(*b.split(',').map { it.split(' ', '/') }.map { (system, title, name) -> game(system, title, name) }.toTypedArray())
                    listOf(a, b, inOrder(games, games.find { it.id == a }, "en").joinToString(",") { it.id })
                }
                else -> error(line)
            }
            assertEquals(line, (listOf(kind) + found).joinToString("\t"))
        }
        assertEquals(setOf("shape", "console", "label", "name", "box", "order"), kinds.keys)
        assertEquals("the shapes are in the order of carts.png", SHAPES.values.map { it.at }, SHAPES.values.indices.toList())
    }

    /** A cover is waited for only while some are being downloaded. */
    @Test
    fun aCoverIsWaitedForWhileSomeCome() {
        val titles = listOf("app" to game("nds", "A", "Alpha"), "app" to game("nds", "B", "Bravo"))
        val images = mapOf("nds/A" to Images(icon = "i", coming = true), "nds/B" to Images(cover = "c"))
        assertEquals(listOf(true, false), shelfGames(titles, images, "other", fetching = true).map { it.images.coming })
        assertEquals(listOf(false, false), shelfGames(titles, images, "other").map { it.images.coming })
        assertEquals("i" to false, shelfGames(titles, images, "other", fetching = true)[0].picture(Look.COVERS))
    }

    @Test
    fun theLastOnePlayedComesFirst() {
        val games = shelf(game("nds", "A", "Alpha", 10), game("switch", "B", "Bravo"), game("nds", "D", "Delta"), game("switch", "E", "Écho", 5, 20))
        assertEquals("Écho", lastOne(games)?.game?.name)
        assertEquals(listOf("Écho", "Bravo", "Alpha", "Delta"), inOrder(games, lastOne(games), "fr").map { it.game.name })
        assertEquals(listOf("Switch", "DS"), consolesOf(inOrder(games, lastOne(games), "fr")).map { it.second })
        assertNull("nobody knows", lastOne(shelf(game("nds", "A", "Alpha"))))
    }

    /** The label comes from the key of the save, in capitals as on a PC,
     *  whatever the name of the file. */
    @Test
    fun theIdIsTheOneOfThePc() {
        val g = game("nds", "ab12cd", "Whatever")
        assertEquals("nds/AB12CD", shelf(g)[0].id)
        assertEquals("nds/REF", shelf(g.copy(key = "", ref = "ref"))[0].id)
    }

    /** A cartridge never shows a cover; a game without one keeps its
     *  cartridge among the boxes. */
    @Test
    fun whichPicture() {
        val both = shelf(game("nds", "A", "Alpha"), images = mapOf("nds/A" to Images("cover", "icon")))[0]
        assertEquals("icon" to false, both.picture(Look.CARTS))
        assertEquals("cover" to true, both.picture(Look.COVERS))
        assertEquals("icon" to false, both.copy(images = Images(icon = "icon")).picture(Look.COVERS))
        assertEquals("" to false, both.copy(images = Images(cover = "cover")).picture(Look.CARTS))
    }

    @Test
    fun noBoxIsWiderThanItsPlace() {
        for (i in 1..40) for (most in listOf(32, 44, 56)) {
            val box = boxOf(i / 10.0, most)
            assertTrue("${i / 10.0} in $most: ${box.w}", box.w <= most + 1 && box.h <= 47)
        }
    }
}
