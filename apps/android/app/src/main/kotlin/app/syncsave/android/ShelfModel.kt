package app.syncsave.android

import java.text.Collator
import java.util.Locale
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sqrt

// What the shelf shows, without a view: the same shapes, sizes, labels and
// order as the one of the PC (apps/desktop/src/model/shelf.ts). The values both
// must give are in contracts/shelf/shelf-values.tsv, which the tests of both
// read.

/** What a console reads, in pixels of carts.png: its size, and where its label
 *  shows. at is its place in the drawing. */
class Shape(
    val at: Int, val w: Int, val h: Int, val x: Int, val y: Int, val lw: Int, val lh: Int,
    /** A disc: its label is a circle, and its name is on a strip of paper. */
    val round: Boolean = false,
)

val SHAPES: Map<String, Shape> = linkedMapOf(
    "nds" to Shape(0, 44, 46, 6, 7, 32, 32),
    "n3ds" to Shape(1, 46, 46, 6, 8, 32, 31),
    "switch" to Shape(2, 32, 46, 4, 7, 24, 29),
    "gba" to Shape(3, 56, 34, 8, 7, 40, 20),
    "gb" to Shape(4, 44, 50, 6, 13, 32, 30),
    "nes" to Shape(5, 50, 50, 17, 5, 28, 36),
    "snes" to Shape(6, 56, 42, 12, 8, 32, 23),
    "n64" to Shape(7, 54, 42, 10, 9, 34, 25),
    "md" to Shape(8, 54, 42, 9, 8, 36, 24),
    "gc" to Shape(9, 40, 40, 1, 1, 38, 38, round = true),
    "wii" to Shape(10, 46, 46, 1, 1, 44, 44, round = true),
    "wiiu" to Shape(11, 46, 46, 1, 1, 44, 44, round = true),
    "ps" to Shape(12, 46, 46, 1, 1, 44, 44, round = true),
    "umd" to Shape(13, 46, 46, 6, 5, 34, 34, round = true),
    "card" to Shape(14, 38, 46, 4, 5, 30, 34),
    "none" to Shape(15, 38, 46, 4, 5, 30, 34),
)

/** A console: its shape, its name as the players say it, a shorter one, and the
 *  width of its boxes for a height of one. */
class Console(val shape: String, val name: String, val short: String = name, val box: Double = STANDING)

/** Most boxes stand. */
private const val STANDING = 0.71

val CONSOLES: Map<String, Console> = mapOf(
    "nds" to Console("nds", "Nintendo DS", "DS", 1.12),
    "n3ds" to Console("n3ds", "Nintendo 3DS", "3DS", 1.12),
    "switch" to Console("switch", "Nintendo Switch", "Switch", 0.62),
    "gba" to Console("gba", "Game Boy Advance", "GBA", 1.0),
    "gb" to Console("gb", "Game Boy", box = 1.0),
    "gbc" to Console("gb", "Game Boy Color", box = 1.0),
    "nes" to Console("nes", "NES"),
    "snes" to Console("snes", "Super Nintendo", "SNES", 1.37),
    "n64" to Console("n64", "Nintendo 64", "N64", 1.37),
    "md" to Console("md", "Mega Drive"),
    "gc" to Console("gc", "GameCube"),
    "wii" to Console("wii", "Wii"),
    "wiiu" to Console("wiiu", "Wii U"),
    "psx" to Console("ps", "PlayStation", "PS1", 1.0),
    "ps2" to Console("ps", "PlayStation 2", "PS2"),
    "ps3" to Console("ps", "PlayStation 3", "PS3"),
    "ps4" to Console("ps", "PlayStation 4", "PS4"),
    "psp" to Console("umd", "PSP", box = 0.58),
    "psvita" to Console("card", "PlayStation Vita", "PS Vita"),
    "saturn" to Console("ps", "Saturn"),
    "pce" to Console("card", "PC Engine"),
    "vb" to Console("card", "Virtual Boy"),
    "ws" to Console("card", "WonderSwan"),
)

/** The widest a game may be on the shelf, in pixels of the drawing. */
const val WIDEST = 56

/** Half goes up, as in JavaScript. */
private fun round(v: Double) = floor(v + 0.5).toInt()

/** The box of a game whose picture is a cover, in the proportions of the
 *  picture: none weighs more than another. */
fun boxOf(ratio: Double, most: Int = WIDEST): Shape {
    val shown = min(1.6, max(0.5, ratio))
    val h = round(min(45.0, min(sqrt(1700 / shown), (most - 4) / shown)))
    val w = round(h * shown)
    return Shape(-1, w + 4, h + 2, 3, 1, w, h)
}

/** labels.png: eight colours, never yellow, which is the save; four views. */
const val LABEL_COLOURS = 8
const val LABEL_VIEWS = 4

/** The drawn label of a game without a picture, from its id alone (FNV-1a, 32
 *  bits): the same on every device, whatever the name of the game. */
fun labelOf(id: String): Pair<Int, Int> {
    var hash = 0x811c9dc5.toInt()
    for (c in id) hash = (hash xor c.code) * 0x01000193
    val n = hash.toUInt()
    return (n % LABEL_COLOURS.toUInt()).toInt() to ((n shr 8) % LABEL_VIEWS.toUInt()).toInt()
}

private val spaces = Regex("\\s+")

/** Whether the pixel face holds the name on the label of the game chosen; else
 *  the text face, smaller. */
fun fitsBig(name: String, shape: Shape): Boolean {
    val width = if (shape.round) shape.w - 4 else shape.lw - 2
    val height = if (shape.round) 14 else shape.lh
    val perLine = width * 4 / 12
    var lines = 1
    var used = 0
    for (word in name.split(spaces)) {
        if (word.length > perLine) return false
        if (used > 0 && used + 1 + word.length > perLine) {
            lines++
            used = word.length
        } else {
            used += (if (used > 0) 1 else 0) + word.length
        }
    }
    return lines * 25 <= height * 4
}

/** The size of the letters on the shelf, in pixels of the drawing: smaller when
 *  a long word would be cut. */
fun letterOf(name: String, shape: Shape): Double {
    val width = if (shape.round) shape.w - 4 else shape.lw - 2
    val (most, least) = if (shape.round) 4.6 to 3.8 else 5.4 to 4.2
    val longest = max(1, name.split(spaces).maxOf { it.length })
    return round(min(most, max(least, width / (longest * 0.54))) * 10) / 10.0
}

/** How the games look: what their consoles read, or the boxes of those that
 *  have a cover. */
enum class Look { CARTS, COVERS }

/** The pictures of a game, "" for none; source is the site a downloaded cover
 *  came from. */
data class Images(
    val cover: String = "", val icon: String = "", val source: String = "",
    /** No cover yet, and one is still to be looked for. */
    val coming: Boolean = false,
)

/** What the player chose about the covers to download (AD-27). */
data class Covers(val available: Boolean, val allowed: Boolean, val answered: Boolean, val source: String, val url: String)

/** A game on the shelf. */
data class ShelfGame(
    /** Its place among the games of the player (Model.titles). */
    val index: Int,
    val app: String, val game: Game,
    /** System and title id: what its label comes from, the same everywhere. */
    val id: String,
    val system: String,
    /** The names of its console; "" for one the shelf does not know. */
    val console: String, val short: String,
    val shape: String, val box: Double,
    val images: Images = Images(),
) {
    /** The picture it shows, and whether it is a cover: a cartridge never shows
     *  one. */
    fun picture(look: Look): Pair<String, Boolean> =
        if (look == Look.COVERS && images.cover.isNotEmpty()) images.cover to true else images.icon to false

    fun same(other: ShelfGame?) = other != null && app == other.app && game.adapter == other.game.adapter && id == other.id
}

/** The system and the title id of a game: those of its save when it is
 *  followed. */
fun idOf(g: Game): Pair<String, String> {
    val key = g.key.split('/')
    return if (key.size >= 2) key[0] to key[1] else g.system to g.ref
}

/** When the account last received some progress of a game, whatever the save
 *  (clock of the Service, INV-16). */
fun lastPlayed(g: Game): Long = g.playthroughs.maxOfOrNull { it.saved } ?: 0

/** fetching: covers are being downloaded; else none is waited for. */
fun shelfGames(titles: List<Pair<String, Game>>, images: Map<String, Images>, other: String, fetching: Boolean = false): List<ShelfGame> =
    titles.mapIndexed { i, (app, g) ->
        val (system, title) = idOf(g)
        val c = CONSOLES[system]
        val own = images["$system/$title"] ?: Images()
        ShelfGame(
            i, app, g, "$system/${title.uppercase(Locale.ROOT)}", system, c?.name ?: other, c?.short ?: other,
            c?.shape ?: "card", c?.box ?: STANDING, if (own.coming && !fetching) own.copy(coming = false) else own,
        )
    }

/** The game played last among these, null when nobody knows. */
fun lastOne(games: List<ShelfGame>): ShelfGame? = games.maxByOrNull { lastPlayed(it.game) }?.takeIf { lastPlayed(it.game) > 0 }

/** In the order of the shelf: first and the games of its console, then the
 *  others by console; by name within each. */
fun inOrder(games: List<ShelfGame>, first: ShelfGame?, language: String): List<ShelfGame> {
    val words = Collator.getInstance(Locale.forLanguageTag(language))
    val head = games.find { it.same(first) }
    val rank = { g: ShelfGame -> if (g === head) 0 else if (g.console == head?.console) 1 else 2 }
    return games.sortedWith { a, b ->
        val (x, y) = rank(a) to rank(b)
        when {
            x != y -> x - y
            x == 2 && a.console != b.console -> words.compare(a.console, b.console)
            else -> words.compare(a.game.name, b.game.name).takeIf { it != 0 } ?: a.id.compareTo(b.id)
        }
    }
}

/** The consoles of the player, in the order of the shelf: name, then short
 *  name. */
fun consolesOf(games: List<ShelfGame>): List<Pair<String, String>> = games.map { it.console to it.short }.distinctBy { it.first }

/** The room the shelf keeps above the plank, in pixels of the drawing: the
 *  tallest of its games, so that the plank never moves. */
fun tallest(games: List<ShelfGame>): Int = max(47, games.maxOfOrNull { SHAPES.getValue(it.shape).h } ?: 0)
